"""Pull requests at tasks: github_pulls.py against a stand-in for GitHub (tests/github_fake.py).

No test reaches GitHub. The stand-in refuses everything but GET and remembers every request, so the tests
also show that the app only reads.
"""

import os
from pathlib import Path
import tempfile
import time
import unittest
from unittest.mock import patch

import github_pulls
import project_settings
import server
import store
import team
from tests.github_fake import FakeGitHub
from tests.test_local_ui import LoopbackHTTPTest
from scripts.mcp_client import Client

TOKEN = "token_anna_0123456789"
FINE = "token_fine_0123456789"


class GitHubCase:
    """A database with the demo project "orders", and a GitHub with the public repository anna/shop on its list."""

    def github(self):
        self.fake = FakeGitHub().start()
        self.addCleanup(self.fake.stop)
        env = patch.dict(os.environ, {"TENETMAP_GITHUB_API": self.fake.url, "no_proxy": "127.0.0.1"})
        env.start()
        self.addCleanup(env.stop)
        github_pulls._ANONYMOUS.clear()
        self.fake.token(TOKEN, "anna")
        self.fake.token(FINE, "anna", kind="fine", scopes=(), repos=["anna/vault"])
        self.shop = self.fake.repo("anna/shop")
        project_settings.save("orders", {"repos": [{"repo": "anna/shop"}]})

    def task(self, label, **values):
        return team.add_task("orders", "Ola", label, ["cart"], **values)["id"]

    def sync(self):
        return github_pulls.sync_project("orders", force=True)

    def summary(self):
        return github_pulls.summary("orders", store.map_data("orders")["tasks"])

    def pulls(self, task_id):
        return self.summary()["tasks"].get(task_id, [])

    def state(self, repo="anna/shop"):
        with github_pulls._db() as db:
            return github_pulls._states(db, "orders")[repo.casefold()]


