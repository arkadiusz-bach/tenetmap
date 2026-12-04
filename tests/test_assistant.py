"""The panel assistant: Claude or Codex with the app's MCP tools, driven from the browser."""

import json
import os
import tempfile
import threading
import unittest
from pathlib import Path
from unittest.mock import patch

import agent_panel

DRAFT = json.dumps({"id": "d1", "project_id": "orders", "version": 2, "status": "pending"})
TASK = json.dumps({"id": "t-1", "label": "Check the limit", "status": "todo", "anchors": ["cart"]})


def lines(*items):
    return [json.dumps(item) for item in items]


class Parsing(unittest.TestCase):
    def test_claude_stream(self):
        pending, events = {}, []
        for line in lines(
            {"type": "system", "subtype": "init"},
            {"type": "assistant", "message": {"content": [
                {"type": "text", "text": "Checking."},
                {"type": "tool_use", "id": "u1", "name": "mcp__tenetmap__propose_map_change", "input": {"x": 1}}]}},
            {"type": "user", "message": {"content": [
                {"type": "tool_result", "tool_use_id": "u1", "content": [{"type": "text", "text": DRAFT}]}]}},
            {"type": "assistant", "message": {"content": [
                {"type": "tool_use", "id": "u2", "name": "mcp__tenetmap__create_task", "input": {}}]}},
            {"type": "user", "message": {"content": [
                {"type": "tool_result", "tool_use_id": "u2", "content": TASK}]}},
            {"type": "assistant", "message": {"content": [
                {"type": "tool_use", "id": "u3", "name": "mcp__tenetmap__claim_task", "input": {}}]}},
            {"type": "user", "message": {"content": [
                {"type": "tool_result", "tool_use_id": "u3", "is_error": True, "content": "No access"}]}},
            {"type": "result", "subtype": "success", "is_error": False, "result": "Done."},
        ):
            events += agent_panel.parse_claude(line, pending)
        self.assertEqual([e["kind"] for e in events],
                         ["text", "tool", "tool_result", "tool", "tool_result", "tool", "tool_result", "done"])
        self.assertEqual(events[1]["tool"], "propose_map_change")
        self.assertEqual((events[2]["draft"], events[2]["version"]), ("d1", 2))
        self.assertEqual((events[4]["task"], events[4]["title"]), ("t-1", "Check the limit"))
        self.assertEqual((events[6]["ok"], events[6]["error"]), (False, "No access"))
        self.assertEqual(events[-1], {"kind": "done", "ok": True, "text": "Done."})

    def test_codex_stream(self):
        pending, events = {}, []
        for line in lines(
            {"type": "thread.started"},
            {"type": "item.started", "item": {"type": "mcp_tool_call", "server": "tenetmap", "tool": "create_task",
                                              "arguments": {"task_id": "t-1"}}},
            {"type": "item.completed", "item": {"type": "mcp_tool_call", "server": "tenetmap", "tool": "create_task",
                                                "status": "completed",
                                                "result": {"content": [{"type": "text", "text": TASK}]}}},
            {"type": "item.completed", "item": {"type": "agent_message", "text": "I created the task."}},
            {"type": "turn.completed"},
        ):
            events += agent_panel.parse_codex(line, pending)
        self.assertEqual([e["kind"] for e in events], ["tool", "tool_result", "text", "done"])
        self.assertEqual(events[1]["task"], "t-1")
        failed = agent_panel.parse_codex(json.dumps({"type": "turn.failed", "error": {"message": "limit"}}), {})
        self.assertEqual(failed, [{"kind": "done", "ok": False, "text": "limit"}])
        pending = {}
        self.assertEqual(agent_panel.parse_codex(json.dumps({"type": "error", "message": "Reconnecting... 401"}), pending), [])
        self.assertEqual(agent_panel.parse_codex(json.dumps({"type": "turn.failed"}), pending)[0]["text"],
                         "Reconnecting... 401")

    def test_prompt_carries_context_and_history(self):
        text = agent_panel._assistant_input(
            {"message": "Add a task", "selected": "cart",
             "conversation": [{"role": "user", "text": "Hi"}, {"role": "assistant", "text": "Hello"}]},
            {"id": "orders", "name": "Orders", "revision": 3})
        self.assertIn('"selected_element": "cart"', text)
        self.assertIn("User: Hi\nAssistant: Hello", text)
        self.assertTrue(text.endswith("Add a task"))
        self.assertNotIn("open_task", text)

    def test_prompt_names_the_open_task(self):
        text = agent_panel._assistant_input({"message": "What is left here?", "task": "t-cart"},
                                            {"id": "orders", "name": "Orders", "revision": 3})
        self.assertIn('"open_task": "t-cart"', text)
        odd = agent_panel._assistant_input({"message": "x", "task": "a b\n"}, {"id": "orders"})
        self.assertNotIn("open_task", odd)


FAKE_CLAUDE = """#!/usr/bin/env python3
import json, sys, time, os
prompt = sys.stdin.read()
config = json.load(open(sys.argv[sys.argv.index("--mcp-config") + 1]))
assert config["mcpServers"]["tenetmap"]["headers"]["Authorization"] == "Bearer secret-token"
assert "--allowedTools" in sys.argv and "mcp__tenetmap" in sys.argv
if "wait" in prompt:
    time.sleep(30)
print(json.dumps({"type": "assistant", "message": {"content": [{"type": "text", "text": "Answer"}]}}), flush=True)
print(json.dumps({"type": "result", "is_error": False, "result": "Answer"}), flush=True)
"""


