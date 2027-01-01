#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Bounded native qualification, verified archives and hidden child tooling."""
import argparse
from contextlib import contextmanager
import hashlib
import json
import math
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parent))
import qualification_timing as timing
from process_tree import ProcessTree, native_webview_environment, native_webview_probe
from go_module_notices import PATCH_POLICIES, repository_patch_source

ROOT = Path(__file__).resolve().parent.parent
LOCK = json.loads((ROOT / 'internal/qualification/dependencies.json').read_text(encoding='utf-8'))
VERSION = json.loads((ROOT / 'package.json').read_text(encoding='utf-8'))['version']
BUILD = ROOT / 'build/native'


def validate_pins(go_mod=None, lock=None):
    source = (ROOT / 'go.mod').read_text(encoding='utf-8') if go_mod is None else go_mod
    selected = LOCK if lock is None else lock
    expected = {'go': selected['go'], 'github.com/wailsapp/wails/v2': 'v' + selected['wails'],
                'github.com/LadybugDB/go-ladybug': selected['ladybug']['binding']}
    for dependency, version in expected.items():
        match = re.search(r'^\s*' + re.escape(dependency) + r'\s+(\S+)', source, re.MULTILINE)
        if not match or match.group(1) != version:
            raise ValueError('qualification dependency pin differs: ' + dependency)
    validate_maintained_sources(selected)


def validate_maintained_sources(selected=None):
    selected = LOCK if selected is None else selected
    expected = {}
    for module, policy in PATCH_POLICIES.items():
        _, identity = repository_patch_source(module)
        manifest = policy['directory'] + '.source.json'
        authority = json.loads((ROOT / manifest).read_text(encoding='utf-8'))
        expected[module] = {'version': policy['version'], 'manifest': manifest,
                            'upstream_sum': authority['upstream_sum'], 'patched_sum': identity[2]}
    if selected.get('maintained_sources') != expected:
        raise ValueError('qualification maintained source identities differ')

def xvfb_command(args, *, runner='/usr/bin/xvfb-run'):
    # Ubuntu's xvfb-run merges the client's stderr into stdout. Preserve the
    # original stderr on fd 9, then restore it in the client before exec. Fixed
    # shell programs receive every executable/argument separately, never as code.
    return ['/bin/sh', '-c', 'exec "$@" 9>&2', 'insonic-xvfb', str(runner), '-a',
            '/bin/sh', '-c', 'exec "$@" 2>&9 9>&-', 'insonic-xvfb-child', *args]


def webview_qualification_command(executable):
    args = [executable, '--webview-qualification']
    if platform.system() == 'Linux':
        return xvfb_command(['/usr/bin/env', 'INSONIC_QUALIFICATION_XVFB=1', *args])
    return args


def child(args, *, env=None, timeout=timing.SUBPROCESS_SECONDS, allow_detached=False):
    timeout = timing.phase_bound(timeout)
    merged = os.environ.copy()
    if env:
        merged.update(env)
    with ProcessTree([str(arg) for arg in args], cwd=ROOT, env=merged, allow_detached=allow_detached) as tree:
        started = time.monotonic()
        try:
            stdout, stderr = tree.process.communicate(timeout=timeout)
            if tree.process.returncode == 0 and native_webview_probe(args, merged):
                if not tree.wait_for_descendants(timeout - (time.monotonic() - started)):
                    raise subprocess.TimeoutExpired(args, timeout)
        except subprocess.TimeoutExpired:
            tree.kill()
            stdout, stderr = tree.process.communicate(timeout=timing.CLEANUP_SECONDS)
            # Keep controlled compiler/test checkpoints when a bounded child
            # times out, so the failed stage remains diagnosable.
            sys.stdout.buffer.write(stdout)
            sys.stderr.buffer.write(stderr)
            raise
        result = tree.process.returncode
    if result:
        # Controlled compiler/test output is useful; no live/user credentials are supplied.
        sys.stdout.buffer.write(stdout)
        sys.stderr.buffer.write(stderr)
        raise RuntimeError('qualification child failed')
    return stdout

def archive_path(root, name):
    relative = PurePosixPath(name.replace('\\', '/'))
    if relative.is_absolute() or '..' in relative.parts or ':' in name:
        raise ValueError('archive path escapes destination')
    target = root.joinpath(*relative.parts)
    if not target.resolve().is_relative_to(root.resolve()):
        raise ValueError('archive path escapes destination')
    return target

def extract(archive, destination):
    destination.mkdir(parents=True, exist_ok=True)
    if zipfile.is_zipfile(archive):
        with zipfile.ZipFile(archive) as source:
            for entry in source.infolist():
                target = archive_path(destination, entry.filename)
                if entry.is_dir():
                    target.mkdir(parents=True, exist_ok=True)
                else:
                    target.parent.mkdir(parents=True, exist_ok=True)
                    with source.open(entry) as data, target.open('wb') as output:
                        shutil.copyfileobj(data, output)
    else:
        with tarfile.open(archive) as source:
            entries = source.getmembers()
            for entry in entries:
                target = archive_path(destination, entry.name)
                if entry.isdir():
                    target.mkdir(parents=True, exist_ok=True)
                elif entry.isfile():
                    target.parent.mkdir(parents=True, exist_ok=True)
                    with source.extractfile(entry) as data, target.open('wb') as output:
                        shutil.copyfileobj(data, output)
                    target.chmod(entry.mode & 0o755)
                elif not entry.issym() and not entry.islnk():
                    raise ValueError('unsupported archive entry')
            # Materialize verified loader aliases; never follow archive-created links.
            for entry in entries:
                if entry.issym() or entry.islnk():
                    target = archive_path(destination, entry.name)
                    link = str(PurePosixPath(entry.name).parent / entry.linkname) if entry.issym() else entry.linkname
                    original = archive_path(destination, link)
                    if not original.is_file():
                        # SONAME aliases may chain; resolve within the archive map.
                        by_name = {str(PurePosixPath(item.name)): item for item in entries}
                        seen = set()
                        while link in by_name and by_name[link].issym():
                            if link in seen:
                                raise ValueError('archive link cycle')
                            seen.add(link)
                            link = str(PurePosixPath(link).parent / by_name[link].linkname)
                        original = archive_path(destination, link)
                    target.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(original, target)

