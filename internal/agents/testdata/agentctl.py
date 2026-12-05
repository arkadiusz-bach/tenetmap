"""Steps of the parity test for the agents: the fake programs, the environment, a local MCP endpoint and waits."""
import json
import os
import shutil
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import agent_access
import agent_panel
import agent_usage
import mcp_transport
import store
import team

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = os.environ.get("FAKE_CLI_DIR", "")


def install(names):
    """Put the fake programs NAMES on PATH and take the others away."""
    bin_dir = os.path.join(FOLDER, "bin")
    for name in ("claude", "codex"):
        path = os.path.join(bin_dir, name)
        if name in names:
            with open(path, "w") as f:
                f.write(f'#!/bin/sh\nexec python3 "{HERE}/fakecli.py" {name} "$@"\n')
            os.chmod(path, 0o755)
        elif os.path.exists(path):
            os.remove(path)


def rules(name, rules):
    with open(os.path.join(FOLDER, name + ".json"), "w") as f:
        json.dump(rules, f)


def calls(name):
    """The calls of a fake program since the last look, without the temporary folders they ran in."""
    path = os.path.join(FOLDER, name + ".calls.json")
    if not os.path.exists(path):
        return []
    with open(path) as f:
        found = json.load(f)
    os.remove(path)
    for call in found:
        if call["cwd"].startswith(tempfile.gettempdir()):
            call["args"] = [a.replace(call["cwd"], "WORK") for a in call["args"]]
            call["cwd"] = "WORK"
    return found


def setenv(name, value):
    if value is None:
        os.environ.pop(name, None)
    else:
        os.environ[name] = value


def old_table():
    """The table of runs as it was before conversations: the first use adds the new columns."""
    store.projects()
    import sqlite3
    db = sqlite3.connect(os.environ["MAP_DB"])
    db.execute("""CREATE TABLE assistant_runs(id TEXT PRIMARY KEY, project_id TEXT, provider TEXT, model TEXT,
        message TEXT, started_at INTEGER, finished_at INTEGER, state TEXT, error TEXT, steps TEXT, drafts TEXT,
        tasks TEXT, input_tokens INTEGER, output_tokens INTEGER, cached_tokens INTEGER, cost_usd REAL)""")
    db.execute("INSERT INTO assistant_runs(id, project_id, provider, started_at, finished_at, state, steps) "
               "VALUES('before', 'orders', 'Claude', 50, 60, 'done', '[{\"tool\": \"get_rules\", \"ok\": true}]')")
    db.commit()
    db.close()


def parse(provider, lines):
    pending = {}
    parse = agent_panel.parse_claude if provider == "Claude" else agent_panel.parse_codex
    out = []
    for line in lines:
        try:
            out.append(parse(line, pending))
        except (ValueError, AttributeError):
            out.append("broken")
    return {"events": out, "pending": pending}


def command(provider, model=None):
    with tempfile.TemporaryDirectory() as work:
        cmd, env = agent_panel._assistant_command(provider, "/bin/" + provider.lower(), "http://127.0.0.1:1", "TOKEN",
                                                  work, model)
        config = os.path.join(work, "mcp.json")
        text = open(config).read() if os.path.exists(config) else None
        mode = oct(os.stat(config).st_mode & 0o777) if text else None
        return {"cmd": [a.replace(work, "WORK") for a in cmd], "env": env, "config": text, "mode": mode}


_server = []


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        auth = self.headers.get("Authorization", "")
        member = team.authenticate(auth[7:]) if auth.startswith("Bearer ") else None
        if not member:
            self.send_response(401)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        msg = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        code, body = mcp_transport.handle_http(msg, self.headers, member["name"], "http://test",
                                               scope=member["project_id"])
        data = b"" if body is None else body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def serve():
    """A local MCP endpoint on this database; the address is the same in every run."""
    if not _server:
        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        _server.append(server)
    return "http://127.0.0.1:%d" % _server[0].server_port


def wait_run(id):
    """The run once it ended and its history was written."""
    deadline = time.time() + 30
    while time.time() < deadline:
        if agent_panel.run_view(id)["state"] != "running" and any(
                r["id"] == id for r in agent_usage.history(500)["runs"]):
            return agent_panel.run_view(id)
        time.sleep(0.05)
    raise TimeoutError(id)


def wait_login():
    deadline = time.time() + 30
    while time.time() < deadline:
        state = agent_access.login_state()
        if state["state"] != "pending":
            return state
        time.sleep(0.05)
    raise TimeoutError("login")


def history():
    """The history with its runs in an order that does not depend on which of them started in the same second."""
    data = agent_usage.history()
    data["runs"].sort(key=lambda r: (r["state"], r["provider"], str(r["model"])))
    return data
