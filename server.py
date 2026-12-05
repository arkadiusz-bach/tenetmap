#!/usr/bin/env python3
"""Tenetmap's local server: the map interface, its API and the MCP endpoint for agents."""

import argparse
import json
import mimetypes
import os
import shutil
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit, parse_qs

import agent_access
import agent_hooks
import agent_panel
import agent_usage
import github_pulls
import project_settings
import repo_export
import inbox
import i18n
from i18n import _
import mcp_transport
import store
import team
import transfer

ROOT = Path(__file__).resolve().parent
STATE = Path(os.environ.get("MAP_STATE_DIR", ROOT / ".local")).resolve()
os.environ.setdefault("MAP_DB", str(STATE / "map.sqlite3"))
AGENTS = {
    "agent": "Codex MCP",
    "agent-b": "Claude MCP",
    "panel-demo": "Local demo",
    "panel-codex": "Codex",
    "panel-claude": "Claude",
}
PANEL = {"Local demo": "panel-demo", "Codex": "panel-codex", "Claude": "panel-claude"}


def secret(name):
    return (STATE / (name + ".token")).read_text().strip()


def init():
    STATE.mkdir(mode=0o700, parents=True, exist_ok=True)
    for name in AGENTS:
        try:
            fd = os.open(
                STATE / (name + ".token"), os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600
            )
        except FileExistsError:
            continue
        with os.fdopen(fd, "w") as f:
            f.write(team.new_token(27) + "\n")
    store.projects()
    for key, name in AGENTS.items():
        team.register_builtin(key, name, secret(key), internal=key in PANEL.values())


