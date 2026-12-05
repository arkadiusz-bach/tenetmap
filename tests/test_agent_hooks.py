"""Session hooks served by Tenetmap, `tenetmap connect` and `tenetmap doctor`, against a real server."""

import contextlib
import io
import json
import os
from pathlib import Path
import shlex
import shutil
import socket
import stat
import subprocess
import sys
import tempfile
import threading
import tomllib
import unittest
from http.server import ThreadingHTTPServer
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import ProxyHandler, Request, build_opener

import agent_hooks
import server
import store
import team

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "scripts"))
import tenetmap as cli  # noqa: E402

OPENER = build_opener(ProxyHandler({}))
MATCHING = "Ask for the confirmed email only after the first order"


def node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"x": 0, "y": 0, "label": label, **values}}


def closed_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return f"http://127.0.0.1:{probe.getsockname()[1]}"


def generation():
    with store._transaction() as db:
        return db.execute("SELECT value FROM generation WHERE id=1").fetchone()[0]


class ServerCase(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        # tenetmap speaks the shell's language; the tests read its English messages.
        env = patch.dict(os.environ, {"MAP_DB": str(self.root / "map.sqlite3"), "no_proxy": "127.0.0.1",
                                      "XDG_CONFIG_HOME": str(self.root / "config"),
                                      "LANGUAGE": "", "LC_ALL": "", "LC_MESSAGES": "", "LANG": "C.UTF-8"})
        env.start()
        self.addCleanup(env.stop)
        settings = patch.object(server, "STATE", self.root / "state")
        settings.start()
        self.addCleanup(settings.stop)
        server.init()

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(self.httpd.server_close)
        self.url = f"http://127.0.0.1:{self.httpd.server_port}"
        self.httpd.origin = self.url
        thread = threading.Thread(target=self.httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)

    def accept(self, *operations):
        revision = store.map_data("orders")["revision"]
        draft = store.propose("orders", revision, list(operations), "Codex", "Assumptions")
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        return store.map_data("orders")["revision"]

    def rules(self):
        return self.accept(
            node("hub", "Assumptions", type="group"),
            node("r-email", "An order needs a confirmed email", type="assumption", parent="hub",
                 description="The shop asks for the email at the first order."),
            node("r-guest", "Guests can order without an account", type="assumption", parent="hub"),
        )

    def request(self, path, body=None, headers=None):
        """(status, text) of a request to the test server."""
        data = None if body is None else json.dumps(body).encode()
        request = Request(self.url + path, data, method="GET" if body is None else "POST")
        for key, value in (headers or {}).items():
            request.add_header(key, value)
        try:
            with OPENER.open(request, timeout=10) as response:
                return response.status, response.read().decode()
        except HTTPError as error:
            return error.code, error.read().decode()

    def hook(self, event, session="s1", prompt=None, client="claude", project="orders", headers=None):
        payload = {"session_id": session, "hook_event_name": event}
        if prompt is not None:
            payload["prompt"] = prompt
        sent = {"Content-Type": "application/json", "Origin": self.url} if headers is None else headers
        status, text = self.request(f"/api/hook/{event}?project={project}&client={client}", payload, sent)
        self.assertEqual(status, 200, text)
        return text

    def mcp_ping(self, headers):
        status, text = self.request("/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"},
                                    {**headers, "Content-Type": "application/json",
                                     "Accept": "application/json, text/event-stream"})
        self.assertEqual(status, 200, text)