class PullsCase(GitHubCase, unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.database = Path(temp.name) / "map.sqlite3"
        env = patch.dict(os.environ, {"MAP_DB": str(self.database)})
        env.start()
        self.addCleanup(env.stop)
        store.projects()
        self.github()

    def connect(self, token=TOKEN):
        return github_pulls.set_token("orders", token)


class LinkTest(PullsCase):
    def test_pull_request_is_found_by_the_task_id_in_its_title_branch_or_marked_description(self):
        first, second, third, fourth = (self.task(label) for label in ("Retry", "Discount", "Refund", "Lockers"))
        self.assertEqual((first, second, third, fourth), ("T-1", "T-2", "T-3", "T-4"))
        by_title = self.shop.open_pull("t-1: retry a declined payment", "anna/payment-retry")
        by_branch = self.shop.open_pull("Cart with a discount", "anna/T-2-cart-discount")
        by_mark = self.shop.open_pull("Refund", "anna/refund", body="Returns the money.\n\n- Zadania: T-3, T-4\n")
        self.shop.open_pull("Clean up", "anna/cleanup", body="A follow-up of T-1, see also T-12 and CT-1.")
        self.shop.open_pull("Bump T-10 fixtures to T-1x", "anna/t-11-fixtures")
        self.sync()
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls(first)], [(by_title, "title")])
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls(second)], [(by_branch, "branch")])
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls(third)], [(by_mark, "body")])
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls(fourth)], [(by_mark, "body")])
        shown = self.pulls(first)[0]
        self.assertEqual((shown["repo"], shown["title"], shown["state"], shown["branch"], shown["base"], shown["author"]),
                         ("anna/shop", "t-1: retry a declined payment", "open", "anna/payment-retry", "main", "anna"))
        self.assertEqual(shown["url"], "https://github.com/anna/shop/pull/1")

    def test_ids_made_by_agents_are_matched_whole_and_plain_words_are_not(self):
        store.create_task("orders", "t-limit", "Limit", "Codex", anchors=["cart"])
        store.create_task("orders", "t-limit-web", "Limit in the web app", "Codex", anchors=["cart"])
        store.create_task("orders", "limit", "The limit", "Codex", anchors=["cart"])
        web = self.shop.open_pull("Show the limit", "codex/t-limit-web")
        api = self.shop.open_pull("[t-limit] Enforce the limit of the payment", "codex/limit")
        self.sync()
        self.assertEqual([p["number"] for p in self.pulls("t-limit-web")], [web])
        self.assertEqual([p["number"] for p in self.pulls("t-limit")], [api])
        self.assertEqual(self.pulls("limit"), [])

    def test_stranger_cannot_attach_a_pull_request_in_a_public_repository(self):
        task = self.task("Retry")
        self.shop.open_pull("T-1 Free money", "mallory/t-1", author="mallory", association="NONE")
        own = self.shop.open_pull("T-1 Retry", "anna/retry")
        self.sync()
        self.assertEqual([p["number"] for p in self.pulls(task)], [own])
        # In a private repository everyone who can open a pull request was let in by its owner.
        vault = self.fake.repo("anna/vault", private=True)
        bot = vault.open_pull("T-1 Bump the payment library", "bot/t-1-bump", author="dependabot[bot]", association="NONE",
                              bot=True)
        project_settings.save("orders", {"repos": [{"repo": "anna/shop"}, {"repo": "anna/vault"}]})
        self.connect()
        self.sync()
        self.assertEqual([(p["repo"], p["number"]) for p in self.pulls(task)], [("anna/vault", bot), ("anna/shop", own)])

    def test_task_names_its_pull_requests_by_hand_and_in_its_result(self):
        stranger = self.shop.open_pull("Speed up the cart", "mallory/cart", author="mallory", association="NONE")
        task = self.task("Cart", pulls=[f"https://github.com/anna/shop/pull/{stranger}/files", "anna/shop#77",
                                        "Anna/Shop#1", "acme/other#5"])
        self.assertEqual(store.map_data("orders")["tasks"][-1]["pulls"], ["anna/shop#1", "anna/shop#77", "acme/other#5"])
        result = self.shop.open_pull("Checkout copy", "claude/copy")
        store.record_result("orders", "t-copy", "Claude", "Done.", "r-1",
                            code={"pull_request": f"https://github.com/anna/shop/pull/{result}"})
        self.sync()
        shown = self.pulls(task)
        self.assertEqual([(p["repo"], p["number"], p["state"], p["link"]) for p in shown], [
            ("anna/shop", stranger, "open", "manual"), ("anna/shop", 77, "unknown", "manual"),
            ("acme/other", 5, "unknown", "manual")])
        self.assertEqual([p.get("unknown") for p in shown], [None, "missing", "unlisted"])
        self.assertEqual(shown[2]["url"], "https://github.com/acme/other/pull/5")
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls("t-copy")], [(result, "result")])
        # GitHub is not asked again about a pull request it does not have until an hour passed.
        before = len(self.fake.requests)
        self.sync()
        self.assertNotIn("/repos/anna/shop/pulls/77", self.fake.paths(before))

    def test_a_named_pull_request_is_read_even_when_it_is_older_than_the_first_page(self):
        old = self.shop.open_pull("An old change", "anna/old")
        self.shop.merge(old)
        for number in range(100):
            self.shop.open_pull(f"Change {number}", f"anna/change-{number}")
        task = self.task("Old work", pulls=[f"anna/shop#{old}"])
        self.sync()
        self.assertEqual([(p["number"], p["state"]) for p in self.pulls(task)], [(old, "merged")])

    def test_newest_commit_of_a_result_links_its_pull_request(self):
        number = self.shop.open_pull("Checkout copy", "claude/copy")
        sha = self.shop.push(number, "Rewrite the checkout copy")
        store.record_result("orders", "t-copy", "Claude", "Done.", "r-1",
                            code={"commits": [f"{sha[:9]} Rewrite the checkout copy"]})
        self.sync()
        self.assertEqual([(p["number"], p["link"]) for p in self.pulls("t-copy")], [(number, "commit")])

    def test_a_task_with_unexpected_fields_does_not_break_the_view(self):
        # An imported project is not checked field by field, so a task may hold anything.
        self.task("Odd")
        self.shop.open_pull("T-1 Odd", "anna/odd")
        with store._transaction(True) as db:
            data = store._project(db, "orders")
            task = next(item for item in data["tasks"] if item["id"] == "T-1")
            task.update(pulls=7, code="none")
            other = dict(task, id="T-0", pulls=[None, {"a": 1}, "anna/shop#1"], code={"commits": [5, None, "x"], "pull_request": 9})
            data["tasks"].append(other)
            store._save(db, data)
        self.sync()
        views = self.summary()["tasks"]
        self.assertEqual([(pull["number"], pull["link"]) for pull in views["T-1"]], [(1, "title")])
        self.assertEqual([(pull["number"], pull["link"]) for pull in views["T-0"]], [(1, "manual")])

    def test_wrong_references_are_refused(self):
        for pulls in (["#12"], ["https://github.com/anna/shop/issues/1"], ["https://example.com/anna/shop/pull/1"],
                      "anna/shop#1", [f"anna/shop#{n}" for n in range(1, 22)]):
            with self.subTest(pulls=pulls), self.assertRaises(ValueError):
                self.task("Cart", pulls=pulls)


