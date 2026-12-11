#!/bin/sh
# Loads the test shop into a running Tenetmap as the project "sklep-testowy": creates the project, then sends its
# model (internal/store/pattern/units-sklep-testowy.json) and approves it at once. Use it on a preview with a copy
# of the data, not on the app you work in.
# usage: sh examples/sklep-testowy/load.sh [http://127.0.0.1:8792]
set -eu
URL=${1:-http://127.0.0.1:8792}
HERE=$(cd "$(dirname "$0")" && pwd)
MODEL=$HERE/../../internal/store/pattern/units-sklep-testowy.json
call() { curl -fsS -H "Origin: $URL" -H 'Content-Type: application/json' -X "$1" "$URL$2" --data-binary @-; }
draft=$(printf '%s' '{"project_id":"sklep-testowy","base_revision":0,"project_name":"Sklep testowy","reason":"Sklep testowy","operations":[{"op":"add","kind":"node","id":"system","values":{"label":"System","type":"group","x":0,"y":0}}]}' |
  call POST /api/propose)
# The draft's id is its only 32-digit hex string, and its version the first one in the answer.
id=$(printf '%s' "$draft" | grep -o '"id": *"[0-9a-f]\{32\}"' | head -1 | grep -o '[0-9a-f]\{32\}')
version=$(printf '%s' "$draft" | grep -o '"version": *[0-9]*' | head -1 | grep -o '[0-9]*$')
printf '{"id":"%s","version":%s,"action":"approve","feedback":""}' "$id" "$version" | call POST /api/decision >/dev/null
{ printf '{"units": '; cat "$MODEL"; printf ', "reason": "Sklep testowy", "approve": true, "expected_revision": 1}'; } |
  call PUT /api/projects/sklep-testowy/units >/dev/null
echo "$URL/?project=sklep-testowy&page=scenario-map"
