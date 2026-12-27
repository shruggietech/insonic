# SPDX-License-Identifier: Apache-2.0
"""Use a verified published predecessor to qualify an existing library."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import wave

import qualification_timing as timing


PREDECESSOR = '1.8.0'
RELEASE = 'https://github.com/shruggietech/insonic/releases/download/v' + PREDECESSOR
# Exact assets from the published v1.8.0 SHA256SUMS and release manifest.
ASSETS = {
    'windows_amd64': ('insonic_1.8.0_windows_amd64_setup.exe', 201689863,
                      'd00dc390857d4c4dbe7802658518b98783ab0b8e07db0f010fad17cf510d3a1f'),
    'linux_amd64': ('insonic_1.8.0_linux_amd64_desktop.tar.gz', 172692667,
                    'a133a3548ba1d34ad4394af711da1d6f5c2d3587b9cce707ed9c4bf0eafa4534'),
}


def elected():
    version = os.environ.get('INSONIC_RELEASE_UPGRADE_FROM', '')
    if version not in ('', PREDECESSOR):
        raise ValueError('release upgrade qualification has no pinned assets for ' + version)
    return version == PREDECESSOR


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def verify_asset(path, platform):
    name, size, digest = ASSETS[platform]
    if not path.is_file() or path.is_symlink() or path.stat().st_size != size or sha(path) != digest:
        raise ValueError('published predecessor asset did not match ' + name)
    return {'version': PREDECESSOR, 'name': name, 'size_bytes': size, 'sha256': digest}


def download(directory, platform):
    name, size, _ = ASSETS[platform]
    asset = directory / name
    temporary = directory / (name + '.partial')
    curl = 'curl.exe' if os.name == 'nt' else 'curl'
    try:
        subprocess.run([curl, '--disable', '--fail', '--location', '--silent', '--show-error',
                        '--proto', '=https', '--proto-redir', '=https', '--retry', '2',
                        '--retry-max-time', str(timing.SOURCE_DOWNLOAD_SECONDS),
                        '--max-time', str(timing.SOURCE_DOWNLOAD_SECONDS), '--max-filesize', str(size),
                        '--output', str(temporary), RELEASE + '/' + name],
                       stdin=subprocess.DEVNULL, check=True, timeout=timing.SOURCE_DOWNLOAD_SECONDS,
                       creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
        verify_asset(temporary, platform)
        temporary.replace(asset)
        return asset
    finally:
        temporary.unlink(missing_ok=True)


def seed(call, source):
    with wave.open(str(source), 'wb') as fixture:
        fixture.setparams((1, 2, 16000, 0, 'NONE', 'not compressed'))
        fixture.writeframes(b'\0\0'*16000)
    job = call('media', 'import', source, '--copy', '--no-pipeline',
               '--originated-at', '2020-02-03T12:00:00Z')['work_id']
    work = call('work', 'wait', job, '--timeout-ms', str(timing.NATIVE_ACTION_SECONDS*1000))
    if work['state'] != 'succeeded' or len(work['result']['items']) != 1:
        raise ValueError('the published predecessor did not admit the fixture recording')
    media = work['result']['items'][0]['media_id']
    details = read_recording(call, media)
    if details['occurrence']['filename'] != source.name or not details['metadata'] or not details['dates']:
        raise ValueError('the published predecessor did not retain the fixture metadata')
    return details


def read_recording(call, media):
    entry = call('media', 'show', media)
    originals = call('media', 'originals', media)
    if entry['id'] != media or originals['original_preservation'] != 'available' or len(originals['items']) != 1:
        raise ValueError('recording identity or original occurrence is missing')
    return {'id': media, 'metadata': entry['metadata'], 'dates': entry['dates'],
            'occurrence': originals['items'][0]}


def check(call, before, source, exported):
    if read_recording(call, before['id']) != before:
        raise ValueError('the candidate changed the retained recording identity or metadata')
    call('media', 'export-original', before['occurrence']['id'], exported)
    if sha(source) != sha(exported):
        raise ValueError('the candidate did not export the byte-identical retained original')
    return {'recording_identity': 'passed', 'metadata': 'passed', 'original_sha256': sha(exported)}


def linux(package, cli, directory, env, identity, scratch):
    asset = download(scratch, 'linux_amd64')
    extracted = scratch / 'predecessor'
    package.extract_package(asset, extracted)
    prior_root = extracted / 'insonic_1.8.0_linux_amd64_desktop'
    old_bin, _ = package.package_directories(prior_root, 'linux_amd64', 'desktop')
    predecessor = old_bin / 'insonic'
    library = scratch / 'existing library'

    # The runtime appends its own directory and 32-character socket ID to
    # XDG_CACHE_HOME. The relocated package and workspace paths can stay long.
    with tempfile.TemporaryDirectory(prefix='inso-up-', dir='/tmp') as runtime_cache:
        environment = {**env, 'XDG_CACHE_HOME': runtime_cache,
                       'XDG_CONFIG_HOME': str(scratch / 'xdg-config'),
                       'XDG_DATA_HOME': str(scratch / 'xdg-data')}

        def call(executable, root, args):
            output = package.child([executable, *args], directory=root, env=environment,
                                   allow_detached=True, timeout=timing.FIRST_USE_COMMAND_SECONDS)
            return output.decode('utf-8').strip()

        def operation(executable, root, *args):
            return json.loads(call(executable, root, ['--workspace', library, *args, '--json']))['result']

        if call(predecessor, prior_root, ['version']) != PREDECESSOR:
            raise ValueError('published Linux CLI product version differs')
        call(predecessor, prior_root, ['workspace', 'init', library, '--json'])
        source = scratch / 'published release recording.wav'
        try:
            operation(predecessor, prior_root, 'credentials', 'select', 'session')
            before = seed(lambda *args: operation(predecessor, prior_root, *args), source)
        finally:
            package.wait_for_detached_idle()
        try:
            proof = check(lambda *args: operation(cli, directory, *args), before,
                          source, scratch / 'v1.9.0 export.wav')
        finally:
            package.wait_for_detached_idle()
    return {'state': 'passed', 'platform': 'linux_amd64',
            'predecessor': verify_asset(asset, 'linux_amd64'), 'candidate': identity, **proof}