def write_secret(name, token):
    """Replace a built-in agent's token file atomically, readable only by the server's user."""
    temporary = STATE / (name + ".token.tmp")
    fd = os.open(temporary, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w") as f:
        f.write(token + "\n")
    os.replace(temporary, STATE / (name + ".token"))


class Denied(Exception):
    pass


class Handler(BaseHTTPRequestHandler):
    server_version = "Tenetmap/0.1"

    def log_message(self, fmt, *args):
        if not (args and "200" in args):
            super().log_message(fmt, *args)

    def send_data(self, status, data=b"", mime="application/json", headers=None):
        if not isinstance(data, bytes):
            data = json.dumps(data, ensure_ascii=False, allow_nan=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", mime)
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Referrer-Policy", "no-referrer")
        self.send_header("X-Frame-Options", "DENY")
        self.send_header(
            "Content-Security-Policy",
            "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'",
        )
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if data:
            self.wfile.write(data)

    def local(self):
        port = self.server.server_port
        hosts = {f"127.0.0.1:{port}", f"localhost:{port}"}
        origin = self.headers.get("Origin")
        if self.headers.get("Host") not in hosts or (
            origin is not None and origin not in {"http://" + h for h in hosts}
        ):
            raise Denied(_("The server accepts only local requests."))

    def do_GET(self):
        self.dispatch(False)

    def do_POST(self):
        self.dispatch(True)

    def do_DELETE(self):
        # The MCP endpoint keeps no sessions to end (2026-07-28 answers GET and DELETE with 405), and the API has
        # no DELETE routes.
        self.send_data(405, {"error": _("Unsupported method.")}, headers={"Allow": "GET, POST"})

    def dispatch(self, post):
        i18n.use(i18n.language_of(self.headers))
        try:
            self.local()
            uri = urlsplit(self.path)
            path = uri.path
            q = {k: v[-1] for k, v in parse_qs(uri.query).items()}
            if path.startswith("/.well-known/") or path in ("/register", "/authorize", "/token"):
                # After a 401 MCP clients look for OAuth. Name the agent token instead of a misleading 403.
                return self.send_data(404, {"error": _("Tenetmap does not support OAuth. An MCP client connects with an "
                                                       "agent token in the Authorization header: run tenetmap connect in "
                                                       "the repository or issue a token in the Members view.")})
            if path == "/mcp":
                if not post:
                    return self.send_data(405, headers={"Allow": "POST"})
                auth = self.headers.get("Authorization", "")
                member = team.authenticate(auth[7:]) if auth.startswith("Bearer ") else None
                if not member:
                    return self.send_data(
                        401,
                        {"error": _("An agent token is required.")},
                        headers={"WWW-Authenticate": "Bearer"},
                    )
                try:
                    msg = self.body()
                except ValueError:
                    return self.send_data(
                        400,
                        dict(
                            jsonrpc="2.0",
                            id=None,
                            error=dict(code=-32700, message="Parse error"),
                        ),
                    )
                # The version check moved to handle_http: an unknown version gets the JSON-RPC error of 2026-07-28.
                code, body = mcp_transport.handle_http(
                    msg, self.headers, member["name"], self.server.origin, scope=member["project_id"]
                )
                return self.send_data(code, b"" if body is None else body)
            if not post:
                if path == "/healthz":
                    return self.send_data(200, {"status": "ok"})
                if path == "/api/hook/status":
                    sessions = agent_hooks.sessions(q["project"])
                    return self.send_data(200, {"project_id": q["project"], "sessions": sessions})
                if path == "/api/connection":
                    # Which agent connection a token belongs to, for `tenetmap doctor`. Unlike /mcp it does not
                    # mark the connection as in use.
                    auth = self.headers.get("Authorization", "")
                    member = team.connection(auth[7:]) if auth.startswith("Bearer ") else None
                    if not member:
                        return self.send_data(401, {"error": _("The token does not belong to an active agent connection.")})
                    return self.send_data(200, member)
                if path.startswith("/locales/") and path.endswith(".json"):
                    # The catalog for `tenetmap` started from /tenetmap.py, which has no repository next to it.
                    catalog = i18n.CATALOGS.get(path[len("/locales/"):-len(".json")])
                    if catalog is not None:
                        return self.send_data(200, catalog)
                if path == "/tenetmap.py":
                    # `tenetmap connect` and `tenetmap doctor` for machines without this repository.
                    script = (ROOT / "scripts" / "tenetmap.py").read_bytes()
                    return self.send_data(200, script, "text/x-python; charset=utf-8")
                if path == "/api/state":
                    return self.state(q)
                if path == "/api/rules":
                    return self.rules(q)
                if path == "/api/check":
                    return self.check(q)
                if path == "/api/agents":
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees the state of agent access.")})
                    return self.send_data(200, agent_access.status())
                if path == "/api/assistant/conversation":
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees conversations with the assistant.")})
                    return self.send_data(200, agent_panel.conversation_view(q.get("id")))
                if path == "/api/assistant/history":
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees the history of the assistant.")})
                    return self.send_data(200, agent_usage.history(q.get("limit", 50)))
                if path == "/api/assistant":
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees conversations with the assistant.")})
                    return self.send_data(200, agent_panel.run_view(q.get("id"), q.get("after", 0)))
                if path == "/api/agents/login":
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees the state of agent access.")})
                    return self.send_data(200, agent_access.login_state())
                if path == "/api/inbox":
                    # What waits for the owner in every project, for the "Waiting for you" list in the menu.
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees what waits for the owner.")})
                    return self.send_data(200, inbox.waiting(team.owner_name()))
                if path == "/api/project/settings":
                    # Repositories and other settings of a project, edited on its settings page.
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees the settings of a project.")})
                    try:
                        return self.send_data(200, project_settings.view(q["project"]))
                    except store.NotFound as exc:
                        return self.send_data(404, {"error": str(exc)})
                if path == "/api/github":
                    # How the project reads its repositories on GitHub: whether a token is set, and what each
                    # repository last answered. Never the token.
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner sees the settings of a project.")})
                    try:
                        return self.send_data(200, github_pulls.view(q["project"]))
                    except store.NotFound as exc:
                        return self.send_data(404, {"error": str(exc)})
                if path == "/api/project/export":
                    # A whole project with drafts and history, for `tenetmap export`. Agents read the map over MCP.
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner can export a project.")})
                    try:
                        document = transfer.export_project(q["project"])
                    except store.NotFound as exc:
                        return self.send_data(404, {"error": str(exc)})
                    project = document["project"]
                    disposition = f'attachment; filename="{project["id"]}-r{project["revision"]}.json"'
                    return self.send_data(200, document, headers={"Content-Disposition": disposition})
                if path in ("/api/project/export/files", "/api/project/export/zip"):
                    # The export for a repository (docs/export): Markdown and project.json, for
                    # `tenetmap export --md` as JSON and for the Export button as a zip.
                    if self.headers.get("Authorization"):
                        return self.send_data(403, {"error": _("Only the owner can export a project.")})
                    try:
                        contents = repo_export.files(q["project"])
                    except store.NotFound as exc:
                        return self.send_data(404, {"error": str(exc)})
                    if path.endswith("/files"):
                        return self.send_data(200, {"project_id": q["project"], "directory": repo_export.DIRECTORY,
                                                    "files": contents})
                    disposition = f'attachment; filename="{q["project"]}-export.zip"'
                    return self.send_data(200, repo_export.zip_bytes(contents), "application/zip",
                                          headers={"Content-Disposition": disposition})
                if path == "/api/proposal":
                    return self.send_data(200, store.proposal(q["id"], include_diagram=True))
                assets = {
                    "/": "index.html",
                    "/app.js": "app.js",
                    "/style.css": "style.css",
                    "/app.css": "app.css",
                    "/mark.svg": "mark.svg",
                    "/app.js.LEGAL.txt": "app.js.LEGAL.txt",
                }
                if path in assets:
                    file = ROOT / "web" / assets[path]
                    return self.send_data(
                        200,
                        file.read_bytes(),
                        mimetypes.guess_type(str(file))[0] or "text/plain",
                    )
                return self.send_data(404, {"error": _("Resource not found.")})
            data = self.body(transfer.MAX_BYTES) if path == "/api/project/import" else self.body()
            if not isinstance(data, dict):
                raise ValueError(_("Expected a JSON object."))
            if path in ("/api/hook/session-start", "/api/hook/prompt", "/api/hook/stop"):
                # Session hooks of Claude Code and Codex: the body is the hook's own JSON, the reply its context.
                # With the agent's token (tenetmap connect sends it) the reply also says what waits for that agent,
                # so they come before the check below, which refuses a token; they only read and note sessions.
                member = self.hook_member()
                if self.headers.get("Origin") != "http://" + self.headers["Host"] or (
                        self.headers.get("Authorization") and not member):
                    raise Denied(_("This operation is available from the local map interface."))
                if path.endswith("session-start"):
                    text = agent_hooks.session_start(q["project"], data, q.get("client"), self.server.origin, member)
                elif path.endswith("stop"):
                    text = agent_hooks.stop(q["project"], data, q.get("client"), member)
                else:
                    text = agent_hooks.prompt(q["project"], data, q.get("client"), self.server.origin,
                                              q.get("relevant"), member)
                return self.send_data(200, text.encode(), "text/plain; charset=utf-8")
            # The loopback UI belongs to the local user. Browser writes must
            # originate from that UI. MCP credentials authorize only /mcp.
            if (
                self.headers.get("Authorization")
                or self.headers.get("Origin") != "http://" + self.headers["Host"]
            ):
                raise Denied(_("This operation is available from the local map interface."))
            if path == "/api/decision":
                res = store.decide(
                    data["id"],
                    data["version"],
                    data["action"],
                    team.owner_name(),
                    data.get("feedback", ""),
                    confirm_rules=data.get("confirm_rules") is True,
                )
            elif path == "/api/propose":
                res = store.propose(
                    data["project_id"],
                    data["base_revision"],
                    data["operations"],
                    team.owner_name(),
                    data["reason"],
                    data.get("proposal_id"),
                    data.get("expected_version"),
                    data.get("project_name"),
                    ui=True,
                )
            elif path == "/api/project/delete":
                try:
                    res = store.delete_project(
                        data["project_id"],
                        expected_revision=data["expected_revision"],
                        confirmed_name=data["confirmed_name"],
                    )
                    project_settings.forget(data["project_id"])
                    github_pulls.forget(data["project_id"])
                except store.NotFound as exc:
                    return self.send_data(404, {"error": str(exc)})
            elif path == "/api/project/import":
                # The body is a document from /api/project/export. ?as=ID imports a copy, ?dry_run=1 only checks it.
                res = transfer.import_project(data, q.get("as") or None, q.get("name") or None, q.get("dry_run") == "1")
            elif path == "/api/project/export/repository":
                # The Export button: docs/export in the project's repository on this machine, if the server has one.
                res = repo_export.save_to_repository(data["project_id"], ROOT)
            elif path == "/api/task":
                res = self.task(data)
            elif path == "/api/members":
                res = self.members(data)
            elif path == "/api/question":
                res = self.question(data)
            elif path == "/api/project/settings":
                res = project_settings.save(data["project_id"], data)
                github_pulls.wake()  # a repository added to the list is read at once
            elif path == "/api/github":
                try:
                    res = github_pulls.configure(data["project_id"], data)
                except store.NotFound as exc:
                    return self.send_data(404, {"error": str(exc)})
            elif path == "/api/agents/login":
                res = agent_access.start_login(data.get("provider"))
            elif path == "/api/agents/login/cancel":
                res = agent_access.cancel_login()
            elif path == "/api/agents/logout":
                res = agent_access.logout(data.get("provider"))
            elif path == "/api/assistant":
                provider = data.get("provider")
                if provider not in PANEL:
                    raise ValueError(_("Unknown provider."))
                res = agent_panel.start_assistant(data, self.server.origin, secret(PANEL[provider]))
            elif path == "/api/assistant/cancel":
                res = agent_panel.cancel_assistant(data.get("id"))
            elif path == "/api/plan":
                provider = data.get("provider")
                if provider not in PANEL:
                    raise ValueError(_("Unknown provider."))
                res = agent_panel.plan(
                    data, self.server.origin, secret(PANEL[provider])
                )
            else:
                return self.send_data(404, {"error": _("Operation not found.")})
            return self.send_data(200, res)
        except (Denied, PermissionError) as exc:
            self.send_data(403, {"error": str(exc)})
        except store.Conflict as exc:
            self.send_data(409, {"error": str(exc)})
        except (ValueError, TypeError, KeyError) as exc:
            self.send_data(400, {"error": str(exc)})
        except (BrokenPipeError, ConnectionResetError):
            return
        except Exception:
            import traceback

            traceback.print_exc()
            self.send_data(
                500, {"error": _("Server error. The details are in the terminal.")}
            )

    def task(self, data):
        """The owner's side of tasks: decisions on results, comments and the board's changes."""
        if data.get("action") == "review":
            return team.review_task(
                data["project_id"],
                data["task_id"],
                team.owner_name(),
                data["decision"],
                data.get("feedback", ""),
                data.get("expected_updated_at"),
            )
        if data.get("action") == "comment":
            return team.add_comment(data["project_id"], data["task_id"], team.owner_name(), data["comment"], "comment",
                                    reply_to=data.get("reply_to"))
        if data.get("action") == "edit_comment":
            return team.edit_comment(data["project_id"], data["task_id"], data["comment_id"], team.owner_name(),
                                     data["comment"])
        if data.get("action") == "delete_comment":
            return team.delete_comment(data["project_id"], data["task_id"], data["comment_id"], team.owner_name())
        if data.get("action") == "check":
            return team.check_item(data["project_id"], data["task_id"], team.owner_name(), data["item_id"],
                                   data.get("done"), owner=True)
        if data.get("action") == "board":
            return team.set_board(data["project_id"], team.owner_name(), data.get("wip"), data.get("wip_per_owner"))
        if data.get("action") == "restore":
            return team.restore_task(data["project_id"], data["task_id"], team.owner_name())
        # The owner's board: add, edit, move (to a column or a place in the order) and delete tasks.
        if data.get("action") == "create":
            values = {key: data[key] for key in team.TASK_EDIT_FIELDS if key in data and key not in ("label", "anchors")}
            task = team.add_task(data["project_id"], team.owner_name(), data.get("label"), data.get("anchors"),
                                 before=data.get("before"), **values)
            if task.get("pulls"):
                github_pulls.look(data["project_id"])
            return task
        if data.get("action") in ("accept_change", "reject_change"):
            task = team.decide_task_change(data["project_id"], data["task_id"], data["proposal_id"], team.owner_name(),
                                           data["action"] == "accept_change", data.get("note", ""))
            if data["action"] == "accept_change" and task.get("pulls"):
                github_pulls.look(data["project_id"])
            return task
        if data.get("action") == "edit":
            task = team.edit_task(data["project_id"], data["task_id"], team.owner_name(), data.get("values"),
                                  data.get("expected_updated_at"))
            if isinstance(data.get("values"), dict) and data["values"].get("pulls"):
                github_pulls.look(data["project_id"])  # a pinned pull request shows its state without a wait
            return task
        if data.get("action") == "move":
            return team.move_task(data["project_id"], data["task_id"], team.owner_name(), data.get("status"),
                                  data.get("before"), data.get("feedback", ""), data.get("expected_updated_at"))
        if data.get("action") == "delete":
            return team.delete_task(data["project_id"], data["task_id"], team.owner_name(),
                                    data.get("expected_updated_at"))
        raise ValueError(_("Unknown operation on a task."))

    def question(self, data):
        """The owner's answer to an agent's question, or a draft that adds the answer to the map as an assumption."""
        action = data.get("action")
        if action in ("answer", "dismiss"):
            return team.answer_question(
                data["project_id"], data["question_id"], team.owner_name(), action, data.get("text", "")
            )
        if action == "draft_rule":
            return team.draft_rule(data["project_id"], data["question_id"], team.owner_name(), data["text"])
        raise ValueError(_("Unknown operation on a question."))

    def hook_member(self):
        """The agent connection of the hook's token, or None: hooks work without one too."""
        auth = self.headers.get("Authorization", "")
        return team.authenticate(auth[7:]) if auth.startswith("Bearer ") else None

    def members(self, data):
        """People and agent connections. A new token appears once, in this response only."""
        action = data.get("action")
        if action == "owner":
            return {"member": team.set_owner(data["name"])}
        if action == "add":
            member, token = team.add_member(
                data["kind"], data["name"], data.get("guardian"), data.get("environment"), data.get("project_id")
            )
            return {"member": member, "token": token}
        if action == "token":
            member, token = team.issue_token(data["id"])
            if member["builtin"]:
                write_secret(member["id"], token)
            return {"member": member, "token": token}
        if action == "revoke":
            return {"member": team.revoke_member(data["id"])}
        if action == "restore":
            return {"member": team.restore_member(data["id"])}
        raise ValueError(_("Unknown operation on members."))

    def body(self, limit=4_000_000):
        if self.headers.get_content_type() != "application/json":
            raise ValueError(_("The Content-Type must be application/json."))
        size = int(self.headers.get("Content-Length", 0))
        if not 0 < size <= limit:
            raise ValueError(_("Invalid size of the data."))
        return json.loads(self.rfile.read(size))

    def rules(self, q):
        """Read-only rules for agent hooks and shells.

        ?project=ID[&ids=a,b][&since=N][&q=text][&full=1][&format=md[&limit=chars]]
        """
        ids = [x for x in q["ids"].split(",") if x] if q.get("ids") else None
        since = int(q["since"]) if q.get("since") else None
        data = store.project_rules(q["project"], ids, since, q.get("q") or None, q.get("full") == "1")
        headers = {
            "X-Tenetmap-Revision": str(data["revision"]),
            "X-Tenetmap-Count": str(data["count"] + len(data.get("removed", ()))),
        }
        if q.get("format") == "md":
            limit = int(q["limit"]) if q.get("limit") else None
            text = store.rules_markdown(data, self.server.origin, limit)
            return self.send_data(200, text.encode(), "text/markdown; charset=utf-8", headers)
        return self.send_data(200, data, headers=headers)

    def check(self, q):
        """Rules a planned change may touch, for agent hooks and shells.

        ?project=ID&text=planned change[&ids=a,b][&limit=N][&min_score=X][&min_terms=N][&format=md[&chars=N]]
        """
        ids = [x for x in q["ids"].split(",") if x] if q.get("ids") else None
        options = {}
        if q.get("limit"):
            options["limit"] = int(q["limit"])
        if q.get("min_score"):
            options["min_score"] = float(q["min_score"])
        if q.get("min_terms"):
            options["min_terms"] = int(q["min_terms"])
        data = store.check_change(q["project"], q.get("text", ""), ids, **options)
        headers = {
            "X-Tenetmap-Revision": str(data["revision"]),
            "X-Tenetmap-Count": str(len(data["rules"]) + len(data["element_assumptions"])),
        }
        if q.get("format") == "md":
            chars = int(q["chars"]) if q.get("chars") else None
            text = store.check_markdown(data, self.server.origin, chars)
            return self.send_data(200, text.encode(), "text/markdown; charset=utf-8", headers)
        return self.send_data(200, data, headers=headers)

    def state(self, q):
        data = store.ui_snapshot(q.get("project", "orders"), q.get("since"))
        if not data.get("unchanged"):
            data.update(members=team.members(), me=team.owner_name())
            if data.get("project"):
                data["pulls"] = github_pulls.summary(data["project"]["id"], data["project"]["tasks"])
        providers = ["Local demo"] + [
            name for name in ("Codex", "Claude") if shutil.which(name.lower())
        ]
        return self.send_data(
            200,
            {
                **data,
                "reviewer": not bool(self.headers.get("Authorization")),
                "providers": providers,
            },
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument("--host", default="127.0.0.1", choices=["127.0.0.1", "0.0.0.0"])
    args = parser.parse_args()
    init()
    github_pulls.start()
    origin = f"http://127.0.0.1:{args.port}"
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    server.origin = origin
    print(
        f"Tenetmap: {origin}\nMCP: {origin}/mcp",
        flush=True,
    )
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