class HookEndpointTest(ServerCase):
    def test_session_gets_the_index_then_rule_changes_once_and_rules_matching_its_prompt(self):
        revision = self.rules()
        briefing = self.hook("session-start")
        self.assertIn(f"revision {revision}", briefing)
        self.assertIn("An order needs a confirmed email", briefing)
        self.assertEqual(self.hook("prompt", prompt="Refactor the HttpClient"), "")

        self.accept({"op": "update", "kind": "node", "id": "r-email", "values": {"x": 400, "y": 120}})
        self.assertEqual(self.hook("prompt"), "", "layout is not a rule change")

        self.accept({"op": "update", "kind": "node", "id": "r-guest",
                     "values": {"description": "Without an account, the customer sees no history."}})
        warning = self.hook("prompt", prompt="Refactor the HttpClient")
        self.assertTrue(warning.startswith("WARNING"), warning)
        self.assertIn("Without an account, the customer sees no history.", warning)
        self.assertEqual(self.hook("prompt"), "", "a change is reported once")

        hint = self.hook("prompt", prompt=MATCHING)
        self.assertIn("`r-email` **An order needs a confirmed email**", hint)
        self.assertNotIn("r-guest", hint)

        local = {"Content-Type": "application/json", "Origin": self.url}
        status, text = self.request("/api/hook/prompt?project=orders&client=claude&relevant=0",
                                    {"session_id": "s1", "prompt": MATCHING}, local)
        self.assertEqual((status, text), (200, ""), "relevant=0 turns the hints off")
        self.assertEqual(self.request("/api/hook/prompt?project=orders&client=claude&relevant=99",
                                      {"session_id": "s1", "prompt": MATCHING}, local)[0], 400)

    def test_session_without_the_index_gets_it_with_its_first_prompt(self):
        revision = self.rules()
        late = self.hook("prompt", session="late", client="codex", prompt="Refactor the HttpClient")
        self.assertTrue(late.startswith(agent_hooks.LATE), late)
        self.assertIn(f"revision {revision}", late)
        self.assertIn("Guests can order without an account", late)
        self.assertEqual(self.hook("prompt", session="late", client="codex"), "")
        status, text = self.request("/api/hook/status?project=orders")
        self.assertEqual(status, 200)
        [session] = json.loads(text)["sessions"]
        self.assertEqual((session["client"], session["session_id"], session["revision"]), ("codex", "late", revision))

    def test_hook_bookkeeping_does_not_wake_the_browser(self):
        self.rules()
        before = generation()
        self.hook("session-start")
        self.hook("prompt", prompt=MATCHING)
        self.hook("prompt", session="other")
        self.assertEqual(generation(), before)

    def test_hooks_answer_only_the_local_machine_and_name_bad_input(self):
        url = "/api/hook/session-start?project=orders&client=claude"
        body = {"session_id": "s1"}
        self.assertEqual(self.request(url, body, {"Content-Type": "application/json"})[0], 403)
        self.assertEqual(self.request(url, body, {"Content-Type": "application/json", "Origin": self.url,
                                                  "Authorization": "Bearer x"})[0], 403)
        self.assertEqual(self.request(url, body, {"Content-Type": "application/json",
                                                  "Origin": "http://evil.example"})[0], 403)
        local = {"Content-Type": "application/json", "Origin": self.url}
        status, text = self.request("/api/hook/session-start?project=nope&client=claude", body, local)
        self.assertEqual(status, 400)
        self.assertIn("nope", text)
        self.assertEqual(self.request("/api/hook/prompt?project=orders&client=a%20b", body, local)[0], 400)
        self.assertEqual(self.request("/api/hook/status?project=nope")[0], 400)

    def test_status_lists_sessions_newest_first_and_forgets_month_old_ones(self):
        with store._transaction() as db:
            db.execute("""INSERT INTO hook_sessions VALUES('orders','ancient','claude',1,
                          '2020-01-01T00:00:00.000+00:00','2020-01-01T00:00:00.000+00:00')""")
        self.hook("session-start", session="a", client="claude")
        self.hook("session-start", session="b", client="codex")
        self.hook("session-start", session="x", project="orders")
        self.hook("prompt", session="a")
        sessions = json.loads(self.request("/api/hook/status?project=orders")[1])["sessions"]
        self.assertEqual([s["session_id"] for s in sessions], ["a", "x", "b"])
        self.assertLess(sessions[0]["started_at"], sessions[0]["seen_at"])

    def test_token_check_does_not_mark_the_connection_as_used(self):
        member, token = team.add_member("agent", "Claude · shop", project_id="orders")
        bearer = {"Authorization": "Bearer " + token}
        for _ in range(2):
            status, text = self.request("/api/connection", headers=bearer)
            self.assertEqual(status, 200, text)
            self.assertEqual(json.loads(text), {"id": member["id"], "name": "Claude · shop", "project_id": "orders",
                                                "last_seen": None})
        self.assertEqual(self.request("/api/connection", headers={"Authorization": "Bearer nope"})[0], 401)
        self.assertEqual(self.request("/api/connection")[0], 401)
        self.mcp_ping(bearer)
        self.assertIsNotNone(json.loads(self.request("/api/connection", headers=bearer)[1])["last_seen"])

    def test_server_hands_out_the_command_line_tool(self):
        status, text = self.request("/tenetmap.py")
        self.assertEqual(status, 200)
        self.assertEqual(text, (Path(cli.__file__)).read_text(encoding="utf-8"))

    def test_rules_and_check_answer_shells_with_the_revision_in_headers(self):
        revision = self.rules()
        rules = store.project_rules("orders")
        check = store.check_change("orders", MATCHING)
        for path, count in (("/api/rules?project=orders&format=md", rules["count"]),
                            (f"/api/check?project=orders&format=md&text={quote(MATCHING)}",
                             len(check["rules"]) + len(check["element_assumptions"]))):
            with OPENER.open(self.url + path, timeout=10) as response:
                self.assertEqual(response.headers["X-Tenetmap-Revision"], str(revision))
                self.assertEqual(response.headers["X-Tenetmap-Count"], str(count))
                self.assertIn("An order needs a confirmed email", response.read().decode())


