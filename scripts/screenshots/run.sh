#!/bin/sh
# Takes the screenshots of README.md and README.pl.md again (README.md beside this file):
#   1. the image of the Dockerfile here is built: Chromium with Playwright, and sharp,
#   2. examples/demo/start.sh starts a Tenetmap of its own on 127.0.0.1:8811 with the demo data of both shops,
#   3. shots.mjs takes the eight screens in English and in Polish,
#   4. the check (go run ./scripts/screenshots/check) looks for the wrong language in the text of every frame,
#   5. the demo stops,
#   6. when every frame and check passed, the files go to docs/images/<language>/<name>.webp.
# Everything runs in containers. What a run makes stays in .local/screenshots/<language>: the PNG as the browser
# gave it, the text of the frame and the WebP file.
# usage: sh scripts/screenshots/run.sh                          all of it
#        sh scripts/screenshots/run.sh --only inbox --lang pl   with options of shots.mjs
#        REUSE=1 sh scripts/screenshots/run.sh                  use the demo that already runs and leave it running
#        FONTS=/path/to/fonts sh scripts/screenshots/run.sh     the folder of fonts for the browser
#        FONTS= sh scripts/screenshots/run.sh                   draw with the fonts of the image
#        DEMO_PORT=8812 sh scripts/screenshots/run.sh           another port for the demo
set -eu
REPO=$(cd "$(dirname "$0")/../.." && pwd)
DEMO=tenetmap-readme
TOOLS=tenetmap-readme-tools
# The check is compiled in a container, as the program of the demo is; the same volume keeps what the compiler made.
GO=golang:1.26-bookworm
CACHE=tenetmap-readme-gocache
PORT=${DEMO_PORT:-8811}
WORK=$REPO/.local/screenshots
# The files in the repository are drawn with the fonts of Windows (Segoe UI, Consolas), which WSL shows here.
FONTS=${FONTS-/mnt/c/Windows/Fonts}

if [ -n "$FONTS" ] && [ ! -d "$FONTS" ]; then
  echo "no folder of fonts at $FONTS: name one (FONTS=/path/to/fonts) or draw with the fonts of the image (FONTS=)" >&2
  exit 2
fi
if [ -n "${REUSE:-}" ] && [ "$(docker inspect -f '{{.State.Running}}' "$DEMO" 2>/dev/null)" != "true" ]; then
  echo "REUSE is set and no demo runs: start one with sh examples/demo/start.sh" >&2
  exit 2
fi
# A run starts with an empty work folder, so the check and the copy at the end see the frames of this run only.
rm -rf "$WORK/en" "$WORK/pl"
mkdir -p "$WORK/no-fonts"
if [ -z "$FONTS" ]; then
  FONTS=$WORK/no-fonts
  set -- --fonts any "$@"
fi

echo "building the image of the tools"
docker build -q -t "$TOOLS:latest" "$REPO/scripts/screenshots" >/dev/null
if [ -z "${REUSE:-}" ]; then
  DEMO_PORT=$PORT sh "$REPO/examples/demo/start.sh"
fi

# Each step sees only what it reads. The browser: the fonts, the demo data and the scripts here.
tools() {
  net=$1
  shift
  docker run --rm --network "$net" -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$FONTS":/fonts:ro \
    -v "$REPO/examples":/repo/examples:ro -v "$REPO/scripts/screenshots":/tool/screenshots:ro \
    -v "$WORK":/work -w /repo "$TOOLS:latest" "$@"
}
# The check: what it is compiled from, the frames, the demo data and the models, the texts of the interface and the
# code that holds their plural forms.
check() {
  docker run --rm --network none -v "$REPO/go.mod":/src/go.mod:ro -v "$REPO/go.sum":/src/go.sum:ro \
    -v "$REPO/internal":/src/internal:ro -v "$REPO/scripts/screenshots":/src/scripts/screenshots:ro \
    -v "$REPO/examples":/src/examples:ro -v "$REPO/locales":/src/locales:ro -v "$REPO/src":/src/src:ro \
    -v "$REPO/cmd":/src/cmd:ro -v "$WORK":/work:ro -v "$CACHE":/root/.cache/go-build -w /src "$GO" \
    go run ./scripts/screenshots/check --work /work
}

status=0
# The browser shares the network of the app, so the address is the one a person opens on this computer.
tools "container:$DEMO" node /tool/screenshots/shots.mjs --url "http://127.0.0.1:$PORT" --work /work "$@" || status=$?
check || status=$?

if [ -z "${REUSE:-}" ]; then
  sh "$REPO/examples/demo/start.sh" --stop
fi
if [ "$status" -ne 0 ]; then
  echo "a frame or a check failed: docs/images stays as it was" >&2
  exit "$status"
fi
copied=0
for lang in en pl; do
  for file in "$WORK/$lang"/*.webp; do
    [ -f "$file" ] || continue
    mkdir -p "$REPO/docs/images/$lang"
    cp "$file" "$REPO/docs/images/$lang/"
    copied=$((copied + 1))
  done
done
if [ "$copied" -eq 0 ]; then
  echo "no files for docs/images: only a frame taken at scale 2 becomes one"
else
  echo "$copied file(s) copied to docs/images"
fi