class Runs(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        fake = Path(temp.name) / "claude"
        fake.write_text(FAKE_CLAUDE)
        fake.chmod(0o755)
        for p in (patch.object(agent_panel.shutil, "which", lambda name: str(fake) if name == "claude" else None),
                  patch("store.projects", lambda: [{"id": "orders", "name": "Orders", "revision": 1}]),
                  patch.object(agent_panel, "_signed_in", lambda provider: provider == "Claude"),
                  patch.dict(os.environ, {"MAP_DB": str(Path(temp.name) / "map.sqlite3")})):
            p.start()
            self.addCleanup(p.stop)

    def wait(self, run_id):
        for _ in range(200):
            view = agent_panel.run_view(run_id)
            if view["state"] != "running":
                return view
            threading.Event().wait(0.05)
        self.fail(view)

    def recorded(self, run_id):
        """Wait until the finished run reaches the history, so it never lands in the next test's database."""
        import agent_usage
        for _ in range(200):
            runs = {r["id"]: r for r in agent_usage.history()["runs"]}
            if run_id in runs:
                return runs[run_id]
            threading.Event().wait(0.05)
        self.fail(run_id)

    def start(self, message):
        return agent_panel.start_assistant(
            {"provider": "Claude", "project_id": "orders", "message": message}, "http://127.0.0.1:1", "secret-token")

    def test_run_finishes_and_reports_events(self):
        view = self.wait(self.start("Question")["id"])
        self.assertEqual(view["state"], "done")
        self.assertEqual([e["kind"] for e in view["events"]], ["text", "done"])
        self.assertEqual(agent_panel.run_view(view["id"], after=1)["events"][0]["kind"], "done")
        item = self.recorded(view["id"])
        self.assertEqual((item["message"], item["state"]), ("Question", "done"))

    def test_conversation_lists_running_and_finished_runs(self):
        first = agent_panel.start_assistant({"provider": "Claude", "project_id": "orders", "message": "First",
                                             "conversation_id": "conv-a"}, "http://127.0.0.1:1", "secret-token")
        self.wait(first["id"])
        second = agent_panel.start_assistant({"provider": "Claude", "project_id": "orders", "message": "wait",
                                              "conversation_id": "conv-a"}, "http://127.0.0.1:1", "secret-token")
        for _ in range(100):
            view = agent_panel.conversation_view("conv-a")
            if len(view["runs"]) == 2:
                break
            threading.Event().wait(0.05)
        self.assertEqual([r["message"] for r in view["runs"]], ["First", "wait"])
        self.assertEqual(view["runs"][1]["state"], "running")
        agent_panel.cancel_assistant(second["id"])
        self.assertEqual(self.recorded(second["id"])["state"], "cancelled")
        with self.assertRaisesRegex(ValueError, "conversation"):
            agent_panel.conversation_view("../bad")
        with self.assertRaisesRegex(ValueError, "conversation"):
            agent_panel.start_assistant({"provider": "Claude", "project_id": "orders", "message": "x",
                                         "conversation_id": "a b"}, "", "")

    def test_cancel_stops_the_agent(self):
        run = self.start("wait")
        view = agent_panel.cancel_assistant(run["id"])
        self.assertEqual(view["state"], "cancelled")
        self.assertEqual(self.wait(run["id"])["events"][-1]["text"], "Stopped at your request.")
        self.recorded(run["id"])

    def test_model_is_passed_to_the_cli(self):
        cmd, _ = agent_panel._assistant_command("Claude", "claude", "http://x", "t", tempfile.mkdtemp(), "opus")
        self.assertEqual(cmd[-2:], ["--model", "opus"])
        cmd, env = agent_panel._assistant_command("Codex", "codex", "http://x", "t", tempfile.mkdtemp(), "gpt-a")
        self.assertEqual(cmd[-3:], ["-m", "gpt-a", "-"])
        self.assertEqual(env, {"TENETMAP_PANEL_TOKEN": "t"})
        with self.assertRaisesRegex(ValueError, "model name"):
            agent_panel.start_assistant({"provider": "Claude", "project_id": "orders", "message": "x",
                                         "model": "--dangerous flag"}, "", "")

    def test_rejects_bad_requests(self):
        with self.assertRaisesRegex(ValueError, "local demo"):
            agent_panel.start_assistant({"provider": "Local demo", "message": "x"}, "", "")
        with self.assertRaisesRegex(ValueError, "8000"):
            self.start("  ")
        with self.assertRaisesRegex(ValueError, "project"):
            agent_panel.start_assistant({"provider": "Claude", "project_id": "missing", "message": "x"}, "", "")
        with self.assertRaisesRegex(ValueError, "no Codex program"):
            agent_panel.start_assistant({"provider": "Codex", "project_id": "orders", "message": "x"}, "", "")
        with patch.object(agent_panel, "_signed_in", lambda provider: False), \
                self.assertRaisesRegex(ValueError, "Claude is neither signed in"):
            self.start("x")
        with self.assertRaisesRegex(ValueError, "not found"):
            agent_panel.run_view("missing")


if __name__ == "__main__":
    unittest.main()
