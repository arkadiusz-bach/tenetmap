"""People, agent connections and the owner's decisions on tasks (team.py), down to MCP and HTTP."""

from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import tempfile
import threading
import unittest
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from unittest.mock import patch

import mcp_transport
import server
import store
import team
from scripts.mcp_client import Client


def update(key, kind="node", **values):
    return {"op": "update", "kind": kind, "id": key, "values": values}


class Database(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name) / "map.sqlite3"
        env = patch.dict(os.environ, {"MAP_DB": str(self.path)})
        env.start()
        self.addCleanup(env.stop)
        self.initial = store.map_data("orders")

    def accept(self, *operations):
        revision = store.map_data("orders")["revision"]
        draft = store.propose("orders", revision, list(operations), "Codex", "A change")
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        return store.map_data("orders")["revision"]

    def events(self, task_id):
        return [event["event"] for event in team.get_task("orders", task_id)["history"]]


class SchemaTests(Database):
    def test_schema_1_database_is_upgraded_in_place(self):
        with closing(sqlite3.connect(self.path)) as db:
            db.execute("DROP TABLE members")
            db.execute("PRAGMA user_version=1")
            db.commit()
        self.assertEqual(store.map_data("orders"), self.initial)
        self.assertEqual(team.members(), [])
        with closing(sqlite3.connect(self.path)) as db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], store.SCHEMA_VERSION)

    def test_database_from_a_newer_version_is_refused(self):
        with closing(sqlite3.connect(self.path)) as db:
            db.execute(f"PRAGMA user_version={store.SCHEMA_VERSION + 1}")
            db.commit()
        with self.assertRaises(RuntimeError):
            store.map_data("orders")


class MemberTests(Database):
    def test_owner_name_replaces_the_generic_reviewer(self):
        self.assertEqual(team.owner_name(), store.LOCAL_REVIEWER)
        for name in ("local reviewer", "recenzent lokalny", "  ", "x" * 61):
            with self.subTest(name=name), self.assertRaises(ValueError):
                team.set_owner(name)
        team.add_member("human", "Eve")
        with self.assertRaises(store.Conflict):
            team.set_owner("eve")
        team.set_owner("Alex")
        team.set_owner("Alexandra")
        self.assertEqual(team.owner_name(), "Alexandra")
        self.assertEqual([m["id"] for m in team.members() if m["kind"] == "human"], ["eve", "owner"])
        with self.assertRaises(ValueError):
            team.revoke_member(store.OWNER_ID)
        self.assertEqual(team.member_name("alexandra", "human"), "Alexandra")
        team.revoke_member("eve")
        with self.assertRaises(ValueError):
            team.member_name("Eve")
        team.restore_member("eve")
        self.assertEqual(team.member_name("EVE"), "Eve")

    def test_owner_continues_a_map_draft_after_naming_themselves(self):
        revision = self.initial["revision"]
        first = [update("cart", description="Check the items.")]
        second = [update("cart", description="Check the items and the prices.")]
        # A draft saved before drafts recorded their source still counts as the browser's.
        legacy = store.propose("orders", revision, first, store.LOCAL_REVIEWER, "Description")
        team.set_owner("Alex")
        continued = store.propose("orders", revision, second, "Alex", "Description", legacy["id"], legacy["version"], ui=True)
        self.assertEqual((continued["version"], continued["author"], continued["source"]), (2, "Alex", "ui"))
        with self.assertRaises(PermissionError):
            store.propose("orders", revision, first, "Codex", "Takeover", legacy["id"], continued["version"])
        agent = store.propose("orders", revision, first, "Codex", "The agent's draft")
        with self.assertRaises(PermissionError):
            store.propose("orders", revision, second, "Alex", "Takeover", agent["id"], agent["version"], ui=True)

    def test_agent_connection_has_its_own_revocable_token(self):
        member, token = team.add_member("agent", "Claude · Linux · Shop", guardian="Alex",
                                        environment="WSL, ~/shop", project_id="orders")
        self.assertEqual(member["id"], "claude-linux-shop")
        self.assertTrue(member["has_token"])
        self.assertNotIn("token_hash", member)
        self.assertEqual(team.authenticate(token),
                         {"id": "claude-linux-shop", "name": "Claude · Linux · Shop", "project_id": "orders"})
        listed = next(m for m in team.members() if m["id"] == member["id"])
        self.assertIsNotNone(listed["last_seen"])
        self.assertEqual((listed["guardian"], listed["environment"]), ("Alex", "WSL, ~/shop"))
        self.assertIsNone(team.authenticate(token + "x"))
        self.assertIsNone(team.authenticate(""))

        with self.assertRaises(store.Conflict):
            team.add_member("agent", "claude · linux · shop")
        with self.assertRaises(ValueError):
            team.add_member("agent", store.LOCAL_REVIEWER)
        with self.assertRaises(ValueError):
            team.add_member("agent", store.FORMER_LOCAL_REVIEWER)  # the same name before the English interface
        with self.assertRaises(ValueError):
            team.add_member("human", "Eve", environment="Linux")
        with self.assertRaises(ValueError):
            team.add_member("robot", "R2")
        with self.assertRaises(store.NotFound):
            team.add_member("agent", "Guest", project_id="missing")
        self.assertEqual(team.add_member("human", "Eve")[1], None)

        _, second = team.issue_token(member["id"])
        self.assertIsNone(team.authenticate(token))
        self.assertEqual(team.authenticate(second)["id"], member["id"])
        self.assertIsNotNone(team.revoke_member(member["id"])["revoked"])
        self.assertIsNone(team.authenticate(second))
        with self.assertRaises(ValueError):
            team.restore_member(member["id"])
        _, third = team.issue_token(member["id"])  # A switched-off connection returns with a new token.
        self.assertEqual(team.authenticate(third)["id"], member["id"])
        with self.assertRaises(ValueError):
            team.issue_token("eve")

    def test_tokens_never_start_with_a_dash(self):
        # A command line would take such a token for an option, e.g. e2e_scenario.py --token -abc.
        tokens = iter(["-first", "second"])
        with patch.object(team.secrets, "token_urlsafe", lambda nbytes: next(tokens)):
            self.assertEqual(team.new_token(), "second")

    def test_builtin_agents_follow_their_token_files_until_revoked(self):
        team.register_builtin("agent", "Codex MCP", "first")
        team.register_builtin("panel-demo", "Local demo", "panel", internal=True)
        self.assertEqual(team.authenticate("first")["name"], "Codex MCP")
        team.register_builtin("agent", "Codex MCP", "second")  # The file changed between two starts.
        self.assertIsNone(team.authenticate("first"))
        self.assertEqual(team.authenticate("second")["id"], "agent")
        team.revoke_member("agent")
        team.register_builtin("agent", "Codex MCP", "second")  # A restart does not switch it back on.
        self.assertIsNone(team.authenticate("second"))
        _, token = team.issue_token("agent")
        team.register_builtin("agent", "Codex MCP", token)
        self.assertEqual(team.authenticate(token)["id"], "agent")
        for action in (team.issue_token, team.revoke_member):
            with self.subTest(action=action.__name__), self.assertRaises(ValueError):
                action("panel-demo")
        with self.assertRaises(ValueError):
            team.member_name("Local demo")  # The panel's identities take no assignments.
        team.add_member("agent", "Gemini")
        with self.assertRaises(store.Conflict):
            team.register_builtin("gemini", "Gemini", "x")


