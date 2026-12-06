#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Qualify saved and Off biography modes through the native CLI and a clean restore."""

import argparse
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread
from uuid import uuid4

# Reuse the companion slice's owned-runtime helper and generated biography.
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / '086-saved-speaker-biographies'))
from qualify import NO_WINDOW, example_biography, fixture_owner, write_document
from cli_media_qualification import pcm_fixture


@contextmanager
def unused_provider():
    class RequestRecorder(BaseHTTPRequestHandler):
        def do_POST(self):
            self.server.calls += 1
            self.send_error(503)

        def log_message(self, *_args):
            pass

    with ThreadingHTTPServer(('127.0.0.1', 0), RequestRecorder) as server:
        server.calls = 0
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield server
        finally:
            server.shutdown()
            thread.join(5)
            if thread.is_alive():
                raise RuntimeError('The owned fixture provider did not stop.')


def fixture_tools(package):
    """Use the existing package's declared executable and support-file pins."""
    with (package / 'insonic-companions.json').open(encoding='utf-8') as source:
        tools = json.load(source)['media']

    def absolute(entry):
        tool = (package / entry['path']).resolve(strict=True)
        if not tool.is_file() or not tool.is_relative_to(package):
            raise ValueError('A fixture tool does not belong to the selected package.')
        entry['path'] = str(tool)

    for field in ('ffmpeg', 'ffprobe', 'exiftool'):
        entry = tools[field]
        absolute(entry)
        if 'interpreter' in entry:
            absolute(entry['interpreter'])
        for support in entry.get('support_files', []):
            absolute(support)
    return tools


