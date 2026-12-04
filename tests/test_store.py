"""Domain acceptance tests, with a separate on-disk database per test."""

from concurrent.futures import ThreadPoolExecutor
import multiprocessing
import os
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import patch

import store
import team


def rename(kind, key, label):
    return {"op": "update", "kind": kind, "id": key, "values": {"label": label}}


def add_node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"label": label, **values}}


def claim_after_reading_task_list(actor, barrier, results):
    task = next(t for t in store.list_work("orders", status="todo") if t["id"] == "t-retry")
    barrier.wait(timeout=15)  # Both clients have seen the same available task before either claims it.
    try:
        claimed = store.claim_task("orders", task["id"], actor)
    except store.Conflict:
        results.put((actor, "conflict"))
    else:
        results.put((actor, claimed["owner"]))


class MapReviewTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        env = patch.dict(os.environ, {"MAP_DB": str(Path(directory.name) / "map.sqlite3")})
        env.start()
        self.addCleanup(env.stop)
        self.initial = store.map_data("orders")

    def suggest(self, *operations):
        revision = store.map_data("orders")["revision"]
        return store.propose("orders", revision, list(operations), "Codex", "A change of the process")

    def accept(self, draft):
        return store.decide(draft["id"], draft["version"], "approve", "Anna")

    def test_revision_and_decision_are_bound_to_one_reviewed_version(self):
        edit = rename("edge", "e-declined", "Refusal")
        draft = self.suggest(edit)
        self.assertEqual(self.initial, store.map_data("orders"))
        store.decide(draft["id"], 1, "request_changes", "Anna", "Make the label more precise.")
        with self.assertRaises(store.Conflict):
            self.accept(draft)
        updated = rename("edge", "e-declined", "Payment declined")
        with self.assertRaises(PermissionError):
            store.propose("orders", 1, [updated], "Claude", "A correction", draft["id"], 1)
        second = store.propose("orders", 1, [updated], "Codex", "A correction", draft["id"], 1)
        with self.assertRaises(store.Conflict):
            self.accept(draft)
        self.assertEqual(self.initial, store.map_data("orders"))
        self.accept(second)
        prior = store.proposal(draft["id"], 1)
        self.assertEqual(prior["operations"], [edit])
        self.assertEqual(prior["feedback"], "Make the label more precise.")
        event = store.map_data("orders")["history"][-1]
        self.assertEqual((event["version"], event["author"], event["reviewer"]), (2, "Codex", "Anna"))
        self.assertEqual(event["changes"], second["changes"])

    def test_archived_movement_diagram_uses_its_base_revision(self):
        card = self.initial["nodes"][0]
        move = self.suggest({"op": "update", "kind": "node", "id": card["id"], "values": {"x": card["x"] + 250}})
        self.assertNotIn("diagram_base", store.proposal(move["id"], include_diagram=True))
        self.accept(move)
        self.accept(self.suggest(add_node("later", "A later step")))
        base = store.proposal(move["id"], include_diagram=True)["diagram_base"]
        self.assertEqual(base["revision"], self.initial["revision"])
        for field in ("nodes", "edges"):
            self.assertCountEqual(base[field], self.initial[field])
        self.assertNotIn("diagram_base", store.proposal(move["id"]))
        self.assertEqual(store.map_data("orders")["revision"], self.initial["revision"] + 2)

    def test_stale_rebase_requires_review_and_accepts_exactly_once(self):
        first = self.suggest(rename("node", "cart", "Cart control"))
        second = self.suggest(rename("node", "cart", "Cart review"))
        self.accept(first)
        with self.assertRaises(store.Conflict):
            self.accept(second)
        current = store.map_data("orders")
        rebased = store.decide(second["id"], 1, "rebase", "Anna")
        self.assertEqual(rebased["version"], 2)
        self.assertEqual(rebased["base_revision"], 2)
        self.assertEqual(rebased["changes"][0]["before"]["label"], "Cart control")
        self.assertEqual(current, store.map_data("orders"))
        with self.assertRaises(store.Conflict):
            self.accept(second)
        self.accept(rebased)
        with self.assertRaises(store.Conflict):
            self.accept(rebased)
        data = store.map_data("orders")
        self.assertEqual(data["revision"], 3)
        self.assertEqual(len(data["history"]), 2)

    def test_new_map_unpublished_and_id_collision_requires_new_id(self):
        node = add_node("start", "Start")
        args = dict(project_id="returns", base_revision=0, operations=[node], reason="A new diagram",
                    project_name="Returns")
        draft = store.propose(author="Codex", **args)
        conflict = store.propose(author="Claude", **args)
        self.assertFalse(any(x["id"] == "returns" for x in store.projects()))
        store.decide(draft["id"], 1, "reject", "Anna")
        self.assertFalse(any(x["id"] == "returns" for x in store.projects()))
        retry = store.propose(author="Codex", **args)
        self.accept(retry)
        with self.assertRaises(store.Conflict):
            self.accept(conflict)
        with self.assertRaises(store.Conflict):
            store.decide(conflict["id"], 1, "rebase", "Anna")
        self.assertEqual(store.map_data("returns")["revision"], 1)
        self.assertEqual(len(store.projects()), 2)

    def test_atomic_validation_of_graph_and_task_anchors(self):
        broken = {"op": "add", "kind": "edge", "id": "bad",
                  "values": {"source": "added", "target": "missing"}}
        with self.assertRaises(ValueError):
            self.suggest(add_node("added", "Step"), broken)
        cyclic = [add_node("a", "Group A", type="group", parent="b"),
                  add_node("b", "Group B", type="group", parent="a")]
        with self.assertRaisesRegex(ValueError, "cycle"):
            self.suggest(*cyclic)
        anchor = {"op": "update", "kind": "task", "id": "t-copy", "values": {"anchors": ["missing"]}}
        with self.assertRaises(ValueError):
            self.suggest(anchor)
        self.assertEqual(store.proposals(), [])
        self.assertEqual(store.map_data("orders"), self.initial)

    def test_cascade_with_explicit_reattachment_is_reviewed_and_preserves_task(self):
        group = add_node("group", "Payment", type="group")
        move = {"op": "update", "kind": "node", "id": "declined", "values": {"parent": "group"}}
        self.accept(self.suggest(group, move))
        remove = {"op": "remove", "kind": "node", "id": "group"}
        reattach = {"op": "update", "kind": "task", "id": "t-copy", "values": {"anchors": ["method"]}}
        draft = self.suggest(remove, reattach)
        changes = {c["id"]: c for c in draft["changes"]}
        self.assertEqual(set(changes), {"group", "declined", "e-declined", "t-retry", "t-copy"})
        self.assertEqual(changes["t-copy"]["before"]["anchors"], ["declined", "e-declined"])
        self.assertEqual(changes["t-copy"]["after"]["anchors"], ["method"])
        self.assertEqual(changes["t-retry"]["after"]["anchors"], ["payment"])
        self.assertIsNone(changes["e-declined"]["after"])
        self.assertEqual(store.get_element_context("orders", "declined")["group_paths"], {"declined":["group"]})
        self.accept(draft)
        work = {t["id"]: t for t in store.list_work("orders")}
        self.assertEqual(work["t-copy"]["owner"], "Claude")
        self.assertEqual(work["t-copy"]["anchors"], ["method"])
        with self.assertRaises(store.NotFound):
            store.get_element_context("orders", "declined")

    def test_concurrent_claim_and_result_replay(self):
        actors = ["A", "B", "C", "D"]
        barrier = threading.Barrier(len(actors))
        def claim(actor):
            barrier.wait(timeout=10)
            try:
                return store.claim_task("orders", "t-retry", actor)["owner"]
            except store.Conflict:
                return None

        with ThreadPoolExecutor(max_workers=len(actors)) as executor:
            winners = [owner for owner in executor.map(claim, actors) if owner is not None]
        self.assertEqual(len(winners), 1)
        owner = winners[0]
        self.assertEqual(store.claim_task("orders", "t-retry", owner)["claimed_revision"], 1)
        with self.assertRaises(PermissionError):
            store.record_result("orders", "t-retry", "outsider", "Done", "r1")
        for _ in range(2):
            result = store.record_result("orders", "t-retry", owner, "Done", "r1")
            self.assertEqual(result["status"], "review")
        with self.assertRaises(store.Conflict):
            store.record_result("orders", "t-retry", owner, "Another result", "r1")
        self.assertEqual([x["event"] for x in store.map_data("orders")["history"]],
                         ["task_claimed", "task_result"])

    def test_only_one_process_can_claim_a_task_after_both_have_listed_it(self):
        context = multiprocessing.get_context("spawn")
        actors = ["Codex MCP", "Claude MCP"]
        barrier = context.Barrier(len(actors))
        results = context.Queue()
        self.addCleanup(results.close)
        workers = [context.Process(target=claim_after_reading_task_list, args=(actor, barrier, results))
                   for actor in actors]
        for worker in workers:
            worker.start()
        try:
            for worker in workers:
                worker.join(timeout=30)
                self.assertEqual(worker.exitcode, 0)
            outcomes = dict(results.get(timeout=5) for _ in workers)
        finally:
            for worker in workers:
                if worker.is_alive():
                    worker.terminate()
                worker.join(timeout=5)
                worker.close()

        task = next(t for t in store.list_work("orders") if t["id"] == "t-retry")
        owner = task["owner"]
        self.assertIn(owner, actors)
        loser = next(actor for actor in actors if actor != owner)
        self.assertEqual(outcomes, {owner: owner, loser: "conflict"})
        self.assertEqual(task["status"], "in_progress")
        self.assertEqual(store.claim_task("orders", "t-retry", owner), task)
        with self.assertRaises(store.Conflict):
            store.claim_task("orders", "t-retry", loser)
        claims = [event for event in store.map_data("orders")["history"] if event["event"] == "task_claimed"]
        self.assertEqual([(event["task_id"], event["actor"]) for event in claims], [("t-retry", owner)])

    def test_dependency_validation_and_idempotent_task_creation(self):
        with self.assertRaises(ValueError):
            store.create_task("orders", "q", "Control", "Codex", ["q"])
        with self.assertRaises(ValueError):
            store.create_task("orders", "q", "Control", "Codex", ["unknown"])
        for _ in range(2):
            store.create_task("orders", "q", "Control", "Codex", ["t-auth"], anchors=["payment"])
        with self.assertRaises(store.Conflict):
            store.claim_task("orders", "q", "B")
        # Only a person closes a task: the agent submits a result and the reviewer accepts it.
        store.record_result("orders", "t-auth", "Codex", "The authorization result is checked", "r-auth")
        with self.assertRaises(store.Conflict):
            store.claim_task("orders", "q", "B")
        team.review_task("orders", "t-auth", "Anna", "accept")
        self.assertEqual(store.claim_task("orders", "q", "B")["owner"], "B")
        self.assertEqual(sum(t["id"] == "q" for t in store.list_work("orders")), 1)

    def test_changed_task_is_not_replaced_by_a_stale_cascade(self):
        # t-copy hangs only on declined, so the same draft moves it before the node disappears.
        draft = self.suggest({"op": "remove", "kind": "node", "id": "declined"},
                             {"op": "update", "kind": "task", "id": "t-copy", "values": {"anchors": ["payment"]}})
        store.claim_task("orders", "t-retry", "Anna")
        with self.assertRaises(store.Conflict):
            self.accept(draft)
        self.assertEqual(store.map_data("orders")["revision"], 1)
        current = store.decide(draft["id"], 1, "rebase", "Anna")
        self.accept(current)
        task = store.list_work("orders", owner="Anna", status="in_progress")[0]
        self.assertEqual(task["anchors"], ["payment"])
        self.assertEqual(task["claimed_assumptions"]["payment"]["revision"], 1)

    def test_every_new_task_is_pinned_to_the_map_and_stays_pinned(self):
        with self.assertRaisesRegex(ValueError, "Pin the task"):
            store.create_task("orders", "loose", "Without a place", "Codex")
        with self.assertRaisesRegex(ValueError, "not on the map: ghost"):
            store.create_task("orders", "loose", "Without a place", "Codex", anchors=["payment", "ghost"])
        task = store.create_task("orders", "pinned", "On the map", "Codex", anchors=["declined"])
        self.assertEqual(task["anchors"], ["declined"])
        with self.assertRaisesRegex(ValueError, "Tasks (pinned, t-copy|t-copy, pinned) would lose"):
            self.suggest({"op": "remove", "kind": "node", "id": "declined"})
        with self.assertRaisesRegex(ValueError, "Tasks pinned would lose"):
            self.suggest({"op": "update", "kind": "task", "id": "pinned", "values": {"anchors": []}})

    def test_task_work_log_keeps_comments_with_status(self):
        store.claim_task("orders", "t-retry", "Codex")
        store.comment_task("orders", "t-retry", "Codex", "I checked the limits of the gateway.", "finding")
        store.update_task("orders", "t-retry", "Codex", status="blocked", note="The API key is missing.")
        with self.assertRaises(ValueError):
            store.comment_task("orders", "t-retry", "Codex", "x", "gossip")
        with self.assertRaises(ValueError):
            store.comment_task("orders", "t-retry", "Codex", "   ")
        with self.assertRaises(ValueError):
            store.comment_task("orders", "t-retry", "Codex", "Long", "progress", minutes=0)
        store.comment_task("orders", "t-retry", "Anna", "Please add a limit of attempts too.", "comment")
        timed = store.comment_task("orders", "t-retry", "Codex", "Tests", "progress", minutes=25)
        self.assertEqual(timed["id"], "t-retry")
        last = store.map_data("orders")["history"][-1]
        self.assertEqual((last["actor"], last["minutes"], last["status"]), ("Codex", 25, "blocked"))
        log = [(e["event"], e.get("kind"), e.get("comment") or e.get("note"), e.get("status") or e.get("after"))
               for e in store.map_data("orders")["history"] if e.get("task_id") == "t-retry"]
        self.assertEqual(log[1:3], [("task_comment", "finding", "I checked the limits of the gateway.", "in_progress"),
                                    ("task_updated", None, "The API key is missing.", "blocked")])

    def test_claim_keeps_assumptions_snapshot_through_revision(self):
        task = store.claim_task("orders", "t-retry", "A")
        baseline = task["claimed_assumptions"]["payment"]
        self.accept(self.suggest({"op": "update", "kind":"node", "id":"payment",
                                  "values":{"assumptions":["The server confirms the authorization."]}}))
        context = store.get_element_context("orders", "payment")
        self.assertEqual(context["assumptions"]["revision"], 2)
        self.assertNotEqual(baseline["values"], context["assumptions"]["values"])
        assigned = next(t for t in context["tasks"] if t["id"] == "t-retry")
        self.assertEqual(assigned["claimed_assumptions"]["payment"], baseline)


if __name__ == "__main__":
    unittest.main()
