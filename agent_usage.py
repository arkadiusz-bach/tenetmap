"""History and usage of the panel assistant: every Claude or Codex run, when, with which
model, how long, how many tokens, which steps it took and what it created.

Kept in its own table of the app database, created on first use.
"""

import json
import os
import sqlite3
import time
from contextlib import closing
from pathlib import Path

SCHEMA = """CREATE TABLE IF NOT EXISTS assistant_runs(
    id TEXT PRIMARY KEY, project_id TEXT, provider TEXT, model TEXT, message TEXT,
    started_at INTEGER, finished_at INTEGER, state TEXT, error TEXT,
    steps TEXT, drafts TEXT, tasks TEXT,
    input_tokens INTEGER, output_tokens INTEGER, cached_tokens INTEGER, cost_usd REAL,
    conversation_id TEXT, events TEXT)"""
ADDED = {"conversation_id": "TEXT", "events": "TEXT"}
FIELDS = ("id", "project_id", "provider", "model", "message", "started_at", "finished_at", "state", "error",
          "steps", "drafts", "tasks", "input_tokens", "output_tokens", "cached_tokens", "cost_usd",
          "conversation_id", "events")
JSON_FIELDS = ("steps", "drafts", "tasks")


def _connect():
    default = Path(__file__).resolve().parent / ".local/map.sqlite3"
    path = Path(os.environ.get("MAP_DB", default)).resolve()
    path.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(path, timeout=15)
    db.row_factory = sqlite3.Row
    db.execute(SCHEMA)
    have = {row["name"] for row in db.execute("PRAGMA table_info(assistant_runs)")}
    for name, kind in ADDED.items():
        if name not in have:
            db.execute(f"ALTER TABLE assistant_runs ADD COLUMN {name} {kind}")
    db.execute("CREATE INDEX IF NOT EXISTS assistant_runs_conversation ON assistant_runs(conversation_id, started_at)")
    return db


def _stored_events(events):
    """Events for replaying the conversation; tool inputs can be whole maps, so they are left out."""
    return json.dumps([{k: v for k, v in e.items() if k not in ("input", "usage")} for e in events],
                      ensure_ascii=False)


def usage_of(events):
    """Sum the token counts and cost the agent reported in its events."""
    total = dict(input_tokens=0, output_tokens=0, cached_tokens=0, cost_usd=None)
    for event in events:
        usage = event.get("usage")
        if not isinstance(usage, dict):
            continue
        # Claude counts prompt text written to its cache separately; it is still fresh input.
        total["input_tokens"] += int(usage.get("input_tokens") or 0) + int(usage.get("cache_creation_input_tokens") or 0)
        total["output_tokens"] += int(usage.get("output_tokens") or 0)
        total["cached_tokens"] += int(usage.get("cache_read_input_tokens") or usage.get("cached_input_tokens") or 0)
        if usage.get("cost_usd") is not None:
            total["cost_usd"] = (total["cost_usd"] or 0) + float(usage["cost_usd"])
    return total


def record(run, events):
    steps, drafts, tasks, error = [], [], [], None
    for event in events:
        if event.get("kind") == "tool":
            steps.append(dict(tool=event.get("tool"), ok=None))
        elif event.get("kind") == "tool_result":
            for step in reversed(steps):
                if step["tool"] == event.get("tool") and step["ok"] is None:
                    step["ok"] = bool(event.get("ok"))
                    break
            if event.get("draft"):
                drafts.append(dict(id=event["draft"], version=event.get("version")))
            if event.get("task"):
                tasks.append(dict(id=event["task"], title=event.get("title")))
        elif event.get("kind") == "done" and not event.get("ok"):
            error = (event.get("text") or "")[:500]
    row = dict(id=run["id"], project_id=run["project_id"], provider=run["provider"], model=run.get("model"),
               message=(run.get("message") or "")[:8000], started_at=run["started_at"],
               finished_at=int(time.time()), state=run["state"], error=error,
               steps=json.dumps(steps, ensure_ascii=False), drafts=json.dumps(drafts, ensure_ascii=False),
               tasks=json.dumps(tasks, ensure_ascii=False), conversation_id=run.get("conversation_id"),
               events=_stored_events(events), **usage_of(events))
    with closing(_connect()) as db, db:
        db.execute(f"INSERT OR REPLACE INTO assistant_runs({','.join(FIELDS)}) VALUES({','.join('?' * len(FIELDS))})",
                   [row[k] for k in FIELDS])


def _row(row):
    item = dict(row)
    item.pop("events", None)
    for key in JSON_FIELDS:
        item[key] = json.loads(item[key] or "[]")
    item["duration_s"] = max(0, (item["finished_at"] or item["started_at"]) - item["started_at"])
    return item


def _totals(rows):
    out = dict(runs=len(rows), failed=0, input_tokens=0, output_tokens=0, cached_tokens=0, cost_usd=None,
               drafts=0, tasks=0, duration_s=0)
    for r in rows:
        out["failed"] += r["state"] != "done"
        for key in ("input_tokens", "output_tokens", "cached_tokens", "duration_s"):
            out[key] += r[key] or 0
        if r["cost_usd"] is not None:
            out["cost_usd"] = (out["cost_usd"] or 0) + r["cost_usd"]
        out["drafts"] += len(r["drafts"])
        out["tasks"] += len(r["tasks"])
    return out


def history(limit=50, now=None):
    now = int(now or time.time())
    with closing(_connect()) as db:
        recent = [_row(r) for r in db.execute(
            "SELECT * FROM assistant_runs ORDER BY started_at DESC LIMIT ?", (max(1, min(int(limit), 500)),))]
        week = [_row(r) for r in db.execute(
            "SELECT * FROM assistant_runs WHERE started_at >= ?", (now - 7 * 86400,))]
    day = [r for r in week if r["started_at"] >= now - 86400]
    providers = {}
    for r in week:
        providers.setdefault(r["provider"], []).append(r)
    return dict(
        runs=recent,
        day=_totals(day),
        week=_totals(week),
        by_provider={name: _totals(rows) for name, rows in sorted(providers.items())},
    )


def conversation(conversation_id, limit=40):
    """Finished runs of one panel conversation, oldest first, with their events for replay."""
    with closing(_connect()) as db:
        rows = db.execute("""SELECT id, provider, model, message, state, started_at, events FROM assistant_runs
                             WHERE conversation_id=? ORDER BY started_at DESC LIMIT ?""",
                          (conversation_id, limit)).fetchall()
    return [dict(id=r["id"], provider=r["provider"], model=r["model"], message=r["message"], state=r["state"],
                 started_at=r["started_at"], events=json.loads(r["events"] or "[]")) for r in reversed(rows)]