class StateTest(PullsCase):
    def test_state_ci_and_reviews_follow_github(self):
        task = self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry", draft=True)
        first = self.shop.pulls[number]["head"]["sha"]
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["state"], pull["checks"]["state"], pull["review"]["state"]), ("draft", "none", "none"))
        self.assertEqual([(c["sha"], c["subject"]) for c in pull["commits"]], [(first[:7], "T-1 Retry")])

        self.shop.edit(number, draft=False)
        self.shop.check(first, "tests", status="in_progress")
        self.shop.check(first, "lint")
        self.shop.request_review(number, "bartek")
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["state"], pull["checks"]["state"], pull["review"]["state"]),
                         ("open", "pending", "review_requested"))
        self.assertEqual((pull["checks"]["passed"], pull["checks"]["pending"], pull["review"]["requested"]), (1, 1, ["bartek"]))

        self.shop.check(first, "tests", conclusion="failure")
        self.shop.review(number, "bartek", "CHANGES_REQUESTED")
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["checks"]["state"], pull["checks"]["failed"], pull["review"]["state"]),
                         ("failure", 1, "changes_requested"))
        self.assertEqual([(i["name"], i["state"]) for i in pull["checks"]["items"]], [("tests", "failure"), ("lint", "success")])
        self.assertEqual([(r["reviewer"], r["state"], r["stale"]) for r in pull["review"]["reviews"]],
                         [("bartek", "changes_requested", False)])

        # A later revision: the review is of an earlier commit, CI starts again for the new one.
        second = self.shop.push(number, "Limit the retries")
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["head"], pull["commit_count"], pull["checks"]["state"]), (second, 2, "none"))
        self.assertEqual([(r["state"], r["stale"]) for r in pull["review"]["reviews"]], [("changes_requested", True)])
        self.assertEqual(pull["review"]["state"], "changes_requested")

        self.shop.check(second, "tests")
        self.shop.status(second, "deploy/preview", "success")
        self.shop.review(number, "bartek", "APPROVED")
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["checks"]["state"], pull["checks"]["passed"], pull["review"]["state"]), ("success", 2, "approved"))

        self.shop.merge(number)
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["state"], bool(pull["merged_at"])), ("merged", True))
        # GitHub changes nothing in the task: a person accepts a result in the app.
        self.assertEqual(store.map_data("orders")["tasks"][-1]["status"], "todo")

    def test_a_commit_with_more_than_a_hundred_checks_is_read_whole(self):
        task = self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry")
        sha = self.shop.pulls[number]["head"]["sha"]
        for index in range(120):
            self.shop.check(sha, f"job {index:03}", conclusion="failure" if index == 110 else "success")
        self.connect()
        self.sync()
        checks = self.pulls(task)[0]["checks"]
        self.assertEqual((checks["state"], checks["passed"], checks["failed"]), ("failure", 119, 1))
        self.assertEqual(checks["items"][0]["name"], "job 110")
        # Such a commit is read without the shortcut of an unchanged first page, so less often once CI finished.
        before = len(self.fake.requests)
        self.sync()
        self.assertFalse([path for path in self.fake.paths(before) if "check-runs" in path])
        self.shop.check(sha, "job 110", status="in_progress")
        with patch.object(github_pulls, "SETTLED_CHECKS", 0):
            self.sync()
        self.assertEqual(self.pulls(task)[0]["checks"]["state"], "pending")
        before = len(self.fake.requests)
        self.sync()  # while CI runs, at every look
        self.assertEqual(len([path for path in self.fake.paths(before) if "check-runs" in path]), 2)

    def test_a_reviewer_asked_again_is_waited_for_and_comments_do_not_decide(self):
        task = self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry")
        self.shop.review(number, "bartek", "CHANGES_REQUESTED")
        self.shop.review(number, "celina", "APPROVED")
        self.shop.review(number, "bartek", "COMMENTED")
        self.shop.review(number, "mallory", "APPROVED", association="NONE")
        self.shop.review(number, "copilot", "CHANGES_REQUESTED", bot=True)
        self.sync()
        review = self.pulls(task)[0]["review"]
        self.assertEqual(review["state"], "changes_requested")  # bartek's last verdict, not his comment
        self.assertEqual([(r["reviewer"], r["counts"]) for r in review["reviews"]],
                         [("bartek", True), ("celina", True), ("bartek", True), ("mallory", False), ("copilot", False)])
        self.shop.request_review(number, "bartek")
        self.sync()
        self.assertEqual(self.pulls(task)[0]["review"]["state"], "approved")  # celina approved, bartek looks again
        self.shop.review(number, "celina", "DISMISSED")
        self.sync()
        self.assertEqual(self.pulls(task)[0]["review"]["state"], "review_requested")

    def test_the_interface_reloads_only_when_something_visible_changed(self):
        self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry")
        self.connect()
        self.sync()
        generation = store.ui_snapshot("orders")["generation"]
        for _ in range(3):
            self.sync()
        self.assertEqual(store.ui_snapshot("orders")["generation"], generation)
        self.shop.check(self.shop.pulls[number]["head"]["sha"], "tests")
        self.sync()
        self.assertGreater(store.ui_snapshot("orders")["generation"], generation)

    def test_catches_up_after_more_changes_than_a_page_holds(self):
        self.task("Retry")
        numbers = [self.shop.open_pull(f"Change {n}", f"anna/change-{n}") for n in range(130)]
        self.sync()
        with github_pulls._db() as db:
            self.assertEqual(len(github_pulls._cached(db, "orders")), 100)  # the first look takes the newest hundred
        for number in numbers[:120]:
            self.shop.edit(number, title=f"T-1 change {number}")
        self.sync()
        self.assertEqual(len(self.pulls("T-1")), 120)

    def test_old_closed_pull_requests_of_no_task_leave_the_copy(self):
        task = self.task("Retry")
        kept = self.shop.open_pull("T-1 Retry", "anna/retry")
        dropped = self.shop.open_pull("Typo", "anna/typo")
        still_open = self.shop.open_pull("Long work", "anna/long")
        self.shop.merge(kept)
        self.shop.close(dropped)
        with patch.object(github_pulls, "KEEP_DAYS", -400 * 365):  # the stand-in's clock runs in 2026
            self.sync()
        with github_pulls._db() as db:
            self.assertEqual(sorted(number for _repo, number in github_pulls._cached(db, "orders")), [kept, still_open])
        self.assertEqual([p["number"] for p in self.pulls(task)], [kept])
        # A repository taken off the list takes its copy along.
        project_settings.save("orders", {"repos": []})
        self.sync()
        with github_pulls._db() as db:
            self.assertEqual((github_pulls._cached(db, "orders"), github_pulls._states(db, "orders")), ({}, {}))
        self.assertIsNone(self.summary())


