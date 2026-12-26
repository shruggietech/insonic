#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Create a disposable #296 library using the packaged CLI."""
import argparse
from datetime import datetime
import json
from pathlib import Path
import subprocess
from uuid import UUID

ROOT = Path(__file__).resolve().parents[2]
MEDIA = ROOT / 'tests' / 'fixtures' / 'media'
POLICY = json.loads((ROOT / 'internal/qualificationtiming/policy.json').read_text(encoding='utf-8'))
TERM_ID = str(UUID('b42738f0-a8c3-4d96-a2c9-ca0042b06960'))


def run(binary, directory, *args):
    result = subprocess.run(
        [str(binary), *map(str, args), '--json'], cwd=directory, stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, encoding='utf-8',
        creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0),
        timeout=POLICY['subprocess_seconds'], check=False,
    )
    operation = ' '.join(args[2:4] if args[0] == '--workspace' else args[:2])
    if result.returncode:
        raise RuntimeError(f'{operation} exited {result.returncode}: {result.stderr or result.stdout}')
    document = json.loads(result.stdout)
    if document.get('error'):
        raise RuntimeError(f'{operation}: {document["error"]}')
    return document.get('result', document)


def write(path, data):
    with path.open('w', encoding='utf-8', newline='\n') as stream:
        json.dump(data, stream, indent=2, ensure_ascii=False)
        stream.write('\n')
    return path


def exact_utc(value):
    return {'iso': value, 'unix_ns': int(datetime.fromisoformat(value).timestamp()) * 1_000_000_000}


def fixture(directory, cli):
    if not cli.is_file() or not all((MEDIA / name).is_file() for name in
                                   ['speech.flac', 'speech.srt', 'sintel-dialogue.mkv', 'sintel.srt']):
        raise ValueError('Provide the extracted package CLI and the repository media fixtures.')
    directory.mkdir(exist_ok=False)
    workspace = directory / 'Replay library'
    run(cli, directory, 'workspace', 'init', workspace)

    def library(*args):
        return run(cli, directory, '--workspace', workspace, *args)

    items = [
        {'source': str(MEDIA / 'speech.flac'), 'title': f'June survey recording {number:02}',
         'originated_on': '2024-06-12'}
        for number in range(1, 27)
    ]
    items += [
        {'source': str(MEDIA / 'speech.flac'), 'transcript': str(MEDIA / 'speech.srt'),
         'title': 'Birch canoe field interview', 'originated_on': '2024-06-12'},
        {'source': str(MEDIA / 'sintel-dialogue.mkv'), 'transcript': str(MEDIA / 'sintel.srt'),
         'title': 'Late source passage with an approximate summer recording date',
         'originated_earliest': exact_utc('2024-06-28T00:00:00Z'),
         'originated_latest': exact_utc('2024-07-15T23:59:59Z')},
        {'source': str(MEDIA / 'speech.flac'), 'title': 'Unlabeled date field note'},
    ]
    manifest = write(directory / 'replay-import.json', {
        'kind': 'import-manifest', 'schema_version': '1.8.0',
        'items': [{**item, 'new_entry': True} for item in items],
    })
    admission = library('media', 'import', '--manifest', manifest, '--no-pipeline')
    if admission.get('work_id'):
        library('work', 'wait', admission['work_id'], '--timeout-ms', POLICY['admission_seconds'] * 1000)
    term = write(directory / 'term.json', {'expected_revision': 0, 'term': {
        'id': TERM_ID, 'canonical': 'as long as I can remember', 'variants': [],
        'language': 'en', 'context': '', 'state': 'active', 'provenance': {},
    }})
    library('terms', 'set', TERM_ID, '--input', term)
    library('graph', 'publish')
    observed = library('timeline', 'library')
    if (observed['total'], observed['dated'], observed['undated']) != (29, 28, 1):
        raise RuntimeError(f'Unexpected replay totals: {observed}')
    page_options = {'view': 'recordings', 'from': '2024-06-12', 'through': '2024-06-12'}
    page_input = directory / 'replay-page.json'
    first = library('timeline', 'library', '--input', write(page_input, page_options))
    second = library('timeline', 'library', '--input', write(page_input, {
        **page_options, 'expected_revision': first['catalog_revision'], 'after_id': first['next_id'],
    }))
    ids = {item['id'] for result in (first, second) for item in result['items']}
    if first['total'] != 27 or second['total'] != 27 or len(first['items']) != 25 or len(ids) != 27:
        raise RuntimeError('June 12 does not have 27 distinct recordings across both pages.')
    graph = library('graph', 'neighborhood', '--input', write(directory / 'replay-graph.json', {
        'node': 'term:' + TERM_ID,
    }))
    if graph['graph_state'] != 'current' or not any(
        edge['kind'] == 'mentions-term' and str((edge.get('citation') or {}).get('start_us')) == '18950000'
        for edge in graph['edges']
    ):
        raise RuntimeError('The fixture does not expose the expected active connection at 18.95 seconds.')
    print(workspace)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--cli', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True,
                        help='New empty parent directory for this independent replay')
    options = parser.parse_args()
    fixture(options.output.resolve(), options.cli.resolve())
