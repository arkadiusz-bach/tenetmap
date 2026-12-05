"""What waits for one agent connection, so it notices it by itself, out of the box.

An agent connected with `tenetmap connect` sends its own token with the session hooks. The hooks then tell it:
at the start of a session everything in its inbox, before each prompt what came since, and when it is about to
stop, what came during its turn (the Stop hook makes it go on, once per novelty). The MCP tool get_inbox and the
prompt work_queue give the same list on demand.

Agents always come to the server (MCP, hooks); the server never connects to them or starts them. Nothing waits in
memory: the state of the work lives on the task (log, result, code, review feedback), so any new session picks it up.
"""

import store
import team

KINDS = ("changes", "mention", "assigned")
LIMIT = 8
CHARS = 3000

WORK_QUEUE = """Work through what waits for you in Tenetmap, in this order, and stop when nothing is left:
1. Changes requested: a person did not accept your result. Read the task with get_task: review_feedback says what
   to change; your earlier result, code and work log say where you stopped. Fix it, log the steps with
   comment_task, and submit a new result with record_result and a new request_id.
2. Mentions: answer each in its comment's thread (comment_task with reply_to) or mark it with ack_mention.
3. Tasks assigned to you in To do: claim the first one you may take (claim_task), in the order of get_inbox.
   A task of yours already In progress (list_work) comes before a new one: continue it from its last work log entry.
get_inbox lists all of it. Follow the binding rules (get_rules, check_change) as always.
Keep the whole state of the work in the app, never only in your session: the next session may be a fresh agent
that knows nothing but the task. The description, criteria, work log, result and code changes must be enough to go
on. Before you stop or pause, add a comment_task entry with where you stopped and what comes next, with the
branch and commits."""


def _last(history, task_id, events):
    for event in reversed(history):
        if event.get("task_id") == task_id and event.get("event") in events:
            return event
    return None


def inbox(project_id, name):
    """Items waiting for this member, most urgent first: [{kind, task_id, label, time, ...}]."""
    data = store.map_data(project_id)
    history = data["history"]
    items = []
    for task in store.task_queue(data["tasks"]):
        if task.get("owner") != name:
            continue
        if task["status"] == "in_progress" and task.get("review_feedback"):
            event = _last(history, task["id"], ("task_changes_requested",))
            items.append(dict(kind="changes", task_id=task["id"], label=task["label"], feedback=task["review_feedback"],
                              by=event["actor"] if event else None, time=event["time"] if event else task["updated_at"]))
        elif task["status"] == "todo":
            event = _last(history, task["id"], ("task_created", "task_edited", "task_reopened", "task_updated"))
            items.append(dict(kind="assigned", task_id=task["id"], label=task["label"], priority=task.get("priority"),
                              due=task.get("due"), time=event["time"] if event else task.get("updated_at", "")))
    for mention in team.list_mentions(project_id, name):
        items.append(dict(kind="mention", task_id=mention["task_id"], label=mention["task_label"],
                          comment_id=mention["comment_id"], by=mention["actor"], comment=mention["comment"],
                          time=mention["time"]))
    items.sort(key=lambda item: KINDS.index(item["kind"]))
    return items


def _line(item):
    def short(text, size=200):
        text = " ".join(str(text or "").split())
        return text if len(text) <= size else text[:size - 1] + "…"
    if item["kind"] == "changes":
        return (f"- CHANGES REQUESTED on {item['task_id']} „{item['label']}” by {item['by'] or 'the owner'}: "
                f"{short(item['feedback'])}")
    if item["kind"] == "mention":
        return (f"- MENTION on {item['task_id']} „{item['label'] or ''}” by {item['by']} (comment_id "
                f"{item['comment_id']}): {short(item['comment'])}")
    extra = "".join(f", {key} {item[key]}" for key in ("priority", "due") if item.get(key))
    return f"- ASSIGNED TO YOU in To do: {item['task_id']} „{item['label']}”{extra}"


def markdown(items, name, intro=None):
    """The inbox as context for the agent; empty when there is nothing."""
    if not items:
        return ""
    lines = [intro or f"Waiting for you in Tenetmap (your connection: {name}):"]
    lines += [_line(item) for item in items[:LIMIT]]
    if len(items) > LIMIT:
        lines.append(f"- … and {len(items) - LIMIT} more (get_inbox).")
    lines += ["", "Handle it before other work unless the user asks otherwise: requested changes first (get_task shows "
              "the feedback, your result and log), then mentions, then claim assigned tasks. The prompt work_queue "
              "has the steps."]
    return "\n".join(lines)[:CHARS]