class TaskTests(Database):
    def test_only_a_person_closes_a_task(self):
        store.claim_task("orders", "t-retry", "Codex")
        with self.assertRaises(PermissionError):
            store.update_task("orders", "t-retry", "Codex", status="done")
        with self.assertRaises(ValueError):
            store.update_task("orders", "t-retry", "Codex", status="review")
        with self.assertRaises(store.Conflict):
            team.review_task("orders", "t-retry", "Alex", "accept")  # Nothing to accept yet.
        submitted = store.record_result("orders", "t-retry", "Codex", "The retry works.", "r1")
        with self.assertRaises(ValueError):
            team.review_task("orders", "t-retry", "Alex", "request_changes", "  ")
        with self.assertRaises(ValueError):
            team.review_task("orders", "t-retry", "Alex", "merge")
        with self.assertRaises(store.Conflict):
            team.review_task("orders", "t-retry", "Alex", "accept", expected_updated_at="2000-01-01T00:00:00Z")
        done = team.review_task("orders", "t-retry", "Alex", "accept", expected_updated_at=submitted["updated_at"])
        self.assertEqual((done["status"], done["accepted_by"]), ("done", "Alex"))
        with self.assertRaises(store.Conflict):
            store.update_task("orders", "t-retry", "Codex", note="One more thing.")
        self.assertEqual(self.events("t-retry"), ["task_claimed", "task_result", "task_accepted"])

    def test_requested_changes_go_back_to_the_assignee(self):
        store.claim_task("orders", "t-retry", "Codex")
        changed = self.accept(update("payment", assumptions=["At most three attempts."]))
        store.record_result("orders", "t-retry", "Codex", "First version", "r1", rules_revision=changed)
        returned = team.review_task("orders", "t-retry", "Alex", "request_changes", "Add a message about the limit.")
        self.assertEqual((returned["status"], returned["review_feedback"]), ("in_progress", "Add a message about the limit."))
        # No rule changed since the first result, so the agent need not confirm the rules again.
        again = store.record_result("orders", "t-retry", "Codex", "Second version", "r2")
        self.assertEqual((again["status"], again["review_feedback"]), ("review", "Add a message about the limit."))
        done = team.review_task("orders", "t-retry", "Alex", "accept")
        self.assertNotIn("review_feedback", done)
        history = team.get_task("orders", "t-retry")["history"]
        self.assertEqual([e["event"] for e in history],
                         ["task_claimed", "task_result", "task_changes_requested", "task_result", "task_accepted"])
        self.assertEqual(history[2]["feedback"], "Add a message about the limit.")

    def test_rules_changed_under_work_in_progress_are_flagged(self):
        store.claim_task("orders", "t-retry", "Codex")
        self.accept(update("payment", assumptions=["A new condition."]))
        snapshot = {t["id"]: t for t in store.ui_snapshot("orders")["project"]["tasks"]}
        self.assertEqual([d["id"] for d in snapshot["t-retry"]["rules_drift"]], ["payment"])
        self.assertNotIn("rules_drift", snapshot["t-auth"])  # Claimed before revisions were recorded.
        self.assertNotIn("rules_drift", store.map_data("orders")["tasks"][0])  # Computed, never stored.
        detail = team.get_task("orders", "t-retry")
        self.assertEqual(detail["rules_drift"], snapshot["t-retry"]["rules_drift"])
        self.assertEqual([a["id"] for a in detail["anchors"]], ["payment", "e-declined"])
        current = store.map_data("orders")["revision"]
        store.record_result("orders", "t-retry", "Codex", "Checked against the new condition.", "r1", rules_revision=current)
        self.assertNotIn("rules_drift", team.get_task("orders", "t-retry"))


