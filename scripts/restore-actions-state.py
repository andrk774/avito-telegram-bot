"""Restore authenticated state from this workflow on the default branch only."""
import json
import os
import pathlib
import subprocess

def api(path):
    return json.loads(subprocess.check_output(['gh','api',path],stderr=subprocess.DEVNULL))

repo = os.environ['GITHUB_REPOSITORY']
branch = api(f'repos/{repo}')['default_branch']
if os.environ['GITHUB_REF'] != f'refs/heads/{branch}':
    raise SystemExit('Run the watcher only from the default branch.')
workflow = api(f'repos/{repo}/actions/workflows/watch.yml')['id']
items = api(f'repos/{repo}/actions/artifacts?name=avito-state-v1&per_page=100')['artifacts']
for item in items:
    run_id = item.get('workflow_run',{}).get('id')
    if item['expired'] or not run_id or str(run_id) == os.environ['GITHUB_RUN_ID']: continue
    run = api(f'repos/{repo}/actions/runs/{run_id}')
    if run['workflow_id'] != workflow or run['head_branch'] != branch or run['event'] not in {'workflow_dispatch','schedule'}: continue
    directory = pathlib.Path('.state'); directory.mkdir(exist_ok=True)
    subprocess.run(['gh','run','download',str(run_id),'--repo',repo,'--name','avito-state-v1','--dir',str(directory)],check=True)
    encrypted = directory/'state.enc'
    if not encrypted.is_file(): raise SystemExit('State artifact is missing state.enc. Refusing to reset history.')
    subprocess.run(['./statecrypt','decrypt',str(encrypted),'state.json'],check=True)
    print('Previous encrypted state restored.')
    break
else:
    if os.environ.get('INITIALIZE_STATE') != 'true':
        raise SystemExit('No retained state found. Restore a backup or explicitly initialize the first manual run. History was not reset.')
    print('Explicit first-run initialization; existing history not found.')