@unittest.skipUnless(shutil.which("curl") and shutil.which("sh"), "needs curl and sh")
class HookCommandTest(ServerCase):
    """The one-line commands `tenetmap connect` writes into a repository, run the way agents run them."""

    def run_hook(self, url, client, event, session="c1", prompt=None):
        command = cli.hook_command(cli.Server(url), "orders", client, event)
        payload = {"session_id": session, **({"prompt": prompt} if prompt else {})}
        result = subprocess.run(["sh", "-c", command], input=json.dumps(payload), capture_output=True, text=True,
                                timeout=30)
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout

    def test_commands_bring_the_rules_and_stay_quiet_when_the_map_is_down(self):
        revision = self.rules()
        self.assertIn(f"revision {revision}", self.run_hook(self.url, "claude", "session-start"))
        self.assertIn("`r-email`", self.run_hook(self.url, "claude", "prompt", prompt=MATCHING))
        self.assertEqual(self.run_hook(self.url, "claude", "prompt"), "")
        self.assertIn("Guests can order without an account", self.run_hook(self.url, "codex", "prompt", session="c2"))

        down = closed_port()
        self.assertIn("is unavailable", self.run_hook(down, "codex", "session-start"))
        self.assertEqual(self.run_hook(down, "codex", "prompt", prompt=MATCHING), "")


class CliCase(ServerCase):
    def setUp(self):
        super().setUp()
        self.repo = self.root / "shop"
        self.repo.mkdir()
        if shutil.which("git"):  # the image has no git; tenetmap then takes the directory as the repository
            subprocess.run(["git", "init", "-q", str(self.repo)], check=True)
        team.set_owner("Alex")

    def command(self, *args, server=None):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cli.main([*args, "--server", server or self.url, "--dir", str(self.repo)])
        return code, out.getvalue(), err.getvalue()

    def connect(self, *args):
        code, out, err = self.command("connect", "--project", "orders", "--yes", *args)
        self.assertEqual(code, 0, out + err)
        return out

    def agents(self):
        return {m["name"]: m for m in team.members() if m["kind"] == "agent" and not m["builtin"]}

    def saved(self, client):
        return json.loads(cli.headers_file("orders", client).read_text())

    def repo_files(self):
        return {path: path.read_text() for path in self.repo.rglob("*") if path.is_file() and ".git" not in path.parts}


