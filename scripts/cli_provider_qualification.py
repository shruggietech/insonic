#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Exercise exact installed HTTP contracts with owned, non-inference fixtures."""
import qualification_timing as timing
import base64
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
from cli_corpus import finish_server
import threading
import time
from cli_media_qualification import pcm_fixture


HOSTED_FINDINGS = {
    0: ('Unit Cedar', 'closed', 'valve seven'),
    128: ('Unit Flint', 'verified', 'pump two'),
}


class HostedResponsesFixture:
    credential = '7886d5a6-01b6-46c2-805c-d030a62b1c2c'
    token = 'generated-provider-fixture'
    model = 'deterministic-hosted-fixture'
    max_bytes = 16384
    window = 64

    def __init__(self, cues):
        self.cue_ids = [cue['id'] for cue in cues]
        self.calls = []
        self.errors = []
        self.interrupted = threading.Event()
        self.release = threading.Event()

    def response(self, raw, authorization):
        request = json.loads(raw)
        source = json.loads(request['input'])
        targets = [cue['id'] for cue in source['target_cues']]
        context = [cue['id'] for cue in source['context_cues']]
        start = self.cue_ids.index(targets[0])
        self.calls.append(start)
        if (start % self.window or targets != self.cue_ids[start:start + self.window]
                or context != self.cue_ids[max(0, start - 2):start]
                or not 0 < len(raw) <= self.max_bytes or request.get('model') != self.model
                or request.get('store') is not False or request.get('max_output_tokens') != 4096
                or request.get('text', {}).get('format', {}).get('strict') is not True
                or authorization != 'Bearer ' + self.token):
            self.errors.append('Provider received a different request than elected')
            return 400, b'{}'
        if self.calls == [0, 64]:
            self.interrupted.set()
            if not self.release.wait(timing.phase_bound(timing.READINESS_SECONDS)):
                self.errors.append('Provider did not observe cancellation before its fixture deadline')
                return 503, b'{}'
        assertions = []
        if start in HOSTED_FINDINGS:
            subject, relation, obj = HOSTED_FINDINGS[start]
            assertions.append({'subject': subject, 'relation': relation, 'object': obj,
                               'polarity': 'positive', 'modality': 'asserted', 'conditions': [],
                               'cue_ids': targets[:1]})
        result = {'status': 'completed', 'output': [{'type': 'message', 'role': 'assistant',
                   'content': [{'type': 'output_text', 'text': json.dumps({'assertions': assertions})}]}]}
        if start != 128:
            result['usage'] = {'input_tokens': 20 + start, 'output_tokens': 4}
        return 200, json.dumps(result).encode()


