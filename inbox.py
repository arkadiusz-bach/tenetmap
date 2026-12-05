"""What waits for the owner across all projects: drafts of the map to decide, results to accept, proposed
changes of tasks and questions from agents. The interface shows it as one list with a count, so the owner
does not have to look through the proposals and the task board of every project."""
import json

import store

LIMIT = 200  # items in the list; the counts cover everything


def _task_label(task):
    return task.get("label") or task["id"]


def waiting(owner):
    """Items that wait for the owner, newest first, and their number per project."""
    items, counts = [], {}
    with store._transaction() as db:
        projects = [(row["id"], row["name"], json.loads(row["body"]))
                    for row in db.execute("SELECT id,name,body FROM projects ORDER BY rowid")]
        drafts = db.execute("""
            SELECT p.id,p.project_id,p.updated,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            WHERE p.status='pending'""").fetchall()
    names = {pid: name for pid, name, _ in projects}

    def add(project_id, **item):
        counts[project_id] = counts.get(project_id, 0) + 1
        items.append(dict(project_id=project_id, project_name=names.get(project_id, project_id), **item))

    for row in drafts:
        if row["project_id"] in names:
            add(row["project_id"], kind="draft", id=row["id"], label=row["reason"] or row["id"],
                actor=row["author"], at=row["updated"])
    for pid, _name, data in projects:
        for task in data.get("tasks", []):
            if task.get("deleted_at"):
                continue
            if task.get("status") == "review" and (not task.get("reviewer") or task.get("reviewer") == owner):
                add(pid, kind="result", id=task["id"], task_id=task["id"], label=_task_label(task),
                    actor=task.get("owner"), at=task.get("updated") or "")
            for proposal in task.get("proposals") or []:
                if proposal.get("state") == "pending":
                    add(pid, kind="task_change", id=proposal["id"], task_id=task["id"], label=_task_label(task),
                        actor=proposal.get("author"), at=proposal.get("time") or "")
        for question in data.get("questions", []):
            if question.get("status") == "open":
                add(pid, kind="question", id=question["id"], task_id=question.get("task_id"),
                    element_id=question.get("element_id"), label=question.get("question") or question["id"],
                    actor=question.get("asked_by"), at=question.get("asked_at") or "")
    items.sort(key=lambda item: item["at"] or "", reverse=True)
    return dict(items=items[:LIMIT], counts=counts, total=sum(counts.values()))
