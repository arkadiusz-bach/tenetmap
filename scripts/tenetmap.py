#!/usr/bin/env python3
"""Tenetmap command line: connect a repository to a project map, check it, export and import projects.

  tenetmap connect --project ID   Adds the session hooks and the MCP server for Claude Code and Codex
                                  to this repository and creates their agent connections. Shows every
                                  change first and writes only after you agree.
  tenetmap doctor [--project ID]  Checks the server, the connections, the hooks and whether agents got
                                  the binding rules at the start of their sessions.
  tenetmap watch [--run claude]   Agent on duty: checks what waits for the repository's agent (requested
                                  changes, mentions, assigned tasks) every minute, also after a restart,
                                  and tells you or starts the agent for it.
  tenetmap export --project ID    Saves the project with its drafts and history to a JSON file.
  tenetmap import FILE [--as ID]  Adds a project from such a file, or a copy of it under another ID.

Standard library only, so it also runs straight from a running server:
  python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) connect --project ID

Tokens never go into the repository. Each connection's header file lives in
${XDG_CONFIG_HOME:-~/.config}/tenetmap/headers/ with mode 0600, and the clients read it with a
small command. The hooks only call the server, so the repository does not depend on where
Tenetmap is installed.
"""

import argparse
from datetime import datetime
import difflib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urlencode, urlsplit
from urllib.request import ProxyHandler, Request, build_opener

DEFAULT_SERVER = os.environ.get("TENETMAP_URL") or "http://127.0.0.1:8765"
CLIENTS = {
    "claude": dict(label="Claude", program="Claude Code"),
    "codex": dict(label="Codex", program="Codex"),
}
HOOK_PATH = "/api/hook/"  # in every hook command this tool writes
SERVER_NAME = "tenetmap"  # the MCP server's name in client configs
CONFIG_NAME = "tenetmap"  # ~/.config/tenetmap/headers/ holds the token files
TOML_MARK = "# Tenetmap: the MCP server of the project map (tenetmap connect)"
# The hook prints this when the map does not answer. It goes inside single quotes in a shell command.
UNAVAILABLE = (
    "The Tenetmap project map ({server}) is unavailable, so the binding rules of the project were not loaded. "
    "Before changing code, ask the human to start Tenetmap or to confirm that you may work without the map."
)
DESCRIPTION = ("Tenetmap: the binding rules of the project from the map at session start and their "
               "changes before each prompt.")
OPENER = build_opener(ProxyHandler({}))  # the server is local; never send its traffic through a proxy


class Failure(Exception):
    """A problem the user can fix; printed without a traceback."""


# --- language -------------------------------------------------------------------------------------
# Messages are English. In a Polish shell (LANGUAGE, LC_ALL, LC_MESSAGES or LANG starting with pl) they come
# from the Tenetmap catalog: locales/pl.json in a checkout, or /locales/pl.json on the server when this
# script runs from /tenetmap.py. Without a catalog the messages stay English.

LANGUAGE = "en"
CATALOG = {}
PLACEHOLDER = re.compile(r"\{(\w+)\}")


def shell_language():
    for name in ("LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"):
        value = os.environ.get(name)
        if value:
            return "pl" if value.lower().startswith("pl") else "en"
    return "en"


def load_catalog(language, server_url):
    CATALOG.clear()
    if language == "en":
        return
    try:
        path = Path(__file__).resolve().parents[1] / "locales" / f"{language}.json"
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError, IndexError):
        try:
            with OPENER.open(f"{server_url.rstrip('/')}/locales/{language}.json", timeout=3) as response:
                data = json.loads(response.read())
        except (OSError, ValueError):
            return
    if isinstance(data, dict):
        CATALOG.update(data)


def _(text, **params):
    translated = CATALOG.get(text)
    return PLACEHOLDER.sub(lambda match: str(params[match[1]]) if match[1] in params else match[0],
                           translated if isinstance(translated, str) else text)


def option(argv, name):
    """The value of an option in the raw arguments, before argparse runs."""
    for index, arg in enumerate(argv):
        if arg == name and index + 1 < len(argv):
            return argv[index + 1]
        if arg.startswith(name + "="):
            return arg[len(name) + 1:]
    return None


# --- server ---------------------------------------------------------------------------------------


