#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Prepare or apply a local transfer from a retained Facet biography export."""

import argparse
from collections import Counter
import json
import re
import subprocess
from pathlib import Path
from uuid import UUID


SOURCE_SCHEMA = 'urn:facet:schema:speaker-biographies:1.0.0'
SOURCE_ID = re.compile(r'biography-[0-9a-f]{24}')
MAX_FILE_BYTES = 64 << 20


def unique_object(pairs):
    obj = {}
    for key, value in pairs:
        if key in obj:
            raise ValueError(f'Duplicate JSON field: {key}')
        obj[key] = value
    return obj


def reject_constant(value):
    raise ValueError(f'Unsupported JSON value: {value}')


def read_document(path):
    with path.open('rb') as source:
        raw = source.read(MAX_FILE_BYTES + 1)
    if len(raw) > MAX_FILE_BYTES:
        raise ValueError('The selected input exceeds the local transfer file limit.')
    return json.loads(raw.decode('utf-8'), object_pairs_hook=unique_object, parse_constant=reject_constant)


def source_records(value):
    if (not isinstance(value, dict) or value.get('$schema') != SOURCE_SCHEMA
            or value.get('biographies_version') != '1.0.0' or not isinstance(value.get('biographies'), list)):
        raise ValueError('Select a complete Facet biography export at version 1.0.0.')
    rows = value['biographies']
    for row in rows:
        if not isinstance(row, dict) or not isinstance(row.get('id'), str) or not SOURCE_ID.fullmatch(row['id']):
            raise ValueError('The retained export contains a malformed source ID.')
    return rows


def mapping_rows(value):
    if not isinstance(value, list):
        raise ValueError('The mapping file must contain an array of explicit assignments.')
    for row in value:
        if not isinstance(row, dict) or set(row) != {'source_id', 'speaker_id', 'expected_revision'}:
            raise ValueError('Each mapping needs source_id, speaker_id and expected_revision.')
        if not isinstance(row['source_id'], str) or not SOURCE_ID.fullmatch(row['source_id']):
            raise ValueError('A mapping must name a stable biography ID in the source export.')
        speaker_id = row['speaker_id']
        if not isinstance(speaker_id, str) or str(UUID(speaker_id)) != speaker_id:
            raise ValueError('A mapping must name a canonical Insonic speaker UUID.')
        if type(row['expected_revision']) is not int or not 0 <= row['expected_revision'] < 1 << 63:
            raise ValueError('Expected biography revision must be a nonnegative integer.')
    return value


def build_transfer(records, mapping):
    by_source = {row['source_id']: row for row in mapping}
    mapping_count = Counter(row['source_id'] for row in mapping)
    speaker_count = Counter(row['speaker_id'] for row in mapping)
    source_count = Counter(row['id'] for row in records)
    source_by_id = {row['id']: row for row in records}
    prepared, unresolved = [], []
    for source_id in sorted(source_count.keys() | mapping_count.keys()):
        target = by_source.get(source_id)
        reason = None
        if source_count[source_id] == 0:
            reason = 'source_absent'
        elif source_count[source_id] > 1:
            reason = 'duplicate_source'
        elif target is None:
            reason = 'mapping_missing'
        elif mapping_count[source_id] > 1 or speaker_count[target['speaker_id']] > 1:
            reason = 'mapping_conflict'
        if reason is not None:
            unresolved.append({'source_id': source_id, 'reason': reason})
            continue
        native = {
            'expected_revision': target['expected_revision'],
            'source_namespace': 'facet-biographies',
            'source_id': source_id,
            'biography': {key: value for key, value in source_by_id[source_id].items() if key != 'id'},
        }
        prepared.append((target['speaker_id'], native))
    return prepared, unresolved


def write_document(path, value):
    with path.open('x', encoding='utf-8', newline='\n') as out:
        out.write(json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False) + '\n')


def apply_request(executable, workspace, speaker_id, source_id, input_path):
    args = [str(executable), '--workspace', str(workspace), 'speakers', 'biography-import', speaker_id,
            '--input', str(input_path), '--json']
    try:
        result = subprocess.run(args, stdin=subprocess.DEVNULL, capture_output=True, timeout=120,
                                creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0), check=False)
        response = json.loads(result.stdout)
        body = response.get('result') or {}
        if (result.returncode == 0 and body.get('state') == 'accepted' and body.get('speaker_id') == speaker_id
                and body.get('source_namespace') == 'facet-biographies' and body.get('source_id') == source_id
                and type(body.get('revision')) is int and body['revision'] > 0):
            return {'state': 'accepted', 'revision': body['revision']}
        error = response.get('error') or {}
        return {'state': 'failed', 'code': error.get('code', 'operation_failed')}
    except subprocess.TimeoutExpired:
        return {'state': 'unknown', 'code': 'local_deadline'}
    except (OSError, ValueError, AttributeError):
        return {'state': 'unknown', 'code': 'local_cli_result'}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('export', type=Path, help='Retained local Facet speaker-biographies export')
    parser.add_argument('mapping', type=Path, help='Explicit source-to-speaker mapping JSON')
    parser.add_argument('output', type=Path, help='New directory for native import inputs and the local outcome')
    parser.add_argument('--insonic', type=Path, help='Exact local Insonic executable to apply the mapped inputs')
    parser.add_argument('--workspace', type=Path, help='Explicit local Insonic workspace to write')
    args = parser.parse_args()
    if (args.insonic is None) != (args.workspace is None):
        parser.error('--insonic and --workspace must be selected together')
    try:
        records = source_records(read_document(args.export))
        mapping = mapping_rows(read_document(args.mapping))
        prepared, unresolved = build_transfer(records, mapping)
        if args.insonic is not None:
            executable = args.insonic.resolve(strict=True)
            workspace = args.workspace.resolve(strict=True)
            if not executable.is_file() or not workspace.is_dir():
                raise ValueError('Apply mode needs an existing executable and workspace.')
        args.output.mkdir()
        planned = []
        for speaker_id, request in prepared:
            filename = speaker_id + '.json'
            path = args.output / filename
            write_document(path, request)
            planned.append({'source_id': request['source_id'], 'speaker_id': speaker_id,
                            'input': filename, 'state': 'prepared'})
        if args.insonic is not None:
            for item in planned:
                item.update(apply_request(executable, workspace, item['speaker_id'], item['source_id'], args.output / item['input']))
        write_document(args.output / 'transfer.json', {'entries': planned, 'unresolved': unresolved})
    except (OSError, ValueError) as error:
        parser.exit(2, f'transfer: {error}\n')
    print(json.dumps({'entries': len(planned), 'unresolved': len(unresolved),
                      'outcome': str(args.output / 'transfer.json')}))
    return int(bool(unresolved or any(item['state'] in {'failed', 'unknown'} for item in planned)))


if __name__ == '__main__':
    raise SystemExit(main())
