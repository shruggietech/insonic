# SPDX-License-Identifier: Apache-2.0
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest
from unittest.mock import Mock, patch

import public_verification_test as public_fixture


ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'scripts'))
spec = importlib.util.spec_from_file_location('pages_actions', ROOT / 'scripts/pages-actions.py')
actions = importlib.util.module_from_spec(spec)
spec.loader.exec_module(actions)
COMMIT, TREE = 'b' * 40, 'c' * 40
REVISION, VERSION = public_fixture.REVISION, public_fixture.VERSION
IDENTITY = {'workflow_revision': 'd' * 40, 'run_id': 81, 'run_attempt': 2}
SCHEMA = f'schemas/v{VERSION}/master.schema.json'
NESTED = f'docs/v{VERSION}/__next.docs/$d$version/__PAGE__.txt'
FLAT = f'docs/v{VERSION}/__next.docs.$d$version.__PAGE__.txt'


class API:
    def __init__(self):
        self.calls = []
        self.head = COMMIT
        self.branch = 'main'
        self.result = 'success'

    def call(self, method, endpoint):
        if method != 'GET':
            raise AssertionError('Pages script attempted a remote write')
        self.calls.append(endpoint)
        if endpoint.endswith('/pages'):
            return {'build_type': 'workflow', 'cname': 'insonic.io', 'https_enforced': True}
        if endpoint.endswith('/environments/github-pages'):
            return {'deployment_branch_policy': {'protected_branches': False, 'custom_branch_policies': True}}
        if endpoint.endswith('/deployment-branch-policies'):
            return {'total_count': 1, 'branch_policies': [{'name': self.branch, 'type': 'branch'}]}
        if endpoint.endswith('/git/ref/heads/gh-pages'):
            return {'object': {'type': 'commit', 'sha': self.head}}
        if endpoint.endswith('/git/commits/' + COMMIT):
            return {'tree': {'sha': TREE}}
        if endpoint.endswith('/actions/runs/81/attempts/2'):
            return {'id': 81, 'run_attempt': 2, 'head_sha': IDENTITY['workflow_revision'], 'head_branch': 'main',
                    'event': 'workflow_dispatch', 'status': 'completed', 'path': '.github/workflows/release.yml'}
        if endpoint.endswith('/actions/runs/81/attempts/2/jobs?per_page=100'):
            return {'total_count': 1, 'jobs': [{'name': 'promote-pages / Deploy Pages artifact',
                    'status': 'completed', 'conclusion': self.result}]}
        raise AssertionError(endpoint)


class PublishedRelease:
    def __init__(self, archive):
        self.api_metadata_reads = 0
        self.metadata_requests = []
        self.downloads = []
        self.change_after_download = False
        self.mismatch_download = False
        self.archive = archive
        self.tag = 'v' + VERSION
        self.url = f'https://github.com/shruggietech/insonic/releases/download/{self.tag}/'
        packages = [
            f'insonic_{VERSION}_{platform}_{variant}{extension}'
            for platform, extension in (('windows_amd64', '.zip'), ('linux_amd64', '.tar.gz'))
            for variant in ('cli', 'desktop')
        ] + [f'insonic_{VERSION}_windows_amd64_installer.msi', f'insonic_{VERSION}_windows_amd64_setup.exe']
        payloads = {name: name.encode('utf-8') for name in [*packages, 'offline-help.tar.gz']}
        payloads['documentation.tar.gz'] = archive
        entries = [{'name': name, 'size_bytes': len(data), 'sha256': hashlib.sha256(data).hexdigest()}
                   for name, data in payloads.items()]
        manifest = {'kind': 'release-candidate', 'repository': 'shruggietech/insonic', 'version': VERSION,
                    'schema_version': VERSION, 'tag': self.tag, 'revision': REVISION, 'assets': entries}
        manifest_bytes = json.dumps(manifest).encode('utf-8')
        checksums = [*entries, {'name': 'release-manifest.json', 'sha256': hashlib.sha256(manifest_bytes).hexdigest()}]
        sums_bytes = ''.join(entry['sha256'] + '  ' + entry['name'] + '\n'
                             for entry in sorted(checksums, key=lambda value: value['name'])).encode('utf-8')
        self.metadata = {self.url + 'release-manifest.json': manifest_bytes, self.url + 'SHA256SUMS': sums_bytes}
        payloads.update({'release-manifest.json': manifest_bytes, 'SHA256SUMS': sums_bytes})
        self.assets = [{'id': index, 'name': name, 'size': len(data), 'state': 'uploaded',
                        'digest': 'sha256:' + hashlib.sha256(data).hexdigest(), 'browser_download_url': self.url + name}
                       for index, (name, data) in enumerate(payloads.items(), 1)]

    def call(self, method, endpoint):
        if method != 'GET':
            raise AssertionError('Published documentation must use read-only release metadata')
        if endpoint.endswith('/releases/tags/' + self.tag):
            return {'id': 123, 'draft': False, 'prerelease': False, 'tag_name': self.tag,
                    'published_at': '2026-12-02T08:01:00Z', 'target_commitish': REVISION}
        if endpoint.endswith('/git/ref/tags/' + self.tag):
            return {'object': {'type': 'commit', 'sha': REVISION}}
        if endpoint.endswith('/releases/123/assets?per_page=100'):
            self.api_metadata_reads += 1
            return self.assets
        raise AssertionError(endpoint)

    @property
    def documentation(self):
        return next(asset for asset in self.assets if asset['name'] == 'documentation.tar.gz')

    def fetch(self, url):
        self.metadata_requests.append(url)
        return self.metadata[url]

    def download_asset(self, identity, path, size, sha256):
        asset = self.documentation
        if (identity, path.name, size, sha256) != (asset['id'], asset['name'], asset['size'], asset['digest'][7:]):
            raise AssertionError('Only the bound documentation asset may be fetched')
        self.downloads.append(identity)
        path.write_bytes((b'X' + self.archive[1:]) if self.mismatch_download else self.archive)
        if self.change_after_download:
            asset['id'] += 1000


