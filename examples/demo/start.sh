#!/bin/sh
# Starts a Tenetmap of its own with the demo data of the two test shops (README.md beside this file):
#   1. builds the image from the commit you are on (committed files only, as scripts/podglad.sh does),
#   2. starts the app in the container tenetmap-readme on 127.0.0.1:8811, on a fresh volume,
#   3. starts the stand-in for GitHub beside it, which serves the shops' code (go run ./examples/demo github),
#   4. makes both projects with their demo data (go run ./examples/demo load).
# Everything runs in containers; the app you work in (8765) and its data are not touched.
# usage: sh examples/demo/start.sh                  start and load (an earlier demo is replaced)
#        sh examples/demo/start.sh --stop           stop the containers; the image and the volumes stay
#        DEMO_PORT=8812 sh examples/demo/start.sh   another port
set -eu
REPO=$(cd "$(dirname "$0")/../.." && pwd)
NAME=tenetmap-readme
GITHUB=tenetmap-readme-github
LOADER=tenetmap-readme-load
VOLUME=tenetmap-readme-data
# The program of the demo is compiled in a container. What the compiler made stays in this volume, so only the first
# start compiles everything.
CACHE=tenetmap-readme-gocache
GO=golang:1.26-bookworm
PORT=${DEMO_PORT:-8811}
GITHUB_PORT=8099
URL=http://127.0.0.1:$PORT
# The dates of the demo are counted from the day of the browser that takes the screenshots (shots.mjs).
ZONE=Europe/Warsaw

if [ "${1:-}" = "--stop" ]; then
  docker rm -f "$LOADER" "$GITHUB" "$NAME" >/dev/null 2>&1 || true
  echo "stopped; the image $NAME:latest and the volumes $VOLUME and $CACHE stay"
  exit 0
fi
case $PORT in
  '' | *[!0-9]*)
    echo "DEMO_PORT=$PORT is not a port number" >&2
    exit 2
    ;;
  "$GITHUB_PORT")
    echo "DEMO_PORT=$PORT is taken inside the container by the stand-in for GitHub: choose another port" >&2
    exit 2
    ;;
esac
docker rm -f "$LOADER" "$GITHUB" "$NAME" >/dev/null 2>&1 || true

COMMIT=$(git -C "$REPO" rev-parse --short HEAD)
echo "building the image of $COMMIT"
if [ -n "$(git -C "$REPO" status --porcelain -- Dockerfile package.json package-lock.json go.mod go.sum assets.go \
  cmd internal locales src web ':(exclude)*_test.go')" ]; then
  echo "note: the image is built without the app's uncommitted changes; the demo data is read from the files" >&2
fi
git -C "$REPO" archive --format=tar HEAD | docker build -q --target standalone -t "$NAME:latest" - >/dev/null

docker volume rm "$VOLUME" >/dev/null 2>&1 || true
docker volume create "$VOLUME" >/dev/null
# Host and Origin must name the app's own port, so it listens on that port inside the container too.
docker run -d --name "$NAME" --read-only --tmpfs /tmp --init --security-opt no-new-privileges:true \
  -p "127.0.0.1:$PORT:$PORT" -v "$VOLUME":/data -e TENETMAP_GITHUB_API="http://127.0.0.1:$GITHUB_PORT" \
  --health-cmd "tenetmap-server health $PORT" --health-interval 10s --label tenetmap.demo.commit="$COMMIT" \
  "$NAME:latest" tenetmap-server --host 0.0.0.0 --port "$PORT" --root /app >/dev/null

# demo CONTAINER -d|--rm ARGUMENT…: the program of the demo (main.go beside this file) in a container. It sees the
# files it is compiled from and the ones it reads, and it shares the app's network: the app reaches the stand-in on
# 127.0.0.1 and nothing else does.
demo() {
  container=$1
  how=$2
  shift 2
  docker run "$how" --name "$container" --network "container:$NAME" -e TZ="$ZONE" \
    -v "$REPO/go.mod":/src/go.mod:ro -v "$REPO/go.sum":/src/go.sum:ro -v "$REPO/internal":/src/internal:ro \
    -v "$REPO/examples":/src/examples:ro -v "$CACHE":/root/.cache/go-build -w /src "$GO" \
    go run ./examples/demo "$@"
}
demo "$GITHUB" -d github --port "$GITHUB_PORT" >/dev/null

i=0
until docker exec "$NAME" tenetmap-server health "$PORT" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 60 ]; then
    echo "the app did not start: docker logs $NAME" >&2
    exit 1
  fi
  sleep 1
done
# The stand-in is compiled (the first start takes longer), reads the code of both shops and then listens; a mistake
# in data.json stops it, with the reason in its log.
i=0
until docker exec "$GITHUB" curl -s -o /dev/null "http://127.0.0.1:$GITHUB_PORT/" 2>/dev/null; do
  i=$((i + 1))
  if [ "$i" -gt 300 ] || [ "$(docker inspect -f '{{.State.Running}}' "$GITHUB" 2>/dev/null)" != "true" ]; then
    echo "the stand-in for GitHub did not start:" >&2
    docker logs "$GITHUB" >&2 || true
    exit 1
  fi
  sleep 1
done

demo "$LOADER" --rm load "$URL" || {
  echo "the demo data is not loaded; the containers $NAME and $GITHUB keep running for a look" >&2
  exit 1
}
echo "demo: $URL/?project=test-shop and $URL/?project=sklep-testowy"
echo "stop it with: sh examples/demo/start.sh --stop"