class ReadOnlyTest(PullsCase):
    def test_only_get_requests_and_the_token_only_in_its_header(self):
        task = self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry")
        sha = self.shop.pulls[number]["head"]["sha"]
        self.shop.check(sha, "tests")
        self.shop.review(number, "bartek", "APPROVED")
        self.connect()
        self.sync()
        self.shop.merge(number)
        self.sync()
        github_pulls.refresh("orders")
        github_pulls.set_token("orders", "")
        self.assertEqual(self.pulls(task)[0]["state"], "merged")
        self.assertEqual(self.fake.methods(), {"GET"})
        self.assertFalse([path for path in self.fake.paths() if TOKEN in path])
        self.assertEqual({path.split("?")[0] for path in self.fake.paths()}, {
            "/user", "/repos/anna/shop/pulls", f"/repos/anna/shop/pulls/{number}/reviews",
            f"/repos/anna/shop/pulls/{number}/commits", f"/repos/anna/shop/commits/{sha}/check-runs",
            f"/repos/anna/shop/commits/{sha}/status"})

    def test_the_client_cannot_send_anything_but_get(self):
        client = github_pulls.Client(self.fake.url, TOKEN)
        self.assertEqual([name for name in dir(client) if name in ("post", "put", "patch", "delete", "write", "call")], [])
        client.get("/user")
        self.assertEqual(self.fake.methods(), {"GET"})


