"""History of panel assistant runs: what ran when, with which model, tokens and results."""

import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import agent_panel
import agent_usage


def run(run_id, provider="Claude", started=1000, state="done", model="opus"):
    return dict(id=run_id, project_id="orders", provider=provider, model=model, message="Dodaj zadanie",
                started_at=started, state=state)


EVENTS = [
    {"kind": "tool", "tool": "check_change"},
    {"kind": "tool_result", "tool": "check_change", "ok": True},
    {"kind": "tool", "tool": "create_task"},
    {"kind": "tool_result", "tool": "create_task", "ok": True, "task": "t-1", "title": "Limit"},
    {"kind": "tool", "tool": "propose_map_change"},
    {"kind": "tool_result", "tool": "propose_map_change", "ok": False, "error": "conflict"},
    {"kind": "done", "ok": True, "text": "Done",
     "usage": {"input_tokens": 60, "cache_creation_input_tokens": 40, "output_tokens": 20, "cache_read_input_tokens": 5000, "cost_usd": 0.25}},
]


class History(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(temp.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)

    def test_records_steps_results_and_usage(self):
        agent_usage.record(run("r1", started=1000), EVENTS)
        data = agent_usage.history(now=1000 + 3600)
        (item,) = data["runs"]
        self.assertEqual((item["provider"], item["model"], item["state"]), ("Claude", "opus", "done"))
        self.assertEqual(item["steps"], [{"tool": "check_change", "ok": True}, {"tool": "create_task", "ok": True},
                                         {"tool": "propose_map_change", "ok": False}])
        self.assertEqual(item["tasks"], [{"id": "t-1", "title": "Limit"}])
        self.assertEqual((item["input_tokens"], item["output_tokens"], item["cached_tokens"]), (100, 20, 5000))
        self.assertAlmostEqual(item["cost_usd"], 0.25)
        self.assertEqual(data["day"]["runs"], 1)
        self.assertEqual(data["day"]["tasks"], 1)

    def test_totals_by_period_and_provider(self):
        now = 10 * 86400
        agent_usage.record(run("old", started=now - 8 * 86400), EVENTS)
        agent_usage.record(run("week", provider="Codex", started=now - 3 * 86400, model=None),
                           [{"kind": "done", "ok": True, "usage": {"input_tokens": 7, "cached_input_tokens": 3}}])
        agent_usage.record(run("today", started=now - 60, state="failed"),
                           [{"kind": "done", "ok": False, "text": "limit reached"}])
        data = agent_usage.history(now=now)
        self.assertEqual([r["id"] for r in data["runs"]], ["today", "week", "old"])
        self.assertEqual(data["runs"][0]["error"], "limit reached")
        self.assertEqual((data["day"]["runs"], data["day"]["failed"]), (1, 1))
        self.assertEqual((data["week"]["runs"], data["week"]["input_tokens"], data["week"]["cached_tokens"]), (2, 7, 3))
        self.assertEqual(sorted(data["by_provider"]), ["Claude", "Codex"])
        self.assertIsNone(data["by_provider"]["Codex"]["cost_usd"])

    def test_conversation_replays_runs_without_tool_inputs(self):
        first = dict(run("c1", started=100), conversation_id="conv-1")
        agent_usage.record(first, [{"kind": "tool", "tool": "get_rules", "input": {"big": "x" * 1000}},
                                   *EVENTS[1:]])
        agent_usage.record(dict(run("c2", started=200), conversation_id="conv-1"), EVENTS)
        agent_usage.record(dict(run("other", started=150), conversation_id="conv-2"), EVENTS)
        runs = agent_usage.conversation("conv-1")
        self.assertEqual([r["id"] for r in runs], ["c1", "c2"])
        self.assertNotIn("input", runs[0]["events"][0])
        self.assertNotIn("usage", runs[0]["events"][-1])
        self.assertNotIn("events", agent_usage.history()["runs"][0])

    def test_old_table_gets_the_new_columns(self):
        import sqlite3
        db = sqlite3.connect(os.environ["MAP_DB"])
        db.execute("""CREATE TABLE assistant_runs(id TEXT PRIMARY KEY, project_id TEXT, provider TEXT, model TEXT,
            message TEXT, started_at INTEGER, finished_at INTEGER, state TEXT, error TEXT, steps TEXT, drafts TEXT,
            tasks TEXT, input_tokens INTEGER, output_tokens INTEGER, cached_tokens INTEGER, cost_usd REAL)""")
        db.commit()
        db.close()
        agent_usage.record(dict(run("n1"), conversation_id="conv-9"), EVENTS)
        self.assertEqual([r["id"] for r in agent_usage.conversation("conv-9")], ["n1"])

    def test_parsers_carry_usage(self):
        import json
        done = agent_panel.parse_claude(json.dumps({"type": "result", "result": "x", "total_cost_usd": 0.1,
                                                    "usage": {"input_tokens": 3, "service_tier": "x"}}), {})[0]
        self.assertEqual(done["usage"], {"input_tokens": 3, "cost_usd": 0.1})
        done = agent_panel.parse_codex(json.dumps({"type": "turn.completed", "usage": {"output_tokens": 9}}), {})[0]
        self.assertEqual(done["usage"], {"output_tokens": 9})


if __name__ == "__main__":
    unittest.main()