class ConnectTest(CliCase):
    def test_dry_run_shows_the_changes_and_writes_nothing(self):
        code, out, _ = self.command("connect", "--project", "orders", "--dry-run")
        self.assertEqual(code, 0)
        self.assertIn("+ new agent connection “Claude · shop”", out)
        self.assertIn("Creating .claude/settings.json", out)
        self.assertIn("+++ b/.codex/config.toml", out)
        self.assertIn("nothing was saved", out)
        self.assertEqual(self.repo_files(), {})
        self.assertEqual(self.agents(), {})
        self.assertFalse(cli.config_dir().exists())

    def test_without_a_terminal_it_asks_for_yes(self):
        with patch.object(sys, "stdin", io.StringIO("t\n")):
            code, _, err = self.command("connect", "--project", "orders")
        self.assertEqual(code, 2)
        self.assertIn("--yes", err)
        self.assertEqual(self.repo_files(), {})

    def test_connect_writes_hooks_and_mcp_servers_and_keeps_tokens_out_of_the_repository(self):
        out = self.connect()
        self.assertIn("Done.", out)
        claude = json.loads((self.repo / ".claude/settings.json").read_text())
        start = claude["hooks"]["SessionStart"][0]["hooks"][0]
        self.assertIn(f"'{self.url}/api/hook/session-start?project=orders&client=claude'", start["command"])
        self.assertEqual(start["timeout"], 15)
        self.assertIn("/api/hook/prompt?project=orders&client=claude",
                      claude["hooks"]["UserPromptSubmit"][0]["hooks"][0]["command"])
        codex = json.loads((self.repo / ".codex/hooks.json").read_text())
        codex_start = codex["hooks"]["SessionStart"][0]["hooks"][0]
        self.assertIn("client=codex", codex_start["command"])
        self.assertEqual((codex_start["additionalContextLimit"], bool(codex_start["statusMessage"])), (12000, True))
        mcp = json.loads((self.repo / ".mcp.json").read_text())["mcpServers"]["tenetmap"]
        self.assertEqual(mcp, {"type": "http", "url": self.url + "/mcp",
                               "headersHelper": cli.helper_command("orders", "claude")})
        toml = tomllib.loads((self.repo / ".codex/config.toml").read_text())["mcp_servers"]["tenetmap"]
        self.assertEqual(toml, {"url": self.url + "/mcp", "http_headers_helper": cli.helper_command("orders", "codex")})

        agents = self.agents()
        self.assertEqual(sorted(agents), ["Claude · shop", "Codex · shop"])
        for name, client in (("Claude · shop", "claude"), ("Codex · shop", "codex")):
            self.assertEqual((agents[name]["project_id"], agents[name]["guardian"]), ("orders", "Alex"))
            self.assertIn(str(self.repo), agents[name]["environment"])
            path = cli.headers_file("orders", client)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            self.assertEqual(stat.S_IMODE(path.parent.stat().st_mode), 0o700)
            token = self.saved(client)["Authorization"][7:]
            self.assertEqual(team.connection(token)["name"], name)
            for text in self.repo_files().values():
                self.assertNotIn(token, text)

        # Claude Code runs the helper through a shell; Codex may split it into words. Both get the headers.
        helper = cli.helper_command("orders", "claude")
        for argv in (["sh", "-c", helper], shlex.split(helper)):
            result = subprocess.run(argv, capture_output=True, text=True, timeout=10)
            self.assertEqual(json.loads(result.stdout), self.saved("claude"), result.stderr)

        before = self.repo_files()
        code, again, _ = self.command("connect", "--project", "orders", "--yes")
        self.assertEqual(code, 0)
        self.assertIn("already connected", again)
        self.assertEqual(self.repo_files(), before)
        self.assertEqual(sorted(self.agents()), ["Claude · shop", "Codex · shop"])

    def test_connect_keeps_other_settings_and_replaces_its_earlier_entries(self):
        earlier = "curl -fsS 'http://127.0.0.1:9/api/hook/session-start?project=orders'; exit 0"
        (self.repo / ".claude").mkdir()
        (self.repo / ".claude/settings.json").write_text(json.dumps({
            "permissions": {"allow": ["Bash(ls)"]},
            "hooks": {
                "SessionStart": [{"hooks": [{"type": "command", "command": "echo own"},
                                            {"type": "command", "command": earlier}]}],
                "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo before"}]}],
            },
        }))
        (self.repo / ".mcp.json").write_text(json.dumps({"mcpServers": {"other": {"type": "http", "url": "http://x/mcp"},
                                                                         "tenetmap": {"type": "http", "url": "http://old/mcp"}}}))
        (self.repo / ".codex").mkdir()
        (self.repo / ".codex/config.toml").write_text(
            'model = "gpt-5.5"\n\n[mcp_servers.tenetmap]\nurl = "http://old/mcp"\n\n[mcp_servers.tenetmap.env]\nA = "1"\n\n'
            '[mcp_servers.other]\ncommand = "other-server"\n')
        self.connect()

        claude = json.loads((self.repo / ".claude/settings.json").read_text())
        self.assertEqual(claude["permissions"], {"allow": ["Bash(ls)"]})
        start = [hook["command"] for group in claude["hooks"]["SessionStart"] for hook in group["hooks"]]
        self.assertEqual(start[0], "echo own")
        self.assertEqual(len(start), 2)
        self.assertIn(self.url + "/api/hook/session-start", start[1])
        self.assertEqual(claude["hooks"]["PreToolUse"][0]["hooks"][0]["command"], "echo before")
        servers = json.loads((self.repo / ".mcp.json").read_text())["mcpServers"]
        self.assertEqual(servers["other"], {"type": "http", "url": "http://x/mcp"})
        self.assertEqual(servers["tenetmap"]["url"], self.url + "/mcp")
        config = tomllib.loads((self.repo / ".codex/config.toml").read_text())
        self.assertEqual(config["model"], "gpt-5.5")
        self.assertEqual(config["mcp_servers"]["other"], {"command": "other-server"})
        self.assertEqual(config["mcp_servers"]["tenetmap"]["url"], self.url + "/mcp")
        self.assertNotIn("env", config["mcp_servers"]["tenetmap"])

    def test_lost_token_file_gets_a_new_token_for_the_same_connection(self):
        self.connect()
        old = self.saved("claude")["Authorization"][7:]
        cli.headers_file("orders", "claude").unlink()
        code, out, _ = self.command("connect", "--project", "orders", "--yes")
        self.assertEqual(code, 0, out)
        self.assertIn("~ new token for the connection “Claude · shop”", out)
        self.assertIn("= the connection “Codex · shop” already has a working token", out)
        self.assertIsNone(team.connection(old))
        self.assertEqual(team.connection(self.saved("claude")["Authorization"][7:])["name"], "Claude · shop")
        self.assertEqual(sorted(self.agents()), ["Claude · shop", "Codex · shop"])

    def test_switched_off_connection_stays_off(self):
        self.connect("--clients", "claude")
        team.revoke_member(self.agents()["Claude · shop"]["id"])
        code, _, err = self.command("connect", "--project", "orders", "--yes", "--clients", "claude")
        self.assertEqual(code, 2)
        self.assertIn("switched off", err)
        self.assertTrue(self.agents()["Claude · shop"]["revoked"])

    def test_connection_of_another_project_gets_its_own_name(self):
        draft = store.propose("other-shop", 0, [node("a", "Start", type="start")], "Alex", "A new map",
                              project_name="Another shop")
        store.decide(draft["id"], draft["version"], "approve", "Alex")
        team.add_member("agent", "Claude · shop", project_id="other-shop")
        self.connect("--clients", "claude")
        self.assertEqual(self.agents()["Claude · shop · orders"]["project_id"], "orders")

    def test_refuses_unknown_projects_missing_servers_and_odd_addresses(self):
        code, _, err = self.command("connect", "--project", "nope", "--yes")
        self.assertEqual(code, 2)
        self.assertIn("has no project nope", err)
        code, _, err = self.command("connect", "--project", "orders", "--yes", server=closed_port())
        self.assertEqual(code, 2)
        self.assertIn("does not answer", err)
        code, _, err = self.command("connect", "--project", "orders", "--yes", server=self.url + "/'; rm -rf ~; '")
        self.assertEqual(code, 2)
        self.assertIn("Invalid server address", err)
        self.assertEqual(self.repo_files(), {})


