#!/bin/sh
# Refreshes examples/tenetmap from the project `tenetmap` of a running Tenetmap, replaces people's names with their
# roles and home directories with descriptions (anonymize.py), and checks that it holds no e-mail address, no home
# path and nothing that looks like a token. Run it from any directory:
#   examples/update-tenetmap.sh                  # the server at http://127.0.0.1:8765
#   TENETMAP_SERVER=http://127.0.0.1:8799 examples/update-tenetmap.sh
# The export depends only on the project's data, so an unchanged project gives no diff.
set -eu
cd "$(dirname "$0")/.."
tenetmap=${TENETMAP:-tenetmap}
"$tenetmap" export --project tenetmap --md examples/tenetmap --server "${TENETMAP_SERVER:-http://127.0.0.1:8765}"
python3 examples/anonymize.py examples/tenetmap
found=0
if grep -rIoE '[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}' examples/tenetmap; then
  echo "examples/tenetmap holds an e-mail address; remove it in Tenetmap and run this again." >&2
  found=1
fi
if grep -rIoE '(~|/home/[A-Za-z0-9._-]+)/[A-Za-z0-9_-][A-Za-z0-9._-]*' examples/tenetmap | grep -vE '/\.(config|local)' | head -5 | grep .; then
  echo "examples/tenetmap holds a home path; add its folder to anonymize.py." >&2
  found=1
fi
# A token mixes digits with upper and lower case letters; hex IDs do not, and names of Go tests (Test…) are skipped.
if grep -rIhoE '[A-Za-z0-9_+=-]{32,}' examples/tenetmap | grep -v '^Test' | grep '[0-9]' | grep '[A-Z]' | grep '[a-z]' | head -5 | grep .; then
  echo "examples/tenetmap holds a long string that may be a token; check it before committing." >&2
  found=1
fi
exit $found