class Server:
    def __init__(self, url):
        self.url = url.rstrip("/")
        parts = urlsplit(self.url)
        # The address goes into shell commands in the repository's hook files, so it stays plain.
        if parts.scheme not in ("http", "https") or not parts.netloc or not re.fullmatch(r"[A-Za-z0-9.:/_-]+", self.url):
            raise Failure(_("Invalid server address: {url}", url=url))
        self.origin = f"{parts.scheme}://{parts.netloc}"

    def request(self, path, body=None, headers=None, timeout=10):
        data = None if body is None else json.dumps(body).encode()
        request = Request(self.url + path, data, method="GET" if body is None else "POST")
        request.add_header("Accept-Language", LANGUAGE)  # server errors in the language of the messages
        if body is not None:
            request.add_header("Content-Type", "application/json")
        for key, value in (headers or {}).items():
            request.add_header(key, value)
        try:
            with OPENER.open(request, timeout=timeout) as response:
                raw = response.read()
                return response.status, (json.loads(raw) if raw and "json" in response.headers.get("Content-Type", "")
                                         else raw.decode("utf-8", "replace"))
        except HTTPError as error:
            raw = error.read()
            try:
                detail = json.loads(raw).get("error") or ""
            except ValueError:
                detail = raw.decode("utf-8", "replace")[:200]
            return error.code, {"error": detail}

    def get(self, path):
        status, data = self.request(path)
        if status != 200:
            raise Failure(_("The server answered {status} to {path}: {detail}", status=status, path=path,
                            detail=data.get("error") if isinstance(data, dict) else data))
        return data

    def post(self, path, body, timeout=10):
        # The local UI API accepts writes only with the page's own origin and without an Authorization header.
        status, data = self.request(path, body, {"Origin": self.origin}, timeout)
        if status != 200:
            raise Failure(_("The server refused {path} ({status}): {detail}", path=path, status=status,
                            detail=data.get("error") if isinstance(data, dict) else data))
        return data

    def alive(self):
        try:
            return self.request("/healthz", timeout=3)[0] == 200
        except (URLError, OSError):
            return False

    def connection(self, headers):
        """The agent connection these headers authenticate, or None. Does not mark it as in use."""
        status, data = self.request("/api/connection", headers={"Authorization": headers["Authorization"]})
        return data if status == 200 and isinstance(data, dict) else None


def project_rules(server, project):
    status, data = server.request(f"/api/rules?project={quote(project)}")
    if status != 200:
        raise Failure(_("The server {server} has no project {project}. The project ID is in the map's address "
                        "after ?project=.", server=server.url, project=project))
    return data


# --- files in the repository ----------------------------------------------------------------------


def repo_root(directory):
    try:
        out = subprocess.run(["git", "-C", str(directory), "rev-parse", "--show-toplevel"],
                             capture_output=True, text=True, timeout=10)
        if out.returncode == 0 and out.stdout.strip():
            return Path(out.stdout.strip())
    except OSError:
        pass
    return Path(directory).resolve()


def config_dir():
    return Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / CONFIG_NAME


def headers_file(project, client):
    return config_dir() / "headers" / f"{project}--{client}.json"


def header_line_file(project, client):
    """The same token as a curl header line, which the session hooks send so the server knows the agent."""
    return config_dir() / "headers" / f"{project}--{client}.header"


def helper_command(project, client):
    # Claude Code runs the helper in a shell, Codex may run it as a plain command: `sh -c` works in both,
    # and $HOME expands on each person's machine, so the repository files are the same for everyone.
    return ("sh -c 'cat \"${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/"
            f"{project}--{client}.json\"'")


def hook_command(server, project, client, event):
    url = f"{server.url}/api/hook/{event}?project={quote(project)}&client={client}"
    # The agent's token goes along when its header file exists on this machine, so the reply says what waits
    # for this agent. Without it the hook still works, as for anyone who cloned the repository.
    token = (f'h="${{XDG_CONFIG_HOME:-$HOME/.config}}/tenetmap/headers/{project}--{client}.header"; '
             'set --; [ -r "$h" ] && set -- -H "@$h"; ')
    curl = (f"{token}curl -fsS --noproxy '*' --max-time {10 if event == 'session-start' else 8} "
            f"-H 'Content-Type: application/json' -H 'Origin: {server.origin}' \"$@\" --data-binary @- '{url}' "
            "2>/dev/null")
    if event == "session-start":
        return f"{curl} || echo '{UNAVAILABLE.format(server=server.url)}'; exit 0"
    return f"{curl}; exit 0"  # between prompts stay quiet; a hook must never block the user's prompt


def hook_groups(server, project, client):
    start = {"type": "command", "command": hook_command(server, project, client, "session-start"), "timeout": 15}
    prompt = {"type": "command", "command": hook_command(server, project, client, "prompt"), "timeout": 10}
    # When the agent is about to stop and something came for it during its turn, it goes on with that.
    stop = {"type": "command", "command": hook_command(server, project, client, "stop"), "timeout": 10}
    if client == "codex":
        # Codex passes about 2500 tokens of hook context by default; the rules index needs more.
        start.update(statusMessage="Loading the binding rules of the project from Tenetmap",
                     additionalContextLimit=12000)
        prompt.update(additionalContextLimit=12000)
    return {"SessionStart": {"hooks": [start]}, "UserPromptSubmit": {"hooks": [prompt]}, "Stop": {"hooks": [stop]}}


