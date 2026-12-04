#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Stage and verify artifact-based Pages publication from trusted main."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import time
from urllib.parse import quote

import website


pages, public, release, timing = website.pages, website.public, website.release, website.timing
SITE = 'https://insonic.io/'
MANIFEST = 'pages-publication.json'
BUILD_MARKER = 'documentation-build.json'
HISTORY = Path(__file__).with_name('pages-history.json')
LIMIT = 4 << 20
STAGED_PAYLOAD_BYTES = 160 << 20
SHA256 = re.compile(r'[0-9a-f]{64}')
VERSION = re.compile(r'[0-9]+\.[0-9]+\.[0-9]+')
WORKFLOWS = {'.github/workflows/release.yml', '.github/workflows/website.yml'}


def preflight(api):
    endpoint = website.ENDPOINT
    site = api.call('GET', endpoint + '/pages') or {}
    if site.get('build_type') != 'workflow' or site.get('cname') != pages.DOMAIN or site.get('https_enforced') is not True:
        raise ValueError('Pages must deploy through Actions with the existing domain and HTTPS')
    environment = api.call('GET', endpoint + '/environments/github-pages') or {}
    policy = environment.get('deployment_branch_policy') or {}
    if policy != {'protected_branches': False, 'custom_branch_policies': True}:
        raise ValueError('Pages must use the main-only deployment environment')
    rules = api.call('GET', endpoint + '/environments/github-pages/deployment-branch-policies') or {}
    branches = [(item.get('name'), item.get('type')) for item in rules.get('branch_policies', [])]
    if rules.get('total_count') != 1 or branches != [('main', 'branch')]:
        raise ValueError('Pages environment is not limited to main')


def deployment_identity(env):
    if env.get('GITHUB_REF') != 'refs/heads/main' or env.get('GITHUB_EVENT_NAME') != 'workflow_dispatch':
        raise ValueError('Pages publication requires a trusted main dispatch')
    return {'workflow_revision': pages.commit_sha(env['GITHUB_SHA']),
            'run_id': int(env['GITHUB_RUN_ID']), 'run_attempt': int(env['GITHUB_RUN_ATTEMPT'])}


def public_bytes(path, *, deadline, fetch=public.http.read, missing_ok=False):
    return fetch(SITE + quote(path, safe='/'), max_bytes=LIMIT, deadline=deadline, missing_ok=missing_ok)


def route(path, url):
    path = pages.member_path(path)
    possible = [path]
    if path == 'index.html' or path.endswith('/index.html'):
        directory = path.removesuffix('index.html')
        possible.extend((directory, directory.rstrip('/')))
    if url not in {SITE + quote(value, safe='/') for value in possible}:
        raise ValueError('Pages manifest URL differs from its static path')


def checked_manifest(raw):
    if len(raw) > LIMIT:
        raise ValueError('Pages manifest exceeds limit')
    value = json.loads(raw)
    if (not isinstance(value, dict) or value.get('kind') != 'insonic-pages-publication'
            or value.get('format') != 1 or value.get('site') != SITE
            or not VERSION.fullmatch(value.get('version', ''))):
        raise ValueError('Pages manifest identity is invalid')
    for key in ('workflow_revision', 'revision', 'release_revision'):
        pages.commit_sha(value.get(key))
    for key in ('run_id', 'run_attempt', 'release_id'):
        if type(value.get(key)) is not int or value[key] < 1:
            raise ValueError('Pages manifest run or release identity is invalid')
    paths = value.get('paths')
    if not isinstance(paths, list) or not 0 < len(paths) <= public.http.MAX_PATHS:
        raise ValueError('Pages manifest path inventory is invalid')
    entries, urls, aliases = {}, set(), set()
    for item in paths:
        path, url, digest = item['path'], item['url'], item['sha256']
        route(path, url)
        if (not SHA256.fullmatch(digest) or url in urls or path == MANIFEST
                or (path in entries and digest != entries[path])
                or (path not in entries and path.casefold() in aliases)):
            raise ValueError('Pages manifest has conflicting or duplicate entries')
        urls.add(url)
        aliases.add(path.casefold())
        entries[path] = digest
    version = value['version']
    required = {'index.html', BUILD_MARKER, 'docs/latest/index.html',
                f'docs/v{version}/index.html', f'schemas/v{version}/master.schema.json'}
    if not required <= entries.keys() or SITE not in urls or len(entries) != value.get('checked_files'):
        raise ValueError('Pages manifest is missing required entry points')
    return value, entries