class LimitTest(PullsCase):
    def test_unchanged_answers_cost_nothing_with_a_token(self):
        self.task("Retry")
        number = self.shop.open_pull("T-1 Retry", "anna/retry")
        self.shop.check(self.shop.pulls[number]["head"]["sha"], "tests")
        self.connect()
        self.sync()
        used = self.fake.used[TOKEN]
        requests = len(self.fake.requests)
        for _ in range(5):
            self.sync()
        self.assertEqual(self.fake.used[TOKEN], used)
        # Every look asks about the list and the CI of the open pull request, and each answer is "not modified".
        self.assertEqual(len(self.fake.requests) - requests, 5 * 3)
        self.assertTrue(all(request[3] for request in self.fake.requests[requests:]))

    def test_without_a_token_the_worker_keeps_to_a_part_of_the_hourly_limit(self):
        self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        with patch.object(github_pulls, "ANONYMOUS_HOURLY", 9):
            for _ in range(6):
                self.sync()
        self.assertEqual(len(self.fake.requests), 9)
        state = self.state()
        self.assertEqual(state["paused_reason"], "budget")
        self.assertGreater(state["next_at"], time.time() + 3000)
        view = self.summary()["repos"][0]
        self.assertEqual((view["paused_reason"], view["paused_until"]), ("budget", state["paused_until"]))
        self.assertEqual(github_pulls.sync_project("orders"), 0)  # nothing is due before the pause ends
        self.assertEqual(len(self.fake.requests), 9)
        self.assertEqual(self.pulls("T-1")[0]["state"], "open")  # what was read stays

    def test_githubs_limit_pauses_every_repository_of_the_project_until_it_resets(self):
        self.fake.repo("anna/web")
        project_settings.save("orders", {"repos": [{"repo": "anna/shop"}, {"repo": "anna/web"}]})
        self.connect()
        self.fake.limit[TOKEN] = self.fake.used[TOKEN]
        self.sync()
        shop, web = self.state(), self.state("anna/web")
        self.assertEqual(shop["paused_reason"], "limit")
        self.assertGreater(shop["next_at"], time.time() + 1700)
        self.assertEqual(web["next_at"], shop["next_at"])
        self.assertEqual((web["paused_until"], web["paused_reason"]), (shop["paused_until"], "limit"))
        self.assertEqual([repo.get("paused_reason") for repo in self.summary()["repos"]], ["limit", "limit"])
        requests = len(self.fake.requests)
        self.assertEqual(github_pulls.sync_project("orders"), 0)
        # A pull request pinned now, or the owner's "read now", does not make the app ask before the pause ends.
        github_pulls.refresh("orders")
        self.assertEqual(github_pulls.sync_project("orders"), 0)
        self.assertEqual(len(self.fake.requests), requests)
        # A secondary limit names its own wait.
        self.fake.limit[TOKEN] = 5000
        self.fake.retry_after = 120
        self.sync()
        self.assertAlmostEqual(self.state()["next_at"], time.time() + 120, delta=5)
        self.sync()
        self.assertNotIn("paused_until", self.state())

    def test_a_failure_is_shown_and_tried_again_later(self):
        self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        self.sync()
        self.fake.broken = 1
        self.sync()
        state = self.state()
        self.assertEqual((state["error"]["code"], state["error"]["status"], state["failures"]), ("github", 502, 1))
        self.assertIn("502", self.summary()["repos"][0]["error"])
        self.assertEqual(self.pulls("T-1")[0]["state"], "open")
        self.assertGreater(state["next_at"], time.time() + github_pulls.POLL_ANONYMOUS)
        self.sync()
        self.assertIsNone(self.state()["error"])
        self.assertNotIn("error", self.summary()["repos"][0])


class MeanwhileTest(PullsCase):
    """A look at GitHub takes seconds, and nobody waits for it: the owner pins a pull request, saves a token or
    deletes the project while one runs."""

    def during_a_look(self, action):
        read = github_pulls._sync_repo

        def interrupted(*args):
            result = read(*args)
            action()  # GitHub has answered, the look has not written down yet when it comes back
            return result

        with patch.object(github_pulls, "_sync_repo", interrupted):
            return self.sync()

    def test_a_look_asked_for_while_another_runs_comes_right_after_it(self):
        task = self.task("Retry")
        self.sync()
        number = self.shop.open_pull("Payment retry", "anna/retry")

        def pin():
            team.edit_task("orders", task, "Ola", {"pulls": [f"anna/shop#{number}"]})
            github_pulls.look("orders")

        self.during_a_look(pin)
        self.assertEqual(self.pulls(task)[0]["commit_count"], 0)  # the look started before the pull request was pinned
        self.assertEqual(self.state()["next_at"], 0)
        self.assertGreater(github_pulls.sync_project("orders"), 0)
        self.assertEqual(self.pulls(task)[0]["commit_count"], 1)
        self.assertGreater(self.state()["next_at"], time.time())

    def test_a_token_saved_while_a_look_runs_is_used_by_the_next_one(self):
        task = self.task("Rotate")
        vault = self.fake.repo("anna/vault", private=True)
        vault.open_pull("T-1 Rotate the keys", "anna/rotate")
        project_settings.save("orders", {"repos": [{"repo": "anna/vault"}]})
        self.during_a_look(self.connect)  # the look itself ran without the token, so GitHub hid the repository
        self.assertNotIn("error", self.state("anna/vault"))
        self.assertNotIn("error", github_pulls.view("orders")["repos"][0])
        self.assertGreater(github_pulls.sync_project("orders"), 0)
        self.assertEqual(self.pulls(task)[0]["state"], "open")

    def test_a_project_deleted_while_a_look_runs_leaves_nothing(self):
        self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        self.connect()

        def delete():
            project = store.map_data("orders")
            store.delete_project("orders", expected_revision=project["revision"], confirmed_name=project["name"])
            project_settings.forget("orders")
            github_pulls.forget("orders")

        self.during_a_look(delete)
        with github_pulls._db() as db:
            for table in ("github_access", "github_repos", "github_pulls"):
                self.assertEqual(db.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0], 0, table)
        self.assertAlmostEqual(github_pulls.run_once(), github_pulls.POLL, delta=1)  # and the worker goes on