class BoardTests(Database):
    """The owner's task board: add, edit, move and reorder tasks, and the order agents take work in."""

    def order(self, status=None):
        return [task["id"] for task in store.list_work("orders", status)]

    def test_owner_adds_a_task_at_the_end_of_to_do(self):
        team.add_member("agent", "Codex")
        task = team.add_task("orders", "Alex", " Limit retries ", ["payment"], owner="codex", priority="high",
                             labels=["backend", " Backend ", "risk"], description="  ")
        self.assertEqual((task["id"], task["label"], task["owner"], task["priority"], task["labels"]),
                         ("T-1", "Limit retries", "Codex", "high", ["backend", "risk"]))
        self.assertNotIn("description", task)
        self.assertEqual(self.order("todo"), ["t-retry", "T-1"])
        self.assertEqual(team.add_task("orders", "Alex", "First", ["cart"], before="t-retry")["id"], "T-2")
        self.assertEqual(self.order("todo"), ["T-2", "t-retry", "T-1"])
        for bad in ({"anchors": []}, {"anchors": ["nowhere"]}, {"priority": "asap"}, {"owner": "Nobody"},
                    {"labels": ["x" * 41]}, {"depends": ["t-gone"]}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                team.add_task("orders", "Alex", "Bad", **{"anchors": ["cart"], **bad})
        self.assertEqual(self.events("T-1"), ["task_created"])

    def test_agents_take_work_in_the_board_order(self):
        store.create_task("orders", "t-new", "New", "Codex", anchors=["cart"], priority="low", labels=["ui"])
        self.assertEqual(self.order("todo"), ["t-retry", "t-new"])
        team.move_task("orders", "t-new", "Alex", before="t-retry")
        self.assertEqual(self.order("todo"), ["t-new", "t-retry"])
        team.move_task("orders", "t-new", "Alex")  # To the end of its column.
        self.assertEqual(self.order("todo"), ["t-retry", "t-new"])
        # Reordering is not news in the history and leaves the time of the last change alone.
        self.assertEqual(self.events("t-new"), ["task_created"])

    def test_moving_a_result_decides_on_it(self):
        with self.assertRaises(ValueError):
            team.move_task("orders", "t-copy", "Alex", "in_progress")  # Changes need feedback.
        with self.assertRaises(store.Conflict):
            team.move_task("orders", "t-copy", "Alex", "todo")
        returned = team.move_task("orders", "t-copy", "Alex", "in_progress", feedback="Shorter, please.")
        self.assertEqual((returned["status"], returned["review_feedback"]), ("in_progress", "Shorter, please."))
        store.record_result("orders", "t-copy", "Claude", "Shorter copy", "r1")
        done = team.move_task("orders", "t-copy", "Alex", "done")
        self.assertEqual((done["status"], done["accepted_by"]), ("done", "Alex"))
        reopened = team.move_task("orders", "t-copy", "Alex", "todo")
        self.assertEqual(reopened["status"], "todo")
        self.assertNotIn("accepted_by", reopened)
        self.assertEqual(self.events("t-copy")[-4:],
                         ["task_changes_requested", "task_result", "task_accepted", "task_reopened"])

    def test_only_an_assignee_submits_and_only_acceptance_closes(self):
        for task, status in (("t-retry", "review"), ("t-retry", "done"), ("t-auth", "done")):
            with self.subTest(task=task, status=status), self.assertRaises(store.Conflict):
                team.move_task("orders", task, "Alex", status)
        with self.assertRaises(store.Conflict):
            team.move_task("orders", "t-retry", "Alex", "in_progress")  # Nobody to work on it.
        with self.assertRaises(store.Conflict):
            team.move_task("orders", "t-ship", "Alex", "in_progress")  # t-auth is not done yet.
        blocked = team.move_task("orders", "t-auth", "Alex", "blocked")
        self.assertEqual((blocked["status"], blocked["owner"]), ("blocked", "Codex"))
        with self.assertRaises(store.Conflict):
            team.move_task("orders", "t-auth", "Alex", "todo", expected_updated_at="2000-01-01T00:00:00Z")

    def test_owner_edits_a_task(self):
        team.add_member("human", "Anna")
        edited = team.edit_task("orders", "t-retry", "Alex", {
            "label": "Retry twice", "description": "Two attempts.", "reviewer": "anna", "anchors": ["payment"],
            "depends": ["t-auth"], "priority": "urgent", "labels": ["backend"]})
        self.assertEqual((edited["label"], edited["reviewer"], edited["depends"], edited["priority"]),
                         ("Retry twice", "Anna", ["t-auth"], "urgent"))
        cleared = team.edit_task("orders", "t-retry", "Alex", {"description": "", "priority": None, "labels": []})
        for field in ("description", "priority", "labels"):
            self.assertNotIn(field, cleared)
        history = team.get_task("orders", "t-retry")["history"]
        self.assertEqual(history[-1]["fields"], ["description", "priority", "labels"])
        with self.assertRaises(store.Conflict):
            team.edit_task("orders", "t-retry", "Alex", {"label": "Late"}, "2000-01-01T00:00:00Z")
        with self.assertRaises(ValueError):
            team.edit_task("orders", "t-auth", "Alex", {"depends": ["t-ship"]})  # t-ship waits for t-auth.
        with self.assertRaises(ValueError):
            team.edit_task("orders", "t-retry", "Alex", {"status": "done"})
        with self.assertRaises(store.Conflict):
            team.edit_task("orders", "t-auth", "Alex", {"owner": None})
        self.assertEqual(team.edit_task("orders", "t-retry", "Alex", {"label": "Retry twice"})["label"], "Retry twice")

    def test_owner_deletes_a_task_nothing_requires(self):
        with self.assertRaises(store.Conflict):
            team.delete_task("orders", "t-auth", "Alex")  # t-ship requires it.
        self.assertEqual(team.delete_task("orders", "t-ship", "Alex"), {"deleted": "t-ship"})
        self.assertNotIn("t-ship", self.order())
        event = store.map_data("orders")["history"][-1]
        self.assertEqual((event["event"], event["task_id"], event["label"]), ("task_deleted", "t-ship", "Check the handover to fulfillment"))
        created = team.add_task("orders", "Alex", "First", ["cart"])
        team.delete_task("orders", created["id"], "Alex")
        # A deleted task's ID is never given again, so a new task never shows the old one's history.
        self.assertEqual(team.add_task("orders", "Alex", "Second", ["cart"])["id"], "T-2")


class DatesAndLimitsTests(Database):
    """Start and due days, the history of edits with old and new values, and work-in-progress limits."""

    def test_dates_are_days_and_the_start_comes_first(self):
        task = store.create_task("orders", "t-dated", "Dated", "Codex", anchors=["cart"], start="2026-12-01",
                                 due="2026-12-10")
        self.assertEqual((task["start"], task["due"]), ("2026-12-01", "2026-12-10"))
        for bad in ({"due": "10.12.2026"}, {"due": "2026-02-30"}, {"start": "2026-12-11"}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                team.edit_task("orders", "t-dated", "Alex", bad)
        edited = team.edit_task("orders", "t-dated", "Alex", {"due": "2026-12-12", "description": "Longer text"})
        self.assertEqual(edited["due"], "2026-12-12")
        event = team.get_task("orders", "t-dated")["history"][-1]
        self.assertEqual(event["before_after"], {"due": ["2026-12-10", "2026-12-12"]})
        self.assertIn("description", event["fields"])
        self.assertNotIn("start", team.edit_task("orders", "t-dated", "Alex", {"start": None}))

    def test_an_assignee_takes_no_more_than_the_owner_allows(self):
        board = team.set_board("orders", "Alex", {"in_progress": 3, "review": None}, 2)  # Codex works on t-auth.
        self.assertEqual(board, {"wip": {"in_progress": 3}, "wip_per_owner": 2})
        store.create_task("orders", "t-one", "One", "Alex", anchors=["cart"])
        store.create_task("orders", "t-two", "Two", "Alex", anchors=["cart"])
        store.claim_task("orders", "t-one", "Codex")
        with self.assertRaises(store.Conflict):
            store.claim_task("orders", "t-two", "Codex")
        team.set_board("orders", "Alex", {}, None)
        self.assertEqual(store.claim_task("orders", "t-two", "Codex")["status"], "in_progress")
        for bad in ({"wip": {"later": 2}}, {"wip": {"todo": 0}}, {"wip_per_owner": 100}, {"wip_per_owner": "2"}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                team.set_board("orders", "Alex", **bad)


class MentionInboxTests(Database):
    """Agents find comments that call them by @name, mark them and answer in their thread; hooks remind them."""

    def test_a_mention_is_open_seen_answered_or_done(self):
        import agent_hooks
        team.add_member("agent", "Codex")
        team.add_comment("orders", "t-retry", "Alex", "@Codex can the limit be 3?", "comment")
        asked = team.get_task("orders", "t-retry")["history"][-1]
        self.assertIn("@Codex", agent_hooks.session_start("orders", {"session_id": "s1"}, "claude"))
        inbox = team.list_mentions(None, "Codex")
        self.assertEqual([(m["project_id"], m["comment_id"], m["state"]) for m in inbox],
                         [("orders", asked["comment_id"], "open")])
        # A log entry on the same task is not an answer; only a reply in the thread is.
        team.add_comment("orders", "t-retry", "Codex", "Working on retries.")
        team.ack_mention("orders", "t-retry", asked["comment_id"], "Codex", "seen")
        self.assertEqual(team.list_mentions("orders", "Codex")[0]["state"], "seen")
        team.add_comment("orders", "t-retry", "Codex", "Yes, 3.", reply_to=asked["comment_id"])
        self.assertEqual(team.list_mentions("orders", "Codex"), [])
        self.assertEqual(team.list_mentions("orders", "Codex", open_only=False)[0]["state"], "answered")
        team.add_comment("orders", "t-retry", "Alex", "@Codex thanks!", "comment")
        thanks = team.get_task("orders", "t-retry")["history"][-1]
        # The session already saw the first mention; its next prompt brings only the new one.
        reminder = agent_hooks.prompt("orders", {"session_id": "s1", "prompt": "go on"}, "claude", relevant=0)
        self.assertIn(thanks["comment_id"], reminder)
        self.assertNotIn(asked["comment_id"], reminder)
        self.assertEqual(agent_hooks.prompt("orders", {"session_id": "s1", "prompt": "next"}, "claude", relevant=0), "")
        team.ack_mention("orders", "t-retry", thanks["comment_id"], "Codex", "done")
        self.assertEqual(team.list_mentions(None, "Codex"), [])
        with self.assertRaises(PermissionError):
            team.ack_mention("orders", "t-retry", thanks["comment_id"], "Alex", "done")
        with self.assertRaises(ValueError):
            team.ack_mention("orders", "t-retry", thanks["comment_id"], "Codex", "read")


class AgentReviewTests(Database):
    """Reviewers people run in their own agents: the queue, the instructions and the verdict on the task."""

    def test_a_reviewer_checks_plans_and_results_but_not_their_own_work(self):
        import agent_review
        import mcp_transport
        store.create_task("orders", "t-plan", "Plan", "Alex", anchors=["cart"], criteria="Cart shows totals")
        queue = agent_review.queue("orders", "Rita")["items"]
        self.assertIn(("t-plan", "plan"), [(item["task_id"], item["stage"]) for item in queue])
        self.assertEqual(queue[0]["stage"], "result")  # t-copy waits in To review, so it comes first.
        self.assertEqual([i["task_id"] for i in agent_review.queue("orders", "Alex")["items"]].count("t-plan"), 0)
        brief = agent_review.brief("orders", "t-plan", "Rita")
        self.assertEqual(brief["stage"], "plan")
        self.assertIn("acceptance criterion", brief["instructions"])
        agent_review.submit("orders", "t-plan", "Rita", "plan", "concerns", "Criterion is vague.",
                            ["Say which totals."])
        self.assertNotIn("t-plan", [i["task_id"] for i in agent_review.queue("orders", "Rita")["items"]])
        event = team.get_task("orders", "t-plan")["history"][-1]
        self.assertEqual((event["event"], event["verdict"], event["findings"]),
                         ("task_agent_review", "concerns", ["Say which totals."]))
        # A changed plan needs a new review.
        team.edit_task("orders", "t-plan", "Alex", {"criteria": "Cart shows the total with VAT"})
        self.assertIn("t-plan", [i["task_id"] for i in agent_review.queue("orders", "Rita")["items"]])
        # A result with its code changes; the assignee does not review it.
        store.claim_task("orders", "t-plan", "Codex")
        task = store.record_result("orders", "t-plan", "Codex", "Totals shown", "r1",
                                   code={"commits": ["abc1234 Show totals"], "pull_request": "https://x.test/pr/1",
                                         "summary": "Adds totals; tests pass."})
        self.assertEqual(task["code"]["commits"], ["abc1234 Show totals"])
        with self.assertRaises(PermissionError):
            agent_review.submit("orders", "t-plan", "Codex", "result", "ok", "Fine")
        agent_review.submit("orders", "t-plan", "Rita", "result", "ok", "Meets the criterion.")
        self.assertNotIn("t-plan", [i["task_id"] for i in agent_review.queue("orders", "Rita")["items"]])
        self.assertEqual(store.map_data("orders")["tasks"][-1]["status"], "review")  # Only a person accepts.
        for bad in ({"verdict": "great"}, {"stage": "code"}, {"findings": ["x" * 601]}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                agent_review.submit(**{"project_id": "orders", "task_id": "t-plan", "actor": "Rita",
                                       "stage": "result", "verdict": "ok", "summary": "x", **bad})
        with self.assertRaises(ValueError):
            store.record_result("orders", "t-plan", "Codex", "Again", "r2", code={"pull_request": "ftp://x"})
        # The schema of the MCP tool takes the code changes too.
        mcp_transport.check_arguments({"project_id": "orders", "task_id": "t-plan", "result": "x", "request_id": "r3",
                                       "code": {"commits": ["abc1234 Fix"], "summary": "Tests pass."}},
                                      mcp_transport.BY_NAME["record_result"]["inputSchema"])
        # The instructions come as MCP prompts too.
        _, body = mcp_transport.handle({"jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": {
            "name": "review_task", "arguments": {"project_id": "orders", "task_id": "t-plan"}}}, "Rita", "")
        self.assertIn("get_review_brief", body["result"]["messages"][0]["content"]["text"])
        _, body = mcp_transport.handle({"jsonrpc": "2.0", "id": 2, "method": "prompts/get",
                                        "params": {"name": "nope"}}, "Rita", "")
        self.assertEqual(body["error"]["code"], -32602)


class TaskChangeProposalTests(Database):
    """Members propose new values of a task's fields; the owner accepts or rejects them with one click."""

    def test_the_owner_accepts_or_rejects_a_proposal_and_a_stale_one_cannot_be_accepted(self):
        import mcp_transport
        proposal = team.propose_task_change("orders", "t-retry", "Rita", {"criteria": "At most 3 tries",
                                                                           "priority": "high"}, "Not testable now")
        self.assertEqual(proposal["changes"]["priority"], [None, "high"])
        self.assertEqual(store.map_data("orders")["tasks"][0].get("priority"), None)  # Nothing changed yet.
        task = team.decide_task_change("orders", "t-retry", proposal["id"], "Alex", True)
        self.assertEqual((task["criteria"], task["priority"]), ("At most 3 tries", "high"))
        events = [e for e in team.get_task("orders", "t-retry")["history"]][-3:]
        self.assertEqual([e["event"] for e in events], ["task_change_proposed", "task_edited", "task_change_accepted"])
        self.assertEqual((events[1]["actor"], events[1]["proposed_by"]), ("Alex", "Rita"))
        with self.assertRaises(store.Conflict):
            team.decide_task_change("orders", "t-retry", proposal["id"], "Alex", True)
        # A field changed after the proposal makes it outdated.
        stale = team.propose_task_change("orders", "t-retry", "Rita", {"label": "Retry payments"})
        team.edit_task("orders", "t-retry", "Alex", {"label": "Retry a payment"})
        with self.assertRaises(store.Conflict):
            team.decide_task_change("orders", "t-retry", stale["id"], "Alex", True)
        rejected = team.decide_task_change("orders", "t-retry", stale["id"], "Alex", False, "Old")
        self.assertEqual(rejected["proposals"][-1]["state"], "rejected")
        for bad in ({}, {"owner": "Rita"}, {"label": "Retry a payment"}, {"anchors": ["nowhere"]}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                team.propose_task_change("orders", "t-retry", "Rita", bad)
        created = mcp_transport.call_tool("propose_task_change", {"project_id": "orders", "task_id": "t-retry",
                                          "values": {"due": "2026-12-31"}}, "Codex", "")
        self.assertEqual(created["author"], "Codex")


class CommentAndChecklistTests(Database):
    """Replies, @mentions, the author's corrections, checklists and the trash."""

    def test_replies_mentions_and_corrections(self):
        team.add_member("agent", "Codex")
        team.add_member("agent", "Codex Two")
        store.claim_task("orders", "t-retry", "Codex")
        team.add_comment("orders", "t-retry", "Alex", "@codex two and @Codex, check the limit. Mail: a@codex.dev", "comment")
        asked = team.get_task("orders", "t-retry")["history"][-1]
        self.assertEqual(asked["mentions"], ["Codex Two", "Codex"])
        self.assertEqual([m["comment_id"] for m in team.list_mentions("orders", "Codex")], [asked["comment_id"]])
        reply = team.add_comment("orders", "t-retry", "Codex", "Done.", reply_to=asked["comment_id"])
        events = team.get_task("orders", "t-retry")["history"]
        self.assertEqual(events[-1]["reply_to"], asked["comment_id"])
        # Answering on the task closes the mention for that agent only.
        self.assertEqual(team.list_mentions("orders", "Codex"), [])
        self.assertTrue(team.list_mentions("orders", "Codex", open_only=False)[0]["answered"])
        self.assertEqual(len(team.list_mentions("orders", "Codex Two")), 1)
        nested = team.add_comment("orders", "t-retry", "Alex", "Thanks", reply_to=events[-1]["comment_id"])
        self.assertEqual(team.get_task("orders", "t-retry")["history"][-1]["reply_to"], asked["comment_id"])
        with self.assertRaises(PermissionError):
            team.edit_comment("orders", "t-retry", asked["comment_id"], "Codex", "Mine now")
        store.comment_task("orders", "t-retry", "Alex", "From GitHub", origin={"service": "github"})
        mirrored = team.get_task("orders", "t-retry")["history"][-1]
        for change in (lambda: team.edit_comment("orders", "t-retry", mirrored["comment_id"], "Alex", "Here"),
                       lambda: team.delete_comment("orders", "t-retry", mirrored["comment_id"], "Alex")):
            with self.assertRaises(store.Conflict):  # The original stays on GitHub; it is changed there.
                change()
        edited = team.edit_comment("orders", "t-retry", asked["comment_id"], "Alex", "Only the limit.")
        self.assertIn("edited_at", edited)
        self.assertNotIn("mentions", edited)
        deleted = team.delete_comment("orders", "t-retry", asked["comment_id"], "Alex")
        self.assertEqual(deleted["comment"], "")
        with self.assertRaises(store.Conflict):
            team.edit_comment("orders", "t-retry", asked["comment_id"], "Alex", "Back")
        with self.assertRaises(store.NotFound):
            team.add_comment("orders", "t-auth", "Alex", "Wrong task", reply_to=asked["comment_id"])
        self.assertTrue(reply and nested)

    def test_checklist_is_ticked_by_the_assignee_and_the_owner(self):
        task = store.create_task("orders", "t-list", "Steps", "Codex", anchors=["cart"],
                                 checklist=["Read the rules", "Write the code"])
        first, second = (item["id"] for item in task["checklist"])
        with self.assertRaises(PermissionError):
            team.check_item("orders", "t-list", "Codex", first, True)  # Not claimed yet.
        store.claim_task("orders", "t-list", "Codex")
        ticked = team.check_item("orders", "t-list", "Codex", first, True)
        self.assertEqual([item["done"] for item in ticked["checklist"]], [True, False])
        team.check_item("orders", "t-list", "Alex", second, True, owner=True)
        with self.assertRaises(store.NotFound):
            team.check_item("orders", "t-list", "Codex", "i-nothing", True)
        edited = team.edit_task("orders", "t-list", "Alex", {"checklist": [
            {"id": first, "text": "Read the rules", "done": True}, {"text": "Test it"}]})
        self.assertEqual([item["text"] for item in edited["checklist"]], ["Read the rules", "Test it"])
        self.assertEqual(self.events("t-list")[-3:], ["task_checked", "task_checked", "task_edited"])
        with self.assertRaises(ValueError):
            team.edit_task("orders", "t-list", "Alex", {"checklist": [{"text": " "}]})

    def test_a_deleted_task_waits_in_the_trash(self):
        team.delete_task("orders", "t-ship", "Alex")
        self.assertEqual([item["id"] for item in store.map_data("orders")["trash"]], ["t-ship"])
        with self.assertRaises(store.NotFound):
            team.restore_task("orders", "t-gone", "Alex")
        team.delete_task("orders", "t-auth", "Alex")  # t-ship no longer requires it.
        restored = team.restore_task("orders", "t-ship", "Alex")
        self.assertEqual((restored["status"], restored["depends"]), ("blocked", []))
        self.assertNotIn("deleted_at", restored)
        self.assertEqual([item["id"] for item in store.map_data("orders")["trash"]], ["t-auth"])
        self.assertEqual(self.events("t-ship")[-2:], ["task_deleted", "task_restored"])


class McpTests(Database):
    def call(self, name, arguments, actor="Codex", scope=None):
        status, body = mcp_transport.handle(
            {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": name, "arguments": arguments}},
            actor, "http://127.0.0.1:8765", scope=scope)
        self.assertEqual(status, 200)
        result = body["result"]
        text = result["content"][0]["text"]
        return (text, True) if result.get("isError") else (json.loads(text), False)

    def test_connection_scoped_to_one_project(self):
        draft = store.propose("other", 0, [{"op": "add", "kind": "node", "id": "start",
                                            "values": {"label": "Start", "x": 0, "y": 0}}],
                              "Codex", "A new map", project_name="Another project")
        store.decide(draft["id"], draft["version"], "approve", "Anna")
        self.assertIn("other", [p["id"] for p in self.call("list_projects", {})[0]])
        self.assertEqual([p["id"] for p in self.call("list_projects", {}, scope="orders")[0]], ["orders"])
        message, refused = self.call("get_project_map", {"project_id": "other"}, scope="orders")
        self.assertTrue(refused)
        self.assertIn("orders", message)
        self.assertTrue(self.call("get_change_proposal", {"proposal_id": draft["id"]}, scope="orders")[1])
        store.propose("orders", self.initial["revision"], [update("cart", label="Basket")], "Codex", "Name")
        listed, _ = self.call("list_change_proposals", {}, scope="orders")
        self.assertEqual({p["project_id"] for p in listed}, {"orders"})
        self.assertFalse(self.call("get_project_map", {"project_id": "orders"}, scope="orders")[1])

    def test_agent_assigns_work_to_members_by_name(self):
        team.add_member("agent", "Claude · Linux · Shop")
        team.set_owner("Alex")
        created, refused = self.call("create_task", {
            "project_id": "orders", "task_id": "t-limits", "label": "Limits of attempts", "criteria": "The description has a limit.",
            "anchors": ["payment"],
            "owner": "claude · linux · shop", "reviewer": "alex"})
        self.assertFalse(refused, created)
        self.assertEqual((created["owner"], created["reviewer"], created["criteria"]),
                         ("Claude · Linux · Shop", "Alex", "The description has a limit."))
        for field, value in (("owner", "Unknown"), ("reviewer", "Claude · Linux · Shop")):
            with self.subTest(field=field):
                arguments = {"project_id": "orders", "task_id": "t-other", "label": "Other", field: value}
                self.assertTrue(self.call("create_task", arguments)[1])
        mine, _ = self.call("list_work", {"project_id": "orders", "mine": True}, actor="Claude · Linux · Shop")
        self.assertEqual([t["id"] for t in mine], ["t-limits"])
        detail, _ = self.call("get_task", {"project_id": "orders", "task_id": "t-limits"})
        self.assertEqual((detail["task"]["id"], [e["event"] for e in detail["history"]]), ("t-limits", ["task_created"]))
        self.call("claim_task", {"project_id": "orders", "task_id": "t-limits"}, actor="Claude · Linux · Shop")
        message, refused = self.call("update_task", {"project_id": "orders", "task_id": "t-limits", "status": "done"},
                                     actor="Claude · Linux · Shop")
        self.assertTrue(refused, message)



class QuestionTests(Database):
    call = McpTests.call

    def ask(self, actor="Codex", scope=None, **arguments):
        return self.call("ask_owner", {"project_id": "orders", "request_id": "q1", **arguments}, actor, scope)

    def test_agent_asks_and_reads_the_owners_answer(self):
        team.set_owner("Alex")
        asked, refused = self.ask(question="How many payment attempts do we allow?", element_id="e-declined",
                                  task_id="t-retry", options=["2", "3"], context="The map gives no limit.")
        self.assertFalse(refused, asked)
        self.assertEqual((asked["status"], asked["asked_by"], asked["options"]), ("open", "Codex", ["2", "3"]))
        self.assertEqual(self.ask(question="How many payment attempts do we allow?", element_id="e-declined",
                                  task_id="t-retry")[0]["id"], asked["id"])  # A retry returns the same question.
        message, refused = self.ask(question="Another question", element_id="e-declined")
        self.assertTrue(refused, message)
        context, _ = self.call("get_element_context", {"project_id": "orders", "element_id": "e-declined"})
        self.assertEqual([q["id"] for q in context["questions"]], [asked["id"]])
        self.assertEqual(self.call("list_questions", {"project_id": "orders", "mine": True}, actor="Claude")[0], [])

        answered = team.answer_question("orders", asked["id"], team.owner_name(), "answer", " Three attempts. ")
        self.assertEqual((answered["status"], answered["answer"], answered["answered_by"]),
                         ("answered", "Three attempts.", "Alex"))
        read, _ = self.call("get_question", {"project_id": "orders", "question_id": asked["id"]})
        self.assertEqual((read["question"]["answer"], read["element"]["id"], read["task"]["id"]),
                         ("Three attempts.", "e-declined", "t-retry"))
        mine, _ = self.call("list_questions", {"project_id": "orders", "status": "answered", "mine": True})
        self.assertEqual([q["id"] for q in mine], [asked["id"]])
        with self.assertRaises(store.Conflict):
            team.answer_question("orders", asked["id"], "Alex", "dismiss")
        self.assertEqual(self.events("t-retry")[-2:], ["question_asked", "question_answered"])

    def test_question_needs_a_place_on_the_map_or_a_task(self):
        for arguments in ({}, {"element_id": "missing"}, {"task_id": "missing"},
                          {"element_id": "cart", "options": ["Yes", "yes"]},
                          {"element_id": "cart", "options": ["x"] * (team.MAX_OPTIONS + 1)}):
            with self.subTest(arguments=arguments):
                self.assertTrue(self.ask(question="Really?", **arguments)[1])
        self.assertTrue(self.ask(question="  ", element_id="cart")[1])
        self.assertTrue(self.ask(question="Really?", element_id="cart", scope="other")[1])
        self.assertEqual(store.map_data("orders").get("questions", []), [])

    def test_owner_closes_a_question_or_turns_the_answer_into_a_draft(self):
        first, _ = self.ask(question="Does the cart have a limit of items?", element_id="cart")
        second, _ = self.ask(question="Should the prices include tax?", element_id="cart", actor="Claude")
        with self.assertRaises(ValueError):
            team.answer_question("orders", first["id"], "Alex", "answer", " ")
        closed = team.answer_question("orders", second["id"], "Alex", "dismiss")
        self.assertEqual((closed["status"], closed.get("answer")), ("dismissed", None))
        with self.assertRaises(store.Conflict):
            team.draft_rule("orders", first["id"], "Alex", "The cart holds up to 50 items.")
        team.answer_question("orders", first["id"], "Alex", "answer", "Yes, 50.")
        draft = team.draft_rule("orders", first["id"], "Alex", "The cart holds at most 50 items.")
        self.assertEqual((draft["author"], draft["source"]), ("Alex", "ui"))
        self.assertEqual(draft["rule_changes"][0]["id"], "cart")
        self.assertEqual(team.get_question("orders", first["id"])["question"]["draft_id"], draft["id"])
        self.assertNotIn("The cart holds at most 50 items.", store.get_element_context("orders", "cart")["assumptions"]["values"])
        with self.assertRaises(ValueError):  # A rule change needs the owner's explicit confirmation.
            store.decide(draft["id"], draft["version"], "approve", "Alex", confirm_rules=False)
        store.decide(draft["id"], draft["version"], "approve", "Alex")
        self.assertEqual(store.get_element_context("orders", "cart")["assumptions"]["values"][-1],
                         "The cart holds at most 50 items.")


class MapWorkTests(Database):
    def test_waiting_drafts_name_the_elements_they_change(self):
        revision = store.map_data("orders")["revision"]
        draft = store.propose("orders", revision, [
            update("cart", label="The customer's cart"),
            update("t-retry", kind="task", anchors=["payment", "fulfill"]),
        ], "Codex", "Payment retry")
        decided = store.propose("orders", revision, [update("order", label="Order")], "Claude", "Name")
        store.decide(decided["id"], decided["version"], "reject", "Alex", "The old name stays")
        drafts = {p["id"]: p for p in store.ui_snapshot("orders")["proposals"]}
        # The task was relinked from the arrow e-declined to fulfill; payment stays as it was.
        self.assertEqual(drafts[draft["id"]]["elements"], ["cart", "e-declined", "fulfill"])
        self.assertNotIn("elements", drafts[decided["id"]])
        other = {p["id"]: p for p in store.ui_snapshot("other")["proposals"]}
        self.assertNotIn("elements", other[draft["id"]])

    def test_a_draft_with_new_elements_names_where_they_attach(self):
        revision = store.map_data("orders")["revision"]
        draft = store.propose("orders", revision, [
            {"op": "add", "kind": "node", "id": "sms",
             "values": {"label": "SMS notification", "type": "action", "x": 300, "y": 512}},
            {"op": "add", "kind": "edge", "id": "e-sms", "values": {"source": "fulfill", "target": "sms"}},
            {"op": "add", "kind": "node", "id": "authorize-log",
             "values": {"label": "Attempt log", "type": "action", "parent": "authorize", "x": 630, "y": 190}},
            update("t-retry", kind="task", anchors=["payment", "e-declined", "sms", "e-sms"]),
        ], "Claude", "SMS notification")
        drafts = {p["id"]: p for p in store.ui_snapshot("orders")["proposals"]}
        # sms, e-sms and authorize-log appear on the map only after approval; fulfill and authorize are there now.
        self.assertEqual(drafts[draft["id"]]["elements"], ["sms", "authorize-log", "authorize", "e-sms", "fulfill"])


    def test_a_task_depends_only_on_existing_tasks(self):
        with self.assertRaisesRegex(ValueError, "These required tasks do not exist: t-later, t-gone"):
            store.create_task("orders", "t-next", "Next step", "Codex", depends=["t-auth", "t-later", "t-gone"])
        with self.assertRaisesRegex(ValueError, "cannot depend on itself"):
            store.create_task("orders", "t-next", "Next step", "Codex", depends=["t-next"])
        created = store.create_task("orders", "t-next", "Next step", "Codex", depends=["t-auth", "t-copy"],
                                    anchors=["payment"])
        self.assertEqual(created["depends"], ["t-auth", "t-copy"])


class OwnerHttpTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        state = Path(temp.name)
        env = patch.dict(os.environ, {"MAP_DB": str(state / "map.sqlite3"), "no_proxy": "127.0.0.1"})
        env.start()
        self.addCleanup(env.stop)
        settings = patch.object(server, "STATE", state)
        settings.start()
        self.addCleanup(settings.stop)
        server.init()
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(self.httpd.server_close)
        self.origin = f"http://127.0.0.1:{self.httpd.server_port}"
        self.httpd.origin = self.origin
        thread = threading.Thread(target=self.httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)

    def request(self, path, body=None, headers=None):
        headers = dict(headers or {})
        payload = None
        if body is not None:
            headers["Content-Type"] = "application/json"
            payload = json.dumps(body).encode()
        conn = HTTPConnection("127.0.0.1", self.httpd.server_port, timeout=5)
        try:
            conn.request("GET" if body is None else "POST", path, body=payload, headers=headers)
            res = conn.getresponse()
            return res.status, json.load(res)
        finally:
            conn.close()

    def post(self, path, body):
        status, data = self.request(path, body, {"Origin": self.origin})
        self.assertEqual(status, 200, data)
        return data

    def test_owner_connects_an_agent_and_accepts_its_result(self):
        status, state = self.request("/api/state")
        self.assertEqual((status, state["me"]), (200, store.LOCAL_REVIEWER))
        self.assertLessEqual({"agent", "agent-b", "panel-demo"}, {m["id"] for m in state["members"]})
        self.assertNotIn("token_hash", json.dumps(state))
        for path in ("/api/members", "/api/task"):
            with self.subTest(path=path):
                self.assertEqual(self.request(path, {"action": "owner", "name": "Alex"})[0], 403)

        self.post("/api/members", {"action": "owner", "name": "Alex"})
        added = self.post("/api/members", {"action": "add", "kind": "agent", "name": "Claude · Linux · Shop",
                                           "environment": "WSL, ~/shop", "project_id": "orders"})
        token = added["token"]
        state = self.request("/api/state")[1]
        self.assertEqual(state["me"], "Alex")
        self.assertNotIn(token, json.dumps(state))
        # Another agent writes the task down at the owner's request and assigns it by name.
        planner = Client(self.origin + "/mcp", server.secret("agent-b"))
        planner.initialize()
        created = planner.call("create_task", {"project_id": "orders", "task_id": "t-limits",
                                               "label": "Describe the limits of attempts", "owner": "claude · linux · shop",
                                               "anchors": ["payment"],
                                               "criteria": "The description has a limit."})
        self.assertEqual(created["owner"], "Claude · Linux · Shop")
        # Tasks come from agents over MCP; the map only takes the owner's decision on a result.
        refused = self.request("/api/task", {"action": "save", "project_id": "orders", "values": {"label": "X"}},
                               {"Origin": self.origin})
        self.assertEqual(refused[0], 400)

        client = Client(self.origin + "/mcp", token)
        client.initialize()
        self.assertEqual([p["id"] for p in client.call("list_projects", {})], ["orders"])
        mine = client.call("list_work", {"project_id": "orders", "mine": True})
        self.assertEqual([t["id"] for t in mine], [created["id"]])
        client.call("claim_task", {"project_id": "orders", "task_id": created["id"]})
        submitted = client.call("record_result", {"project_id": "orders", "task_id": created["id"],
                                                  "result": "The limit of three attempts is described.", "request_id": "r1"})
        accepted = self.post("/api/task", {"action": "review", "project_id": "orders", "task_id": created["id"],
                                           "decision": "accept", "expected_updated_at": submitted["updated_at"]})
        self.assertEqual((accepted["status"], accepted["accepted_by"]), ("done", "Alex"))

        self.post("/api/members", {"action": "revoke", "id": added["member"]["id"]})
        call = {"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {}}
        self.assertEqual(self.request("/mcp", call, {"Authorization": "Bearer " + token})[0], 401)

    def test_new_token_for_a_builtin_agent_replaces_its_file(self):
        old = server.secret("agent")
        issued = self.post("/api/members", {"action": "token", "id": "agent"})
        self.assertEqual(server.secret("agent"), issued["token"])
        self.assertNotEqual(old, issued["token"])
        self.assertEqual((server.STATE / "agent.token").stat().st_mode & 0o777, 0o600)
        server.init()  # A restart keeps the new token.
        Client(self.origin + "/mcp", issued["token"]).initialize()
        with self.assertRaises(ValueError):
            Client(self.origin + "/mcp", old).initialize()

    def test_owner_answers_a_question_in_the_app(self):
        self.post("/api/members", {"action": "owner", "name": "Alex"})
        agent = Client(self.origin + "/mcp", server.secret("agent-b"))
        agent.initialize()
        asked = agent.call("ask_owner", {"project_id": "orders", "request_id": "q1", "element_id": "e-declined",
                                         "question": "How many payment attempts do we allow?", "options": ["2", "3"]})
        self.assertEqual([q["id"] for q in self.request("/api/state")[1]["project"]["questions"]], [asked["id"]])
        answer = {"action": "answer", "project_id": "orders", "question_id": asked["id"], "text": "3"}
        self.assertEqual(self.request("/api/question", answer)[0], 403)
        self.assertEqual(self.post("/api/question", answer)["answered_by"], "Alex")
        read = agent.call("get_question", {"project_id": "orders", "question_id": asked["id"]})
        self.assertEqual((read["question"]["status"], read["question"]["answer"]), ("answered", "3"))
        draft = self.post("/api/question", {"action": "draft_rule", "project_id": "orders", "question_id": asked["id"],
                                            "text": "After a declined payment, we allow three attempts."})
        self.assertEqual((draft["author"], draft["source"], draft["status"]), ("Alex", "ui", "pending"))

    def test_owner_plans_work_on_the_board_and_the_agent_takes_it_in_that_order(self):
        self.post("/api/members", {"action": "owner", "name": "Alex"})
        task = {"project_id": "orders"}
        created = self.post("/api/task", {**task, "action": "create", "label": "Refunds", "anchors": ["payment"],
                                          "priority": "high", "labels": ["backend"], "before": "t-retry"})
        self.assertEqual((created["id"], created["created_by"], created["priority"]), ("T-1", "Alex", "high"))
        agent = Client(self.origin + "/mcp", server.secret("agent-b"))
        agent.initialize()
        queue = agent.call("list_work", {"project_id": "orders", "status": "todo"})
        self.assertEqual([item["id"] for item in queue], ["T-1", "t-retry"])
        self.post("/api/task", {**task, "action": "move", "task_id": "T-1"})
        edited = self.post("/api/task", {**task, "action": "edit", "task_id": "T-1", "values": {"labels": []}})
        self.assertNotIn("labels", edited)
        queue = agent.call("list_work", {"project_id": "orders", "status": "todo"})
        self.assertEqual([item["id"] for item in queue], ["t-retry", "T-1"])
        refused = self.request("/api/task", {**task, "action": "move", "task_id": "T-1", "status": "done"},
                               {"Origin": self.origin})
        self.assertEqual(refused[0], 409)
        self.assertEqual(self.post("/api/task", {**task, "action": "delete", "task_id": "T-1"}), {"deleted": "T-1"})

    def test_map_review_is_recorded_under_the_owner_name(self):
        self.post("/api/members", {"action": "owner", "name": "Alex"})
        revision = self.request("/api/state")[1]["project"]["revision"]
        draft = self.post("/api/propose", {"project_id": "orders", "base_revision": revision, "reason": "Description",
                                           "operations": [update("cart", description="Check the items.")]})
        self.assertEqual((draft["author"], draft["source"]), ("Alex", "ui"))
        listed = next(p for p in self.request("/api/state")[1]["proposals"] if p["id"] == draft["id"])
        self.assertEqual(listed["source"], "ui")
        self.post("/api/decision", {"id": draft["id"], "version": draft["version"], "action": "approve"})
        history = self.request("/api/state")[1]["project"]["history"]
        approved = next(e for e in history if e["event"] == "approved" and e["proposal_id"] == draft["id"])
        self.assertEqual(approved["actor"], "Alex")


if __name__ == "__main__":
    unittest.main()
