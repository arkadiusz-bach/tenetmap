#!/bin/sh
# Loads the test shop into a running Tenetmap as the project "sklep-testowy": creates the project, then sends its
# model (internal/store/testdata/units-sklep-testowy.json) and approves it at once. Use it on a preview with a copy
# of the data, not on the app you work in.
# usage: sh examples/sklep-testowy/load.sh [http://127.0.0.1:8792]
set -eu
URL=${1:-http://127.0.0.1:8792}
HERE=$(cd "$(dirname "$0")" && pwd)
MODEL=$HERE/../../internal/store/testdata/units-sklep-testowy.json
call() { curl -fsS -H "Origin: $URL" -H 'Content-Type: application/json' -X "$1" "$URL$2" --data-binary @-; }
draft=$(printf '%s' '{"project_id":"sklep-testowy","base_revision":0,"project_name":"Sklep testowy","reason":"Sklep testowy","operations":[{"op":"add","kind":"node","id":"system","values":{"label":"System","type":"group","x":0,"y":0}}]}' |
  call POST /api/propose)
id=$(printf '%s' "$draft" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["id"], d["version"])')
set -- $id
printf '{"id":"%s","version":%s,"action":"approve","feedback":""}' "$1" "$2" | call POST /api/decision >/dev/null
python3 -c 'import json,sys; print(json.dumps({"units": json.load(open(sys.argv[1])), "reason": "Sklep testowy", "approve": True, "expected_revision": 1}))' "$MODEL" |
  call PUT /api/projects/sklep-testowy/units >/dev/null
echo "$URL/?project=sklep-testowy&page=scenario-map"