def workflow_authority(api, manifest):
    run_id, attempt = manifest['run_id'], manifest['run_attempt']
    endpoint = f'{website.ENDPOINT}/actions/runs/{run_id}/attempts/{attempt}'
    run = api.call('GET', endpoint) or {}
    if (run.get('id') != run_id or run.get('run_attempt') != attempt or run.get('status') != 'completed'
            or run.get('head_sha') != manifest['workflow_revision'] or run.get('head_branch') != 'main'
            or run.get('event') != 'workflow_dispatch' or run.get('path') not in WORKFLOWS):
        raise ValueError('Live Pages inventory does not identify a trusted publication run')
    response = api.call('GET', endpoint + '/jobs?per_page=100') or {}
    jobs = response.get('jobs', [])
    deploys = [job for job in jobs if job.get('name', '').endswith(' / Deploy Pages artifact')]
    if (len(jobs) != response.get('total_count') or len(deploys) != 1
            or deploys[0].get('status') != 'completed' or deploys[0].get('conclusion') != 'success'):
        raise ValueError('Live Pages inventory does not identify a successful deployment')


def live_history(api, bootstrap, deadline, fetch):
    baseline = json.loads(HISTORY.read_text(encoding='utf-8'))
    if bootstrap:
        if public_bytes(MANIFEST, deadline=deadline, fetch=fetch, missing_ok=True) is not None:
            raise ValueError('An Actions Pages manifest is already deployed')
        endpoint = website.ENDPOINT
        ref = api.call('GET', endpoint + '/git/ref/heads/' + pages.BRANCH) or {}
        commit = baseline['previous_pages_commit']
        ref_object = ref.get('object') or {}
        if ref_object.get('type') != 'commit' or ref_object.get('sha') != commit:
            raise ValueError('Initial Pages cutover requires the exact legacy rollback ref')
        previous = api.call('GET', endpoint + '/git/commits/' + commit) or {}
        if previous.get('tree', {}).get('sha') != baseline['previous_pages_tree']:
            raise ValueError('Initial Pages cutover requires the exact legacy rollback tree')
        return baseline, {}
    raw = public_bytes(MANIFEST, deadline=deadline, fetch=fetch)
    previous, entries = checked_manifest(raw)
    workflow_authority(api, previous)
    return baseline, entries


def published_documentation(source_root, revision, output, api, assets_api, *, fetch=website.package_response):
    """Retrieve the exact published docs without downloading the product packages."""
    version = release.versions(source_root)
    release.exact_source(revision, source_root, tag='v' + version)
    release.trusted_history(revision, assets_api)
    metadata = {}

    def fetch_metadata(url):
        if url not in metadata:
            metadata[url] = fetch(url)
        return metadata[url]

    product = website.published_product(api, version, fetch_metadata, include_documentation=True)
    if product['release_revision'] != revision:
        raise ValueError('Published Pages source differs from the selected release')
    artifact = product['documentation']
    if artifact['size_bytes'] > pages.STATIC_PAYLOAD_BYTES:
        raise ValueError('Published Pages archive exceeds its compressed size limit')
    archive = output / artifact['name']
    assets_api.download_asset(artifact['id'], archive, artifact['size_bytes'], artifact['sha256'])
    if release.file_entry(archive) != {key: artifact[key] for key in ('name', 'size_bytes', 'sha256')}:
        raise ValueError('Downloaded Pages archive differs from the published release')
    release.verify_documentation(archive, version, revision, require_release=True)
    if website.published_product(api, version, fetch_metadata, include_documentation=True) != product:
        raise ValueError('Published Pages authority changed during archive retrieval')
    return archive, version, product