class DoctorTest(CliCase):
    def doctor(self, *args):
        code, out, err = self.command("doctor", *args)
        return code, out + err

    def test_doctor_follows_a_repository_from_connecting_to_agents_using_the_map(self):
        code, out = self.doctor("--project", "orders")
        self.assertEqual(code, 1)
        self.assertIn("is not connected to the project orders", out)

        self.connect()
        code, out = self.doctor()  # the project comes from the hooks
        self.assertEqual(code, 1, out)
        self.assertIn("✓ the hooks in .claude/settings.json ask the server for the rules of the project orders", out)
        self.assertIn("✓ the MCP server “tenetmap” in .codex/config.toml", out)
        self.assertIn("✓ the token belongs to the connection “Codex · shop”", out)
        self.assertIn("Claude Code has not connected to the map's MCP yet", out)
        self.assertIn("✗ no session has fetched the rules index yet", out)
        self.assertEqual([m["last_seen"] for m in self.agents().values()], [None, None], "doctor is not an agent")

        self.hook("session-start", session="claude-1", client="claude")
        code, out = self.doctor()
        self.assertIn("Claude Code worked in the repository but did not connect to the map's MCP", out)

        for client in ("claude", "codex"):
            self.mcp_ping(self.saved(client))
        self.hook("session-start", session="codex-1", client="codex")
        code, out = self.doctor()
        self.assertEqual(code, 0, out)
        self.assertIn("the agent's last MCP call", out)
        self.assertIn("Everything works.", out)

        self.rules()
        code, out = self.doctor()
        self.assertEqual(code, 0, out)
        self.assertIn("the agent gets the rule changes with its next prompt", out)

    def test_doctor_checks_only_connected_clients(self):
        self.connect("--clients", "claude")
        self.hook("session-start", session="claude-1", client="claude")
        self.mcp_ping(self.saved("claude"))
        code, out = self.doctor()
        self.assertEqual(code, 0, out)
        self.assertIn("not connected; to connect: tenetmap connect --project orders --clients codex", out)

    def test_doctor_points_at_hooks_for_another_server_and_a_revoked_token(self):
        (self.repo / ".claude").mkdir()
        (self.repo / ".claude/settings.json").write_text(json.dumps({"hooks": {"SessionStart": [{"hooks": [
            {"type": "command", "command": "curl -fsS 'http://127.0.0.1:9/api/hook/session-start?project=orders'"}]}]}}))
        code, out = self.doctor()
        self.assertEqual(code, 1)
        self.assertIn("the hooks in .claude/settings.json are for another project or server address", out)

        self.connect("--clients", "claude")
        team.revoke_member(self.agents()["Claude · shop"]["id"])
        code, out = self.doctor()
        self.assertEqual(code, 1)
        self.assertIn("the server does not accept the token", out)

    def test_doctor_without_a_server_or_project(self):
        code, out = self.command("doctor", "--project", "orders", server=closed_port())[:2]
        self.assertEqual(code, 1)
        self.assertIn("the server does not answer", out)
        code, out = self.doctor()
        self.assertEqual(code, 1)
        self.assertIn("so the project is unknown", out)


