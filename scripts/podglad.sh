#!/bin/sh
# A preview of a change before it goes to the running app: a separate container on 127.0.0.1:8790 built from a
# branch, with a fresh copy of the data of the app on 8765, and a static server on 127.0.0.1:8791 for the page that
# compares the two (~/tenetmap-views/podglad/). The app on 8765 is not touched; its data are only read, through the
# same consistent copy that the backup makes.
# The preview never reads GitHub (TEN-153): GitHub gives one address 60 requests an hour without a token, and every copy
# of the app reading it takes them from the app on 8765, which then stops refreshing pull requests. It runs with
# TENETMAP_GITHUB=off, so pull requests stay as they were in the copy of the data, or, with TENETMAP_GITHUB_API set, it
# reads that stand-in for GitHub's API instead of api.github.com.
# usage: sh scripts/podglad.sh [branch or commit]   (default: the current branch)
#        sh scripts/podglad.sh --stop               stops the preview and its page
set -eu
REPO=$(cd "$(dirname "$0")/.." && pwd)
LIVE=${LIVE:-tenetmap-tenetmap-1}
NAME=tenetmap-podglad
PAGE=tenetmap-podglad-strona
VOLUME=tenetmap-podglad-data
PORT=8790
SITE=${SITE:-$HOME/tenetmap-views/podglad}

if [ "${1:-}" = "--stop" ]; then
  docker rm -f "$NAME" "$PAGE" >/dev/null 2>&1 || true
  echo "stopped"
  exit 0
fi
REF=${1:-$(git -C "$REPO" rev-parse --abbrev-ref HEAD)}
COMMIT=$(git -C "$REPO" rev-parse --short "$REF")

# 1. The image of the branch, from its committed files only (git archive), so work in progress stays out.
echo "building $REF ($COMMIT)"
git -C "$REPO" archive --format=tar "$COMMIT" | docker build -q --target standalone -t "$NAME:latest" - >/dev/null

# 2. Fresh data: a consistent copy of the running app's volume, unpacked into the preview's own volume.
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker volume create "$VOLUME" >/dev/null
docker exec "$LIVE" tenetmap-server backup |
  docker run --rm -i -u 0 -v "$VOLUME":/data --entrypoint sh "$NAME:latest" -c \
    'find /data -mindepth 1 -delete && tar -xzf - -C /data'

# 3. The preview itself. Host and Origin must name its own port, so it listens on 8790 inside too.
if [ -n "${TENETMAP_GITHUB_API:-}" ]; then
  GITHUB="TENETMAP_GITHUB_API=$TENETMAP_GITHUB_API"
else
  GITHUB=TENETMAP_GITHUB=off
fi
docker run -d --name "$NAME" --restart unless-stopped --read-only --tmpfs /tmp --init \
  --security-opt no-new-privileges:true -p 127.0.0.1:$PORT:$PORT -v "$VOLUME":/data -e "$GITHUB" \
  --label tenetmap.podglad.ref="$REF" --label tenetmap.podglad.commit="$COMMIT" \
  "$NAME:latest" tenetmap-server --host 0.0.0.0 --port $PORT --root /app >/dev/null

# 4. The page that compares before and after, served as plain files.
mkdir -p "$SITE"
if ! docker ps --format '{{.Names}}' | grep -qx "$PAGE"; then
  docker rm -f "$PAGE" >/dev/null 2>&1 || true
  docker run -d --name "$PAGE" --restart unless-stopped -p 127.0.0.1:8791:80 -v "$SITE":/www:ro \
    busybox:1.36 httpd -f -p 80 -h /www >/dev/null
fi

for i in $(seq 30); do
  curl -fs -o /dev/null "http://127.0.0.1:$PORT/" && break
  sleep 1
done
echo "preview of $REF ($COMMIT): http://127.0.0.1:$PORT/"
echo "comparison page: http://127.0.0.1:8791/"