def stage(archive, version, revision, product, api, identity, output, *, bootstrap=False, fetch=public.http.read):
    preflight(api)
    deadline = time.monotonic() + timing.SUBPROCESS_SECONDS
    baseline, history = live_history(api, bootstrap, deadline, fetch)
    files = pages.prepare_archive(archive, version, revision, set(baseline['docs']) | set(baseline['schemas']) | set(history),
                                  staged_bytes=STAGED_PAYLOAD_BYTES)
    if bootstrap and pages.git_blob_sha(files[BUILD_MARKER]) != baseline['documentation_build_blob']:
        raise ValueError('Initial Pages cutover requires the exact predecessor release export')
    website.immutable_schemas({'entries': baseline['schemas']}, files)
    for path, digest in history.items():
        if path.startswith('schemas/v') and hashlib.sha256(files[path]).hexdigest() != digest:
            raise ValueError('Pages export changes an already published schema')
    files.pop('CNAME', None)
    files.pop('.nojekyll', None)
    if MANIFEST in files or any(part.startswith('.') for path in files for part in path.split('/')):
        raise ValueError('Pages export uses a reserved deployment path')
    urls = [item['url'] for item in product['packages']]
    digests = {path: hashlib.sha256(data).hexdigest() for path, data in files.items()}
    paths = [{'path': path, 'url': url, 'sha256': digests[path]}
             for url, path in public.inventory(files, version, revision, SITE, urls)]
    manifest = {**identity, 'kind': 'insonic-pages-publication', 'format': 1, 'site': SITE,
                'version': version, 'revision': revision, 'release_revision': product['release_revision'],
                'release_id': product['release_id'], 'paths': paths, 'checked_files': len(files)}
    raw = (json.dumps(manifest, separators=(',', ':')) + '\n').encode('utf-8')
    checked_manifest(raw)

    output.mkdir(parents=True, exist_ok=False)
    for path, data in files.items():
        target = output / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
    (output / MANIFEST).write_bytes(raw)
    return raw


