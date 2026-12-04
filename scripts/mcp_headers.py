#!/usr/bin/env python3
"""Print MCP auth headers for Tenetmap as JSON, for Claude Code's `headersHelper`.

Reads the token of a built-in agent connection, first match wins:
  1. $TENETMAP_TOKEN
  2. <repo>/.local/<name>.token (server started from sources)
  3. `docker compose exec` in the Tenetmap container (/data/<name>.token)

Usage in a project's .mcp.json:
  "headersHelper": "python3 /path/to/tenetmap/scripts/mcp_headers.py agent-b"
"""

import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent


def token(name):
    if os.environ.get("TENETMAP_TOKEN"):
        return os.environ["TENETMAP_TOKEN"].strip()
    local = ROOT / ".local" / f"{name}.token"
    if local.is_file():
        return local.read_text().strip()
    result = subprocess.run(
        ["docker", "compose", "-f", str(ROOT / "compose.yaml"), "exec", "-T", "tenetmap", "cat", f"/data/{name}.token"],
        capture_output=True, text=True, timeout=8, check=True,
    )
    return result.stdout.strip()


def main():
    name = sys.argv[1] if len(sys.argv) > 1 else "agent-b"
    if not re.fullmatch(r"[a-z0-9-]{1,40}", name):
        sys.exit("Invalid key name.")
    try:
        value = token(name)
    except (OSError, subprocess.SubprocessError) as error:
        sys.exit(f"Could not read the Tenetmap key {name}: {error}")
    if not value:
        sys.exit(f"The Tenetmap key {name} is empty.")
    print(json.dumps({"Authorization": "Bearer " + value}))


if __name__ == "__main__":
    main()
