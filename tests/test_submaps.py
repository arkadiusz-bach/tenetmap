"""Review and read nested flows and ordered sequence data through the MCP contract."""
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import agent_panel
import mcp_transport
import store
from seed import payment_sequence, payment_submap


class SubmapTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(directory.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)

    def call(self, tool, args):
        _, response = mcp_transport.handle({
            "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": tool, "arguments": args},
        }, "Codex", "http://127.0.0.1:8765")
        result = response["result"]
        text = result["content"][0]["text"]
        if result.get("isError"):
            raise ValueError(text)
        return json.loads(text)

    def suggest(self, *ops):
        return self.call("propose_map_change", {
            "project_id": "orders", "base_revision": store.map_data("orders")["revision"],
            "reason": "An edit of a subdiagram", "operations": list(ops),
        })

    def submap(self, parent_id=None):
        args = {"project_id": "orders"}
        if parent_id is not None:
            args["parent_id"] = parent_id
        return self.call("get_submap", args)

    def context(self, id):
        return self.call("get_element_context", {"project_id": "orders", "element_id": id})

    def test_catalog_preserves_root_and_parents_after_review(self):
        project = {"project_id": "orders"}
        root = dict(id=None, label="Main map", kind="flow", parent_id=None, tags=[], actors=[])

        def catalog():
            return self.call("list_project_diagrams", project)

        def diagram(key, kind, parent):
            return dict(op="add", kind="node", id=key,
                        values=dict(label=key, type="diagram", diagram_kind=kind, parent=parent))

        default = catalog()
        ordinary = dict(id="authorize", label="Authorization", kind="flow", parent_id=None, tags=[], actors=[])
        self.assertEqual(default, dict(project, main_diagram_id=None, diagrams=[root, ordinary]))
        initial = self.suggest(diagram("billing", "flow", "cart"), diagram("auth", "sequence", "billing"))
        self.assertEqual(catalog(), default)
        store.decide(initial["id"], 1, "approve", "Anna")
        for result in (catalog(), self.call("get_project_map", project), self.call("get_project_map", dict(project, max_depth=0))):
            self.assertIsNone(result["main_diagram_id"])
            self.assertEqual(result["diagrams"], [root, dict(id="cart", label="Cart check", kind="flow", parent_id=None, tags=[], actors=[]),
                                                   ordinary, dict(id="billing", label="billing", kind="flow", parent_id="cart", tags=[], actors=[]),
                                                   dict(id="auth", label="auth", kind="sequence", parent_id="billing", tags=[], actors=[])])
        self.assertEqual(self.context("auth")["group_paths"]["auth"], ["cart", "billing"])
        move = self.suggest(dict(op="update", kind="node", id="auth", values=dict(parent=None)))
        remove = self.suggest(dict(op="remove", kind="node", id="billing"))
        store.decide(move["id"], 1, "approve", "Anna")
        with self.assertRaises(store.Conflict):
            store.decide(remove["id"], 1, "approve", "Anna")
        self.assertIsNone(catalog()["diagrams"][-1]["parent_id"])

    def test_node_tags_are_canonical_in_directory_and_mcp_reads(self):
        project = {"project_id": "orders"}
        init = self.suggest(dict(op="add", kind="node", id="flow-tags", values={
            "type": "diagram", "diagram_kind": "flow", "label": "Checkout flow", "tags": ["  Checkout ", "LOGIC", "checkout"]
        }), dict(op="update", kind="node", id="cart", values={"tags": [" logic "] * 32}))
        store.decide(init["id"], 1, "approve", "Anna")
        catalog = self.call("list_project_diagrams", project)
        self.assertEqual([d["tags"] for d in catalog["diagrams"]], [[], [], ["Checkout", "LOGIC"]])
        self.assertEqual(self.context("cart")["element"]["tags"], ["logic"])
        for tags in (["  "], ["a" * 49], [3], ["t"] * 33, "tag", None):
            with self.subTest(tags=tags), self.assertRaises(ValueError):
                self.suggest(dict(op="update", kind="node", id="cart", values={"tags": tags}))
        with self.assertRaises(ValueError):
            self.suggest(dict(op="update", kind="edge", id="e-cart", values={"tags": ["cart"]}))
        clear = self.suggest(dict(op="update", kind="node", id="flow-tags", values={"tags": []}),
                             dict(op="update", kind="node", id="cart", values={"tags": ["a" * 48]}))
        store.decide(clear["id"], 1, "approve", "Anna")
        self.assertEqual(self.call("list_project_diagrams", project)["diagrams"][-1]["tags"], [])
        self.assertEqual(self.context("cart")["element"]["tags"], ["a" * 48])

    def test_process_actors_round_trip_independently_of_task_owner_and_tags(self):
        project = {"project_id": "orders"}
        legacy = self.context("authorize")["element"]
        self.assertNotIn("actors", legacy)
        patch = dict(op="update", kind="node", id="authorize", values={
            "actors": ["  Customer", "Shop ", "customer", "Payment service"], "tags": ["logic"],
        })
        draft = self.suggest(patch)
        self.assertEqual(self.context("authorize")["element"], legacy)
        store.decide(draft["id"], 1, "approve", "Anna")
        actors = ["Customer", "Shop", "Payment service"]
        for result in (self.call("get_project_map", project),
                       self.call("get_project_map", dict(project, max_depth=0))):
            accepted = next(n for n in result["nodes"] if n["id"] == "authorize")
            self.assertEqual(accepted["actors"], actors)
            self.assertEqual(accepted["tags"], ["logic"])
            self.assertEqual(accepted["owner"], legacy["owner"])
            self.assertEqual(accepted["label"], legacy["label"])
        directory = self.call("list_project_diagrams", project)["diagrams"]
        self.assertEqual(directory[0]["actors"], [])
        self.assertEqual(next(d["actors"] for d in directory if d["id"] == "authorize"), actors)
        other = self.suggest(dict(op="update", kind="node", id="authorize", values={"tags": [], "owner": "Anna"}))
        store.decide(other["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("authorize")["element"]["actors"], actors)
        for invalid in ("Shop", [" "], [False], ["a" * 49], ["Shop"] * 33):
            with self.subTest(invalid=invalid), self.assertRaises(ValueError):
                self.suggest(dict(op="update", kind="node", id="authorize", values={"actors": invalid}))
        clear = self.suggest(dict(op="update", kind="node", id="authorize", values={"actors": []}))
        store.decide(clear["id"], 1, "approve", "Anna")
        self.assertNotIn("actors", self.context("authorize")["element"])

    def test_global_assumptions_from_containment_and_typed_edges(self):
        def node(key, label, kind, parent=None, **extra):
            return dict(op="add", kind="node", id=key, values=dict(type=kind, label=label, parent=parent, **extra))

        def edge(key, source, target, relation="assumption"):
            return dict(op="add", kind="edge", id=key, values=dict(source=source, target=target, relation=relation))

        # A collection keeps its Polish name too: "Założenia" means "Assumptions".
        draft = self.suggest(
            node("rules", "  PROJECT ASSUMPTIONS  ", "action"), node("other", "Rules of the whole project", "diagram", diagram_kind="assumptions"),
            node("note", "Offline work", "note", parent="cart"), node("rule", "Currency", "assumption", parent="rules"),
            node("local-set", "Assumptions", "diagram", parent="cart", diagram_kind="assumptions"),
            node("local-rule", "A local condition", "assumption", parent="local-set"),
            node("ordinary", "Other", "note"), node("nested", "Założenia", "action", parent="cart"),
            node("nested-entry", "A local assumption", "assumption", parent="nested"),
            node("flow", "Assumptions", "diagram", diagram_kind="flow"), node("flow-entry", "Inside a flow", "assumption", parent="flow"),
            edge("a", "note", "rules"), edge("b", "rules", "note"), edge("c", "other", "note"),
            edge("d", "rule", "rules"), edge("e", "ordinary", "local-set"), edge("f", "rules", "ordinary", relation=None),
            edge("loop", "rules", "rules"),
        )
        self.assertEqual(self.context("cart")["project_assumptions"], [])
        store.decide(draft["id"], 1, "approve", "Anna")
        expected = [dict(id="note", label="Offline work", description=""), dict(id="rule", label="Currency", description="")]
        for result in (store.map_data("orders"), self.submap("cart"), self.context("a")):
            self.assertEqual(result["project_assumptions"], expected)
        directory = {d["id"]: d for d in self.call("list_project_diagrams", {"project_id": "orders"})["diagrams"]}
        self.assertEqual(directory["rules"]["kind"], "assumptions")
        self.assertEqual(directory["nested"]["kind"], "assumptions")
        self.assertEqual(directory["flow"]["kind"], "flow")
        self.assertEqual(self.context("note")["element"]["type"], "note")
        self.assertEqual(self.context("e")["element"]["relation"], "assumption")
        self.assertNotIn("relation", self.context("f")["element"])
        detach = self.suggest(*[dict(op="update", kind="edge", id=k, values={"relation": None}) for k in ("a", "b", "c")])
        store.decide(detach["id"], 1, "approve", "Anna")
        self.assertEqual(store.map_data("orders")["project_assumptions"], [expected[1]])
        for relation in ("dependency", False, {}):
            with self.subTest(relation=relation), self.assertRaises(ValueError):
                self.suggest(edge("invalid", "note", "cart", relation=relation))
        demo, = agent_panel.demo_ops(store.map_data("orders"), "ordinary", "Link to assumptions rules")
        self.assertEqual(demo["values"], dict(source="ordinary", target="rules", relation="assumption", label=""))

    def test_named_assumptions_and_sequence_round_trip_without_hiding_children(self):
        def add(key, kind, **values):
            return dict(op="add", kind="node", id=key, values=dict(type=kind, label=key, **values))

        def change(key, **values):
            return dict(op="update", kind="node", id=key, values=values)

        sequence = payment_sequence()
        draft = self.suggest(
            add("rules", "diagram", diagram_kind="assumptions"), add("seq", "diagram", diagram_kind="sequence", sequence=sequence),
            add("entry", "assumption", parent="rules", description="The project works offline."),
            add("local", "assumption", parent="entry"), add("rule-root", "assumption"),
        )
        store.decide(draft["id"], 1, "approve", "Anna")
        nested = self.suggest(add("nested-diagram", "diagram", diagram_kind="flow", parent="rules"))
        store.decide(nested["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("seq")["element"]["sequence"], sequence)
        self.assertEqual([n["id"] for n in self.submap("rules")["nodes"]], ["entry", "nested-diagram"])
        self.assertEqual(self.context("local")["project_assumptions"],
                         [dict(id="entry", label="entry", description="The project works offline."),
                          dict(id="rule-root", label="rule-root", description="")])
        test_map = store.map_data("orders")
        rule, = agent_panel.demo_ops(test_map, None, "Add assumption Privacy", "rules")
        self.assertEqual(rule["values"]["parent"], "rules")
        for op in [add("no-kind", "diagram"), add("nested", "diagram", diagram_kind="flow", parent="seq"),
                   add("bad-type", "diagram", diagram_kind="other"), change("cart", is_main=False),
                   change("cart", diagram_kind="flow"), change("rules", is_main=1), change("rules", is_main=None),
                   change("cart", parent="rules"), change("cart", parent="seq"),
                   change("rules", diagram_kind="sequence"), change("seq", diagram_kind="flow")]:
            with self.subTest(op=op), self.assertRaises(ValueError):
                self.suggest(op)
        moved = self.suggest(change("entry", parent="cart"), change("nested-diagram", parent="cart"), change("rules", diagram_kind="sequence"),
                             change("seq", diagram_kind="flow", sequence=None))
        store.decide(moved["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("local")["group_paths"]["local"], ["cart", "entry"])
        self.assertEqual([n["id"] for n in self.context("local")["project_assumptions"]], ["rule-root"])

    def test_root_assumptions_follow_accepted_nodes_across_mcp_reads(self):
        project = {"project_id": "orders"}
        global_rule = {"id": "offline", "label": "Offline mode", "description": "The data stays local."}
        draft = self.suggest(
            dict(op="add", kind="node", id="offline", values=dict(type="assumption", label=global_rule["label"], description=global_rule["description"])),
            dict(op="add", kind="node", id="memo", values=dict(type="note", label="Glossary")),
            dict(op="add", kind="node", id="local-rule", values=dict(type="assumption", label="Limit", parent="authorize")),
        )
        self.assertEqual(self.context("cart")["project_assumptions"], [])
        store.decide(draft["id"], 1, "approve", "Anna")
        for result in (self.call("get_project_map", project), self.call("get_project_map", dict(project, max_depth=0)),
                       self.submap(), self.submap("authorize"), self.context("authorize-check"), self.context("e-cart")):
            self.assertEqual(result["project_assumptions"], [global_rule])
        for node in ("memo", "offline", "local-rule"):
            self.assertEqual(self.context(node)["edges"], [])

        moved = self.suggest(dict(op="update", kind="node", id="offline", values={"parent": "memo"}))
        store.decide(moved["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("offline")["project_assumptions"], [])
        self.assertEqual(self.submap("memo")["nodes"][0]["id"], "offline")

    def test_grouped_rules_follow_their_collection_and_reviewed_type(self):
        def add(key, kind, parent=None, label=None):
            return dict(op="add", kind="node", id=key, values=dict(type=kind, label=label or key, parent=parent))

        draft = self.suggest(
            add("global", "group", label=" General Assumptions "), add("group", "group", "global"),
            add("subgroup", "group", "group"), add("rule", "action", "subgroup"),
            add("action", "action", "group"), add("action-group", "group", "action"),
            add("action-rule", "assumption", "action-group"), add("local", "group", "group", "Assumptions"),
            add("local-group", "group", "local"), add("local-rule", "assumption", "local-group"),
        )
        store.decide(draft["id"], 1, "approve", "Anna")
        correction = self.suggest(dict(op="update", kind="node", id="rule", values={"type": "assumption"}))
        self.assertEqual(self.submap("global")["project_assumptions"], [])
        store.decide(correction["id"], 1, "approve", "Anna")
        for result in (self.call("get_project_map", {"project_id": "orders", "max_depth": 0}),
                       self.submap(), self.submap("subgroup"), self.context("rule")):
            self.assertEqual([rule["id"] for rule in result["project_assumptions"]], ["rule"])

    def test_blocked_end_is_explicit_and_survives_review(self):
        project = {"project_id": "orders"}
        draft = self.suggest(
            dict(op="add", kind="node", id="stop", values=dict(type="blocked_end", label="Closing", parent="cart")),
            dict(op="add", kind="node", id="normal", values=dict(type="end", label="Blocker", parent="cart")),
        )
        store.decide(draft["id"], 1, "approve", "Anna")
        for result in (self.call("get_project_map", project), self.submap("cart")):
            types = {node["id"]: node["type"] for node in result["nodes"]}
            self.assertEqual(types["stop"], "blocked_end")
            self.assertEqual(types["normal"], "end")
        change = self.suggest(dict(op="update", kind="node", id="normal", values={"type": "blocked_end"}))
        self.assertEqual(self.context("normal")["element"]["type"], "end")
        store.decide(change["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("normal")["element"]["type"], "blocked_end")

    def test_demo_can_start_a_new_map_with_one_independent_vertex(self):
        operations = agent_panel.demo_ops({}, None, "Add node Concept")
        draft = self.call("propose_map_change", dict(project_id="concept", project_name="Concept",
                          operations=operations, reason="Start with the concept", base_revision=0))
        store.decide(draft["id"], 1, "approve", "Anna")
        map_ = self.call("get_project_map", {"project_id": "concept"})
        first, = map_["nodes"]
        self.assertEqual(first["label"], "Concept")
        self.assertEqual(map_["edges"], [])
        note, = agent_panel.demo_ops(map_, None, "Add note Glossary", first["id"])
        self.assertEqual((note["values"]["type"], note["values"]["parent"]), ("note", first["id"]))
        # The demo understands its commands in Polish too, whatever the language of the request.
        rule, = agent_panel.demo_ops(map_, first["id"], "Dodaj założenie Prywatność", first["id"])
        self.assertEqual((rule["values"]["type"], rule["values"]["parent"]), ("assumption", None))
        step, link = agent_panel.demo_ops(map_, first["id"], "Dodaj krok Uzgodnienie")
        self.assertEqual((link["values"]["source"], link["values"]["target"]), (first["id"], step["id"]))

    def test_sequence_round_trip_and_review_isolation(self):
        sequence = payment_sequence()
        sequence["messages"].insert(1, {"from": "Operator", "to": "Operator", "label": "Verify the amount"})
        op = dict(op="update", kind="node", id="cart", values={"sequence": sequence})
        self.assertNotIn("sequence", self.context("cart")["element"])
        draft = self.suggest(op)
        self.assertNotIn("sequence", self.context("cart")["element"])
        store.decide(draft["id"], 1, "reject", "Anna")
        self.assertNotIn("sequence", self.context("cart")["element"])

        draft = self.suggest(op)
        delta, = draft["changes"]
        self.assertNotIn("sequence", delta["before"])
        self.assertEqual(delta["after"]["sequence"], sequence)
        store.decide(draft["id"], 1, "approve", "Anna")
        self.assertEqual(self.context("cart")["element"]["sequence"], sequence)
        clear = self.suggest(dict(op="update", kind="node", id="cart", values={"sequence": None}))
        self.assertEqual(clear["changes"][0]["before"]["sequence"], sequence)
        store.decide(clear["id"], 1, "approve", "Anna")
        self.assertNotIn("sequence", self.context("cart")["element"])
        with self.assertRaisesRegex(ValueError, "has no changes"):
            self.suggest(dict(op="update", kind="node", id="cart", values={"sequence": None}))

    def test_malformed_nested_shapes_and_domain_limits_are_rejected(self):
        p = ["Shop", "Bank"]
        message = {"from": "Shop", "to": "Bank", "label": "Request"}
        invalid = [
            {"participants": p, "messages": [dict(message, extra=True)]},
            {"participants": p, "messages": [{"from": "Shop", "to": "Bank"}]},
            {"participants": p, "messages": [dict(message, label={})]},
            {"participants": p, "messages": [dict(message, to="Unknown")]},
            {"participants": p, "messages": [dict(message, label="\u200b\u2003")]},
            {"participants": p, "messages": [dict(message, label="a" * 161)]},
            {"participants": p, "messages": [], "extra": 0},
            {"participants": p, "messages": []},
            {"participants": p, "messages": [message] * 41},
            {"participants": ["Bank", "Bank "], "messages": [message]},
            {"participants": ["Bank", "\u2002"], "messages": [message]},
            {"participants": ["Bank", "a" * 61], "messages": [message]},
            {"participants": ["Bank"], "messages": [message]},
            {"participants": [f"Participant {i}" for i in range(9)], "messages": [message]},
        ]
        for sequence in invalid:
            with self.subTest(sequence=sequence), self.assertRaises(ValueError):
                self.suggest(dict(op="update", kind="node", id="cart", values={"sequence": sequence}))
        with self.assertRaises(ValueError):
            self.suggest(dict(op="update", kind="edge", id="e-cart", values={"sequence": payment_sequence()}))
        self.assertEqual(store.proposals(), [])

    def test_submap_scope_breadcrumbs_and_cross_level_edges(self):
        root = self.submap()
        self.assertEqual(root["breadcrumbs"], [])
        self.assertEqual(root["child_counts"]["authorize"], 3)
        children, edges = payment_submap()
        inner = self.submap("authorize")
        self.assertEqual(inner["nodes"], children)
        self.assertEqual(inner["edges"], edges)
        self.assertEqual(inner["breadcrumbs"], [{"id": "authorize", "label": "Authorization"}])
        self.assertEqual(self.context("authorize")["element"]["sequence"], payment_sequence())
        self.assertEqual(inner["boundary_edges"], [])
        self.assertEqual(self.submap("authorize-check")["nodes"], [])
        with self.assertRaisesRegex(ValueError, "not found"):
            self.submap("e-cart")

        child = dict(op="add", kind="node", id="bank-check", values={"label": "Check the limit",
                                                                     "parent": "authorize-check"})
        boundary = dict(op="add", kind="edge", id="bank-out",
                        values={"source": "bank-check", "target": "authorize-result"})
        draft = self.suggest(child, boundary)
        store.decide(draft["id"], 1, "approve", "Anna")
        leaf = self.submap("authorize-check")
        self.assertEqual([x["id"] for x in leaf["breadcrumbs"]], ["authorize", "authorize-check"])
        self.assertEqual([x["id"] for x in leaf["nodes"]], ["bank-check"])
        self.assertEqual(leaf["edges"], [])
        self.assertEqual([e["id"] for e in leaf["boundary_edges"]], ["bank-out"])
        self.assertEqual(self.submap("authorize")["child_counts"]["authorize-check"], 1)

    def test_arbitrary_parent_cycle_move_and_cascade(self):
        def move(id, parent):
            return dict(op="update", kind="node", id=id, values={"parent": parent})

        with self.assertRaisesRegex(ValueError, "cycle"):
            self.suggest(move("authorize", "authorize-result"))
        with self.assertRaisesRegex(ValueError, "not found"):
            self.suggest(move("authorize", "missing"))
        draft = self.suggest(move("authorize-request", "cart"), dict(op="remove", kind="node", id="authorize"))
        removed = {x["id"] for x in draft["changes"] if x["after"] is None}
        self.assertTrue({"authorize", "authorize-check", "authorize-result",
                         "e-authorize-check", "e-authorize-result"}.issubset(removed))
        self.assertNotIn("authorize-request", removed)
        store.decide(draft["id"], 1, "approve", "Anna")
        self.assertEqual(self.submap("cart")["nodes"][0]["id"], "authorize-request")
        task = next(t for t in store.map_data("orders")["tasks"] if t["id"] == "t-auth")
        self.assertEqual(task["anchors"], ["payment"])