def prepare():
    os_name = {'Windows': 'windows', 'Linux': 'linux'}.get(platform.system())
    if os_name is None:
        raise ValueError('unsupported host platform; choose Windows or Linux x86-64')
    arch = {'AMD64': 'amd64', 'x86_64': 'amd64', 'arm64': 'arm64', 'aarch64': 'arm64'}[platform.machine()]
    key = os_name + '_' + arch
    if key not in ('windows_amd64', 'linux_amd64'):
        raise ValueError('unsupported package architecture')
    BUILD.mkdir(parents=True, exist_ok=True)
    from media_source_build import fetch_pin
    receipt = {'platform': key, 'go': LOCK['go'], 'wails': LOCK['wails'], 'assets': []}
    for name, repo in [('ladybug', 'LadybugDB/ladybug'), ('cueson', 'shruggietech/cueson')]:
        filename, digest = LOCK[name]['assets'][key]
        # Reuse the existing three-attempt, verified/atomic source acquisition.
        # Its 60-second scheduling budget is below the old 120-second socket wait.
        url = f'https://github.com/{repo}/releases/download/v{LOCK[name]["version"]}/{filename}'
        archive = fetch_pin({'name': filename, 'url': url, 'sha256': digest}, cache=BUILD)
        destination = BUILD / name
        extract(archive, destination)
        receipt['assets'].append({'name': filename, 'sha256': digest})
    if os.name == 'nt':
        from windows_openssl import prepare as prepare_openssl
        prepare_openssl()
    library = next((BUILD / 'ladybug').rglob('lbug.h')).parent
    cueson = next((BUILD / 'cueson').rglob('cueson.exe' if os.name == 'nt' else 'cueson'))
    cueson.chmod(0o755)
    library_flags = library.as_posix()
    flags = f'-L{library_flags}'
    if os.name != 'nt':
        flags += f' -Wl,-rpath,{library_flags}'
    values = {'CGO_ENABLED': '1', 'CGO_CFLAGS': f'-I{library_flags}', 'CGO_LDFLAGS': flags,
              'CUESON_EXECUTABLE': str(cueson), 'INSONIC_NATIVE_LIBRARY': str(library)}
    (BUILD / 'environment.json').write_text(json.dumps(values, indent=2) + '\n', encoding='utf-8')
    (BUILD / 'asset-receipt.json').write_text(json.dumps(receipt, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(receipt))

def native_env():
    values = json.loads((BUILD / 'environment.json').read_text(encoding='utf-8'))
    values['PATH'] = values['INSONIC_NATIVE_LIBRARY'] + os.pathsep + os.environ['PATH']
    if os.name == 'nt':
        # Loader dependencies belong to the prepared library, independently of
        # whether compilation uses the default or an isolated MSYS2 toolchain.
        compiler = Path(os.environ.get('INSONIC_MSYS2_ROOT', 'C:/msys64')) / 'ucrt64/bin'
        paths = [str(BUILD / 'openssl')]
        if compiler.is_dir():
            paths.append(str(compiler))
        values['PATH'] = os.pathsep.join(paths + [values['PATH']])
    return values

def cueson_probe(env):
    exe = env['CUESON_EXECUTABLE']
    version = child([exe, 'version']).decode().strip()
    if LOCK['cueson']['version'] != version:
        raise ValueError('wrong Cueson version')
    schema = child([exe, 'schema'])
    if hashlib.sha256(schema).hexdigest() != LOCK['cueson']['schema_sha256']:
        raise ValueError('Cueson schema identity mismatch')
    if schema != (ROOT / 'internal/subtitles/schema/cueson.schema.json').read_bytes():
        raise ValueError('packaged Cueson schema differs from runtime schema')
    with tempfile.TemporaryDirectory() as directory:
        directory = Path(directory)
        fixture = directory / 'source.srt'
        data = b'1\n00:00:00,000 --> 00:00:01,000\nQualification source.\n\n'
        fixture.write_bytes(data)
        document = directory / 'document.cueson'
        child([exe, 'encode', '--output', document, fixture])
        source = json.loads(document.read_text(encoding='utf-8'))
        if source['schema_version'] != '1.2.0':
            raise ValueError('Cueson encoded wrong current identity')
        source['media_timing'] = {'duration_milliseconds': 1000}
        source['cues'][0]['speaker_attributions'] = [
            {'speaker_id': '11111111-1111-4111-8111-111111111111', 'start_milliseconds': 100, 'end_milliseconds': 400},
            {'speaker_id': '22222222-2222-4222-8222-222222222222', 'start_milliseconds': 200, 'end_milliseconds': 600},
            {'speaker_id': '11111111-1111-4111-8111-111111111111'},
        ]
        document.write_text(json.dumps(source, separators=(',', ':')) + '\n', encoding='utf-8', newline='\n')
        child([exe, 'validate', '--format', 'cueson', document])
        report = json.loads(child([exe, 'inspect', '--json', document]))
        expected = {'attribution_count': 3, 'timed_attribution_count': 2, 'untimed_attribution_count': 1,
                    'media_timing_present': True, 'media_boundary_check': 'checked', 'cue_media_conflict_count': 0}
        if report.get('consumer_annotations') != expected:
            raise ValueError('Cueson consumer annotation inspection differs')
        child([exe, 'render', '--to', 'srt', '--output', directory / 'rendered.srt', document])
        restored = directory / 'restored.srt'
        child([exe, 'restore', '--no-metadata', '--output', restored, document])
        if restored.read_bytes() != data:
            raise ValueError('subtitle source restoration differs')
        strict = directory / 'strict.srt'
        with ProcessTree([str(arg) for arg in [exe, 'render', '--strict', '--to', 'srt', '--output', strict, document]], cwd=ROOT, env=os.environ.copy()) as tree:
            try:
                stdout, stderr = tree.process.communicate(timeout=timing.READINESS_SECONDS)
            except subprocess.TimeoutExpired:
                tree.kill()
                tree.process.communicate(timeout=timing.CLEANUP_SECONDS)
                raise
            if tree.process.returncode != 1 or strict.exists() or stdout or b'strict' not in stderr:
                raise ValueError('strict annotated export did not refuse before publication')
    return {'version': version, 'schema_sha256': LOCK['cueson']['schema_sha256'],
            'source_roundtrip': 'passed', 'consumer_overlap_untimed': 'passed', 'strict_loss_refusal': 'passed'}

def native():
    for script in ["test-media-tools.py", "test-media-fixtures.py", "test-processing-worker.py"]:
        sys.stdout.buffer.write(child([sys.executable, ROOT / "scripts" / script]))
    sys.stdout.buffer.write(child([sys.executable, ROOT / "scripts/media-fixtures.py", "--native"]))
    env = native_env()
    cueson = cueson_probe(env)
    packages = ['./internal/qualification', './internal/backendsetup', './internal/subtitles',
                './internal/graph', './internal/app', './internal/backup']
    tags = 'native_ladybug,system_ladybug'
    # Cold compilation and actual acceptance each retain the bounded child
    # allowance. The second invocation runs every test, without a -run filter.
    sys.stdout.buffer.write(go_tests([ '-run', '^$', '-tags', tags, *packages], env=env))
    # JSON emits package/test start events immediately; verbose text can buffer
    # an entire unfinished package and hide its active test on an outer timeout.
    output = go_tests([ '-json', '-v', '-tags', tags, *packages], env=env)
    sys.stdout.buffer.write(output)
    (BUILD / 'native-receipt.json').write_text(json.dumps({'cueson': cueson, 'native_pair': 'passed'}, indent=2) + '\n', encoding='utf-8')

def go_tests(arguments, *, env=None):
    return child(['go', 'test', '-timeout=' + str(timing.GO_TEST_SECONDS) + 's', *arguments],
                 env=env, timeout=timing.GO_TEST_PROCESS_SECONDS)


def assets():
    help_dir = ROOT / 'site/offline'
    if not (help_dir / 'index.html').is_file():
        raise ValueError('build offline help before desktop assets')
    target = ROOT / 'desktop/assets'
    target.mkdir(parents=True, exist_ok=True)
    shutil.copytree(help_dir, target / 'help', dirs_exist_ok=True)
    shutil.copyfile(ROOT / 'brand/kit/tokens/interface.css', target / 'interface.css')
    shutil.copyfile(ROOT / 'brand/kit/tokens/typography.css', target / 'typography.css')
    (target / 'fonts').mkdir(exist_ok=True)
    for font in ['Geist-Regular.woff2', 'SpaceGrotesk-Medium.woff2', 'GeistMono-Regular.woff2']:
        shutil.copyfile(ROOT / 'brand/kit/fonts/woff2' / font, target / 'fonts' / font)

QUALIFICATION_STAGES = frozenset(('module fixtures mounted ready library-import audio-playback video-playback metadata-date assembly cue-seek terms speakers pipelines jobs settings keyboard-help explore-calendar explore-query explore-graph query-assistance rosters audio-replacement model-references import-presets complete journey-entered journey-fixtures-request journey-fixtures-returned help-open-request help-open-returned help-control-ready help-frame-ready help-fonts-ready help-network-blocked help-reference-dispatched help-navigation-complete help-closed help-journey-complete complete-smoke-request watchdog-timeout terminal').split())
QUALIFICATION_STAGES |= frozenset(('daily-find', 'daily-answer', 'daily-originals', 'daily-import-outcome', 'visual-library', 'relationships', 'compact-library-identity'))


def record_progress(observation, stderr):
    if observation is None:
        return
    records = []
    last = -1
    frontend_last = -1
    for line in stderr[-65536:].splitlines():
        if len(line) > 4096:
            continue
        try:
            value = json.loads(line)
        except (ValueError, UnicodeDecodeError):
            continue
        if not isinstance(value, dict) or value.get('kind') != 'desktop-qualification-progress':
            continue
        elapsed = value.get('elapsed_ns')
        if (value.get('stage') not in QUALIFICATION_STAGES or value.get('mode') not in ('help', 'gui')
                or value.get('observation') != 'native-receipt' or type(elapsed) is not int
                or not 0 <= elapsed < 2**63 or elapsed < last or len(records) >= 129):
            raise ValueError('Invalid bounded native qualification progress')
        row = {key: value[key] for key in ('kind', 'mode', 'observation', 'elapsed_ns', 'stage')}
        if 'frontend_elapsed_ms' in value or 'frontend_origin' in value:
            frontend = value.get('frontend_elapsed_ms')
            if (value.get('frontend_origin') != 'first-reported-stage' or type(frontend) not in (int, float)
                    or not math.isfinite(frontend) or not 0 <= frontend <= 86400000 or frontend < frontend_last):
                raise ValueError('Invalid bounded frontend qualification progress')
            row.update(frontend_elapsed_ms=frontend, frontend_origin='first-reported-stage')
            frontend_last = frontend
        if value['stage'] == 'terminal':
            if (value.get('scope') != 'application-return' or type(value.get('passed')) is not bool
                    or value.get('classification') not in ('failed', 'passed-within-former-bound', 'passed-after-former-bound')
                    or any(type(value.get(key)) is not int or value[key] <= 0 for key in ('effective_bound_seconds', 'capture_bound_seconds', 'former_bound_seconds'))):
                raise ValueError('Invalid native qualification terminal observation')
            former = 35 if value['mode'] == 'help' else 90
            expected = 'failed' if not value['passed'] else ('passed-after-former-bound' if elapsed > former * 1000000000 else 'passed-within-former-bound')
            if value['former_bound_seconds'] != former or value['classification'] != expected or value['effective_bound_seconds'] >= value['capture_bound_seconds']:
                raise ValueError('Native terminal classification differs from its monotonic observation')
            row.update({key: value[key] for key in ('scope', 'passed', 'classification', 'effective_bound_seconds', 'capture_bound_seconds', 'former_bound_seconds')})
        records.append(row)
        last = elapsed
    observation['progress'] = records


def write_receipt(path, output, expected, *, observation=None):
    # Native loaders can print warnings alongside the compact qualification result.
    values = []
    for line in output.splitlines():
        try:
            values.append(json.loads(line))
        except (json.JSONDecodeError, UnicodeDecodeError):
            continue
    if len(values) != 1 or not isinstance(values[0], dict) or any(values[0].get(key) != value for key, value in expected.items()):
        raise ValueError('missing, ambiguous or failed qualification receipt: ' + json.dumps({
            'json_records': len(values), 'stdout_bytes': len(output),
            'expected_matches': sum(isinstance(value, dict) and all(value.get(key) == wanted for key, wanted in expected.items()) for value in values),
            'stdout_sha256': hashlib.sha256(output).hexdigest(),
            'stdout_tail': output[-4096:].decode('utf-8', errors='replace'),
            'observation': {key: observation[key] for key in ('outcome', 'natural_release', 'owned_process_seconds', 'capture_bound_seconds') if key in (observation or {})},
            'progress_tail': (observation or {}).get('progress', [])[-4:],
        }, ensure_ascii=True))
    if observation is not None:
        terminal = observation.get('progress', [])[-1:]
        if (not terminal or terminal[0].get('stage') != 'terminal' or not terminal[0].get('passed')
                or observation.get('outcome') != 'completed' or not observation.get('natural_release')):
            raise ValueError('Missing completed natural-release qualification observation')
        values[0]['qualification_observation'] = observation
    path.write_text(json.dumps(values[0], sort_keys=True) + '\n', encoding='utf-8')


def native_exit_contract():
    required = {'native_exit': 'passed', 'no_workspace_exit': 'passed', 'workspace_exit': 'passed',
                'ordinary_close': 'passed', 'playback_cleanup': 'passed', 'runtime_work_survival': 'passed', 'schema_version': VERSION}
    if platform.system() == 'Windows':
        required['owned_browser_release'] = 'passed'
        required['startup_recovery'] = 'passed'
    return required


def desktop():
    env = native_env()
    sibling = build_cli(True, env)
    tags = 'desktop,production,system_ladybug'
    if platform.system() == 'Linux':
        tags += ',webkit2_41'
    if platform.system() == 'Windows':
        go_tests([ '-run', '^(TestOwnedWindowDestructionClosesControllerOnceOnItsUIThread|TestBootstrapOnlyEnvironmentVersionDoesNotEnableCDPOrGateNavigation|TestBrowserDiagnosticsEnvironmentHookKeepsNativeCreationOrder|TestBrowserDiagnosticsVersionOwnershipBoundsAndAllowlist|TestBrowserDiagnosticsDisabledAddsNoNativeCalls|TestStartup[^/]*)$',
               'github.com/wailsapp/go-webview2/pkg/edge'], env=env)
    for mode in ['production', 'dev']:
        framework_tags = mode + (',webkit2_41' if platform.system() == 'Linux' else '')
        go_tests([ '-tags', framework_tags,
               '-run=Startup|FreshFrontend', 'github.com/wailsapp/wails/v2/internal/app'], env=env)
    output = go_tests([ '-v', '-tags', tags, './desktop', './cmd/insonic-desktop'], env=env)
    sys.stdout.buffer.write(output)
    executable = ROOT / ('build/insonic-desktop.exe' if os.name == 'nt' else 'build/insonic-desktop')
    child(['go', 'build', '-tags', tags, '-o', executable, './cmd/insonic-desktop'], env=env)
    if os.name == 'nt':
        from pe_resources import DESKTOP_RESOURCE_INPUT_BYTES, enable_utf8
        enable_utf8(executable, input_limit=DESKTOP_RESOURCE_INPUT_BYTES)
    runtime_env = dict(env)
    if os.environ.get('GITHUB_ACTIONS') == 'true':
        runtime_env['INSONIC_PROCESS_STARTUP_DIAGNOSTICS'] = '1'
    output = child([executable, '--qualification'], env=runtime_env, allow_detached=True)
    write_receipt(BUILD / 'desktop-receipt.json', output,
                  {'desktop_bridge': 'passed', 'offline_help': 'packaged', 'schema_version': VERSION})
    help_args = [executable, '--help-qualification']
    if platform.system() == 'Linux':
        help_args = xvfb_command(help_args)
    with native_webview_environment(runtime_env) as profile_env:
        help_output = child(help_args, env=profile_env, timeout=timing.HELP_SECONDS, allow_detached=True)
    write_receipt(BUILD / 'help-webview-receipt.json', help_output,
                  {'offline_help_activation': 'passed', 'workspace': 'not-selected', 'network_policy': 'local-assets-only', 'schema_version': VERSION})
    args = webview_qualification_command(executable)
    with native_webview_environment(runtime_env) as profile_env:
        output = child(args, env=profile_env, timeout=timing.GUI_SECONDS, allow_detached=True)
    write_receipt(BUILD / 'webview-receipt.json', output,
                  {'frontend_bridge_ipc': 'passed', 'native_webview': 'passed', 'ui_model_references': 'passed', 'ui_compact_density': 'passed',
                   'ui_daily_find': 'passed', 'ui_daily_answer': 'passed', 'ui_daily_originals': 'passed',
                   'ui_daily_import_outcome': 'passed', 'ui_visual_library': 'passed', 'ui_relationships': 'passed', 'ui_library_switching': 'passed', 'ui_jobs_recovery': 'passed', 'ui_management_views': 'passed', 'ui_modernized_views': 'passed',
                   'answer_synthesis': 'deterministic-fixture', 'schema_version': VERSION})
    exit_args = [executable, '--exit-qualification']
    if platform.system() == 'Linux':
        exit_args = xvfb_command(exit_args)
    exit_output = child(exit_args, env=runtime_env, timeout=timing.EXIT_MATRIX_SECONDS, allow_detached=True)
    write_receipt(BUILD / 'exit-receipt.json', exit_output, native_exit_contract())


def secrets():
    BUILD.mkdir(parents=True, exist_ok=True)
    executable = ROOT / ('build/insonic-secret-lifecycle.exe' if os.name == 'nt' else 'build/insonic-secret-lifecycle')
    child(['go', 'build', '-o', executable, './cmd/insonic-secret-lifecycle'])
    output = child([executable], timeout=timing.READINESS_SECONDS)
    write_receipt(BUILD / 'secret-service-receipt.json', output,
                  {'native_credential_lifecycle': 'passed', 'cross_process_restart': 'passed', 'credential_values': 'not-returned', 'schema_version': VERSION})
    go_tests([ './internal/secrets', './internal/credentialcmd'])
    sys.stdout.buffer.write(output)

@contextmanager
def cli_workspace():
    with tempfile.TemporaryDirectory() as directory:
        try:
            yield directory
        except BaseException:
            # Detached owner idle exit releases Windows scratch/catalog handles.
            # Preserve the original failure instead of masking it with cleanup.
            import time
            time.sleep(31)
            raise

def qualify_model_references(executable, directory):
    # Tiny non-model files prove real CLI/catalog/download contracts only.
    # No engine import, model initialization or inference occurs here.
    from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
    import threading
    roles = ['config.json', 'model.bin', 'tokenizer.json', 'vocabulary.txt']
    contents = {role: ('synthetic CLI bundle ' + role).encode('utf-8') for role in roles}
    catalog_payload = b''
    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            data = catalog_payload if self.path == '/catalog' else contents.get(self.path.removeprefix('/'))
            if data is None:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        def log_message(self, *_args):
            pass
    server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        origin = 'http://127.0.0.1:' + str(server.server_port)
        manifest = {'kind': 'base-model-manifest', 'schema_version': VERSION,
                    'name': 'cli-synthetic-model', 'model_version': '1', 'upstream_revision': 'fixture-exact-v1',
                    'capabilities': ['transcription'], 'license': 'fixture-only',
                    'files': [{'role': role, 'sha256': hashlib.sha256(contents[role]).hexdigest(),
                               'size': len(contents[role]), 'url': origin + '/' + role,
                               'local_http': True} for role in roles]}
        catalog_payload = json.dumps({'kind': 'model-catalog', 'schema_version': VERSION,
                                      'entries': [{'selector': 'speech:v1', 'manifest': manifest}]}).encode('utf-8')
        update_file = Path(directory) / 'model-reference-input.json'
        def call(*args, data=None):
            argv = [executable, '--workspace', directory, 'models', *args]
            if data is not None:
                update_file.write_text(json.dumps(data) + '\n', encoding='utf-8')
                argv.extend(['--input', update_file])
            # Isolated CLI regressions can outlive the previous owner's idle
            # allowance. This journey elects detached ownership for cold starts
            # as well as reuse; the existing final idle/image checks still join it.
            return json.loads(child([*argv, '--json'], allow_detached=True))['result']
        source_id = '10000000-0000-4000-8000-000000000050'
        source = call('source', 'set', source_id, data={'expected_revision': 0,
                      'source': {'id': source_id, 'name': 'fixture', 'state': 'active',
                                 'url': origin + '/catalog', 'local_http': True}})
        discovered = call('discover', source_id)
        if len(discovered['items']) != 1 or discovered['items'][0]['reference'] != 'source:fixture/speech:v1':
            raise ValueError('CLI model discovery differs')
        manifest_path = Path(directory) / 'synthetic-model.json'
        manifest_path.write_text(json.dumps(manifest) + '\n', encoding='utf-8')
        registered = call('register', manifest_path)
        completed = json.loads(child([executable, '--workspace', directory, 'work', 'wait', registered['work_id'],
                                      '--timeout-ms', str(timing.DURABLE_WORK_SECONDS * 1000), '--json']))['result']
        model_id = completed['result']['model_id']
        alias_id = '10000000-0000-4000-8000-000000000051'
        alias = call('alias', 'set', alias_id, data={'expected_revision': 0,
                     'alias': {'id': alias_id, 'name': 'speech-main', 'state': 'active',
                               'target': {'kind': 'base', 'id': model_id, 'operation': 'transcription'}}})
        resolved = call('resolve', 'speech-main', '--operation', 'transcription')
        if resolved['target']['id'] != model_id or resolved['manifest_digest'] != discovered['items'][0]['manifest_digest']:
            raise ValueError('CLI alias exact resolution differs')
        acquired = call('acquire', manifest_path)
        accepted = json.loads(child([executable, '--workspace', directory, 'work', 'wait', acquired['work_id'],
                                     '--timeout-ms', str(timing.DURABLE_WORK_SECONDS * 1000), '--json']))['result']
        if accepted['state'] != 'succeeded' or not call('verify', model_id)['verified']:
            raise ValueError('CLI synthetic model acquisition failed')
        replay = call('acquire', manifest_path)
        if replay.get('acquisition_ids') != acquired.get('acquisition_ids') or not acquired.get('acquisition_ids'):
            raise ValueError('CLI acquisition was not deduplicated')
        call('alias', 'show', alias_id)
        call('source', 'show', source_id)
        if len(call('alias', 'list')['items']) != 1 or len(call('source', 'list')['items']) != 1:
            raise ValueError('CLI alias/source inventory differs')
        call('alias', 'remove', alias_id, '--expected-revision', str(alias['revision']))
        call('source', 'remove', source_id, '--expected-revision', str(source['revision']))
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=timing.CLEANUP_SECONDS)


