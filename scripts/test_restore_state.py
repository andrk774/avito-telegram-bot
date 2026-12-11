import json
import os
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch

SCRIPT = Path(__file__).with_name('restore-actions-state.py')
class RestoreState(unittest.TestCase):
    def run_restore(self, artifacts, initialize='false', branch='main', fail_decrypt=False):
        calls=[]
        def api(args,**kw):
            url=args[-1]
            if url=='repos/test/bot': value={'default_branch':'main'}
            elif url.endswith('workflows/watch.yml'): value={'id':10}
            elif '/artifacts?' in url: value={'artifacts':artifacts}
            else: value={'workflow_id':10,'head_branch':'main','event':'schedule'}
            return json.dumps(value).encode()
        def run(args,**kw):
            calls.append(args)
            if args[:3]==['gh','run','download']: Path('.state/state.enc').write_bytes(b'encrypted-fixture')
            if args[0]=='./statecrypt' and fail_decrypt: raise RuntimeError('authentication failed')
        old=Path.cwd()
        with tempfile.TemporaryDirectory(prefix='avito-restore-test-') as directory:
            os.chdir(directory)
            try:
                with patch.dict(os.environ,{'GITHUB_REPOSITORY':'test/bot','GITHUB_REF':'refs/heads/'+branch,'GITHUB_RUN_ID':'2','INITIALIZE_STATE':initialize}),patch('subprocess.check_output',side_effect=api),patch('subprocess.run',side_effect=run): runpy.run_path(str(SCRIPT))
            finally: os.chdir(old)
        return calls
    def test_missing_history_needs_explicit_first_run(self):
        with self.assertRaises(SystemExit): self.run_restore([])
        self.assertEqual(self.run_restore([],initialize='true'),[])
    def test_existing_history_restored_even_with_initialize(self):
        calls=self.run_restore([{'expired':False,'workflow_run':{'id':1}}],initialize='true')
        self.assertEqual(calls[-1][1],'decrypt')
    def test_invalid_state_does_not_reset_history(self):
        with self.assertRaises(RuntimeError): self.run_restore([{'expired':False,'workflow_run':{'id':1}}],initialize='true',fail_decrypt=True)
    def test_other_branch_rejected(self):
        with self.assertRaises(SystemExit): self.run_restore([],branch='feature',initialize='true')
if __name__=='__main__': unittest.main()