class PagesActionsTest(unittest.TestCase):
    def setUp(self):
        self.fixture = public_fixture.PublicTests()
        self.fixture.setUp()
        self.addCleanup(self.fixture.doCleanups)
        self.directory = Path(self.fixture.temp.name)
        self.fixture.files[FLAT] = b'published segment'
        self.fixture.pack()
        baseline = self.directory / 'history.json'
        baseline.write_text(json.dumps({'previous_pages_commit': COMMIT, 'previous_pages_tree': TREE,
            'documentation_build_blob': actions.pages.git_blob_sha(self.fixture.files[actions.BUILD_MARKER]),
            'docs': [NESTED], 'schemas': {SCHEMA: actions.pages.git_blob_sha(self.fixture.files[SCHEMA])}}), encoding='utf-8')
        self.enterContext(patch.object(actions, 'HISTORY', baseline))
        self.api = API()
        self.product = {'release_revision': REVISION, 'release_id': 123, 'packages': [{'url': self.fixture.asset, 'size_bytes': 42}]}

    def stage(self, *, name='staged', bootstrap=True, fetch=lambda *args, **options: None):
        return actions.stage(self.fixture.archive, VERSION, REVISION, self.product, self.api, IDENTITY,
                             self.directory / name, bootstrap=bootstrap, fetch=fetch)

    def test_initial_stage_and_branchless_replay_preserve_bytes_and_paths(self):
        raw = self.stage()
        manifest, entries = actions.checked_manifest(raw)
        self.assertEqual(entries[NESTED], hashlib.sha256(self.fixture.files[FLAT]).hexdigest())
        self.assertEqual((self.directory / 'staged' / NESTED).read_bytes(), self.fixture.files[FLAT])
        self.assertEqual(manifest['run_attempt'], 2)
        self.api.calls.clear()
        result = self.stage(name='next', bootstrap=False, fetch=lambda *args, **options: raw)
        self.assertEqual(result, raw)
        self.assertFalse(any('/git/' in endpoint for endpoint in self.api.calls))
        self.api.result = 'failure'
        with self.assertRaisesRegex(ValueError, 'successful deployment'):
            self.stage(name='invalid', bootstrap=False, fetch=lambda *args, **options: raw)

    def test_bootstrap_requires_absence_and_exact_legacy_rollback(self):
        with self.assertRaisesRegex(ValueError, 'already deployed'):
            self.stage(fetch=lambda *args, **options: b'{}')
        with self.assertRaises(TimeoutError):
            self.stage(fetch=lambda *args, **options: self.fail_network())
        self.api.head = 'f' * 40
        with self.assertRaisesRegex(ValueError, 'rollback ref'):
            self.stage()
        self.api.head = COMMIT
        self.api.branch = 'gh-pages'
        with self.assertRaisesRegex(ValueError, 'limited to main'):
            self.stage()
        self.assertFalse((self.directory / 'staged').exists())

    def fail_network(self):
        raise TimeoutError('network unavailable')

    def test_mismatched_versioned_schema_fails_before_materializing(self):
        self.fixture.files[SCHEMA] = b'changed'
        self.fixture.pack()
        with self.assertRaisesRegex(ValueError, 'schema'):
            self.stage()
        self.assertFalse((self.directory / 'staged').exists())

    def test_verifies_staged_urls_and_fences_manifest_before_and_after(self):
        raw = self.stage()
        manifest, _ = actions.checked_manifest(raw)
        urls = {item['url']: item['sha256'] for item in manifest['paths']}
        def batch(jobs, **options):
            return [{'url': item['url'], 'sha256': urls[item['url']]} for item in jobs]
        with patch.object(actions.website, 'published_product', return_value=self.product), patch.object(
                actions.website, 'package_response', return_value=42):
            verified = actions.verify(self.api, raw, fetch=lambda *args, **options: raw, read_many=batch)
            self.assertEqual(verified['phase'], 'verified')
            markers = iter([raw, b'changed deployment'])
            with self.assertRaisesRegex(ValueError, 'changed during'):
                actions.verify(self.api, raw, fetch=lambda *args, **options: next(markers), read_many=batch)
            urls[actions.SITE] = '0' * 64
            with self.assertRaisesRegex(ValueError, 'paths or bytes differ'):
                actions.verify(self.api, raw, fetch=lambda *args, **options: raw, read_many=batch)

    def retrieve_documentation(self, remote):
        output = self.directory / 'retrieved'
        output.mkdir()
        assets_api = Mock(spec=actions.release.GitHub, wraps=remote)
        with patch.object(actions.release, 'versions', return_value=VERSION), patch.object(
                actions.release, 'exact_source') as source, patch.object(actions.release, 'trusted_history') as trusted:
            result = actions.published_documentation(self.directory, REVISION, output, remote, assets_api, fetch=remote.fetch)
            source.assert_called_once_with(REVISION, self.directory, tag='v' + VERSION)
            trusted.assert_called_once_with(REVISION, assets_api)
            return result

    def test_retrieves_only_documentation_and_rechecks_all_published_metadata(self):
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        archive, version, product = self.retrieve_documentation(remote)
        self.assertEqual(version, VERSION)
        self.assertEqual(archive.read_bytes(), remote.archive)
        self.assertEqual(remote.downloads, [product['documentation']['id']])
        self.assertEqual(remote.api_metadata_reads, 2)
        self.assertEqual(remote.metadata_requests, list(remote.metadata))
        self.assertEqual(len(product['packages']), 6)
        previous = actions.website.published_product(remote, VERSION, remote.fetch)
        self.assertNotIn('documentation', previous)

    def test_official_metadata_mismatch_blocks_any_payload_download(self):
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        remote.documentation['digest'] = 'sha256:' + '0' * 64
        with self.assertRaisesRegex(ValueError, 'asset differs from manifest'):
            self.retrieve_documentation(remote)
        self.assertEqual(remote.downloads, [])

    def test_rejects_downloaded_archive_digest_mismatch(self):
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        remote.mismatch_download = True
        with self.assertRaisesRegex(ValueError, 'archive differs'):
            self.retrieve_documentation(remote)
        self.assertEqual(len(remote.downloads), 1)

    def test_oversized_published_archive_blocks_payload_download(self):
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        with patch.object(actions.pages, 'STATIC_PAYLOAD_BYTES', 1):
            with self.assertRaisesRegex(ValueError, 'compressed size limit'):
                self.retrieve_documentation(remote)
        self.assertEqual(remote.downloads, [])

    def test_rejects_official_asset_identity_drift_after_download(self):
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        remote.change_after_download = True
        with self.assertRaisesRegex(ValueError, 'authority changed'):
            self.retrieve_documentation(remote)
        self.assertEqual(len(remote.downloads), 1)

    def test_rejects_snapshot_even_when_published_digests_match(self):
        marker = json.loads(self.fixture.files[actions.BUILD_MARKER])
        marker['documentation_target'] = 'snapshot'
        self.fixture.files[actions.BUILD_MARKER] = json.dumps(marker).encode()
        self.fixture.pack()
        remote = PublishedRelease(self.fixture.archive.read_bytes())
        with self.assertRaisesRegex(ValueError, 'release-target'):
            self.retrieve_documentation(remote)
        self.assertEqual(len(remote.downloads), 1)
