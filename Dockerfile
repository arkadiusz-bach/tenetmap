FROM node:22-bookworm-slim AS frontend
WORKDIR /build
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY src/ src/
COPY locales/ locales/
COPY web/ web/
COPY tests/*.test.mjs tests/
RUN node --test tests/*.test.mjs && npm run build

FROM golang:1.26-bookworm AS server
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY assets.go ./
COPY cmd/ cmd/
COPY internal/ internal/
COPY locales/ locales/
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /out/tenetmap-server ./cmd/tenetmap-server

# Debian rather than an empty image: the agents in the panel need a shell, and restoring a backup needs sh and tar.
FROM debian:bookworm-slim AS runtime
ENV HOME=/home/tenetmap \
    MAP_STATE_DIR=/data
WORKDIR /app
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 tenetmap \
    && useradd --system --uid 10001 --gid tenetmap --home-dir /home/tenetmap tenetmap \
    && install -d -m 0700 -o tenetmap -g tenetmap /data /home/tenetmap
COPY --from=server /out/tenetmap-server /usr/local/bin/tenetmap-server
COPY scripts/tenetmap.py scripts/
COPY --from=frontend /build/web/ web/
USER tenetmap:tenetmap
EXPOSE 8765
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s CMD ["tenetmap-server", "health"]
CMD ["tenetmap-server", "--host", "0.0.0.0", "--port", "8765", "--root", "/app"]

FROM node:22-bookworm-slim AS providers
RUN npm install --global --prefix /opt/providers --no-fund --no-audit \
    @openai/codex@0.174.0 @anthropic-ai/claude-code@2.1.336

FROM runtime AS agents
COPY --from=providers /usr/local/bin/node /usr/local/bin/node
COPY --from=providers /opt/providers /opt/providers
ENV PATH="/opt/providers/bin:${PATH}"

# A plain docker build produces the offline demo.
FROM runtime AS standalone
