#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Qualify the native CLI transfer and local backup using generated biographies."""

import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
from queue import Queue
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread
from uuid import uuid4

from adopt_facet_biographies import SOURCE_SCHEMA, build_transfer, write_document

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'scripts'))
from process_tree import ProcessTree


NO_WINDOW = getattr(subprocess, 'CREATE_NO_WINDOW', 0)
SOURCE_ID = 'biography-' + 'a' * 24
UNMAPPED_ID = 'biography-' + 'b' * 24
TIME = '2026-12-06T12:04:05-05:00'


def example_biography():
    source_id = 'bio-source-' + 'c' * 24
    legacy_id = 'bio-source-' + 'f' * 24
    quote = 'José said “the archive is ready.”'
    return {
        'canonical_name': 'José Example', 'aliases': ['J. Example'],
        'summary': 'Saved wording\nPreserved exactly.', 'roles': ['Organizer'], 'updated_at': TIME,
        'field_authority': {'canonical_name': 'human', 'aliases': 'human', 'summary': 'machine', 'roles': 'human'},
        'facts': [
            {'id': 'bio-fact-' + 'd' * 24, 'category': 'event', 'text': quote,
             'related_person': None, 'scope': 'dated',
             'dates': {'earliest': '2023-04-01', 'latest': '2023-04-30', 'precision': 'month'},
             'authority': 'machine', 'method': 'saved transcript', 'verification': 'source_backed',
             'active': True, 'evidence': [{'source_id': source_id, 'quote': quote}]},
            {'id': 'bio-fact-' + 'e' * 24, 'category': 'role', 'text': 'Earlier roster note.',
             'related_person': None, 'scope': 'general', 'dates': None, 'authority': 'human',
             'method': 'legacy transfer', 'verification': 'legacy_import', 'active': False,
             'evidence': [{'source_id': legacy_id, 'quote': None}]},
        ],
        'sources': [
            {'id': source_id, 'url': 'https://example.org/saved-report', 'title': 'Saved report',
             'kind': 'web', 'retrieved_at': TIME, 'content_sha256': hashlib.sha256(quote.encode()).hexdigest(),
             'excerpts': [quote]},
            {'id': legacy_id, 'url': 'owner:legacy-notes', 'title': 'Earlier roster', 'kind': 'legacy_reference',
             'retrieved_at': None, 'content_sha256': None, 'excerpts': []},
        ],
    }


@contextmanager
def fixture_owner(executable, library, env):
    startup_id = str(uuid4())
    argv = [str(executable), '--workspace', str(library), '--startup-id', startup_id, '--json', 'runtime', 'serve']
    with ProcessTree(argv, cwd=executable.parent, env=env) as owner:
        mailbox = Queue(maxsize=1)
        reader = Thread(target=lambda: mailbox.put(owner.process.stdout.readline()), daemon=True)
        reader.start()
        try:
            ready = json.loads(mailbox.get(timeout=45))
            if ready.get('state') != 'ready' or ready.get('startup_id') != startup_id:
                raise ValueError('Owned native runtime did not report fixture readiness.')
            yield
        finally:
            owner.kill()
            owner.process.communicate(timeout=20)
            reader.join(3)
            if not owner.wait_for_descendants(20):
                raise RuntimeError('Owned fixture runtime did not release its processes.')


