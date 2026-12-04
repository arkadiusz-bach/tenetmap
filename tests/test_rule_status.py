"""Rule status: accepted rules bind agents, proposed and superseded ones stay visible but do not."""

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import mcp_transport
import store


def node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"x": 0, "y": 0, "label": label, **values}}


def update(key, **values):
    return {"op": "update", "kind": "node", "id": key, "values": values}


class RuleStatusTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(directory.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)
        self.base = self.accept(
            node("hub", "Assumptions", type="group"),
            node("r-100", "Delivery is free above 100", type="assumption", parent="hub",
                 description="The shop charges nothing for shipping."),
            node("r-50", "Delivery is free above 50 and the cart shows the threshold", type="assumption", parent="hub",
                 description="Below 50, the customer pays for delivery."),
        )

    def suggest(self, *operations):
        revision = store.map_data("orders")["revision"]
        return store.propose("orders", revision, list(operations), "Codex", "Assumptions")

    def accept(self, *operations):
        draft = self.suggest(*operations)
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        return store.map_data("orders")["revision"]

    def supersede(self):
        return self.accept(update("r-100", status="superseded", superseded_by="r-50",
                                  rationale="Customers asked for a lower threshold.", decided="2026-11-13"))

    def test_invalid_status_data_is_refused_and_accepted_is_the_default(self):
        cases = [
            (update("hub", status="proposed"), "Only an assumption has a status"),
            (update("r-100", superseded_by="r-50"), "needs the status superseded"),
            (update("r-100", status="superseded", superseded_by="hub"), "must be another assumption"),
            (update("r-100", status="superseded", superseded_by="r-100"), "must be another assumption"),
            (update("r-100", status="retired"), "accepted, proposed or superseded"),
            (update("r-100", decided="13.11.2026"), "YYYY-MM-DD"),
            (update("r-100", decided="2026-02-30"), "YYYY-MM-DD"),
        ]
        for operation, message in cases:
            with self.subTest(operation=operation):
                with self.assertRaisesRegex(ValueError, message):
                    self.suggest(operation)
        with self.assertRaisesRegex(ValueError, "has no changes"):
            self.suggest(update("r-100", status="accepted", rationale=""))

    def test_superseded_rule_leaves_the_binding_set_but_stays_readable(self):
        revision = self.supersede()
        node16 = {n["id"]: n for n in store.map_data("orders")["nodes"]}["r-100"]
        self.assertEqual((node16["status"], node16["superseded_by"]), ("superseded", "r-50"))

        index = store.project_rules("orders")
        self.assertEqual([rule["id"] for rule in index["rules"]], ["r-50"])
        self.assertEqual(index["total"], 1)
        self.assertEqual(index["not_binding"][0]["id"], "r-100")
        self.assertEqual(index["not_binding"][0]["superseded_by_label"],
                         "Delivery is free above 50 and the cart shows the threshold")
        text = store.rules_markdown(index)
        self.assertIn("## Not binding (1)", text)
        self.assertIn("(superseded by `r-50` Delivery is free above 50 and the cart shows the threshold)", text)

        explicit = store.project_rules("orders", ids=["r-100"])["rules"][0]
        self.assertEqual(explicit["status"], "superseded")
        self.assertEqual(explicit["rationale"], "Customers asked for a lower threshold.")
        self.assertIn("Decided on: 2026-11-13", store.rules_markdown(store.project_rules("orders", ids=["r-100"])))

        since = store.project_rules("orders", since_revision=self.base)
        self.assertEqual(since["rules"], [])
        self.assertEqual(since["removed"][0]["id"], "r-100")
        self.assertEqual(since["removed"][0]["removed_revision"], revision)
        self.assertIn("SUPERSEDED since revision", store.rules_markdown(since))

        self.assertEqual([rule["id"] for rule in store.check_change("orders", "Delivery is free above 100")["rules"]],
                         ["r-50"])

    def test_superseding_needs_confirmation_and_blocks_stale_results(self):
        store.claim_task("orders", "t-retry", "Codex")
        draft = self.suggest(update("r-100", status="superseded", superseded_by="r-50"))
        self.assertEqual(draft["rule_changes"][0]["fields"], ["status", "superseded_by"])
        with self.assertRaisesRegex(ValueError, "Confirm the change of the assumptions"):
            store.decide(draft["id"], draft["version"], "approve", "Anna", confirm_rules=False)
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        with self.assertRaisesRegex(store.Conflict, "r-100"):
            store.record_result("orders", "t-retry", "Codex", "Done", "req-1")

    def test_successor_cannot_be_removed_while_referenced(self):
        self.supersede()
        with self.assertRaisesRegex(ValueError, "The successor of assumption r-100"):
            self.suggest({"op": "remove", "kind": "node", "id": "r-50"})

    def test_proposed_rule_is_listed_as_not_binding_until_accepted(self):
        self.accept(node("r-ios", "Gift cards in the second quarter", type="assumption", parent="hub",
                         status="proposed"))
        index = store.project_rules("orders")
        self.assertNotIn("r-ios", [rule["id"] for rule in index["rules"]])
        self.assertEqual(index["not_binding"][0]["status"], "proposed")
        revision = self.accept(update("r-ios", status="accepted"))
        self.assertNotIn("status", {n["id"]: n for n in store.map_data("orders")["nodes"]}["r-ios"])
        since = store.project_rules("orders", since_revision=revision - 1)
        self.assertEqual([rule["id"] for rule in since["rules"]], ["r-ios"])

    def test_mcp_schema_accepts_status_fields(self):
        status, body = mcp_transport.handle(
            {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "propose_map_change", "arguments": {
                "project_id": "orders", "base_revision": self.base, "reason": "Replace the rule on free delivery",
                "operations": [update("r-100", status="superseded", superseded_by="r-50", decided="2026-11-13",
                                      rationale="The decision of 13 November.")]}}},
            "Codex", "http://127.0.0.1:8765")
        self.assertEqual(status, 200)
        self.assertNotIn("isError", body["result"], body)
        proposal = json.loads(body["result"]["content"][0]["text"])
        self.assertEqual(proposal["rule_changes"][0]["id"], "r-100")


if __name__ == "__main__":
    unittest.main()
