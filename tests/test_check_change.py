"""check_change: which binding rules a planned change may touch."""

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


class CheckChangeTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(directory.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)
        revision = store.map_data("orders")["revision"]
        draft = store.propose("orders", revision, [
            node("hub", "Assumptions", type="group"),
            node("payments", "Payments", type="group", parent="hub"),
            node("r-email", "An order needs a confirmed email", type="assumption", parent="hub",
                 description="The shop asks for the email at the first order.",
                 assumptions=["No exceptions for tests.", "Each country sets its own limit of unconfirmed orders."]),
            node("r-declined", "A declined card keeps the cart", type="assumption", parent="payments",
                 description="The customer can pay again with another card."),
            node("r-guest", "Guests can order without an account", type="assumption", parent="hub",
                 description="Without an account, the customer sees no history."),
        ], "Codex", "Assumptions")
        store.decide(draft["id"], draft["version"], "approve", "Anna")

    def ids(self, result):
        return [rule["id"] for rule in result["rules"]]

    def test_ranks_rules_by_inflected_words_and_quotes_matching_fragments(self):
        result = store.check_change("orders", "Raise the limits of unconfirmed orders and skip the emails at checkout")
        self.assertEqual(self.ids(result)[0], "r-email")
        email = result["rules"][0]
        self.assertEqual(email["reason"], "text")
        self.assertIn("limits", email["matched"])
        self.assertEqual(email["path"], ["Assumptions"])
        self.assertIn("Each country sets its own limit of unconfirmed orders.", email["snippets"])
        self.assertEqual(result["total"], 3)

        declined = store.check_change("orders", "Empty the cart after a declined payment")
        self.assertEqual(self.ids(declined)[0], "r-declined")
        self.assertEqual(declined["rules"][0]["group_id"], "payments")

    def test_unrelated_change_returns_nothing_and_thresholds_cut_weak_matches(self):
        self.assertEqual(store.check_change("orders", "Refactor the HttpClient and speed up the startup")["rules"], [])
        weak = store.check_change("orders", "The shop gets a nicer icon")
        self.assertTrue(weak["rules"])
        self.assertEqual(store.check_change("orders", "The shop gets a nicer icon", min_terms=2)["rules"], [])
        with self.assertRaises(ValueError):
            store.check_change("orders", "Email", limit=0)

    def test_elements_and_quoted_ids_bring_their_rules_and_written_assumptions(self):
        result = store.check_change("orders", "Rebuild the screen r-guest", element_ids=["payments", "payment"])
        self.assertEqual(self.ids(result)[:2], ["r-declined", "r-guest"])
        self.assertEqual([rule["reason"] for rule in result["rules"][:2]], ["element", "id"])
        self.assertEqual(result["element_assumptions"][0]["id"], "payment")
        self.assertIn("A declined payment keeps the contents of the cart.",
                      result["element_assumptions"][0]["assumptions"])
        with self.assertRaises(store.NotFound):
            store.check_change("orders", "Anything", element_ids=["missing"])

    def test_markdown_lists_rules_with_fragments_and_fits_the_limit(self):
        result = store.check_change("orders", "Raise the limits of unconfirmed orders")
        text = store.check_markdown(result, "http://127.0.0.1:8765")
        self.assertIn("`r-email` **An order needs a confirmed email**", text)
        self.assertIn("ids=r-email", text)
        self.assertIn("  > Each country sets its own limit of unconfirmed orders.", text)
        self.assertLessEqual(len(store.check_markdown(result, limit=300)), 300)
        empty = store.check_markdown(store.check_change("orders", "Refactor the HttpClient"))
        self.assertIn("No assumption matches the description", empty)

    def test_mcp_tool_is_read_only_and_validates_arguments(self):
        self.assertTrue(mcp_transport.BY_NAME["check_change"]["annotations"]["readOnlyHint"])

        def call(arguments):
            status, body = mcp_transport.handle(
                {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                 "params": {"name": "check_change", "arguments": arguments}},
                "Claude MCP", "http://127.0.0.1:8765")
            self.assertEqual(status, 200)
            return body["result"]

        payload = json.loads(call({"project_id": "orders", "description": "Checkout for guests"})["content"][0]["text"])
        self.assertEqual(self.ids(payload)[0], "r-guest")
        self.assertTrue(call({"project_id": "orders"})["isError"])
        self.assertTrue(call({"project_id": "orders", "description": "x", "limit": "8"})["isError"])


if __name__ == "__main__":
    unittest.main()
