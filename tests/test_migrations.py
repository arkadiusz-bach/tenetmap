"""Databases written by earlier versions open with the current code and keep their data.

Each tests/fixtures/schema-N.sql is a dump of a database that the code of schema N created and used
(tests/fixtures/make_schema_fixture.py). Before adding migration N + 1, dump schema N with that script.
"""

import json
import os
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

import agent_hooks
import github_pulls
import store
import team

FIXTURES = Path(__file__).parent / "fixtures"
# Tables that hold what people and agents wrote. A migration may add tables and columns, never change these rows.
TABLES = ("projects", "proposals", "versions", "decisions", "results", "members", "hook_sessions", "github_access")
# What the mirror of tasks as GitHub issues kept, up to schema 3.
MIRROR_TABLES = {"github_config", "github_issues", "github_labels", "github_comments", "github_writes",
                 "github_worker"}


def dumps():
    return {int(path.stem.removeprefix("schema-")): path for path in FIXTURES.glob("schema-*.sql")}


def load(dump, path):
    db = sqlite3.connect(path)
    try:
        db.executescript(dump.read_text(encoding="utf-8"))
    finally:
        db.close()


def snapshot(path):
    """The schema number and every row of the tables in TABLES that exist."""
    db = sqlite3.connect(path)
    try:
        tables = {row[0] for row in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        rows = {name: sorted(map(tuple, db.execute(f"SELECT * FROM {name}"))) for name in TABLES if name in tables}
        return db.execute("PRAGMA user_version").fetchone()[0], rows
    finally:
        db.close()


class MigrationTest(unittest.TestCase):
    def database(self, number):
        """A copy of the dump of schema `number`, which store and team use until the test ends."""
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        path = Path(temp.name) / "map.sqlite3"
        load(dumps()[number], path)
        env = patch.dict(os.environ, {"MAP_DB": str(path)})
        env.start()
        self.addCleanup(env.stop)
        return path

    def test_every_schema_has_a_dump(self):
        # Adding migration N + 1? First run: python3 tests/fixtures/make_schema_fixture.py
        self.assertEqual(sorted(dumps()), list(range(1, store.SCHEMA_VERSION + 1)))

    def test_upgrade_keeps_every_row(self):
        for number in sorted(dumps()):
            with self.subTest(schema=number):
                path = self.database(number)
                version, before = snapshot(path)
                self.assertEqual(version, number)
                store.projects()  # the first connection runs the migrations
                version, after = snapshot(path)
                self.assertEqual(version, store.SCHEMA_VERSION)
                self.assertEqual(set(after), set(TABLES))
                for table, rows in before.items():
                    self.assertEqual(after[table], rows, table)

    def test_upgrade_drops_the_github_mirror_and_its_token(self):
        # Up to schema 3 a project could be mirrored on GitHub as issues. The mirror made its tables when it
        # first ran, so no dump holds them; this is the connection of a project as it stored it.
        path = self.database(3)
        token = "fixture-github-token-0123456789"
        db = sqlite3.connect(path)
        try:
            db.executescript(f"""
                CREATE TABLE github_config(project_id TEXT PRIMARY KEY, repo TEXT NOT NULL,
                    token TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 0, api_url TEXT NOT NULL,
                    settings TEXT NOT NULL DEFAULT '{{}}', state TEXT NOT NULL DEFAULT '{{}}');
                INSERT INTO github_config
                    VALUES('orders','acme/orders','{token}',1,'https://api.github.com','{{}}','{{}}');
                CREATE TABLE github_issues(project_id TEXT NOT NULL, repo TEXT NOT NULL, task_id TEXT NOT NULL,
                    number INTEGER, issue_id INTEGER, url TEXT, pushed TEXT NOT NULL DEFAULT '{{}}',
                    events INTEGER NOT NULL DEFAULT 0, pending TEXT, PRIMARY KEY(project_id, repo, task_id));
                INSERT INTO github_issues(project_id,repo,task_id,number) VALUES('orders','acme/orders','t-retry',7);
                CREATE TABLE github_writes(at REAL NOT NULL);
            """)
        finally:
            db.close()
        self.assertIn(token.encode(), path.read_bytes())
        _, before = snapshot(path)
        store.projects()
        version, after = snapshot(path)
        self.assertEqual(version, store.SCHEMA_VERSION)
        # Schema 5 reads pull requests with a token of its own: the token of the mirror is not carried over.
        self.assertEqual(after, {**before, "github_access": []})
        db = sqlite3.connect(path)
        try:
            tables = {row[0] for row in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        finally:
            db.close()
        self.assertEqual(tables & MIRROR_TABLES, set())
        for file in path.parent.iterdir():  # the database and what SQLite keeps next to it
            self.assertNotIn(token.encode(), file.read_bytes(), file.name)

    def test_current_code_reads_and_continues_old_work(self):
        for number in sorted(dumps()):
            with self.subTest(schema=number):
                self.database(number)
                self.assertEqual([project["id"] for project in store.projects()], ["orders", "notes"])
                for project in store.projects():
                    store.ui_snapshot(project["id"])
                    store.project_rules(project["id"])
                    for item in store.proposals(project["id"]):
                        for version in range(1, item["version"] + 1):
                            store.proposal(item["id"], version)
                drafts = {item["reason"]: item for item in store.proposals("orders")}
                self.assertEqual(drafts["A discount in the cart"]["status"], "approved")
                self.assertEqual(drafts["Courier only"]["status"], "rejected")
                self.assertEqual(store.proposal(drafts["Courier only"]["id"])["feedback"], "We keep the parcel lockers.")
                waiting = drafts["A refund after a refusal, with a description"]
                self.assertEqual((waiting["status"], waiting["version"]), ("pending", 2))
                self.assertEqual(store.proposal(waiting["id"], 1)["review"]["action"], "request_changes")

                data = store.map_data("orders")
                self.assertEqual(data["revision"], 2)
                self.assertEqual([event["event"] for event in data["history"]].count("approved"), 1)
                cart = next(node for node in data["nodes"] if node["id"] == "cart")
                self.assertEqual(cart["assumptions"], ["The discount applies before tax."])
                retry = next(task for task in data["tasks"] if task["id"] == "t-retry")
                self.assertEqual((retry["owner"], retry["result"]), ("Codex MCP", "The payment retry works."))
                self.assertEqual(store.map_data("notes")["name"], "Notes")

                # The owner approves the draft that waited during the upgrade.
                self.assertEqual(store.decide(waiting["id"], 2, "approve", "Ola")["status"], "approved")
                after = store.map_data("orders")
                self.assertEqual(after["revision"], 3)
                self.assertIn("refund", {node["id"] for node in after["nodes"]})

    def test_people_connections_and_sessions_survive(self):
        for number in sorted(dumps()):
            with self.subTest(schema=number):
                self.database(number)
                members = {member["name"]: member for member in team.members()}
                if number == 1:
                    self.assertEqual(members, {})  # schema 2 introduced members
                    continue
                self.assertEqual(team.owner_name(), "Ola")
                self.assertEqual(members["Claude · shop"]["project_id"], "orders")
                self.assertIsNotNone(members["Old script"]["revoked"])
                self.assertEqual(team.authenticate("fixture-agent-token")["name"], "Codex MCP")
                self.assertIsNone(team.authenticate("fixture-unknown-token"))
                questions = store.map_data("orders")["questions"]
                self.assertEqual(questions[0]["answer"], "At most three times.")
                self.assertEqual(store.proposal(questions[0]["draft_id"])["status"], "pending")
                if number >= 3:
                    self.assertEqual([s["session_id"] for s in agent_hooks.sessions("orders")], ["fixture-session"])

    def test_github_connection_and_its_copy_survive(self):
        for number in sorted(dumps()):
            if number < 5:  # schema 5 introduced pull requests at tasks
                continue
            with self.subTest(schema=number):
                self.database(number)
                view = github_pulls.view("orders")
                self.assertEqual((view["connected"], view["login"]), (True, "ola"))
                self.assertEqual([(repo["repo"], repo["pulls"]) for repo in view["repos"]], [("acme/orders", 1)])
                self.assertNotIn("fixture_github_token", json.dumps(view))
                pulls = github_pulls.summary("orders", store.map_data("orders")["tasks"])["tasks"]["t-retry"]
                self.assertEqual([(pull["number"], pull["state"], pull["link"], pull["checks"]["state"],
                                   pull["review"]["state"]) for pull in pulls],
                                 [(7, "open", "title", "success", "changes_requested")])


if __name__ == "__main__":
    unittest.main()