def ours(hook):
    return isinstance(hook, dict) and HOOK_PATH in str(hook.get("command", ""))


def read_json(path):
    if not path.exists():
        return {}
    try:
        data = json.loads(path.read_text(encoding="utf-8") or "{}")
    except ValueError as error:
        raise Failure(_("{path} is not valid JSON ({error}). Fix it, then run the command again.", path=path,
                        error=error))
    if not isinstance(data, dict):
        raise Failure(_("{path} should hold a JSON object.", path=path))
    return data


def with_hooks(config, groups, path):
    """The config with our hooks in place of earlier ones; other hooks stay as they were."""
    config = json.loads(json.dumps(config))
    hooks = config.setdefault("hooks", {})
    if not isinstance(hooks, dict):
        raise Failure(_("The hooks field in {path} has an unexpected format, so it stays as it is.", path=path))
    for event, group in groups.items():
        kept = []
        for item in hooks.get(event) or []:
            inner = item.get("hooks") if isinstance(item, dict) else None
            if isinstance(inner, list):
                rest = [hook for hook in inner if not ours(hook)]
                if rest:
                    kept.append({**item, "hooks": rest})
                elif not inner:
                    kept.append(item)
            else:
                kept.append(item)
        hooks[event] = kept + [group]
    return config


def with_mcp_server(config, server, project):
    config = json.loads(json.dumps(config))
    servers = config.setdefault("mcpServers", {})
    if not isinstance(servers, dict):
        raise Failure(_("The mcpServers field in .mcp.json has an unexpected format, so it stays as it is."))
    servers[SERVER_NAME] = {"type": "http", "url": server.url + "/mcp",
                            "headersHelper": helper_command(project, "claude")}
    return config


def toml_string(value):
    return json.dumps(value, ensure_ascii=False)  # JSON string escapes are valid in TOML basic strings


def with_codex_server(text, server, project):
    """Our [mcp_servers.tenetmap] table in .codex/config.toml, in place of an earlier one."""
    section = re.compile(rf'^\s*\[\s*mcp_servers\.(?:{SERVER_NAME}|"{SERVER_NAME}")(?:\.[^\]]*)?\s*\]')
    header = re.compile(r"^\s*\[")
    kept, skipping = [], False
    for line in text.splitlines():
        if header.match(line):
            skipping = bool(section.match(line))
        if not skipping and line.strip() != TOML_MARK:
            kept.append(line)
    while kept and not kept[-1].strip():
        kept.pop()
    block = [
        TOML_MARK,
        f"[mcp_servers.{SERVER_NAME}]",
        f"url = {toml_string(server.url + '/mcp')}",
        f"http_headers_helper = {toml_string(helper_command(project, 'codex'))}",
    ]
    result = "\n".join(kept + ([""] if kept else []) + block) + "\n"
    try:
        import tomllib
    except ImportError:  # Python < 3.11: the table is simple enough to trust
        return result
    try:
        parsed = tomllib.loads(result)
    except tomllib.TOMLDecodeError as error:
        raise Failure(_(".codex/config.toml would not be valid TOML after the change ({error}), so it stays as "
                        "it is.", error=error))
    assert parsed["mcp_servers"][SERVER_NAME]["url"] == server.url + "/mcp"
    return result


def dumps(config):
    return json.dumps(config, indent=2, ensure_ascii=False) + "\n"


def planned_files(root, server, project, clients):
    """[(path, current text or None, new text)] for the files that change."""
    files = []

    def plan(path, new):
        old = path.read_text(encoding="utf-8") if path.exists() else None
        if old != new:
            files.append((path, old, new))

    if "claude" in clients:
        settings = root / ".claude" / "settings.json"
        plan(settings, dumps(with_hooks(read_json(settings), hook_groups(server, project, "claude"), settings)))
        mcp = root / ".mcp.json"
        plan(mcp, dumps(with_mcp_server(read_json(mcp), server, project)))
    if "codex" in clients:
        hooks = root / ".codex" / "hooks.json"
        current = read_json(hooks)
        if not current.get("description"):
            current["description"] = DESCRIPTION
        plan(hooks, dumps(with_hooks(current, hook_groups(server, project, "codex"), hooks)))
        config = root / ".codex" / "config.toml"
        plan(config, with_codex_server(config.read_text(encoding="utf-8") if config.exists() else "", server, project))
    return files


