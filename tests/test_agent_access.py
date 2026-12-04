"""Provider status for the Agent access page: detection only, no secrets in the answer."""

import json
import os
import tempfile
import threading
import unittest
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from pathlib import Path
from unittest.mock import patch

import agent_access
import i18n
import server

SECRET = "sk-test-do-not-leak"


class Status(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        clean = {k: v for k, v in os.environ.items() if k not in {
            "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CONFIG_DIR", "CODEX_HOME"}}
        env = patch.dict(os.environ, {**clean, "HOME": str(self.home)}, clear=True)
        env.start()
        self.addCleanup(env.stop)
        agent_access._versions.clear()

    def by_id(self, which=lambda name: None):
        with patch.object(agent_access.shutil, "which", which):
            return {p["id"]: p for p in agent_access.status()["providers"]}

    def test_nothing_installed_or_signed_in(self):
        with patch.object(agent_access.shutil, "which", lambda name: None):
            data = agent_access.status()
        self.assertEqual(data["image"], "standalone")
        for p in data["providers"]:
            self.assertFalse(p["cli"]["installed"])
            self.assertFalse(p["subscription"]["signed_in"])
            self.assertFalse(p["api_key"]["set"])

    def test_detects_logins_and_keys_without_returning_them(self):
        (self.home / ".claude").mkdir()
        (self.home / ".claude" / ".credentials.json").write_text(
            json.dumps({"claudeAiOauth": {"accessToken": SECRET}}))
        (self.home / ".codex").mkdir()
        (self.home / ".codex" / "auth.json").write_text(json.dumps({"OPENAI_API_KEY": SECRET, "tokens": None}))
        os.environ["ANTHROPIC_API_KEY"] = SECRET
        data = self.by_id()
        self.assertTrue(data["claude"]["subscription"]["signed_in"])
        self.assertEqual(data["claude"]["api_key"]["source"], "ANTHROPIC_API_KEY")
        self.assertFalse(data["openai"]["subscription"]["signed_in"])
        self.assertEqual(data["openai"]["api_key"]["source"], "~/.codex/auth.json")
        self.assertNotIn(SECRET, json.dumps(data))

    def test_codex_chatgpt_login_and_oauth_token_env(self):
        (self.home / ".codex").mkdir()
        (self.home / ".codex" / "auth.json").write_text(json.dumps({"tokens": {"id_token": SECRET}}))
        os.environ["CLAUDE_CODE_OAUTH_TOKEN"] = SECRET
        data = self.by_id()
        self.assertTrue(data["openai"]["subscription"]["signed_in"])
        self.assertEqual(data["claude"]["subscription"]["source"], "CLAUDE_CODE_OAUTH_TOKEN")

    def test_broken_credentials_file_counts_as_signed_out(self):
        (self.home / ".claude").mkdir()
        (self.home / ".claude" / ".credentials.json").write_text("{nie json")
        self.assertFalse(self.by_id()["claude"]["subscription"]["signed_in"])


class Endpoint(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        state = Path(temp.name)
        for p in (patch.dict(os.environ, {"MAP_DB": str(state / "map.sqlite3"), "no_proxy": "127.0.0.1"}),
                  patch.object(server, "STATE", state)):
            p.start()
            self.addCleanup(p.stop)
        server.init()
        httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(httpd.server_close)
        httpd.origin = f"http://127.0.0.1:{httpd.server_port}"
        thread = threading.Thread(target=httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(httpd.shutdown)
        self.port = httpd.server_port

    def get(self, headers=None):
        conn = HTTPConnection("127.0.0.1", self.port, timeout=5)
        try:
            conn.request("GET", "/api/agents", headers=headers or {})
            res = conn.getresponse()
            return res.status, json.load(res)
        finally:
            conn.close()

    def test_owner_sees_status_agents_do_not(self):
        status, data = self.get()
        self.assertEqual(status, 200)
        self.assertEqual([p["id"] for p in data["providers"]], ["claude", "openai"])
        status, _ = self.get({"Authorization": "Bearer " + server.secret("agent")})
        self.assertEqual(status, 403)


FAKE_CODEX = """#!/bin/sh
if [ "$1" = --version ]; then echo codex-cli 0.0-test; exit 0; fi
if [ "$1" = debug ]; then
  echo '{"models":[{"slug":"gpt-b","display_name":"GPT B","visibility":"list","priority":2},'
  echo '{"slug":"gpt-a","display_name":"GPT A","visibility":"list","priority":1},'
  echo '{"slug":"hidden","visibility":"hide","priority":0}]}'
  exit 0
fi
if [ "$1" = logout ]; then rm -f "$HOME/signed"; exit 0; fi
printf 'Welcome to Codex\\n\\n1. Open this link\\n   \\033[94mhttps://auth.openai.com/codex/device\\033[0m\\n'
printf '2. Enter this one-time code \\033[90m(expires in 15 minutes)\\033[0m\\n   \\033[94mJ5R5-3Z642\\033[0m\\n'
while [ ! -f "$HOME/approve" ] && [ ! -f "$HOME/deny" ]; do sleep 0.05; done
[ -f "$HOME/approve" ] && touch "$HOME/signed" && exit 0
exit 1
"""


class CodexLogin(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        fake = self.home / "codex"
        fake.write_text(FAKE_CODEX)
        fake.chmod(0o755)
        for p in (patch.dict(os.environ, {"HOME": str(self.home)}),
                  patch.object(agent_access.shutil, "which", lambda name: str(fake) if name == "codex" else None),
                  patch.object(agent_access, "_login", None)):
            p.start()
            self.addCleanup(p.stop)
        self.addCleanup(agent_access.cancel_login)

    def wait_for(self, state):
        for _ in range(100):
            if agent_access.login_state()["state"] == state:
                return agent_access.login_state()
            threading.Event().wait(0.05)
        self.fail(agent_access.login_state())

    def test_relays_link_and_code_then_finishes(self):
        self.assertEqual(agent_access.login_state(), {"state": "idle"})
        started = agent_access.start_login("openai")
        self.assertEqual(started["state"], "pending")
        self.assertEqual(started["url"], "https://auth.openai.com/codex/device")
        self.assertEqual(started["code"], "J5R5-3Z642")
        self.assertNotIn("proc", started)
        self.assertEqual(agent_access.start_login("openai")["code"], "J5R5-3Z642")
        (self.home / "approve").touch()
        self.assertEqual(self.wait_for("done")["message"], "Signed in with the ChatGPT subscription.")
        # The message is kept in English and shown in the language of each request.
        self.addCleanup(i18n.use, i18n.DEFAULT)
        i18n.use("pl")
        self.assertEqual(agent_access.login_state()["message"], "Zalogowano subskrypcją ChatGPT.")
        i18n.use("en")
        self.assertTrue((self.home / "signed").exists())
        agent_access.logout("openai")
        self.assertFalse((self.home / "signed").exists())

    def test_denied_and_cancelled_logins(self):
        agent_access.start_login("openai")
        (self.home / "deny").touch()
        self.wait_for("failed")
        (self.home / "deny").unlink()
        agent_access.start_login("openai")
        self.assertEqual(agent_access.cancel_login()["state"], "cancelled")

    def test_models_come_from_each_cli(self):
        agent_access._models.clear()
        data = {p["id"]: p for p in agent_access.status()["providers"]}
        self.assertEqual([m["id"] for m in data["openai"]["models"]], ["gpt-a", "gpt-b"])
        self.assertEqual(data["claude"]["models"], [])
        with patch.object(agent_access.shutil, "which", lambda name: "/bin/true"):
            agent_access._models.clear()
            self.assertIn("opus", [m["id"] for m in agent_access.models("claude", "/bin/true")])

    def test_claude_is_not_signed_in_by_the_app(self):
        with self.assertRaisesRegex(ValueError, "Claude Code"):
            agent_access.start_login("claude")
        with self.assertRaisesRegex(ValueError, "/logout"):
            agent_access.logout("claude")


if __name__ == "__main__":
    unittest.main()
