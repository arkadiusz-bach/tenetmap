#!/bin/sh
# Adds the example project `tenetmap` to a running Tenetmap: the map with its System, the assumptions, tasks,
# history and drafts. It never replaces an existing project; with one already there, pass --as ID for a copy.
#   examples/import-tenetmap.sh                  # into http://127.0.0.1:8765
#   examples/import-tenetmap.sh --as tenetmap-example
set -eu
cd "$(dirname "$0")/.."
tenetmap=${TENETMAP:-tenetmap}
"$tenetmap" import examples/tenetmap --server "${TENETMAP_SERVER:-http://127.0.0.1:8765}" "$@"
