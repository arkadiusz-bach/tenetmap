"""Project removal is atomic and only affects the selected project."""

from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import sqlite3
import tempfile
import threading
import unittest
from unittest.mock import patch

import store
import team


class ProjectDeletionTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name) / "map.sqlite3"
        env = patch.dict(os.environ, {"MAP_DB": str(self.path)})
        env.start()
        self.addCleanup(env.stop)
        self.addCleanup(store.INITIALIZED.discard, self.path)
        self.project = store.map_data("orders")

    def draft(self, project_id, revision, node_id, project_name=None):
        operation = {"op": "add", "kind": "node", "id": node_id, "values": {"label": node_id}}
        return store.propose(project_id, revision, [operation], "Author", "A new step", project_name=project_name)

    def test_removal_cleans_related_rows_and_preserves_other_projects_and_credentials(self):
        other = self.draft("other", 0, "start", "Another project")
        store.decide(other["id"], 1, "approve", "Reviewer")
        approved = self.draft("orders", self.project["revision"], "first")
        store.decide(approved["id"], 1, "approve", "Reviewer")
        current = store.map_data("orders")
        pending = self.draft("orders", current["revision"], "second")
        for project_id in ("orders", "other"):
            store.create_task(project_id, "work", "Task", "Author",
                              anchors=["first" if project_id == "orders" else "start"])
            store.claim_task(project_id, "work", "Agent")
            store.record_result(project_id, "work", "Agent", "Result", "result-id")
        _, removed_token = team.add_member("agent", "First", project_id="orders")
        _, other_token = team.add_member("agent", "Second", project_id="other")
        _, shared_token = team.add_member("agent", "Shared")
        person, _ = team.add_member("human", "Anna")

        before = store.ui_snapshot("orders")["generation"]
        response = store.delete_project("orders", current["revision"], current["name"])
        self.assertEqual(response, {"deleted_id": "orders"})
        after = store.ui_snapshot("orders", str(before))
        self.assertEqual(after["generation"], before + 1)
        self.assertIsNone(after["project"])
        self.assertEqual([p["id"] for p in after["projects"]], ["other"])
        self.assertEqual([p["id"] for p in after["proposals"]], [other["id"]])
        self.assertEqual(store.proposals("orders"), [])
        for proposal_id in (approved["id"], pending["id"]):
            with self.assertRaises(store.NotFound):
                store.proposal(proposal_id)
        with store._transaction() as db:
            for table in ("versions", "decisions"):
                self.assertEqual([r[0] for r in db.execute(f"SELECT proposal_id FROM {table}")], [other["id"]])
            self.assertEqual([r[0] for r in db.execute("SELECT project_id FROM results")], ["other"])
        self.assertIn(person["id"], [member["id"] for member in team.members()])
        self.assertEqual(team.authenticate(other_token)["project_id"], "other")
        self.assertIsNone(team.authenticate(shared_token)["project_id"])
        self.assertIsNone(team.authenticate(removed_token))
        recreated = self.draft("orders", 0, "fresh", self.project["name"])
        store.decide(recreated["id"], 1, "approve", "Reviewer")
        self.assertIsNone(team.authenticate(removed_token))
        self.assertEqual(store.map_data("orders")["tasks"], [])

    def test_rejected_confirmation_and_stale_revision_leave_state_unchanged(self):
        map_id, name, revision = self.project["id"], self.project["name"], self.project["revision"]
        before = store.ui_snapshot(map_id)
        with self.assertRaisesRegex(ValueError, "The name in the confirmation"):
            store.delete_project(map_id, revision, name + " ")
        with self.assertRaises(store.Conflict):
            store.delete_project(map_id, revision - 1, name)
        with self.assertRaises(store.NotFound):
            store.delete_project("unknown", revision, name)
        self.assertEqual(store.ui_snapshot(map_id), before)

    def test_failure_after_related_deletes_rolls_everything_back(self):
        draft = self.draft("orders", self.project["revision"], "next")
        _, token = team.add_member("agent", "Agent", project_id="orders")
        with store._transaction(True) as db:
            db.execute("CREATE TRIGGER stop_delete BEFORE DELETE ON projects BEGIN SELECT RAISE(ABORT, 'stop'); END")
        before = store.ui_snapshot("orders")
        with self.assertRaises(sqlite3.IntegrityError):
            store.delete_project("orders", self.project["revision"], self.project["name"])
        self.assertEqual(store.ui_snapshot("orders"), before)
        self.assertEqual(store.proposal(draft["id"]), draft)
        self.assertEqual(team.authenticate(token)["project_id"], "orders")

    def test_concurrent_delete_commits_once_and_empty_database_survives_restart(self):
        ready = threading.Barrier(2)
        before = store.ui_snapshot("orders")["generation"]

        def remove():
            ready.wait(timeout=10)
            try:
                return store.delete_project("orders", self.project["revision"], self.project["name"])["deleted_id"]
            except store.NotFound:
                return "missing"

        with ThreadPoolExecutor(2) as pool:
            attempts = [pool.submit(remove) for _ in range(2)]
            self.assertCountEqual([future.result() for future in attempts], ["orders", "missing"])
        store.INITIALIZED.discard(self.path)
        after = store.ui_snapshot("orders")
        self.assertEqual(after["generation"], before + 1)
        self.assertIsNone(after["project"])
        self.assertEqual(after["projects"], [])