def verify(api, raw, *, fetch=public.http.read, read_many=public.http.read_many):
    manifest, _ = checked_manifest(raw)
    deadline = time.monotonic() + timing.SUBPROCESS_SECONDS
    if public_bytes(MANIFEST, deadline=deadline, fetch=fetch) != raw:
        raise ValueError('Live Pages manifest differs from the selected deployment')
    product = website.published_product(api, manifest['version'])
    if any(product[key] != manifest[key] for key in ('release_id', 'release_revision')):
        raise ValueError('Published release differs from the selected Pages deployment')
    paths = manifest['paths']
    results = read_many([{'url': item['url']} for item in paths], deadline=deadline)
    if (len(results) != len(paths) or any(result.get('url') != path['url'] or 'error' in result
            or result.get('sha256') != path['sha256'] for path, result in zip(paths, results))):
        raise ValueError('Live Pages paths or bytes differ from the selected deployment')
    for package in product['packages']:
        if website.package_response(package['url'], head=True) != package['size_bytes']:
            raise ValueError('Public package size differs from published metadata')
    if public_bytes(MANIFEST, deadline=deadline, fetch=fetch) != raw:
        raise ValueError('Deployment changed during live Pages verification')
    if website.published_product(api, manifest['version']) != product:
        raise ValueError('Published release changed during live Pages verification')
    return {**manifest, 'phase': 'verified', 'checked_urls': len(paths), 'packages': product['packages'],
            'manifest_sha256': hashlib.sha256(raw).hexdigest()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command', choices=('preflight', 'stage-release', 'stage-website', 'verify', 'smoke', 'completion'))
    parser.add_argument('--archive', type=Path)
    parser.add_argument('--receipt', type=Path)
    parser.add_argument('--source-root', type=Path)
    parser.add_argument('--revision')
    parser.add_argument('--output', type=Path)
    parser.add_argument('--directory', type=Path)
    parser.add_argument('--bootstrap', action='store_true')
    parser.add_argument('--worker', action='store_true', help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.bootstrap and args.command != 'stage-release':
        parser.error('--bootstrap requires stage-release')
    if not args.worker:
        with website.processes.ProcessTree([sys.executable, str(Path(__file__).resolve()), *sys.argv[1:], '--worker'],
                                           cwd=website.ROOT, env=dict(os.environ)) as owned:
            try:
                out, err = owned.process.communicate(timeout=timing.ARTIFACT_PRODUCER_SECONDS + timing.CLEANUP_SECONDS)
            except subprocess.TimeoutExpired:
                owned.kill()
                owned.process.communicate(timeout=timing.CLEANUP_SECONDS)
                raise TimeoutError('Pages phase exhausted its owned process budget') from None
            sys.stdout.buffer.write(out)
            sys.stderr.buffer.write(err)
            return owned.process.returncode
    token = os.environ.get('GH_TOKEN', '')
    api = website.API(token)
    if args.command == 'preflight':
        preflight(api)
    elif args.command in ('stage-release', 'stage-website'):
        identity = deployment_identity(os.environ)
        attempt = pages.PromotionReceipt(args.output, {**identity, 'phase': 'qualifying', 'site': SITE})
        try:
            if args.command == 'stage-release':
                with tempfile.TemporaryDirectory(prefix='pages-release-', dir=args.output.parent) as temporary:
                    assets_api = release.GitHub(token, read_only=True)
                    archive, version, product = published_documentation(args.source_root, args.revision,
                                                                       Path(temporary), api, assets_api)
                    attempt.record({'phase': 'staging', 'version': version, 'revision': args.revision,
                                    'archive_sha256': product['documentation']['sha256']})
                    raw = stage(archive, version, args.revision, product, api, identity,
                                args.directory, bootstrap=args.bootstrap)
            else:
                value = json.loads(args.receipt.read_text(encoding='utf-8'))
                website.qualified(args.archive, value, api)
                version, revision = value['version'], value['site_revision']
                product = website.published_product(api, version)
                attempt.record({'phase': 'staging', 'version': version, 'revision': revision})
                raw = stage(args.archive, version, revision, product, api, identity, args.directory)
            attempt.record({'phase': 'staged', 'manifest_sha256': hashlib.sha256(raw).hexdigest()})
        except Exception as error:
            attempt.failed(error)
            raise
    else:
        preflight(api)
        deadline = time.monotonic() + timing.SUBPROCESS_SECONDS
        if args.command == 'smoke':
            raw = public_bytes(MANIFEST, deadline=deadline)
            manifest, _ = checked_manifest(raw)
            workflow_authority(api, manifest)
        else:
            raw = args.receipt.read_bytes()
            manifest, _ = checked_manifest(raw)
            if any(manifest[key] != value for key, value in deployment_identity(os.environ).items()):
                raise ValueError('Pages receipt belongs to a different run or attempt')
        if args.command == 'completion':
            if public_bytes(MANIFEST, deadline=deadline) != raw:
                raise ValueError('Deployment changed after live browser verification')
        else:
            initial = {key: manifest[key] for key in ('run_id', 'run_attempt', 'workflow_revision', 'version', 'revision')}
            attempt = pages.PromotionReceipt(args.output, {**initial, 'phase': 'verifying', 'site': SITE,
                                             'manifest_sha256': hashlib.sha256(raw).hexdigest()})
            try:
                website.write(args.output, verify(api, raw))
            except Exception as error:
                attempt.failed(error)
                raise
    print(f'Pages {args.command} completed.')
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, TimeoutError, tarfile.TarError):
        print('Pages phase failed. Inspect the run-specific evidence for the failed stage.', file=sys.stderr)
        sys.exit(1)
