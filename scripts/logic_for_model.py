"""Turns the output of `tenetmap-logic gen` into the file a model's build script merges (the logic of its scenarios
and the code items their lanes stand for, with the lines counted from the annotated code).

usage: python3 scripts/logic_for_model.py GEN.json UNITS.json OUT.json [SCENARIO ...]
OUT: {"scenarios": {ID: {lanes, nodes}}, "code": {"<service>/<part>": [code items]}}
A code item of UNITS.json whose function or method an annotated `@logic fn` names gets that function's line: a func
its line and the line of its one method, a class the line of the method.
"""
import copy
import json
import sys

gen, units, out = (json.load(open(sys.argv[1], encoding='utf-8')), json.load(open(sys.argv[2], encoding='utf-8')),
                   sys.argv[3])
wanted = sys.argv[4:] or sorted(gen['scenarios'])
scenarios = {k: gen['scenarios'][k] for k in wanted}
used = {lane['el'] for k in wanted for lane in scenarios[k]['lanes'] if lane.get('el')}

code = {}
for s in units['services']:
    for p in s.get('parts', []):
        for c in p.get('code', []):
            ref = '%s/%s#%s' % (s['id'], p['id'], c['id'])
            if ref not in used:
                continue
            item = copy.deepcopy(c)
            for m in item.get('m', []):
                name = c['id'] if m['n'] == c['id'] else c['id'] + '.' + m['n']
                sym = gen['symbols'].get(name)
                if sym:
                    m['line'] = sym['line']
                    if c.get('k') == 'func':
                        item['line'] = sym['line']
            code.setdefault('%s/%s' % (s['id'], p['id']), []).append(item)

with open(out, 'w', encoding='utf-8') as f:
    json.dump({'scenarios': scenarios, 'code': code}, f, ensure_ascii=False, indent=1)
    f.write('\n')
print(out, ', '.join(wanted), sum(len(v) for v in code.values()), 'code items')