def fixture(executable, directory):
    env = {key: value for key, value in os.environ.items()
           if key.upper() != 'OPENAI_API_KEY' and not key.upper().startswith(('INSONIC_S3_', 'AWS_'))}
    library, restored, backup = [directory / name for name in ('original', 'restored', 'backup')]
    source, mapping, input_file = [directory / name for name in ('facet.json', 'mapping.json', 'input.json')]
    speaker_id, alias_id = str(uuid4()), str(uuid4())
    biography = example_biography()

    def call(args, workspace=None):
        scoped = [] if workspace is None else ['--workspace', str(workspace)]
        command = [str(executable), *scoped, *map(str, args), '--json']
        result = subprocess.run(command, stdin=subprocess.DEVNULL, capture_output=True, env=env, cwd=executable.parent,
                                timeout=90, creationflags=NO_WINDOW, check=False)
        response = json.loads(result.stdout)
        if result.returncode != 0 or response.get('error'):
            raise ValueError(f'{args[:2]} failed: {response.get("error")}')
        return response['result']

    def transfer(output):
        command = [sys.executable, str(Path(__file__).with_name('adopt_facet_biographies.py')), str(source), str(mapping),
                   str(output), '--insonic', str(executable), '--workspace', str(library)]
        result = subprocess.run(command, stdin=subprocess.DEVNULL, capture_output=True, env=env,
                                timeout=90, creationflags=NO_WINDOW, check=False)
        receipt = json.loads((output / 'transfer.json').read_text(encoding='utf-8'))
        wanted = [{'source_id': UNMAPPED_ID, 'reason': 'mapping_missing'}]
        if result.returncode != 1 or receipt['unresolved'] != wanted or len(receipt['entries']) != 1:
            raise ValueError('The transfer did not separate the mapped and unmapped sources.')
        entry = receipt['entries'][0]
        if entry['state'] != 'accepted' or entry['speaker_id'] != speaker_id or entry['source_id'] != SOURCE_ID:
            raise ValueError(f'The elected speaker did not accept the saved biography: {entry}')
        return entry['revision']

    records = [{'id': key, **biography} for key in (SOURCE_ID, UNMAPPED_ID)]
    collision = [{'source_id': key, 'speaker_id': speaker_id, 'expected_revision': 0}
                 for key in (SOURCE_ID, UNMAPPED_ID)]
    prepared, unresolved = build_transfer(records, collision)
    if prepared or [row['reason'] for row in unresolved] != ['mapping_conflict', 'mapping_conflict']:
        raise ValueError('An ambiguous destination assignment escaped preflight.')
    write_document(source, {'$schema': SOURCE_SCHEMA, 'biographies_version': '1.0.0', 'updated_at': TIME, 'biographies': records})
    source_bytes = source.read_bytes()
    write_document(mapping, [{'source_id': SOURCE_ID, 'speaker_id': speaker_id, 'expected_revision': 0}])
    write_document(input_file, {'expected_revision': 0, 'speaker': {'id': speaker_id, 'name': 'Library speaker', 'state': 'active'},
                               'aliases': [{'id': alias_id, 'speaker_id': speaker_id, 'text': 'Library alias',
                                            'language': 'en', 'state': 'active'}]})
    call(['workspace', 'init', library])
    with fixture_owner(executable, library, env):
        call(['speakers', 'set', speaker_id, '--input', input_file], library)
        identity = call(['speakers', 'show', speaker_id], library)
        accepted = transfer(directory / 'first')
        if transfer(directory / 'replay') != accepted or source.read_bytes() != source_bytes:
            raise ValueError('Replay changed the accepted revision or source bytes.')
        current = call(['speakers', 'biography', speaker_id], library)
        if current['revision'] != accepted or current['biography'] != biography or current['source_id'] != SOURCE_ID:
            raise ValueError('The native read did not retain literal biography values.')
        if identity != call(['speakers', 'show', speaker_id], library):
            raise ValueError('Biography attachment changed operational speaker identity or aliases.')
        page_input = directory / 'page.json'
        write_document(page_input, {'limit': 1})
        first = call(['speakers', 'biography', speaker_id, '--input', page_input], library)
        if first.get('next_fact_offset') != 1 or first.get('next_source_offset') != 1:
            raise ValueError('The first page did not expose continuations for both lists.')
        next_input = directory / 'next.json'
        write_document(next_input, {'expected_revision': accepted, 'fact_offset': 1, 'source_offset': 1, 'limit': 1})
        second = call(['speakers', 'biography', speaker_id, '--input', next_input], library)
        for field in ('facts', 'sources'):
            if first['biography'][field] + second['biography'][field] != biography[field]:
                raise ValueError('Revision-fenced pages changed retained evidence.')

    call(['backup', 'create', backup, '--mode', 'self-contained'], library)
    call(['backup', 'verify', backup], library)
    source.unlink()
    call(['workspace', 'init', restored])
    call(['backup', 'restore', backup], restored)
    with fixture_owner(executable, restored, env):
        recovered = call(['speakers', 'biography', speaker_id], restored)
        if recovered != current or call(['speakers', 'show', speaker_id], restored) != identity:
            raise ValueError('The clean restore changed the biography or operational speaker identity.')
    return {'accepted_biographies': 1, 'unresolved_mappings': 1, 'facts': 2, 'sources': 2,
            'revision': accepted, 'exact_replay': True, 'literal_readback': True, 'restored_without_source': True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('executable', type=Path)
    parser.add_argument('receipt', type=Path)
    args = parser.parse_args()
    executable = args.executable.resolve(strict=True)
    with TemporaryDirectory(prefix='insonic-s086-', dir=args.receipt.resolve().parent) as name:
        result = fixture(executable, Path(name))
    write_document(args.receipt, result)
    print(json.dumps(result))


if __name__ == '__main__':
    main()
