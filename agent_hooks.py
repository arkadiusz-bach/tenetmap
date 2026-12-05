"""Session hooks of Claude Code and Codex, served by Tenetmap itself.

A repository connected with `tenetmap connect` runs a one-line curl command at the start of an agent
session and before each user prompt. The command posts the hook's own JSON (session_id, prompt, ...)
here and prints the reply, which the agent receives as context:

session-start  The binding rules index (fits the hook output caps). Remembers the map revision for
               the session.
prompt         The rules that changed on the map since the revision this session last saw, with
               their full text, and the rules that clearly match the prompt's words (check_change).
Both also list comments that call agents by @name and wait for an answer: all open ones at the
start, then the ones written since the session's previous prompt.
               Empty otherwise. A session that never got the index (the map was down when it
               started, or the repository was connected later) gets it with its first prompt.

The revision each session last saw is kept in the hook_sessions table, one row per session that got
the index. That bookkeeping is not a change of the map, so it does not wake the browser views.
`tenetmap doctor` reads it to tell whether agents get the rules.
"""

import re

from i18n import N_, _
import json

import agent_inbox
import store
import team

INDEX_CHARS = 9000  # Claude Code keeps only the first 10 000 characters of a hook's output.
RELEVANT_RULES = 4
# Rules matching a prompt are shown only on a clear match, so unrelated prompts stay silent.
RELEVANT_MIN_SCORE = 1.35  # about one rare and one common word in a rule's title
RELEVANT_MIN_TERMS = 2
RELEVANT_CHARS = 2500
PROMPT_CHARS = 1500
KEEP_DAYS = 30
CLIENT = re.compile(r"[a-z0-9-]{1,20}")
CHANGED = N_(
    "WARNING: the project's binding rules on the map changed during this session. "
    "Check your plan and changes so far against them before you go on. "
    "If something conflicts with them, tell the human."
)
MENTIONS = N_(
    "Comments on the map's tasks call agents by @name and wait for an answer. If one of them is you (the name of "
    "your MCP connection), handle it: read the task with get_task and answer in the thread with comment_task "
    "reply_to=<comment_id>, or mark it with ack_mention. list_mentions shows your whole inbox."
)
MENTION_LIMIT = 5
MENTION_CHARS = 1500
LATE = N_(
    "This session did not get the index of the project's binding rules from the map at its start, so it gets it now. "
    "Check your plan and changes so far against them before you go on."
)


def _client(value):
    value = (value or "agent").strip().lower()
    if not CLIENT.fullmatch(value):
        raise ValueError(_("Invalid hook client name."))
    return value


def _session(payload):
    value = payload.get("session_id") if isinstance(payload, dict) else None
    return str(value)[:200] if value else "no-session"


def _revision(project_id):
    with store._transaction() as db:
        row = db.execute("SELECT revision FROM projects WHERE id=?", (store._id(project_id),)).fetchone()
    if row is None:
        raise store.NotFound(_("Map {project} not found.", project=project_id))
    return row["revision"]


def _seen(project_id, session):
    with store._transaction() as db:
        row = db.execute("SELECT revision FROM hook_sessions WHERE project_id=? AND session_id=?",
                         (project_id, session)).fetchone()
    return None if row is None else row["revision"]


def _seen_at(project_id, session):
    with store._transaction() as db:
        row = db.execute("SELECT seen_at FROM hook_sessions WHERE project_id=? AND session_id=?",
                         (project_id, session)).fetchone()
    return None if row is None else row["seen_at"]


def mentions_markdown(project_id, since=None):
    """Open mentions of agents, newest first; with since only those written after it. Empty when there are none."""
    found = [m for m in team.open_agent_mentions(project_id) if not since or m["time"] > since]
    if not found:
        return ""
    lines = [_(MENTIONS), ""]
    for item in found[:MENTION_LIMIT]:
        text = " ".join(item["comment"].split())
        text = text if len(text) <= 160 else text[:159] + "…"
        lines.append(f"- @{item['member']} · {item['task_id']} „{item['task_label'] or ''}” · comment_id "
                     f"{item['comment_id']} · {item['actor']}: {text}")
    if len(found) > MENTION_LIMIT:
        lines.append(_("… and {count} more (list_mentions).", count=len(found) - MENTION_LIMIT))
    return "\n".join(lines)[:MENTION_CHARS]


def _remember(project_id, session, client, revision, started=False):
    now = store._now()
    # A plain transaction: the write is not a map change, so the generation that wakes the UI stays.
    with store._transaction() as db:
        db.execute("""INSERT INTO hook_sessions(project_id,session_id,client,revision,started_at,seen_at)
                      VALUES(?,?,?,?,?,?)
                      ON CONFLICT(project_id,session_id) DO UPDATE SET
                        client=excluded.client,revision=excluded.revision,seen_at=excluded.seen_at,
                        started_at=CASE WHEN ? THEN excluded.started_at ELSE hook_sessions.started_at END""",
                   (project_id, session, client, revision, now, now, started))
        if started:
            db.execute("DELETE FROM hook_sessions WHERE seen_at < strftime('%Y-%m-%dT%H:%M:%f', 'now', ?)",
                       (f"-{KEEP_DAYS} days",))


