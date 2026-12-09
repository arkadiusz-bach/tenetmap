"""Pins the tasks of a project to the elements of its new System model: every task anchored to an old address
(unit:f-..., unit:t-..., unit:k-...) also gets the new address that repin.json maps it to. The old anchor stays, so
nothing is lost before the switch and running it again changes nothing. Without --apply it only reports.

usage: python3 repin.py <project> <repin.json> [--url http://127.0.0.1:8792] [--apply]
"""
import json
import sys
import urllib.request

args = [a for a in sys.argv[1:] if not a.startswith('--')]
url = 'http://127.0.0.1:8792'
if '--url' in sys.argv:
    url = sys.argv[sys.argv.index('--url') + 1]
    args.remove(url)
apply = '--apply' in sys.argv
project, mapping = args[0], json.load(open(args[1], encoding='utf-8'))


def call(method, path, body=None):
    req = urllib.request.Request(url + path, method=method, data=json.dumps(body).encode() if body else None,
                                 headers={'Origin': url, 'Content-Type': 'application/json'})
    with urllib.request.urlopen(req) as r:
        return json.load(r)


state = call('GET', '/api/state?project=' + project)['project']
units = call('GET', '/api/projects/%s/units' % project)['units']
known = {'u-' + s['id'] for s in units.get('services', [])} | {'w-' + s['id'] for s in units.get('scenarios', [])}
missing = sorted({v for v in mapping.values() if v not in known})
if missing:
    sys.exit('The model has no element for: ' + ', '.join(missing) + '. Load the new model first.')
changed, unmapped = [], {}
for task in state['tasks']:
    anchors = list(task.get('anchors') or [])
    add = []
    for a in anchors:
        if not a.startswith('unit:'):
            continue
        address = a[5:]
        if address in mapping:
            new = 'unit:' + mapping[address]
            if new not in anchors and new not in add:
                add.append(new)
        elif not address.startswith(('u-', 'w-')):
            unmapped.setdefault(address, []).append(task['id'])
    if add:
        changed.append((task, add))
print('%s: %d tasks, %d get new anchors%s' % (project, len(state['tasks']), len(changed), '' if apply else ' (dry run)'))
for task, add in changed:
    print('  %-48s + %s' % (task['id'], ', '.join(add)))
    if apply:
        call('POST', '/api/task', {'action': 'edit', 'project_id': project, 'task_id': task['id'],
                                   'values': {'anchors': (task.get('anchors') or []) + add},
                                   'expected_updated_at': task.get('updated_at')})
for address, ids in sorted(unmapped.items()):
    print('  no mapping for %s (%s)' % (address, ', '.join(ids)))