def qualify_hosted(invoke, supplied, fixture, endpoint, media_id, record, prior):
    invoke(['credentials', 'select', 'session'])
    invoke(['credentials', 'load'], input=json.dumps({'session': {fixture.credential: fixture.token}}).encode())
    configuration = {'adapter': 'openai-responses', 'contract_version': '1', 'endpoint': endpoint,
                     'model': fixture.model, 'credential_id': fixture.credential,
                     'window_cues': fixture.window, 'overlap_cues': 2, 'max_chunk_bytes': fixture.max_bytes,
                     'max_calls': 2, 'timeout_ms': timing.READINESS_SECONDS * 1000}
    request = {'expected_revision': record['revision'], 'document_digest': record['document_digest'],
               'configuration': configuration}
    limited = supplied(['evidence', 'extract', media_id], request, expected=1)['error']
    if limited['code'] != 'input_limit' or fixture.calls:
        raise ValueError('Installed hosted extraction sent requests for an infeasible call budget')
    configuration['max_calls'] = 4
    work_id = supplied(['evidence', 'extract', media_id], request)['result']['work_id']
    if not fixture.interrupted.wait(timing.phase_bound(timing.READINESS_SECONDS)):
        raise ValueError('Hosted extraction did not enter its interruption fixture')
    active = invoke(['work', 'show', work_id])['result']['hosted_progress']
    if (active['total_chunks'], active['accepted_chunks'], active['provider_requests']) != (3, 1, 2):
        raise ValueError('Installed hosted progress did not observe the accepted and reserved chunks')
    invoke(['work', 'cancel', work_id])
    fixture.release.set()
    invoke(['work', 'wait', work_id], expected=1)
    cancelled = invoke(['work', 'show', work_id])['result']
    if cancelled['state'] != 'cancelled' or cancelled['hosted_progress'] != active:
        raise ValueError('Hosted cancellation lost durable progress')
    if invoke(['evidence', 'show', media_id])['result'] != prior:
        raise ValueError('Hosted cancellation changed currently accepted findings')
    invoke(['work', 'retry', work_id])
    completed = invoke(['work', 'wait', work_id])['result']
    progress = completed['hosted_progress']
    if (completed['state'] != 'succeeded' or progress['plan_digest'] != active['plan_digest']
            or fixture.calls != [0, 64, 64, 128] or fixture.errors
            or tuple(progress[key] for key in ('accepted_chunks', 'provider_requests', 'usage_chunks',
                                               'input_tokens', 'output_tokens')) != (3, 4, 2, 104, 8)):
        raise ValueError('Installed hosted retry lost its plan, repeated accepted work or misreported token usage')
    current = invoke(['evidence', 'show', media_id])['result']
    if (current['revision'] <= prior['revision'] or completed['result']['revision'] != current['revision']
            or len(current['assertions']) != len(HOSTED_FINDINGS)):
        raise ValueError('Hosted retry did not publish exactly one complete replacement')
    timeline = supplied(['timeline', 'recording', media_id], {'pagination': {'limit': 500}})['result']
    rows = [row for row in timeline['items'] if row['kind'] == 'assertion']
    if len(rows) != len(HOSTED_FINDINGS):
        raise ValueError('Hosted findings did not appear on the installed recording timeline')
    query = {'definition': {'mode': 'normalized', 'operation': 'text-search',
              'filters': {'media_ids': [media_id], 'text': 'Unit'}, 'pagination': {'limit': 20}}}
    hits = supplied(['query', 'run'], query)['result']['items']
    source_text = {row['cue_id']: row['text'] for row in hits if row['kind'] == 'cue'}
    if {row['id'] for row in hits if row['kind'] == 'assertion'} != {row['id'] for row in rows}:
        raise ValueError('Hosted findings were not discoverable by installed text search')
    starts = []
    for row, (start, finding) in zip(rows, HOSTED_FINDINGS.items(), strict=True):
        statement = row['statement']
        exact_span = {'cue_id': fixture.cue_ids[start], 'source_start_us': str(start * 1000),
                      'source_end_us': str((start + 1) * 1000)}
        if (tuple(statement[key] for key in ('subject', 'relation', 'object')) != finding
                or row['media_id'] != media_id or row['recording_revision'] != record['revision']
                or row['document_digest'] != record['document_digest']
                or row['source_spans'] != [exact_span] or row['seek_seconds'] != start / 1000
                or source_text.get(exact_span['cue_id']) != f'provider-cue-{start}. {" ".join(finding)}.'):
            raise ValueError('Installed hosted finding has different authority or playback timing')
        starts.append(row['seek_seconds'])
    authority = {'revision': rows[0]['media_revision'], 'recording_revision': record['revision'],
                 'document_digest': record['document_digest']}
    playback = supplied(['media', 'playback', media_id], authority)['result']
    ticket = {'playback_id': playback['playback_id']}
    try:
        checked = supplied(['media', 'playback-check', media_id], ticket)['result']
        audio = Path(checked['path']).read_bytes()
        if (any(checked[key] != value for key, value in authority.items()) or checked['media_id'] != media_id
                or checked['size_bytes'] != len(audio) or checked['digest'] != hashlib.sha256(audio).hexdigest()):
            raise ValueError('Installed playback did not resolve the hosted findings to current media bytes')
    finally:
        supplied(['media', 'playback-close', media_id], ticket)
    return {'accepted_chunks': 3, 'provider_requests': 4, 'usage_chunks': 2, 'input_tokens': 104,
            'output_tokens': 8, 'findings': len(rows), 'playback_seek_seconds': starts}


