#!/usr/bin/env python3
"""Write tests/fixtures/schema-N.sql: a database of the current schema that holds a bit of everything.

tests/test_migrations.py opens every dump with the current code and checks that maps, drafts, history,
task results, agent connections and the connection to GitHub survive the upgrade. Before adding migration N + 1, run this script
with the code that is about to change, so the dump shows what schema N really stored:

    python3 tests/fixtures/make_schema_fixture.py

--code DIR runs it with another checkout, e.g. one made by `git worktree add /tmp/old <commit>`.
The names, tokens and texts in the dump are made up.
"""

import argparse
import importlib
import os
from pathlib import Path
import sqlite3
import sys
import tempfile

HERE = Path(__file__).resolve().parent
OWNER = "Ola"


def optional(name):
    try:
        return importlib.import_module(name)
    except ImportError:
        return None


def activity():
    """Drafts in every state, a second project, task work, members, a question and a hook session."""
    store = importlib.import_module("store")
    team = optional("team")  # schema 2 added members
    hooks = optional("agent_hooks")  # schema 3 added the session hooks
    store.projects()  # creates the database with the demo map "orders" at revision 1
    owner = "Recenzent lokalny"  # the name of the local reviewer in schema 1, before the English interface
    if team:
        team.set_owner(OWNER)
        owner = OWNER
        for key, name in (("agent", "Codex MCP"), ("agent-b", "Claude MCP")):
            team.register_builtin(key, name, f"fixture-{key}-token")
        team.add_member("human", "Bartek")
        team.add_member("agent", "Claude · shop", guardian=OWNER, environment="terminal", project_id="orders")
        old, _ = team.add_member("agent", "Old script", guardian=OWNER)
        team.revoke_member(old["id"])

    # An approved draft that changes a binding assumption: revision 2.
    approved = store.propose("orders", 1, [dict(kind="node", op="update", id="cart", values=dict(
        label="Cart with a discount", assumptions=["The discount applies before tax."]))], "Codex MCP",
        "A discount in the cart")
    store.decide(approved["id"], 1, "approve", owner, "", confirm_rules=True)

    # Changes requested, then a second version that waits for review.
    operations = [
        dict(kind="node", op="add", id="refund", values=dict(label="Refund", type="action", x=900, y=300)),
        dict(kind="edge", op="add", id="e-refund", values=dict(label="refund", source="declined", target="refund")),
    ]
    draft = store.propose("orders", 2, operations, "Claude MCP", "A refund after a refusal")
    store.decide(draft["id"], 1, "request_changes", owner, "Add a description of the step.")
    operations[0]["values"]["description"] = "Return the money after a declined payment."
    store.propose("orders", 2, operations, "Claude MCP", "A refund after a refusal, with a description", draft["id"], 1)

    rejected = store.propose("orders", 2, [dict(kind="node", op="update", id="fulfill", values=dict(
        description="Shipping only by courier."))], "Codex MCP", "Courier only")
    store.decide(rejected["id"], 1, "reject", owner, "We keep the parcel lockers.")

    notes = store.propose("notes", 0, [dict(kind="node", op="add", id="idea", values=dict(
        label="Idea", type="start", x=0, y=0))], owner, "A new map", project_name="Notes")
    store.decide(notes["id"], 1, "approve", owner)

    store.claim_task("orders", "t-retry", "Codex MCP")
    store.record_result("orders", "t-retry", "Codex MCP", "The payment retry works.", "fixture-result-1")
    if team and hasattr(team, "review_task"):
        team.review_task("orders", "t-retry", owner, "request_changes", "Add a limit of attempts.")
    if team and hasattr(team, "ask_owner"):
        question = team.ask_owner("orders", "Codex MCP", "How many times should a payment be retried?",
                                  "fixture-question-1",
                                  element_id="payment")
        team.answer_question("orders", question["id"], owner, "answer", "At most three times.")
        team.draft_rule("orders", question["id"], owner, "At most three payment attempts.")
    if hooks:
        hooks.session_start("orders", {"session_id": "fixture-session"}, "claude", "http://127.0.0.1:8765")
    if optional("github_pulls"):  # schema 5 added pull requests at tasks
        github()


def github():
    """A repository of the project, the owner's read-only token for it and what the worker last read there.
    Nothing is asked of GitHub: the rows are written as the worker would leave them."""
    pulls = importlib.import_module("github_pulls")
    importlib.import_module("project_settings").save(
        "orders", {"repos": [{"repo": "acme/orders", "purpose": "The shop", "branch": "main"}]})
    head, seen = "1f" * 20, "2026-01-05T09:00:00Z"
    pull = dict(
        number=7, title="t-retry: limit the payment attempts", url="https://github.com/acme/orders/pull/7",
        state="open", author="bartek", bot=False, association="MEMBER", branch="retry-limit", head=head, base="main",
        created_at="2026-01-04T08:00:00Z", updated_at=seen, merged_at=None, closed_at=None, marks="", requested=[],
        teams=[], details=dict(
            reviews=[dict(reviewer="ola", bot=False, state="changes_requested", at="2026-01-05T08:30:00Z", commit=head,
                          url="https://github.com/acme/orders/pull/7#pullrequestreview-1", association="OWNER")],
            reviews_for=seen, reviews_etag=None,
            commits=[dict(sha=head, subject="Retry a declined payment", author="bartek", at="2026-01-04T07:50:00Z")],
            commit_count=1, commits_for=head,
            checks={"for": head, "since": 0, "at": 0, "closed": False, "runs_etag": None, "statuses": [],
                    "status_etag": None,
                    "runs": [dict(name="tests", state="success", url="https://github.com/acme/orders/actions/runs/1")]}))
    with pulls._db(True) as db:
        db.execute("INSERT INTO github_access(project_id,token,login,scopes,saved_at) VALUES(?,?,?,?,?)",
                   ("orders", "fixture_github_token_0123456789", "ola", None, "2026-01-05T10:00:00Z"))
        pulls._save_state(db, "orders", "acme/orders", dict(
            private=True, watermark=seen, etag='"fixture"', synced_at="2026-01-05T10:00:00Z", next_at=0, failures=0,
            error=None))
        pulls._save_pull(db, "orders", "acme/orders", pull)


def dump(path):
    """The database as SQL, ending with its schema number (sqlite3's dump leaves user_version out)."""
    db = sqlite3.connect(path)
    try:
        version = db.execute("PRAGMA user_version").fetchone()[0]
        text = "\n".join(db.iterdump())
    finally:
        db.close()
    return version, f"{text}\nPRAGMA user_version={version};\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--code", type=Path, default=HERE.parents[1], help="checkout whose code writes the database")
    parser.add_argument("--output-dir", type=Path, default=HERE, help="where schema-N.sql goes")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as temp:
        os.environ["MAP_DB"] = str(Path(temp) / "map.sqlite3")
        sys.path.insert(0, str(args.code.resolve()))
        activity()
        version, text = dump(os.environ["MAP_DB"])
    path = args.output_dir / f"schema-{version}.sql"
    path.write_text(text, encoding="utf-8")
    print(f"{path}: schema {version}, {len(text.encode())} B")


if __name__ == "__main__":
    main()
