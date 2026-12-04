# SPDX-License-Identifier: Apache-2.0
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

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