class AccessTest(PullsCase):
    def test_a_private_repository_needs_a_token(self):
        task = self.task("Rotate")
        vault = self.fake.repo("anna/vault", private=True)
        number = vault.open_pull("T-1 Rotate the keys", "anna/rotate")
        vault.check(vault.pulls[number]["head"]["sha"], "tests")
        project_settings.save("orders", {"repos": [{"repo": "anna/vault"}]})
        self.sync()
        self.assertEqual(self.state("anna/vault")["error"]["code"], "not_found")
        self.assertIn("read-only token", self.summary()["repos"][0]["error"])
        self.assertEqual(self.pulls(task), [])
        view = self.connect()
        self.assertEqual((view["connected"], view["login"], view["can_write"]), (True, "anna", True))
        self.sync()
        pull = self.pulls(task)[0]
        self.assertEqual((pull["number"], pull["checks"]["state"]), (number, "success"))
        self.assertEqual(github_pulls.view("orders")["repos"][0]["private"], True)

    def test_a_fine_grained_token_reads_ci_from_workflow_runs(self):
        task = self.task("Rotate")
        vault = self.fake.repo("anna/vault", private=True)
        number = vault.open_pull("T-1 Rotate the keys", "anna/rotate")
        sha = vault.pulls[number]["head"]["sha"]
        vault.check(sha, "tests", conclusion="failure")
        vault.check(sha, "tests")  # run again: only the newest run of a workflow counts
        vault.check(sha, "lint", status="queued")
        project_settings.save("orders", {"repos": [{"repo": "anna/vault"}]})
        view = self.connect(FINE)
        self.assertEqual((view["login"], view["can_write"]), ("anna", False))
        self.sync()
        checks = self.pulls(task)[0]["checks"]
        self.assertEqual((checks["state"], checks["passed"], checks["pending"], checks["failed"]), ("pending", 1, 1, 0))
        self.assertEqual(github_pulls.view("orders")["repos"][0]["checks"], "actions")
        before = len(self.fake.requests)
        self.sync()
        self.assertFalse([path for path in self.fake.paths(before) if "check-runs" in path])

    def test_a_token_is_checked_before_it_is_kept_and_never_comes_back(self):
        for wrong in ("short", "has spaces in the token 123456", "token_unknown_0123456789"):
            with self.subTest(token=wrong), self.assertRaises(ValueError):
                self.connect(wrong)
        self.assertFalse(github_pulls.view("orders")["connected"])
        self.fake.stop()
        with self.assertRaisesRegex(ValueError, "not saved"):
            self.connect()
        self.fake = FakeGitHub()
        self.fake.token(TOKEN, "anna")
        self.fake.start(int(os.environ["TENETMAP_GITHUB_API"].rsplit(":", 1)[1]))
        view = self.connect("  " + TOKEN + "\n")
        self.assertEqual((view["connected"], view["login"]), (True, "anna"))
        self.assertNotIn(TOKEN, repr(view) + repr(self.summary()))
        self.assertIn(TOKEN.encode(), self.database.read_bytes() + self.wal())
        # A new token replaces the old one in the file too, and so does removing it.
        other = "token_other_0123456789"
        self.fake.token(other, "anna")
        self.connect(other)
        self.assert_token_gone()
        self.assertIn(other.encode(), self.database.read_bytes() + self.wal())
        github_pulls.set_token("orders", "")
        self.assertFalse(github_pulls.view("orders")["connected"])
        self.assert_token_gone(other)

    def wal(self):
        wal = Path(str(self.database) + "-wal")
        return wal.read_bytes() if wal.exists() else b""

    def assert_token_gone(self, token=TOKEN):
        for file in self.database.parent.iterdir():  # the database and what SQLite keeps next to it
            self.assertNotIn(token.encode(), file.read_bytes(), file.name)

    def test_the_token_and_the_copy_go_with_a_deleted_project(self):
        self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        self.connect()
        self.sync()
        self.assertIn(TOKEN.encode(), self.database.read_bytes() + self.wal())
        github_pulls.forget("orders")
        self.assert_token_gone()
        with github_pulls._db() as db:
            for table in ("github_access", "github_repos", "github_pulls"):
                self.assertEqual(db.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0], 0, table)

    def test_a_rejected_token_is_named_and_a_new_one_starts_clean(self):
        self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        self.connect()
        self.sync()
        del self.fake.tokens[TOKEN]
        self.sync()
        self.assertEqual(self.state()["error"]["code"], "auth")
        self.assertIn("rejected the token", self.summary()["repos"][0]["error"])
        self.fake.token("token_anna_new_0123456789", "anna")
        self.connect("token_anna_new_0123456789")
        self.assertNotIn("error", self.state())
        self.sync()
        self.assertIsNone(self.state()["error"])

    def test_a_renamed_repository_is_followed_but_the_token_never_leaves_github(self):
        task = self.task("Retry")
        self.shop.open_pull("T-1 Retry", "anna/retry")
        self.connect()
        self.fake.rename("anna/shop", "anna/store")
        self.sync()
        self.assertEqual([p["state"] for p in self.pulls(task)], ["open"])
        self.fake.rename("anna/store", "bob/store", elsewhere=True)
        self.fake.moved["anna/shop"] = ("bob/store", True)
        self.sync()
        self.assertEqual(self.state()["error"]["code"], "moved")
        self.assertIn("has moved", self.summary()["repos"][0]["error"])