def _waiting(project_id, member, since=None):
    """What waits: the agent's own inbox when the hook sent its token, else the open mentions of all agents."""
    if member is None:
        return mentions_markdown(project_id, since)
    if member.get("project_id") not in (None, project_id):
        return ""
    items = [item for item in agent_inbox.inbox(project_id, member["name"]) if not since or item["time"] > since]
    return agent_inbox.markdown(items, member["name"])


def session_start(project_id, payload, client, base_url=None, member=None):
    """The rules index for a new session (also after /clear or compaction), and what waits for the agent."""
    client = _client(client)
    data = store.project_rules(project_id)
    _remember(project_id, _session(payload), client, data["revision"], started=True)
    if member:
        agent_inbox.remember_session(project_id, member["name"], client, _session(payload))
    mentions = _waiting(project_id, member)
    rules = store.rules_markdown(data, base_url, INDEX_CHARS - (len(mentions) + 2 if mentions else 0))
    return rules + ("\n\n" + mentions if mentions else "")


def prompt(project_id, payload, client, base_url=None, relevant=None, member=None):
    """What the agent should know before this prompt: rule changes, then rules matching the prompt.

    relevant caps the rules matching the prompt (0 turns them off); the hook passes it as ?relevant=N.
    """
    client = _client(client)
    relevant = RELEVANT_RULES if relevant in (None, "") else int(relevant)
    if not 0 <= relevant <= 30:
        raise ValueError(_("relevant takes a number from 0 to 30."))
    session = _session(payload)
    seen = _seen(project_id, session)
    since = _seen_at(project_id, session)
    # Mentions written since this session's last prompt (all open ones after a late start); they come last.
    mentions = _waiting(project_id, member, since if seen is not None else None)
    if member:
        agent_inbox.remember_session(project_id, member["name"], client, session)
    room = INDEX_CHARS - (len(mentions) + 1 if mentions else 0)
    output = []
    if seen is None:
        # The start hook failed (the map was down) or the session predates the connection.
        data = store.project_rules(project_id)
        intro = _(LATE) + "\n\n"
        output.append(intro + store.rules_markdown(data, base_url, room - len(intro)))
        _remember(project_id, session, client, data["revision"], started=True)
    else:
        data = store.project_rules(project_id, since_revision=seen, full=True)
        if data["count"] or data.get("removed"):
            intro = _(CHANGED) + "\n\n"
            output.append(intro + store.rules_markdown(data, base_url, room - len(intro)))
        _remember(project_id, session, client, data["revision"])
    text = payload.get("prompt") if isinstance(payload, dict) else None
    budget = min(RELEVANT_CHARS, room - sum(len(part) + 1 for part in output) - 100)
    if relevant and isinstance(text, str) and text.strip() and budget >= 600:
        found = store.check_change(project_id, text[:PROMPT_CHARS], limit=relevant,
                                   min_score=RELEVANT_MIN_SCORE, min_terms=RELEVANT_MIN_TERMS)
        if found["rules"] or found["element_assumptions"]:
            output.append(store.check_markdown(found, base_url, budget))
    if mentions:
        output.append(mentions)
    return "\n".join(output)


def stop(project_id, payload, client, member=None):
    """When the agent is about to stop: if something came for it during its turn, a Stop decision that makes it go
    on with that. Once per novelty: a continuation the hook caused (stop_hook_active) never blocks again, and what
    the agent was told is remembered as seen. Without the agent's token, or with nothing new, it stays quiet."""
    client = _client(client)
    if member is None or (isinstance(payload, dict) and payload.get("stop_hook_active")):
        return ""
    session = _session(payload)
    seen = _seen(project_id, session)
    if seen is None:
        return ""  # The session never got its start context; its next prompt brings everything.
    waiting = _waiting(project_id, member, _seen_at(project_id, session))
    _remember(project_id, session, client, seen)
    if not waiting:
        return ""
    return json.dumps({"decision": "block", "reason": waiting + "\n\nIf the user asked you to stop or this "
                       "conflicts with what they asked, finish your answer instead and tell them it waits."},
                      ensure_ascii=False)


def sessions(project_id, limit=20):
    """Recent agent sessions of a project, newest first, for `tenetmap doctor`."""
    _revision(project_id)  # NotFound for an unknown project
    with store._transaction() as db:
        rows = db.execute("""SELECT client,session_id,revision,started_at,seen_at FROM hook_sessions
                             WHERE project_id=? ORDER BY seen_at DESC LIMIT ?""", (project_id, limit))
        return [dict(row) for row in rows]
