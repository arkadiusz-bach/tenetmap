"""Binding project rules: the briefing agents read, review warnings and drift checks."""

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import mcp_transport
import store


def add_node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"x": 0, "y": 0, "label": label, **values}}


def update(key, kind="node", **values):
    return {"op": "update", "kind": kind, "id": key, "values": values}


class ProjectRulesTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(directory.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)

    def suggest(self, *operations, author="Codex"):
        revision = store.map_data("orders")["revision"]
        return store.propose("orders", revision, list(operations), author, "Assumptions")

    def accept(self, *operations):
        draft = self.suggest(*operations)
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        return store.map_data("orders")["revision"]

    def seed_rules(self):
        return self.accept(
            add_node("hub", "Assumptions", type="group"),
            add_node("payments", "Payments", type="group", parent="hub"),
            add_node("r-email", "An order needs a confirmed email", type="assumption", parent="hub",
                     description="Applies to all markets.", assumptions=["No exceptions for tests."]),
            add_node("r-declined", "A declined card keeps the cart", type="assumption", parent="payments"),
            add_node("r-tax", "Prices include tax", type="assumption"),
            add_node("note", "An ordinary note", type="note"),
        )

    def test_index_groups_search_and_full_text(self):
        revision = self.seed_rules()
        index = store.project_rules("orders")
        self.assertEqual((index["revision"], index["total"], index["count"]), (revision, 3, 3))
        by_id = {rule["id"]: rule for rule in index["rules"]}
        self.assertEqual(by_id["r-declined"]["path"], ["Assumptions", "Payments"])
        self.assertEqual(by_id["r-declined"]["group_id"], "payments")
        self.assertIsNone(by_id["r-tax"]["group_id"])
        self.assertNotIn("assumptions", by_id["r-email"])

        group = store.project_rules("orders", ids=["payments"])
        self.assertEqual([rule["id"] for rule in group["rules"]], ["r-declined"])
        everything = store.project_rules("orders", ids=["hub"])
        self.assertEqual({rule["id"] for rule in everything["rules"]}, {"r-email", "r-declined"})
        self.assertEqual(store.project_rules("orders", ids=["r-email"])["rules"][0]["assumptions"],
                         ["No exceptions for tests."])
        with self.assertRaises(store.NotFound):
            store.project_rules("orders", ids=["note"])

        found = store.project_rules("orders", query="EXCEPTIONS")
        self.assertEqual([rule["id"] for rule in found["rules"]], ["r-email"])
        self.assertIn("description", found["rules"][0])
        self.assertIn("description", store.project_rules("orders", full=True)["rules"][0])

    def test_since_ignores_layout_and_reports_rewritten_and_removed_rules(self):
        base = self.seed_rules()
        moved = self.accept(update("r-email", x=400, y=90, parent="payments"))
        self.assertEqual(store.project_rules("orders", since_revision=base)["rules"], [])
        later = self.accept(update("r-declined", label="A declined card keeps the cart for a day"),
                            {"op": "remove", "kind": "node", "id": "r-tax"})
        drift = store.project_rules("orders", since_revision=moved)
        self.assertEqual([rule["id"] for rule in drift["rules"]], ["r-declined"])
        self.assertEqual(drift["rules"][0]["changed_revision"], later)
        self.assertEqual([item["id"] for item in drift["removed"]], ["r-tax"])
        # Moving a whole group out of the collection silently drops its rules unless tracked.
        self.accept(update("payments", parent=None))
        left = store.project_rules("orders", since_revision=later)
        self.assertEqual({item["id"] for item in left["removed"]}, {"r-email", "r-declined"})

        text = store.rules_markdown(drift, "http://127.0.0.1:8765")
        self.assertIn("Changed assumptions", text)
        self.assertIn("REMOVED in revision", text)

    def test_markdown_index_respects_hook_limit(self):
        operations = [add_node("hub", "Assumptions", type="group")]
        for group in range(12):
            operations.append(add_node(f"g{group}", f"Area {group} with a longer name of the section", type="group", parent="hub"))
            for rule in range(15):
                operations.append(add_node(f"r{group}-{rule}", f"Rule {rule} of area {group}: " + "content " * 8,
                                           type="assumption", parent=f"g{group}"))
        self.accept(*operations)
        rules = store.project_rules("orders")
        self.assertGreater(len(store.rules_markdown(rules)), 9000)
        short = store.rules_markdown(rules, limit=9000)
        self.assertLessEqual(len(short), 9000)
        self.assertIn("`g11`", short)
        self.assertIn("exceeds 9000 characters", short)

    def test_review_lists_rule_changes_and_approval_needs_confirmation(self):
        self.seed_rules()
        layout = self.suggest(update("r-email", x=10))
        self.assertEqual(layout["rule_changes"], [])
        store.decide(layout["id"], 1, "approve", "Anna", confirm_rules=False)

        draft = self.suggest(update("r-email", description="Only in the EU."),
                             {"op": "remove", "kind": "node", "id": "r-tax"},
                             update("cart", assumptions=["The cart needs a login."]))
        impact = {(c["id"], c["scope"], c["action"]) for c in draft["rule_changes"]}
        self.assertEqual(impact, {("r-email", "project", "updated"), ("r-tax", "project", "removed"),
                                  ("cart", "element", "updated")})
        with self.assertRaises(ValueError):
            store.decide(draft["id"], 1, "approve", "Anna", confirm_rules=False)
        self.assertEqual(store.proposal(draft["id"])["status"], "pending")
        store.decide(draft["id"], 1, "approve", "Anna", confirm_rules=True)
        event = store.map_data("orders")["history"][-1]
        self.assertEqual(len(event["rule_changes"]), 3)

        renamed = self.suggest(update("payments", label="Payment rules"), update("hub", label="Other"))
        left = {c["id"] for c in renamed["rule_changes"] if c["action"] == "removed"}
        self.assertEqual(left, {"r-email", "r-declined"})

    def test_result_is_refused_until_agent_reads_changed_rules(self):
        self.seed_rules()
        store.claim_task("orders", "t-retry", "Codex")
        self.accept(update("r-declined", description="A declined card keeps the cart for an hour."))
        with self.assertRaises(store.Conflict) as refused:
            store.record_result("orders", "t-retry", "Codex", "Done", "r1")
        current = store.map_data("orders")["revision"]
        self.assertIn("r-declined", str(refused.exception))
        self.assertIn(f"rules_revision={current}", str(refused.exception))
        task = store.record_result("orders", "t-retry", "Codex", "Done", "r1", rules_revision=current)
        self.assertEqual((task["status"], task["rules_revision"]), ("review", current))
        with self.assertRaises(ValueError):
            store.record_result("orders", "t-retry", "Codex", "Other", "r2", rules_revision=current + 5)

    def test_anchor_assumption_change_counts_as_drift(self):
        task = store.claim_task("orders", "t-retry", "Codex")
        anchor = task["anchors"][0]
        self.accept(update(anchor, kind="edge" if anchor.startswith("e-") else "node",
                           assumptions=["A new condition."]))
        with self.assertRaises(store.Conflict) as refused:
            store.record_result("orders", "t-retry", "Codex", "Done", "r1")
        self.assertIn(anchor, str(refused.exception))

    def test_mcp_get_rules_and_record_result_arguments(self):
        self.seed_rules()
        self.assertTrue(mcp_transport.BY_NAME["get_rules"]["annotations"]["readOnlyHint"])

        def call(name, arguments):
            status, body = mcp_transport.handle(
                {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                 "params": {"name": name, "arguments": arguments}},
                "Claude MCP", "http://127.0.0.1:8765")
            self.assertEqual(status, 200)
            return body["result"]

        result = call("get_rules", {"project_id": "orders", "ids": ["payments"], "full": True})
        payload = json.loads(result["content"][0]["text"])
        self.assertEqual([rule["id"] for rule in payload["rules"]], ["r-declined"])
        self.assertTrue(call("get_rules", {"project_id": "orders", "full": "yes"})["isError"])
        store.claim_task("orders", "t-retry", "Claude MCP")
        done = call("record_result", {"project_id": "orders", "task_id": "t-retry", "result": "OK",
                                      "request_id": "x1", "rules_revision": 0})
        self.assertNotIn("isError", done)


if __name__ == "__main__":
    unittest.main()