def cli(native=False):
    if not native:
        return qualify_cli(False)
    saved = os.environ.copy()
    try:
        os.environ.update(native_env())
        return qualify_cli(True)
    finally:
        os.environ.clear()
        os.environ.update(saved)

def require_native_cli_graph(value):
    result = value.get('result', value)
    if result.get('state') != 'available' or result.get('adapter_id') != 'ladybugdb':
        raise ValueError('native CLI qualification requires the actual LadybugDB graph')

def build_cli(native, env=None):
    executable = ROOT / ('build/insonic.exe' if os.name == 'nt' else 'build/insonic')
    child(['go', 'build', *(['-tags', 'system_ladybug'] if native else []), '-o', executable, './cmd/insonic'], env=env)
    if os.name == 'nt':
        from pe_resources import enable_utf8
        enable_utf8(executable)
    return executable


def qualify_cli(native):
    executable = build_cli(native)
    with cli_workspace() as directory:
        child([executable, 'workspace', 'init', directory, '--json'])
        # General CLI fixtures elect transient credentials explicitly. Native
        # persistence is qualified separately against an isolated OS store.
        child([executable, '--workspace', directory, 'credentials', 'select', 'session', '--json'])
        first = json.loads(child([executable, '--workspace', directory, 'workspace', 'show', '--json'], allow_detached=True))
        second = json.loads(child([executable, '--workspace', directory, 'workspace', 'show', '--json']))
        if first['runtime_session_id'] != second['runtime_session_id']:
            raise ValueError('CLI clients reached different owners')
        if native:
            require_native_cli_graph(json.loads(child([executable, '--workspace', directory, 'graph', 'capabilities', '--json'])))
        from cli_contract_qualification import qualify as qualify_contract
        contract_receipt = qualify_contract(executable, directory)
        # Saved configuration and context run through the actual shared owner.
        # Synthetic managed IDs are inspected, never downloaded or executed.
        pipeline_id = '10000000-0000-4000-8000-000000000010'
        speaker_id = '10000000-0000-4000-8000-000000000011'
        alias_id = '10000000-0000-4000-8000-000000000012'
        term_id = '10000000-0000-4000-8000-000000000013'
        config_input = Path(directory) / 'configuration input.json'
        def configuration_call(family, operation, item=None, data=None):
            args = [executable, '--workspace', directory, family, operation]
            if item is not None:
                args.append(item)
            if data is not None:
                config_input.write_text(json.dumps(data) + '\n', encoding='utf-8')
                args.extend(['--input', config_input])
            return json.loads(child([*args, '--json']))['result']
        qualify_model_references(executable, directory)
        definition = {
            'recognition': {'adapter': 'faster-whisper', 'contract_version': '1', 'mode': 'local',
                            'model_id': '10000000-0000-4000-8000-000000000014'},
            'diarization': {'adapter': 'pyannote', 'contract_version': '1', 'mode': 'local',
                           'model_id': '10000000-0000-4000-8000-000000000015'},
        }
        saved = configuration_call('pipelines', 'set', pipeline_id, {
            'expected_revision': 0, 'pipeline': {'id': pipeline_id, 'name': 'Local qualification',
                                                'preset': 'local', 'configuration': definition}})
        inspected = configuration_call('pipelines', 'inspect', pipeline_id)
        if saved['revision'] < 1 or inspected['revision'] != saved['revision'] or inspected['reachability'] != 'not-probed':
            raise ValueError('saved pipeline revision or inspection changed')
        identity = configuration_call('speakers', 'set', speaker_id, {
            'expected_revision': 0, 'speaker': {'id': speaker_id, 'name': 'Example Speaker'},
            'aliases': [{'id': alias_id, 'speaker_id': speaker_id, 'text': 'Example S.'}]})
        if identity['speaker']['revision'] < 1:
            raise ValueError('speaker expected-revision creation failed')
        aliases = configuration_call('speakers', 'aliases', speaker_id)
        if len(aliases['aliases']) != 1 or aliases['aliases'][0]['text'] != 'Example S.':
            raise ValueError('default alias inspection changed')
        configuration_call('terms', 'set', term_id, {'expected_revision': 0,
            'term': {'id': term_id, 'canonical': 'Deterministic terminology'}})
        compiled = configuration_call('terms', 'compile', data={'pipeline_id': pipeline_id,
            'pipeline_revision': saved['revision'], 'speaker_ids': [speaker_id], 'max_hint_bytes': 200})
        if not {'Example Speaker', 'Example S.', 'Deterministic terminology'}.issubset(set(compiled['hints'])):
            raise ValueError('explicit speaker/term hint compilation differs')
        default_context = configuration_call('terms', 'compile')
        if 'Deterministic terminology' not in default_context['hints'] or 'Example Speaker' in default_context['hints']:
            raise ValueError('default context silently elected speaker identities')
        for family, item in [('pipelines', pipeline_id), ('speakers', speaker_id), ('terms', term_id)]:
            if len(configuration_call(family, 'list')['items']) != 1:
                raise ValueError('configuration list failed')
            configuration_call(family, 'show', item)
        selection = configuration_call('speakers', 'select', speaker_id)
        if selection['selection']['items']:
            raise ValueError('selection invented source evidence')
        source = Path(directory) / 'artifact source.bin'
        content = b'CLI artifact\x00\xff\n'
        source.write_bytes(content)
        artifact_args = [executable, '--workspace', directory, '--request-id',
                         '10000000-0000-4000-8000-000000000003', 'artifacts', 'publish', source, 'other', '--json']
        publication = json.loads(child(artifact_args))['result']
        replay = json.loads(child(artifact_args))['result']
        if publication != replay or publication['state'] != 'available' or publication['digest'] != hashlib.sha256(content).hexdigest():
            raise ValueError('artifact publication/replay differs')
        artifact_id = publication['id']
        def artifact_call(operation, *args):
            return json.loads(child([executable, '--workspace', directory, 'artifacts', operation, artifact_id, *args, '--json']))['result']
        if artifact_call('show')['id'] != artifact_id or not artifact_call('verify')['verified']:
            raise ValueError('artifact inspection/verification')
        materialized = artifact_call('materialize', str(len(content)))
        if Path(materialized['path']).read_bytes() != content:
            raise ValueError('artifact materialization differs')
        lease_id = materialized['lease']['id']
        artifact_call('lease-renew', lease_id)
        reference_id = '10000000-0000-4000-8000-000000000004'
        artifact_call('retain', reference_id)
        if artifact_call('show')['reference_count'] != 1:
            raise ValueError('artifact retention')
        artifact_call('release-reference', reference_id)
        artifact_call('lease-release', lease_id)
        if Path(materialized['path']).exists() or artifact_call('cache-prune') != []:
            raise ValueError('artifact cache release')
        child([executable, '--workspace', directory, 'media', 'tools', BUILD / 'media-tools.json', '--json'])
        imported = json.loads(child([executable, '--workspace', directory, 'media', 'import', ROOT / 'tests/fixtures/media/speech.flac', '--known-speaker', speaker_id, '--originated-at', '2020-01-01T00:00:00.123456789Z', '--json']))['result']
        accepted_media = json.loads(child([executable, '--workspace', directory, 'work', 'wait', imported['work_id'], '--timeout-ms', str(timing.DURABLE_WORK_SECONDS * 1000), '--json']))['result']
        if accepted_media['state'] != 'succeeded':
            raise ValueError('CLI roster media admission failed')
        recording_id = accepted_media['result']['items'][0]['media_id']
        dated = json.loads(child([executable, '--workspace', directory, 'media', 'show', recording_id, '--json']))['result']
        instant = dated['dates']['selected']['resolved']
        if instant != {'iso': '2020-01-01T00:00:00.123456789Z', 'unix_ns': 1577836800123456789}:
            raise ValueError('CLI entered offset or exact nanoseconds changed')
        roster_args = [executable, '--workspace', directory, 'recordings', 'roster', 'show', recording_id, '--json']
        roster = json.loads(child(roster_args))['result']
        if len(roster['members']) != 1 or roster['members'][0]['id'] != speaker_id:
            raise ValueError('CLI initial roster missing')
        replaced = json.loads(child([executable, '--workspace', directory, 'media', 'import', ROOT / 'tests/fixtures/media/speech.flac', '--record', recording_id, '--replace-audio', '--existing-transcript', 'clear', '--existing-roster', 'retain', '--json']))['result']
        replacement = json.loads(child([executable, '--workspace', directory, 'work', 'wait', replaced['work_id'], '--timeout-ms', str(timing.DURABLE_WORK_SECONDS * 1000), '--json']))['result']
        retained = json.loads(child(roster_args))['result']
        if replacement['state'] != 'succeeded' or replacement['result']['items'][0]['media_id'] != recording_id or retained['revision'] != roster['revision']:
            raise ValueError('CLI replacement/roster authority changed')
        request_id = '10000000-0000-4000-8000-000000000002'
        # Replayed acceptance and two process launches must happen before this
        # synthetic job can complete naturally. Both attempts are cancelled;
        # their durable history, rather than a short startup race, is asserted.
        start_args = [executable, '--workspace', directory, '--request-id', request_id, 'jobs', 'start', '10000', '--json']
        started = json.loads(child(start_args))
        replayed = json.loads(child(start_args))
        if replayed['result']['attempt_id'] != started['result']['attempt_id']:
            raise ValueError('lost-response job acceptance reconciliation')
        job = started['result']['job_id']
        child([executable, '--workspace', directory, 'jobs', 'cancel', job, '--json'])
        retried = json.loads(child([executable, '--workspace', directory, 'jobs', 'retry', job, '--json']))
        if retried['result']['claim_generation'] != 2:
            raise ValueError('retry generation')
        child([executable, '--workspace', directory, 'jobs', 'cancel', job, '--json'])
        # Owner remains alive until idle exit; wait before removing its private files.
        history = json.loads(child([executable, '--workspace', directory, 'jobs', 'history', job, '--json']))
        if len(history['result']['attempts']) != 2 or any(attempt['state'] != 'cancelled' for attempt in history['result']['attempts']):
            raise ValueError('durable cancellation/retry history')
        import time
        time.sleep(31)
        for failed_id, cause in contract_receipt['typed_failures']:
            result = json.loads(child([executable, '--workspace', directory, 'work', 'show', failed_id, '--json'], allow_detached=True))['result']
            if result['error'] != cause:
                raise ValueError('Durable typed failure did not survive owner restart')
        time.sleep(31)
        snapshot = Path(directory) / 'catalog-export.json'
        child([executable, '--workspace', directory, 'catalog', 'export', snapshot, '--json'])
        exported = json.loads(snapshot.read_text(encoding='utf-8'))
        attempts = next(table['rows'] for table in exported['state'] if table['name'] == 'job_attempt')
        if len(attempts) != 2 or any(attempt[4] != 'cancelled' for attempt in attempts):
            raise ValueError('catalog history did not survive owner exit')
        config_file = Path(directory) / '.insonic' / 'workspace.json'
        config = json.loads(config_file.read_text(encoding='utf-8'))
        config['profiles']['catalog']['configuration']['path'] = 'restored.sqlite'
        config['profiles']['catalog']['profile_revision'] += 1
        config_file.write_text(json.dumps(config) + '\n', encoding='utf-8')
        child([executable, '--workspace', directory, 'catalog', 'restore', snapshot, '--json'])
        roundtrip = Path(directory) / 'catalog-roundtrip.json'
        child([executable, '--workspace', directory, 'catalog', 'export', roundtrip, '--json'])
        restored = json.loads(roundtrip.read_text(encoding='utf-8'))
        restored_attempts = next(table['rows'] for table in restored['state'] if table['name'] == 'job_attempt')
        if restored_attempts != attempts or restored['revision'] != exported['revision'] + 1:
            raise ValueError('CLI restore did not preserve durable history and restoration receipt')
    (BUILD / 'cli-receipt.json').write_text(json.dumps({'cli_contract': contract_receipt, 'owner_reuse': 'passed', 'cancel_retry': 'passed', 'durable_history': 'passed', 'catalog_transfer': 'passed', 'artifact_journey': 'passed', 'saved_configuration': 'passed', 'scoped_hints': 'passed', 'recording_replacement': 'passed', 'declared_roster': 'passed', 'model_references': 'passed', 'inference': 'not-run'}) + '\n', encoding='utf-8')

if __name__ == '__main__':
    validate_pins()
    parser = argparse.ArgumentParser()
    parser.add_argument('stage', choices=['prepare', 'native', 'assets', 'desktop', 'cli', 'secrets'])
    parser.add_argument('--native', action='store_true', help='Qualify the native packaged CLI instead of the generic development CLI.')
    options = parser.parse_args()
    if options.native and options.stage != 'cli': parser.error('--native applies only to CLI qualification')
    if options.stage == 'cli': cli(native=options.native)
    else: globals()[options.stage]()
