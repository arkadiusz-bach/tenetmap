#!/bin/sh
# Runs scripts/podglad_porownanie.mjs, the page that compares a change before and after, with Node.js and Playwright
# in a container, so the computer needs only Docker. The container shares the host's network (the apps on 8765 and
# 8790) and writes the page into SITE (default ~/tenetmap-views/podglad), as the files of the current user.
# usage: sh scripts/podglad_porownanie.sh CONFIG.json
set -eu
REPO=$(cd "$(dirname "$0")/.." && pwd)
CONFIG=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
SITE=${SITE:-$HOME/tenetmap-views/podglad}
IMAGE=${IMAGE:-mcr.microsoft.com/playwright:v1.65.2-noble}
CACHE=${CACHE:-$HOME/.cache/tenetmap-podglad}
mkdir -p "$SITE" "$CACHE"
docker run --rm --network host -u "$(id -u):$(id -g)" -e HOME=/tmp -e SITE=/site \
  -e TZ="${TZ:-$(cat /etc/timezone 2>/dev/null || echo UTC)}" \
  -v "$SITE":/site -v "$CACHE":/tool -v "$REPO/scripts/podglad_porownanie.mjs":/src/podglad_porownanie.mjs:ro \
  -v "$CONFIG":/config.json:ro "$IMAGE" sh -c '
    cd /tool
    [ -d node_modules/playwright ] || npm install --silent --no-audit --no-fund --no-save playwright@1.65.2 >/dev/null
    cp /src/podglad_porownanie.mjs /tool/
    node /tool/podglad_porownanie.mjs /config.json' | sed "s#^/site#$SITE#"