def write_private(path, text):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.chmod(path.parent, 0o700)
    temp = path.with_name(path.name + ".tmp")
    fd = os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        handle.write(text)
    os.replace(temp, path)


def write_file(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_name(path.name + ".tenetmap-tmp")
    temp.write_text(text, encoding="utf-8")
    os.replace(temp, path)


# --- connect --------------------------------------------------------------------------------------


def saved_headers(project, client):
    """The headers saved for the connection, or None."""
    try:
        data = json.loads(headers_file(project, client).read_text())
    except (OSError, ValueError):
        return None
    if isinstance(data, dict) and str(data.get("Authorization", "")).startswith("Bearer "):
        return data
    return None


def connection_plan(server, project, clients, root, members):
    """What to do on the server for each client: keep the saved token, create a connection or reissue a token."""
    steps = []
    for client in clients:
        label = CLIENTS[client]["label"]
        name = f"{label} · {root.name}"
        same = [m for m in members if m["kind"] == "agent" and m["name"].casefold() == name.casefold()]
        if same and same[0].get("project_id") not in (None, project):
            name = f"{name} · {project}"
            same = [m for m in members if m["kind"] == "agent" and m["name"].casefold() == name.casefold()]
        headers = saved_headers(project, client)
        current = headers and server.connection(headers)
        if current and current.get("project_id") in (None, project):
            steps.append(dict(client=client, action="keep", name=current["name"]))
        elif same and same[0].get("revoked"):
            raise Failure(_("The connection “{name}” is switched off in the Members view. Switch it on there or "
                            "give it another name, then run the command again.", name=same[0]["name"]))
        elif same:
            steps.append(dict(client=client, action="token", name=same[0]["name"], id=same[0]["id"]))
        else:
            steps.append(dict(client=client, action="add", name=name,
                              environment=_("{program} in {root}", program=CLIENTS[client]["program"],
                                            root=root)))
    return steps


def show_plan(steps, files, project, root):
    print(_("Connecting {root} to the project {project}.", root=root, project=project) + "\n")
    for step in steps:
        if step["action"] == "add":
            print("  + " + _("new agent connection “{name}” with its own token, only for the project {project}",
                             name=step["name"], project=project))
        elif step["action"] == "token":
            print("  ~ " + _("new token for the connection “{name}” (the previous token stops working)",
                             name=step["name"]))
        else:
            print("  = " + _("the connection “{name}” already has a working token", name=step["name"]))
    for step in steps:
        if step["action"] != "keep":
            print("    " + _("the token goes to {file} (readable only by you), not to the repository",
                             file=headers_file(project, step["client"])))
            break
    for path, old, new in files:
        relative = path.relative_to(root)
        heading = _("Changing {file}:", file=relative) if old is not None else _("Creating {file}:", file=relative)
        print("\n" + heading)
        diff = difflib.unified_diff((old or "").splitlines(keepends=True), new.splitlines(keepends=True),
                                    f"a/{relative}", f"b/{relative}")
        sys.stdout.writelines(diff)


def agree(question):
    if not sys.stdin.isatty():
        raise Failure(_("No terminal to confirm in. Run with --yes to save the changes without asking."))
    answer = input(f"\n{question} {_('[y/N]')} ").strip().lower()
    return answer in ("t", "tak", "y", "yes")


def connect(args):
    server = Server(args.server)
    if not server.alive():
        raise Failure(_("Tenetmap does not answer at {server}. Start it (docker compose up -d) or give its "
                        "address in --server.", server=server.url))
    root = repo_root(args.dir)
    clients = [c.strip() for c in args.clients.split(",") if c.strip()]
    unknown = [c for c in clients if c not in CLIENTS]
    if unknown or not clients:
        raise Failure(_("Unknown client: {clients}. Available: {available}.",
                        clients=", ".join(unknown) or _("(empty)"), available=", ".join(CLIENTS)))
    rules = project_rules(server, args.project)
    state = server.get(f"/api/state?project={quote(args.project)}")
    steps = connection_plan(server, args.project, clients, root, state.get("members", []))
    files = planned_files(root, server, args.project, clients)
    if not files and all(step["action"] == "keep" for step in steps):
        print(_("{root} is already connected to the project {project}. Check it with: tenetmap doctor", root=root,
                project=args.project))
        return 0
    show_plan(steps, files, args.project, root)
    if args.dry_run:
        print("\n" + _("--dry-run: nothing was saved."))
        return 0
    if not args.yes and not agree(_("Save these changes?")):
        print(_("Nothing was saved."))
        return 1
    # The person at the map looks after the new connections; until they give their name, nobody does.
    owner = next((m["name"] for m in state.get("members", []) if m.get("kind") == "human"
                  and m["name"] == state.get("me")), None)
    for step in steps:
        if step["action"] == "keep":
            token = (saved_headers(args.project, step["client"]) or {}).get("Authorization", "")
            if token and not header_line_file(args.project, step["client"]).exists():
                write_private(header_line_file(args.project, step["client"]), "Authorization: " + token + "\n")
            continue
        if step["action"] == "add":
            reply = server.post("/api/members", {"action": "add", "kind": "agent", "name": step["name"],
                                                 "guardian": owner, "environment": step["environment"],
                                                 "project_id": args.project})
        else:
            reply = server.post("/api/members", {"action": "token", "id": step["id"]})
        write_private(headers_file(args.project, step["client"]),
                      json.dumps({"Authorization": "Bearer " + reply["token"]}) + "\n")
        write_private(header_line_file(args.project, step["client"]), "Authorization: Bearer " + reply["token"] + "\n")
    for path, _old, new in files:
        write_file(path, new)
    print("\n" + _("Done. The project {project} is at revision {revision}. Next:", project=args.project,
                    revision=rules["revision"]))
    if "claude" in clients:
        print("  - " + _("Claude Code: run `claude` in the repository and approve the MCP server “tenetmap” from "
                         ".mcp.json."))
    if "codex" in clients:
        print("  - " + _("Codex: mark the repository as trusted and approve the new hooks in /hooks. Otherwise Codex "
                         "skips .codex/hooks.json and .codex/config.toml."))
    print("  - " + _("Check the connection after the first agent session: tenetmap doctor"))
    print(_("The repository files hold no tokens, so you can commit them to git."))
    return 0


# --- watch ----------------------------------------------------------------------------------------

def kind_name(kind):
    return {"changes": _("Changes requested"), "mention": _("Mention"), "assigned": _("Assigned to you")}.get(kind, kind)


def inbox_key(item):
    return f"{item['kind']}:{item['task_id']}:{item.get('comment_id') or ''}"


def describe_item(item):
    kind = kind_name(item["kind"])
    text = item.get("feedback") or item.get("comment") or ""
    text = " ".join(str(text).split())
    return f"{kind}: {item['task_id']} „{item.get('label') or ''}”" + (f" — {text[:160]}" if text else "")


def agent_commands(program, prompt, item, extra):
    """The commands to try in order: resume the session that worked on a task with requested changes, then a new one."""
    session = (item or {}).get("session") or {}
    tries = []
    if session.get("client") == program and session.get("id"):
        tries.append(["claude", "-p", "--resume", session["id"], *extra, prompt] if program == "claude"
                     else ["codex", "exec", *extra, "resume", session["id"], prompt])
    tries.append(["claude", "-p", *extra, prompt] if program == "claude" else ["codex", "exec", *extra, prompt])
    return tries


def run_agent(program, project, items, instructions, root, extra):
    lines = "\n".join("- " + describe_item(item) for item in items)
    prompt = f"{instructions}\n\nProject: {project}. New since the last check:\n{lines}\nStart with get_inbox."
    changes = next((item for item in items if item["kind"] == "changes"), None)
    for command in agent_commands(program, prompt, changes, extra):
        print("  " + _("starting: {command}", command=" ".join(command[:-1]) + " <prompt>"), flush=True)
        try:
            code = subprocess.run(command, cwd=root).returncode
        except FileNotFoundError:
            raise Failure(_("{program} is not installed or not on PATH.", program=program))
        if code == 0:
            return
        print("  " + _("{program} ended with code {code}.", program=program, code=code), flush=True)


def watch(args):
    server = Server(args.server)
    root = repo_root(args.dir)
    project = args.project or configured_project(root)
    if not project:
        raise Failure(_("This repository is not connected. Run: tenetmap connect --project ID"))
    clients = [args.client] if args.client else [c for c in CLIENTS if saved_headers(project, c)]
    headers = saved_headers(project, clients[0]) if clients else None
    if not headers:
        raise Failure(_("No agent connection is saved on this machine for {project}. Run: tenetmap connect "
                        "--project {project}", project=project))
    extra = [arg for arg in args.extra if arg != "--"]
    print(_("Watching what waits for the agent of {project} at {server} every {seconds} s. Ctrl+C stops.",
            project=project, server=server.url, seconds=args.interval), flush=True)
    seen = {}
    while True:
        try:
            status, data = server.request(f"/api/hook/inbox?project={quote(project)}",
                                          headers={"Authorization": headers["Authorization"]})
        except (URLError, OSError) as error:
            status, data = 0, {"error": str(error)}
        if status in (401, 403):
            raise Failure(_("The server refused the agent token: {detail}", detail=data.get("error")))
        if status == 200:
            items = data["items"]
            new = [item for item in items if seen.get(inbox_key(item)) != item["time"]]
            seen = {inbox_key(item): item["time"] for item in items}
            if new:
                stamp = datetime.now().strftime("%H:%M")
                print(f"[{stamp}] " + _("Waiting for {name}:", name=data["member"]), flush=True)
                for item in new:
                    print("  - " + describe_item(item), flush=True)
                if args.run:
                    run_agent(args.run, project, new, data["instructions"], root, extra)
        else:
            print(_("The map does not answer ({detail}); trying again.", detail=data.get("error") if isinstance(
                data, dict) else data), flush=True)
        if args.once:
            return 0
        time.sleep(args.interval)


# --- export and import ----------------------------------------------------------------------------


def describe(info):
    pending = _(" (waiting for review: {count})", count=info["pending"]) if info["pending"] else ""
    return _("project “{name}” ({id}), revision {revision}: nodes {nodes}, arrows {edges}, tasks {tasks}, "
             "drafts {drafts}{pending}, history entries {history}, task results {results}",
             **dict(info, id=info["project_id"], pending=pending))


def export(args):
    server = Server(args.server)
    status, document = server.request(f"/api/project/export?project={quote(args.project)}", timeout=120)
    if status != 200:
        detail = document.get("error") if isinstance(document, dict) else document
        raise Failure(_("The server answered {status}: {detail}", status=status, detail=detail))
    project = document["project"]
    text = json.dumps(document, ensure_ascii=False, indent=1) + "\n"
    if args.output == "-":
        sys.stdout.write(text)
        return 0
    path = Path(args.output or f"{project['id']}-r{project['revision']}.json")
    if path.exists() and not args.force:
        raise Failure(_("The file {path} already exists. Give another file in --output or add --force.",
                        path=path))
    write_file(path, text)
    info = dict(project_id=project["id"], name=project["name"], revision=project["revision"],
                nodes=len(project["nodes"]), edges=len(project["edges"]), tasks=len(project.get("tasks", [])),
                history=len(project.get("history", [])), drafts=len(document["drafts"]),
                pending=sum(draft["status"] == "pending" for draft in document["drafts"]),
                results=len(document["results"]))
    print(_("Saved {path}: {summary}.", path=path, summary=describe(info)))
    print(_("The file holds no tokens or agent connections. Restore it with tenetmap import."))
    return 0


def import_file(args):
    server = Server(args.server)
    try:
        document = json.loads(Path(args.file).read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise Failure(_("Cannot read the file {file}: {error}", file=args.file, error=error))
    query = {"as": args.as_id, "name": args.name, "dry_run": "1" if args.dry_run else None}
    path = "/api/project/import"
    if any(query.values()):
        path += "?" + urlencode({key: value for key, value in query.items() if value})
    info = server.post(path, document, timeout=300)
    if args.dry_run:
        print(_("The file is valid. The import would add {summary}. Nothing was saved.", summary=describe(info)))
        return 0
    print(_("Imported {summary}.", summary=describe(info)))
    if info["new_draft_ids"]:
        print(_("This is a copy under a new ID, so its drafts got new IDs, and the history and questions point to "
                "them."))
    print(_("Map: {url}", url=f"{server.url}/?project={quote(info['project_id'])}"))
    return 0


# --- doctor ---------------------------------------------------------------------------------------


def configured_project(root):
    for path in (root / ".claude" / "settings.json", root / ".codex" / "hooks.json"):
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        match = re.search(r"/api/hook/session-start\?project=([A-Za-z0-9_.:%-]+)", text)
        if match:
            return match.group(1).replace("%3A", ":")
    return None


def when(stamp):
    try:
        moment = datetime.fromisoformat(stamp).astimezone()
    except (TypeError, ValueError):
        return "?"
    return moment.strftime("%Y-%m-%d %H:%M")


class Report:
    def __init__(self):
        self.problems = 0

    def ok(self, text):
        print(f"  ✓ {text}")

    def bad(self, text, fix=None):
        self.problems += 1
        print(f"  ✗ {text}")
        if fix:
            print(f"    → {fix}")

    def note(self, text):
        print(f"  · {text}")


def hooks_state(path, project, server):
    """(our hooks for this project and server present, any Tenetmap hooks present)"""
    try:
        config = read_json(path)
    except Failure:
        return False, False
    commands = [str(h.get("command", "")) for groups in (config.get("hooks") or {}).values() if isinstance(groups, list)
                for item in groups if isinstance(item, dict) for h in item.get("hooks") or [] if isinstance(h, dict)]
    wanted = [f"{server.url}/api/hook/{event}?project={quote(project)}" for event in ("session-start", "prompt")]
    present = all(any(url in command for command in commands) for url in wanted)
    return present, any(ours({"command": c}) for c in commands)


def mcp_server(root, client):
    """The MCP server entry named SERVER_NAME in the repository's config of this client, or None."""
    if client == "claude":
        try:
            servers = read_json(root / ".mcp.json").get("mcpServers")
        except Failure:
            return None
        entry = servers.get(SERVER_NAME) if isinstance(servers, dict) else None
        return entry if isinstance(entry, dict) else None
    path = root / ".codex" / "config.toml"
    try:
        import tomllib
        entry = tomllib.loads(path.read_text(encoding="utf-8")).get("mcp_servers", {}).get(SERVER_NAME)
    except (OSError, ValueError, ImportError):
        return None
    return entry if isinstance(entry, dict) else None


def doctor(args):
    server = Server(args.server)
    root = repo_root(args.dir)
    report = Report()
    project = args.project or configured_project(root)
    print(f"Tenetmap: {server.url}")
    if not server.alive():
        report.bad(_("the server does not answer"), _("start Tenetmap: docker compose up -d in its directory"))
        return 1
    report.ok(_("the server works"))
    if not project:
        report.bad(_("{root} has no Tenetmap hooks, so the project is unknown", root=root),
                   _("connect the repository: tenetmap connect --project ID, or give --project"))
        return 1
    try:
        rules = project_rules(server, project)
    except Failure as error:
        report.bad(str(error))
        return 1
    revision = rules["revision"]
    report.ok(_("project {project}: revision {revision}, binding rules: {count}", project=project,
                revision=revision, count=rules["count"]))
    sessions = server.get(f"/api/hook/status?project={quote(project)}")["sessions"]
    connect = f"tenetmap connect --project {project}"
    print("\n" + _("Repository: {root}", root=root))
    checked = 0
    for client, info in CLIENTS.items():
        print(f"\n{info['program']}")
        hooks_path = root / (".claude/settings.json" if client == "claude" else ".codex/hooks.json")
        where = ".mcp.json" if client == "claude" else ".codex/config.toml"
        present, any_ours = hooks_state(hooks_path, project, server)
        entry = mcp_server(root, client)
        headers = saved_headers(project, client)
        if not (any_ours or entry or headers):
            report.note(_("not connected; to connect: {command} --clients {client}", command=connect,
                          client=client))
            continue
        checked += 1
        relative = hooks_path.relative_to(root)
        if present:
            report.ok(_("the hooks in {file} ask the server for the rules of the project {project}", file=relative,
                        project=project))
        elif any_ours:
            report.bad(_("the hooks in {file} are for another project or server address", file=relative), connect)
        else:
            report.bad(_("no Tenetmap hooks in {file}", file=relative), connect)
        helper = entry and entry.get("headersHelper" if client == "claude" else "http_headers_helper")
        if not entry or entry.get("url") != server.url + "/mcp":
            report.bad(_("no MCP server “{name}” with the address {url} in {file}", name=SERVER_NAME,
                         url=server.url + "/mcp", file=where), connect)
        elif helper != helper_command(project, client):
            report.bad(_("the MCP server “{name}” in {file} does not take the token from this project's file",
                         name=SERVER_NAME, file=where), connect)
        else:
            report.ok(_("the MCP server “{name}” in {file}", name=SERVER_NAME, file=where))
        member = headers and server.connection(headers)
        latest = next((s for s in sessions if s["client"] == client), None)
        if not headers:
            report.bad(_("no token file {file}", file=headers_file(project, client)), connect)
        elif not member:
            report.bad(_("the server does not accept the token: the connection was switched off or got a new token"),
                       _("{command} issues a new token", command=connect))
        elif member.get("project_id") not in (None, project):
            report.bad(_("the token belongs to the connection “{name}” of the project {project}", name=member["name"],
                         project=member["project_id"]), connect)
        else:
            report.ok(_("the token belongs to the connection “{name}”", name=member["name"]))
            if member.get("last_seen"):
                report.ok(_("the agent's last MCP call: {time}", time=when(member["last_seen"])))
            elif latest:
                fix = (_("run `claude` in the repository without -p, accept trust in the folder and approve the "
                         "server “tenetmap” (the /mcp command); without trust Claude Code does not run headersHelper")
                       if client == "claude"
                       else _("mark the repository as trusted in Codex, otherwise it skips .codex/config.toml"))
                report.bad(_("{program} worked in the repository but did not connect to the map's MCP",
                             program=info["program"]), fix)
            else:
                report.note(_("{program} has not connected to the map's MCP yet", program=info["program"]))
        if latest:
            text = _("the session from {time} got the rules index (revision {revision})",
                     time=when(latest["started_at"]), revision=latest["revision"])
            if latest["seen_at"] != latest["started_at"]:
                text += _(", last checked for changes {time}", time=when(latest["seen_at"]))
            report.ok(text)
            if latest["revision"] < revision:
                report.note(_("the map is at revision {revision} now; the agent gets the rule changes with its next "
                              "prompt", revision=revision))
        else:
            fix = (_("run `claude` in the repository") if client == "claude"
                   else _("mark the repository as trusted and approve the hooks in /hooks, then run `codex`"))
            report.bad(_("no session has fetched the rules index yet"), fix)
    if not checked:
        print()
        report.bad(_("{root} is not connected to the project {project}", root=root, project=project), connect)
    print()
    if report.problems:
        print(_("Problems to fix: {count}.", count=report.problems))
        return 1
    print(_("Everything works."))
    return 0


def main(argv=None):
    global LANGUAGE
    argv = sys.argv[1:] if argv is None else list(argv)
    LANGUAGE = shell_language()
    load_catalog(LANGUAGE, option(argv, "--server") or DEFAULT_SERVER)
    project_help = _("the project's ID on the map (map address: ?project=ID)")
    server_help = _("the Tenetmap address (default: %(default)s)")
    parser = argparse.ArgumentParser(prog="tenetmap", description=__doc__.splitlines()[0])
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("connect", "doctor"):
        sub = commands.add_parser(name, help=_("connect a repository to a project") if name == "connect"
                                  else _("check the connection of a repository"))
        sub.add_argument("--project", required=name == "connect", help=project_help)
        sub.add_argument("--server", default=DEFAULT_SERVER, help=server_help)
        sub.add_argument("--dir", default=".", help=_("the repository directory (default: the current one)"))
        if name == "connect":
            sub.add_argument("--clients", default="claude,codex", help=_("claude, codex or both (the default)"))
            sub.add_argument("--yes", action="store_true", help=_("save without asking"))
            sub.add_argument("--dry-run", action="store_true", help=_("show the changes and save nothing"))
    sub = commands.add_parser("watch", help=_("check what waits for the repository's agent and start it for it"))
    sub.add_argument("--project", help=project_help)
    sub.add_argument("--server", default=DEFAULT_SERVER, help=server_help)
    sub.add_argument("--dir", default=".", help=_("the repository directory (default: the current one)"))
    sub.add_argument("--client", choices=list(CLIENTS), help=_("whose connection to watch (default: the saved one)"))
    sub.add_argument("--run", choices=list(CLIENTS), help=_("start this agent in the repository when work waits"))
    sub.add_argument("--interval", type=int, default=60, help=_("seconds between checks (default: %(default)s)"))
    sub.add_argument("--once", action="store_true", help=_("check once and stop"))
    sub.add_argument("extra", nargs=argparse.REMAINDER, help=_("after --: more options for the agent, e.g. "
                                                                 "--permission-mode acceptEdits"))
    sub = commands.add_parser("export", help=_("save a project with its drafts and history to a JSON file"))
    sub.add_argument("--project", required=True, help=project_help)
    sub.add_argument("--server", default=DEFAULT_SERVER, help=server_help)
    sub.add_argument("--output", "-o", help=_("the output file (default: ID-rREVISION.json; '-' prints it)"))
    sub.add_argument("--force", action="store_true", help=_("overwrite an existing file"))
    sub = commands.add_parser("import", help=_("add a project from a file saved by tenetmap export"))
    sub.add_argument("file", help=_("a JSON file from tenetmap export"))
    sub.add_argument("--as", dest="as_id", metavar="ID", help=_("import a copy under another project ID"))
    sub.add_argument("--name", help=_("a new name for the imported project"))
    sub.add_argument("--server", default=DEFAULT_SERVER, help=server_help)
    sub.add_argument("--dry-run", action="store_true", help=_("check the file and save nothing"))
    args = parser.parse_args(argv)
    run = {"connect": connect, "doctor": doctor, "watch": watch, "export": export, "import": import_file}[args.command]
    try:
        return run(args)
    except Failure as error:
        print(f"tenetmap {args.command}: {error}", file=sys.stderr)
        return 2
    except KeyboardInterrupt:
        return 130
    except (URLError, OSError) as error:
        print(_("tenetmap {command}: the connection to {server} failed: {error}", command=args.command,
                server=args.server, error=error), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