def qualify(invoke, supplied, workspace):
    started = time.monotonic()
    directory = workspace / 'provider contract fixtures'
    directory.mkdir()
    audio, subtitle = directory / 'source.wav', directory / 'source.srt'
    pcm_fixture(audio, 2)
    subtitle.write_text(''.join(f'{i + 1}\n00:00:00,{i:03d} --> 00:00:00,{i + 1:03d}\nprovider-cue-{i}. '
                                f'{" ".join(HOSTED_FINDINGS.get(i, ("fixture text",)))}.\n\n'
                                for i in range(130)), encoding='utf-8', newline='\n')
    work = invoke(['media', 'import', audio, '--new-entry', '--no-pipeline'])['result']
    media_id = invoke(['work', 'wait', work['work_id']])['result']['result']['items'][0]['media_id']
    work = invoke(['transcript', 'import', subtitle, '--record', media_id])['result']
    invoke(['work', 'wait', work['work_id']])
    record = invoke(['recordings', 'show', media_id])['result']['recording']
    cues = read_document(invoke, supplied, media_id, record['document_digest'])['cues']
    foreign = directory / 'foreign.srt'
    foreign.write_text('1\n00:00:00,000 --> 00:00:00,001\nforeign-current-cue\n\n', encoding='utf-8', newline='\n')
    work = invoke(['media', 'import', audio, '--new-entry', '--no-pipeline', '--transcript', foreign])['result']
    other_id = invoke(['work', 'wait', work['work_id']])['result']['result']['items'][0]['media_id']
    other_record = invoke(['recordings', 'show', other_id])['result']['recording']
    foreign_cue = read_document(invoke, supplied, other_id, other_record['document_digest'])['cues'][0]['id']
    mode, calls, redirected = 'extract', [], []
    hosted = HostedResponsesFixture(cues)

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self):
            raw = self.rfile.read(int(self.headers['Content-Length']))
            if self.path == '/followed':
                redirected.append(True)
            status, payload = 200, b''
            if self.path == '/responses':
                status, payload = hosted.response(raw, self.headers.get('Authorization'))
            elif self.path == '/extract':
                request = json.loads(raw)
                calls.append((self.path, request.get('operation')))
                chunk = request['chunk']
                if mode == 'spoof':
                    output = {'contract_version': '1', 'assertions': [], 'source_start_us': 'spoof-secret'}
                else:
                    ids = [chunk['cues'][0]['id']]
                    if chunk['index'] == 0:
                        ids += ['unknown-cue', foreign_cue, cues[-1]['id']]
                    output = {'contract_version': '1', 'assertions': [
                        {'subject': 'provider-source', 'relation': 'states', 'object': 'conditional claim',
                         'polarity': 'negative', 'modality': 'conditional', 'conditions': ['unless revised'],
                         'cue_ids': [cue_id]} for cue_id in ids]}
                payload = json.dumps(output).encode()
            else:
                request = json.loads(raw)
                calls.append((self.path, request.get('operation')))
                status = int(mode) if mode.isdigit() else 200
                if status == 302:
                    self.send_response(status)
                    self.send_header('Location', '/followed')
                    self.send_header('Content-Length', '0')
                    self.end_headers()
                    return
                if mode == 'oversize':
                    payload = b'x' * 1025
                elif mode == 'timeout':
                    time.sleep(0.2)
                    payload = b'{}'
                elif mode == 'valid':
                    payload = json.dumps({'contract_version': '1', 'query': {'definition': {
                        'mode': 'normalized', 'operation': 'media-list', 'pagination': {'limit': 5}}},
                        'explanation': 'List current media'}).encode()
                else:
                    payload = b'private-provider-body-secret'
            self.send_response(status)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Content-Length', str(len(payload)))
            self.end_headers()
            try:
                self.wfile.write(payload)
            except ConnectionError:
                pass

        def log_message(self, *_args):
            pass

    server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        endpoint = f'http://127.0.0.1:{server.server_port}'
        extraction = {'expected_revision': record['revision'], 'document_digest': record['document_digest'],
                      'configuration': {'adapter': 'insonic-http', 'contract_version': '1',
                          'endpoint': endpoint + '/extract', 'model': 'deterministic-fixture',
                          'window_cues': 128, 'overlap_cues': 0}}
        for alias in ['insonic-http', 'http']:
            extraction['configuration']['adapter'] = alias
            work = supplied(['evidence', 'extract', media_id], extraction)['result']
            invoke(['work', 'wait', work['work_id']])
            evidence = invoke(['evidence', 'show', media_id])['result']
            if len(evidence['assertions']) != 2 or len(evidence['diagnostics']) == 0:
                raise ValueError('Installed extraction lost assertions or accepted foreign/chunk citations')
            if evidence['provenance']['configuration']['adapter'] != 'insonic-http':
                raise ValueError('Legacy extraction alias was not canonicalized')
            query = {'definition': {'mode': 'normalized', 'operation': 'text-search',
                      'filters': {'media_ids': [media_id], 'text': 'provider-source'}, 'pagination': {'limit': 10}}}
            rows = supplied(['query', 'run'], query)['result']['items']
            assertions = [row for row in rows if row['kind'] == 'assertion']
            if len(assertions) != 2:
                raise ValueError('Installed extraction was not visible to normalized reads')
            for row in assertions:
                assertion = row['statement']
                cue = next(c for c in cues if c['id'] == assertion['cue_ids'][0])
                expected = str(cue['timing']['start_milliseconds'] * 1000)
                if row['source_start_us'] != expected or row['document_digest'] != record['document_digest']:
                    raise ValueError('Provider changed authoritative source provenance')
                if assertion['polarity'] != 'negative' or assertion['modality'] != 'conditional' or assertion['conditions'] != ['unless revised']:
                    raise ValueError('Provider proposition qualifiers were lost')
        hosted_result = qualify_hosted(invoke, supplied, hosted, endpoint + '/responses', media_id, record, evidence)
        mode = 'spoof'
        work = supplied(['evidence', 'extract', media_id], extraction)['result']
        invoke(['work', 'wait', work['work_id']])
        evidence = invoke(['evidence', 'show', media_id])['result']
        if evidence['assertions'] or not evidence['diagnostics']:
            raise ValueError('Spoofed provider fields were published')
        if not invoke(['search', 'provider-cue-0', '--media', media_id])['result']['items']:
            raise ValueError('Rejected extraction blocked current transcript search')

        configuration = {'enabled': True, 'adapter': 'insonic-http', 'contract_version': '1',
                         'endpoint': endpoint + '/query', 'model': 'deterministic-fixture',
                         'limits': {'max_response_bytes': 1024, 'timeout_ms': timing.READINESS_SECONDS * 1000}}
        request = {'prompt': 'private-source-secret', 'configuration': configuration}
        mode = 'valid'
        supplied(['query', 'assist'], request)
        for mode, code, reason in [('401', 'unavailable', 'provider_auth'), ('403', 'unavailable', 'provider_auth'),
                ('404', 'unavailable', 'provider_missing'), ('429', 'unavailable', 'provider_busy'),
                ('503', 'unavailable', 'provider_busy'), ('302', 'unavailable', 'provider_redirect'),
                ('malformed', 'operation_failed', 'provider_protocol'), ('oversize', 'output_limit', 'provider_response_limit'),
                ('timeout', 'unavailable', 'provider_timeout')]:
            configuration['limits']['timeout_ms'] = 30 if mode == 'timeout' else timing.READINESS_SECONDS * 1000
            path = directory / 'assistance.json'
            path.write_text(json.dumps(request) + '\n', encoding='utf-8', newline='\n')
            error = invoke(['query', 'assist', '--input', path], expected=4 if code == 'unavailable' else 1)['error']
            check_error(error, code, reason)
        if redirected:
            raise ValueError('Installed provider followed a redirect')
        artifact = directory / 'artifact.bin'
        artifact.write_bytes(b'x' * 25)
        publication = invoke(['artifacts', 'publish', artifact, 'other'])['result']
        check_error(invoke(['artifacts', 'materialize', publication['id'], '24'], expected=1)['error'],
                    'output_limit', 'artifact_materialization_limit')
        query = directory / 'bounded.cypher'
        query.write_text('UNWIND [' + ','.join(str(i) for i in range(501)) + '] AS n RETURN n', encoding='utf-8')
        check_error(invoke(['query', 'native', '--dialect', 'ladybug-cypher', '--file', query], expected=1)['error'],
                    'output_limit', 'native_result_limit')
        human = invoke(['artifacts', 'materialize', publication['id'], '24'], expected=1, machine=False)
        if 'materialization' not in human or 'max_bytes' not in human or 'child output' in human:
            raise ValueError('Human output did not explain the elected materialization bound')
    finally:
        hosted.release.set()
        finish_server(server, thread)
    return {'state': 'passed', 'issues': [146, 127, 130, 281], 'extraction_aliases': 2, 'cues': len(cues),
            'hosted_extraction': hosted_result,
            'provider_failures': 9, 'operation_limits': 3, 'elapsed_seconds': round(time.monotonic() - started, 3)}


def check_error(error, code, reason):
    if error['code'] != code or error.get('reason') != reason:
        raise ValueError('Installed diagnostic classification differs: ' + json.dumps(error))
    if any(marker in json.dumps(error) for marker in ['private-provider-body-secret', 'private-source-secret', 'spoof-secret']):
        raise ValueError('Installed diagnostic exposed provider or source data')


def read_document(invoke, supplied, media_id, digest):
    data, offset = bytearray(), 0
    for _ in range(8):
        page = supplied(["recordings", "document", media_id], {"document_digest": digest, "offset": offset})["result"]
        if page.get("encoding") != "base64" or page.get("document_digest") != digest:
            raise ValueError("Provider fixture document identity changed")
        data.extend(base64.b64decode(page["data"]))
        if page.get("complete"):
            return json.loads(data)
        if page["next_offset"] <= offset:
            raise ValueError("Document page did not advance")
        offset = page["next_offset"]
    raise ValueError("Provider fixture exceeded its bounded document read")