class InterfaceTest(GitHubCase, LoopbackHTTPTest):
    def setUp(self):
        super().setUp()
        self.github()
        self.own = {"Origin": self.origin}

    def test_owner_connects_the_project_and_the_token_stays_inside(self):
        status, _, view = self.request("/api/github?project=orders")
        self.assertEqual((status, view["connected"], [r["repo"] for r in view["repos"]]), (200, False, ["anna/shop"]))
        self.assertEqual(view["interval"], github_pulls.POLL_ANONYMOUS)
        body = {"project_id": "orders", "action": "token", "token": TOKEN}
        self.assertEqual(self.request("/api/github", body, {})[0], 403)  # not from the local interface
        self.assertEqual(self.request("/api/github", body, {**self.own, "Authorization": "Bearer x"})[0], 403)
        self.assertEqual(self.request("/api/github?project=orders", None, {"Authorization": "Bearer x"})[0], 403)
        status, _, view = self.request("/api/github", body, self.own)
        self.assertEqual((status, view["connected"], view["login"], view["interval"]), (200, True, "anna", github_pulls.POLL))
        for path in ("/api/github?project=orders", "/api/state?project=orders", "/api/project/settings?project=orders",
                     "/api/project/export?project=orders"):
            status, _, answer = self.request(path)
            self.assertEqual(status, 200, path)
            self.assertNotIn(TOKEN, repr(answer), path)
        status, _, answer = self.request("/api/github", {**body, "token": "token_unknown_0123456789"}, self.own)
        self.assertEqual(status, 400)
        self.assertIn("rejected", answer["error"])
        self.assertEqual(self.request("/api/github", {"project_id": "orders", "action": "refresh"}, self.own)[0], 200)
        self.assertEqual(self.request("/api/github", {"project_id": "orders", "action": "other"}, self.own)[0], 400)
        self.assertEqual(self.request("/api/github", {"project_id": "missing", "action": "refresh"}, self.own)[0], 404)
        self.assertEqual(self.request("/api/github?project=missing")[0], 404)
        status, _, view = self.request("/api/github", {**body, "token": ""}, self.own)
        self.assertEqual((status, view["connected"]), (200, False))

    def test_state_carries_the_pull_requests_of_tasks_and_the_owner_pins_one(self):
        number = self.shop.open_pull("Speed up the cart", "anna/cart")
        status, _, task = self.request("/api/task", {"project_id": "orders", "action": "create", "label": "Cart",
                                                     "anchors": ["cart"], "pulls": [f"anna/shop#{number}"]}, self.own)
        self.assertEqual((status, task["pulls"]), (200, [f"anna/shop#{number}"]))
        self.sync()
        state = self.request("/api/state?project=orders")[2]
        self.assertEqual([(p["number"], p["link"], p["state"]) for p in state["pulls"]["tasks"][task["id"]]],
                         [(number, "manual", "open")])
        self.assertEqual(state["pulls"]["repos"], [{"repo": "anna/shop", "waiting": False}])
        self.assertNotIn("pulls", state["project"])  # the project itself holds only what people and agents wrote
        # Unpinning is an edit of the field, kept in the history like any other.
        status, _, task = self.request("/api/task", {"project_id": "orders", "action": "edit", "task_id": task["id"],
                                                     "values": {"pulls": []}}, self.own)
        self.assertEqual((status, "pulls" in task), (200, False))
        state = self.request("/api/state?project=orders")[2]
        self.assertEqual(state["pulls"]["tasks"], {})
        edit = [e for e in state["project"]["history"] if e["event"] == "task_edited"][-1]
        self.assertEqual(edit["before_after"], {"pulls": [[f"anna/shop#{number}"], None]})
        status, _, answer = self.request("/api/task", {"project_id": "orders", "action": "edit", "task_id": task["id"],
                                                       "values": {"pulls": ["not a pull request"]}}, self.own)
        self.assertEqual(status, 400, answer)

    def test_agents_read_the_state_and_pin_a_pull_request_to_their_own_task(self):
        number = self.shop.open_pull("Retry a declined payment", "codex/retry")
        self.shop.check(self.shop.pulls[number]["head"]["sha"], "tests", conclusion="failure")
        self.shop.check(self.shop.pulls[number]["head"]["sha"], "lint")
        codex, claude = (Client(self.origin + "/mcp", server.secret(key)) for key in ("agent", "agent-b"))
        codex.initialize()
        claude.initialize()
        self.assertIn("link_pull_request", {tool["name"] for tool in codex.send("tools/list", {})["tools"]})
        retry = {"project_id": "orders", "task_id": "t-retry"}
        codex.call("claim_task", retry)
        with self.assertRaisesRegex(ValueError, "Only the assignee"):
            claude.call("link_pull_request", {**retry, "pull_request": f"anna/shop#{number}"})
        with self.assertRaisesRegex(ValueError, "not a pull request"):
            codex.call("link_pull_request", {**retry, "pull_request": "#1"})
        task = codex.call("link_pull_request", {**retry, "pull_request": f"https://github.com/anna/shop/pull/{number}"})
        self.assertEqual(task["pulls"], [f"anna/shop#{number}"])
        self.sync()
        read = claude.call("get_task", retry)
        (pull,) = read["pull_requests"]
        self.assertEqual((pull["number"], pull["state"], pull["link"], pull["checks"]["state"], pull["commit_count"]),
                         (number, "open", "manual", "failure", 1))
        self.assertEqual([item["name"] for item in pull["checks"]["items"]], ["tests"])  # only what needs attention
        self.assertNotIn("commits", pull)
        self.assertNotIn("pull_requests", claude.call("get_task", {"project_id": "orders", "task_id": "t-auth"}))
        # Another agent proposes a pull request for a task, and the owner accepts it with one click.
        other = self.shop.open_pull("Authorization result", "claude/auth")
        proposal = claude.call("propose_task_change", {
            "project_id": "orders", "task_id": "t-auth", "values": {"pulls": [f"anna/shop#{other}"]},
            "reason": "The work is in this pull request."})
        status, _, task = self.request("/api/task", {"project_id": "orders", "action": "accept_change",
                                                     "task_id": "t-auth", "proposal_id": proposal["id"]}, self.own)
        self.assertEqual((status, task["pulls"]), (200, [f"anna/shop#{other}"]))
        self.assertEqual(self.fake.methods(), {"GET"})

    def test_deleting_a_project_deletes_its_connection(self):
        self.request("/api/github", {"project_id": "orders", "action": "token", "token": TOKEN}, self.own)
        project = self.request("/api/state?project=orders")[2]["project"]
        body = {"project_id": "orders", "expected_revision": project["revision"], "confirmed_name": project["name"]}
        self.assertEqual(self.request("/api/project/delete", body, self.own)[0], 200)
        with github_pulls._db() as db:
            self.assertIsNone(github_pulls._access(db, "orders"))


if __name__ == "__main__":
    unittest.main()
