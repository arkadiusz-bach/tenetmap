FROM node:22-bookworm-slim AS frontend
WORKDIR /build
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY src/ src/
COPY locales/ locales/
COPY web/ web/
COPY tests/*.test.mjs tests/
RUN node --test tests/*.test.mjs && npm run build

FROM python:3.12-slim-bookworm AS runtime
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    HOME=/home/tenetmap \
    MAP_STATE_DIR=/data
WORKDIR /app
RUN groupadd --system --gid 10001 tenetmap \
    && useradd --system --uid 10001 --gid tenetmap --home-dir /home/tenetmap tenetmap \
    && install -d -m 0700 -o tenetmap -g tenetmap /data /home/tenetmap
COPY server.py mcp_transport.py store.py team.py seed.py agent_access.py agent_hooks.py agent_inbox.py agent_review.py agent_panel.py agent_usage.py transfer.py repo_export.py i18n.py project_settings.py inbox.py github_pulls.py ./
COPY locales/ locales/
COPY scripts/ scripts/
COPY tests/ tests/
COPY --from=frontend /build/web/ web/
USER tenetmap:tenetmap
EXPOSE 8765
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s \
    CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8765/healthz',timeout=2).close()"]
CMD ["python", "server.py", "--host", "0.0.0.0", "--port", "8765"]

FROM node:22-bookworm-slim AS providers
RUN npm install --global --prefix /opt/providers --no-fund --no-audit \
    @openai/codex@0.174.0 @anthropic-ai/claude-code@2.1.336

FROM runtime AS agents
COPY --from=providers /usr/local/bin/node /usr/local/bin/node
COPY --from=providers /opt/providers /opt/providers
ENV PATH="/opt/providers/bin:${PATH}"

# A plain docker build produces the offline demo.
FROM runtime AS standalone