def fixture(executable, package, directory, provider):
    env = {key: value for key, value in os.environ.items()
           if not key.upper().startswith(('INSONIC_S3_', 'AWS_', 'OPENAI_', 'INSONIC_SESSION_CREDENTIALS'))}
    env['PATH'] = str(package) + os.pathsep + env.get('PATH', '')
    credential, known, missing = (str(uuid4()) for _ in range(3))
    env['INSONIC_SESSION_CREDENTIALS'] = json.dumps({credential: 'generated-zero-call-fixture'})
    library, restored, backup = [directory / name for name in ('original', 'restored', 'backup')]
    tools, source = directory / 'media-tools.json', directory / 'test audio.wav'
    write_document(tools, fixture_tools(package))
    pcm_fixture(source, 1)
    biography = example_biography()
    config = {'adapter': 'openai-responses', 'model': 'unused-generated-fixture', 'credential_id': credential,
              'endpoint': 'http://127.0.0.1:' + str(provider.server_port) + '/v1/responses'}

    def call(args, workspace=None):
        scope = [] if workspace is None else ['--workspace', str(workspace)]
        command = [str(executable), *scope, *map(str, args), '--json']
        result = subprocess.run(command, stdin=subprocess.DEVNULL, capture_output=True, env=env, cwd=executable.parent,
                                timeout=90, creationflags=NO_WINDOW, check=False)
        response = json.loads(result.stdout)
        if result.returncode != 0 or response.get('error'):
            raise ValueError(f'{args[:2]} failed: {response.get("error")}')
        return response['result']

    def with_input(args, value, workspace=library):
        path = directory / (str(uuid4()) + '.json')
        write_document(path, value)
        return call([*args, '--input', path], workspace), path

    def plan(args, value, workspace=library):
        result, _ = with_input(['speakers', args], value, workspace)
        if result.get('subjects') != [] or 'work_id' in result or len(result.get('plan_digest', '')) != 64:
            raise ValueError('A zero-call biography election returned work or invalid preview authority.')
        return result

    def states(result, mode, wanted):
        observed = {item['speaker_id']: item['state'] for item in result['items']}
        if result['mode'] != mode or observed != wanted or len(result['items']) != len(wanted):
            raise ValueError('The preview differs from the elected scope or saved biography state.')

    call(['workspace', 'init', library])
    call(['credentials', 'select', 'session'], library)
    with fixture_owner(executable, library, env):
        call(['media', 'tools', tools], library)
        workspace_policy = call(['speakers', 'biography-policy'], library)
        if workspace_policy['policy']['mode'] != 'off' or workspace_policy['selected_mode'] != 'off':
            raise ValueError('A new workspace did not default biography research to Off.')
        for speaker, name in ((known, 'José Fixture'), (missing, 'Mina Fixture')):
            with_input(['speakers', 'set', speaker],
                       {'expected_revision': 0, 'speaker': {'id': speaker, 'name': name, 'state': 'active'}, 'aliases': []})

        accepted, adoption = with_input(['speakers', 'biography-import', known],
                                        {'expected_revision': 0, 'source_namespace': 'generated-fixture',
                                         'source_id': 'example-001', 'biography': biography})
        original = call(['speakers', 'biography', known], library)
        if original['biography'] != biography or original['revision'] != accepted['revision']:
            raise ValueError('Saved biography read did not match the generated source.')

        election = {'speaker_ids': [known, missing, known]}
        expected_off = {known: 'off', missing: 'off'}
        states(plan('biography-plan', election), 'off', expected_off)
        off, _ = with_input(['speakers', 'biography-policy'],
                            {'expected_revision': workspace_policy['revision'], 'mode': 'off', 'configuration': config})
        queued = call(['media', 'import', source, '--copy', '--no-pipeline',
                       '--known-speaker', known, '--known-speaker', missing], library)
        work = call(['work', 'wait', queued['work_id']], library)
        imported = work['result']
        if (work['state'] != 'succeeded' or len(imported['items']) != 1 or imported['items'][0]['state'] != 'admitted'
                or imported.get('biography_work_id')):
            raise ValueError('Ordinary Off import did not admit exactly one recording without biography work.')
        recording = imported['items'][0]['media_id']
        recording_policy = call(['speakers', 'biography-policy', recording], library)
        if recording_policy['selected_mode'] != 'inherit' or recording_policy['policy']['mode'] != 'off':
            raise ValueError('The recording did not inherit the workspace default.')

        saved_policy, _ = with_input(['speakers', 'biography-policy'],
                                     {'expected_revision': off['revision'], 'mode': 'saved-only', 'configuration': config})
        expected_saved = {known: 'saved', missing: 'missing'}
        linked = plan('biography-plan', {'recording_id': recording})
        states(linked, 'saved-only', expected_saved)
        states(plan('biography-research', {'recording_id': recording, 'expected_plan': linked['plan_digest']}),
               'saved-only', expected_saved)
        states(plan('biography-plan', {'speaker_ids': [known]}), 'saved-only', {known: 'saved'})
        states(plan('biography-plan', election), 'saved-only', expected_saved)
        override, _ = with_input(['speakers', 'biography-policy', recording],
                                  {'expected_revision': recording_policy['revision'], 'mode': 'off'})
        if override['selected_mode'] != 'off' or saved_policy['selected_mode'] != 'saved-only':
            raise ValueError('Turning one recording Off changed the workspace choice.')
        states(plan('biography-research', {'recording_id': recording}), 'off', expected_off)
        states(plan('biography-plan', {'recording_id': recording, 'mode': 'saved-only'}), 'saved-only', expected_saved)
        states(plan('biography-plan', election), 'saved-only', expected_saved)

    call(['backup', 'create', backup, '--mode', 'self-contained'], library)
    call(['backup', 'verify', backup], library)
    adoption.unlink()
    source.unlink()
    call(['workspace', 'init', restored])
    call(['backup', 'restore', backup], restored)
    with fixture_owner(executable, restored, env):
        if call(['speakers', 'biography', known], restored) != original:
            raise ValueError('The clean restore changed the saved biography or source evidence.')
        states(plan('biography-plan', {'recording_id': recording}, restored), 'off', expected_off)
        states(plan('biography-plan', {'speaker_ids': [known]}, restored), 'saved-only', {known: 'saved'})
    if provider.calls:
        raise ValueError('An Off or Saved only action contacted the configured provider.')
    return {'default_off': True, 'saved_only': True, 'one_and_selected_speakers': True, 'declared_roster': True,
            'recording_override': True, 'one_run_override': True, 'import_without_research': True,
            'provider_requests': provider.calls, 'biography_restored_without_inputs': True,
            'policies_restored': True, 'facts': len(biography['facts']), 'sources': len(biography['sources'])}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('executable', type=Path)
    parser.add_argument('receipt', type=Path)
    parser.add_argument('--media-package', type=Path, required=True)
    args = parser.parse_args()
    executable, package = (path.resolve(strict=True) for path in (args.executable, args.media_package))
    with TemporaryDirectory(prefix='insonic-s087-', dir=args.receipt.resolve().parent) as name, unused_provider() as provider:
        result = fixture(executable, package, Path(name), provider)
    write_document(args.receipt, result)
    print(json.dumps(result))


if __name__ == '__main__':
    main()