if __name__ == "__main__":
    unittest.main()


class AgentInboxTest(CliCase):
    """What waits for an agent reaches it by itself: hooks with its token, the Stop hook and tenetmap watch."""

    def test_requested_changes_reach_the_agent_through_its_hooks_once_and_watch_sees_them(self):
        self.connect("--clients", "claude")
        name = next(iter(self.agents()))
        self.assertTrue(cli.header_line_file("orders", "claude").exists())
        store.create_task("orders", "t-new", "New work", "Alex", anchors=["cart"], owner=name)
        hook = HookCommandTest.run_hook
        start = hook(self, self.url, "claude", "session-start", session="w1")
        self.assertIn("ASSIGNED TO YOU in To do: t-new", start)
        store.claim_task("orders", "t-new", name)
        store.record_result("orders", "t-new", name, "Done", "r1")
        self.assertEqual(hook(self, self.url, "claude", "prompt", session="w1"), "")
        self.assertEqual(store.map_data("orders")["tasks"][-1]["agent_session"]["id"], "w1")
        # The owner asks for changes while the agent is still in its turn; when it stops, it goes on with them.
        team.review_task("orders", "t-new", "Alex", "request_changes", "Add a test.")
        stop = json.loads(hook(self, self.url, "claude", "stop", session="w1"))
        self.assertEqual(stop["decision"], "block")
        self.assertIn("CHANGES REQUESTED on t-new", stop["reason"])
        self.assertIn("Add a test.", stop["reason"])
        self.assertEqual(hook(self, self.url, "claude", "stop", session="w1"), "")  # Told once.
        # Without its token the hook says nothing about the agent's own work.
        self.assertNotIn("t-new", self.hook("session-start", session="w2"))
        # tenetmap watch sees the same, with the session to resume.
        code, out, err = self.command("watch", "--once")
        self.assertEqual(code, 0, err)
        self.assertIn("Changes requested: t-new", out)
        status, text = self.request("/api/hook/inbox?project=orders")
        self.assertEqual(status, 401)
        commands = cli.agent_commands("claude", "go", {"session": {"client": "claude", "id": "w1"}}, [])
        self.assertEqual(commands[0][:4], ["claude", "-p", "--resume", "w1"])
        self.assertEqual(commands[-1], ["claude", "-p", "go"])
