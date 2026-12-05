"""A project exported as files for a repository: readable Markdown and the canonical project.json.

project.json is the document of transfer.export_project without the export time, so `tenetmap import` restores
the project from it in a fresh installation. The Markdown files say the same for people and agents who have no
Tenetmap: the assumptions with their decisions, the map, every task with its log, and the history. The output
depends only on the project's data, in a fixed order, so two exports of an unchanged project are the same bytes
and a new export shows in git as a readable diff.

Like transfer.py it never holds agent connections, tokens or the project's settings.
"""

import io
import json
import os
from pathlib import Path
import re
import zipfile

from i18n import _
import project_settings
import store
import transfer

DIRECTORY = "docs/export"  # where the files go in a project's repository
MARKER = "project.json"  # a directory with this file holds an earlier export, which a new one may replace
TASK_ORDER = ("in_progress", "review", "blocked", "todo", "done")
TASK_STATUS = {"todo": "To do", "in_progress": "In progress", "blocked": "Blocked", "review": "To review",
               "done": "Done"}
EVENT_TEXT = {
    "task_created": "created the task", "task_claimed": "claimed the task", "task_result": "submitted a result",
    "task_accepted": "accepted the result", "task_changes_requested": "requested changes",
    "task_edited": "edited", "task_moved": "moved the task", "task_deleted": "deleted the task",
    "task_restored": "restored the task", "task_checked": "checked a step", "task_status": "changed the status",
    "task_change_proposed": "proposed a change", "task_change_accepted": "accepted a proposed change",
    "task_change_rejected": "rejected a proposed change", "task_agent_review": "reviewed the task",
    "approved": "approved a draft", "rejected": "rejected a draft", "question_asked": "asked a question",
    "question_answered": "answered a question", "question_dismissed": "dismissed a question",
}


# --- the files ----------------------------------------------------------------------------------------------------


def document(project_id):
    """The canonical data file: the transfer document without the time of the export."""
    data = transfer.export_project(project_id)
    data.pop("exported_at", None)
    return data


def files(project_id):
    """Every file of the export, as {path relative to docs/export: text}."""
    return render(document(project_id))


def render(data):
    project = data["project"]
    tasks = _ordered_tasks(project.get("tasks", []))
    out = {
        "README.md": _readme(data, tasks),
        "assumptions.md": _assumptions(project),
        "map.md": _map(project),
        "tasks.md": _task_index(project, tasks),
        "history.md": _history(data),
        MARKER: json.dumps(data, ensure_ascii=False, indent=1) + "\n",
    }
    for task in tasks:
        out[f"tasks/{_file_id(task['id'])}.md"] = _task(project, task)
    return out


def _ordered_tasks(tasks):
    order = {status: index for index, status in enumerate(TASK_ORDER)}
    return sorted(tasks, key=lambda task: (order.get(task.get("status"), len(order)), task.get("rank") or 0,
                                           task["id"]))


def _file_id(key):
    return re.sub(r"[^A-Za-z0-9._-]", "_", key)


def _cell(text):
    return " ".join(str(text or "").split()).replace("|", "\\|")


def _block(text):
    return str(text or "").strip()


def _date(value):
    return str(value or "")[:16].replace("T", " ")


def _readme(data, tasks):
    project = data["project"]
    nodes = project["nodes"]
    assumptions = [node for node in nodes if node["type"] == "assumption"]
    counts = {status: sum(task.get("status") == status for task in tasks) for status in TASK_ORDER}
    last = max((event.get("time") or "" for event in project.get("history", [])), default="")
    lines = [
        f"# {project['name']}: project export",
        "",
        f"An export of the Tenetmap project `{project['id']}` at map revision {project['revision']}"
        + (f", with the last recorded change from {_date(last)}" if last else "") + ". "
        "The map in Tenetmap is the source of truth: change the project there and export it again "
        f"with `tenetmap export --project {project['id']} --md {DIRECTORY}` or **Export** in the project menu. "
        "Do not edit these files by hand. The export is handed over as a zip or a directory outside git: "
        f"keep `{DIRECTORY}/` in `.gitignore`, so the project's data does not enter the repository's history.",
        "",
        "| File | What it holds |",
        "|---|---|",
        f"| [assumptions.md](assumptions.md) | {len(assumptions)} assumptions with their status, rationale and changes |",
        f"| [map.md](map.md) | {len(nodes)} elements of the map and {len(project['edges'])} arrows, as a tree |",
        f"| [tasks.md](tasks.md) | {len(tasks)} tasks: "
        + ", ".join(f"{TASK_STATUS[status].lower()} {counts[status]}" for status in TASK_ORDER) + " |",
        "| [tasks/](tasks/) | one file per task: description, acceptance criterion, result and the whole log |",
        f"| [history.md](history.md) | {len(project.get('history', []))} history entries and "
        f"{len(data['drafts'])} drafts with their review decisions |",
        f"| [{MARKER}]({MARKER}) | the canonical data: the whole project for `tenetmap import` |",
        "",
        "## Import the project into your own Tenetmap",
        "",
        "1. Start Tenetmap, e.g. `docker compose up -d` in a checkout of Tenetmap, and open http://127.0.0.1:8765.",
        f"2. Unpack the zip you got at the root of the project's repository, so the files land in `{DIRECTORY}`, "
        f"and run `python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) import {DIRECTORY}`. `tenetmap import` "
        "also takes the zip itself. Add `--dry-run` to only check the file, and `--as ID` to import a copy under "
        "another project ID.",
        f"3. Open http://127.0.0.1:8765/?project={project['id']}. Drafts that waited for review still wait.",
        "",
        "The files hold no tokens, agent connections or project settings. Connect agents of your own with "
        f"`tenetmap connect --project {project['id']}` in the project's repository.",
        "",
        "## Where an agent reads the project",
        "",
        "- **Tenetmap first.** An agent reads the assumptions and tasks from Tenetmap: over MCP (`get_rules`, "
        "`list_work`, `get_task`), and without MCP over the `tenetmap` command or the HTTP API. With the repository "
        "connected (`tenetmap connect`) it gets the binding assumptions at the start of each session.",
        f"- **This export when Tenetmap is out of reach.** If `{DIRECTORY}` is there, the agent reads it as a "
        "read-only copy: [assumptions.md](assumptions.md) first (assumptions with the status *accepted* bind the "
        "work), then [tasks.md](tasks.md) for what is in progress and what waits, and the file of a task for its "
        "context and log.",
        "- **The copy can be out of date.** The first line of this file gives the map revision and the time of the "
        "last recorded change. Check with the owner before relying on an old copy.",
        "- **Changes go back to Tenetmap.** The agent does not edit these files. It writes its progress, decisions and "
        "proposed changes of assumptions or tasks in the commit message or the pull request, so a person or an agent "
        "with access enters them into Tenetmap.",
        "",
    ]
    return "\n".join(lines)


# --- assumptions ----------------------------------------------------------------------------------------------------


def _path(nodes, key):
    names, seen = [], set()
    node = nodes.get(key)
    while node and node.get("parent") and node["parent"] not in seen:
        seen.add(node["parent"])
        node = nodes.get(node["parent"])
        if node:
            names.append(node["label"])
    return " / ".join(reversed(names))


def _changes_of(history, key):
    """Approved drafts that changed an element, oldest first."""
    found = []
    for event in history:
        if event.get("event") != "approved":
            continue
        for change in event.get("changes") or []:
            if change.get("id") == key:
                found.append((event, change))
                break
    return found


def _change_kind(change):
    if change.get("before") is None:
        return "added"
    if change.get("after") is None:
        return "removed"
    fields = sorted(key for key in set(change["before"]) | set(change.get("after") or {})
                    if key not in ("x", "y") and change["before"].get(key) != change["after"].get(key))
    return "changed " + ", ".join(fields) if fields else "moved"


def _assumptions(project):
    nodes = {node["id"]: node for node in project["nodes"]}
    history = project.get("history", [])
    groups = {}
    for node in project["nodes"]:
        if node["type"] == "assumption":
            groups.setdefault(node.get("parent"), []).append(node)
    binding = sum(store._binding(node) for items in groups.values() for node in items)
    total = sum(len(items) for items in groups.values())
    lines = [f"# Assumptions of {project['name']}", "",
             f"{binding} of {total} assumptions bind the work (status *accepted*). A proposal does not bind yet, "
             "a superseded assumption no longer does.", ""]
    for parent, items in groups.items():
        group = nodes.get(parent)
        title = group["label"] if group else "Without a group"
        path = _path(nodes, parent) if group else ""
        lines += [f"## {title}", ""]
        if path:
            lines += [f"In {path}.", ""]
        if group and _block(group.get("description")):
            lines += [_block(group["description"]), ""]
        for node in items:
            status = node.get("status") or "accepted"
            lines += [f'<a id="{node["id"]}"></a>', f"### {node['label']}", "",
                      f"`{node['id']}` · status: **{status}**"
                      + (f" · decided {node['decided']}" if node.get("decided") else ""), ""]
            if node.get("superseded_by"):
                successor = nodes.get(node["superseded_by"], {}).get("label", "")
                lines += [f"Superseded by [{successor or node['superseded_by']}](#{node['superseded_by']}).", ""]
            if _block(node.get("description")):
                lines += [_block(node["description"]), ""]
            if _block(node.get("rationale")):
                lines += ["**Rationale:** " + _block(node["rationale"]), ""]
            for text in node.get("assumptions") or []:
                lines.append(f"- {_cell(text)}")
            if node.get("assumptions"):
                lines.append("")
            changes = _changes_of(history, node["id"])
            if changes:
                lines.append("Changes:")
                for event, change in changes:
                    lines.append(f"- revision {event.get('revision')}, {_date(event.get('time'))}: "
                                 f"{_change_kind(change)}; draft by {event.get('author', '?')}, approved by "
                                 f"{event.get('reviewer') or event.get('actor', '?')}. {_cell(event.get('reason'))}")
                lines.append("")
    return "\n".join(lines).rstrip() + "\n"


# --- the map --------------------------------------------------------------------------------------------------------


def _map(project):
    nodes = {node["id"]: node for node in project["nodes"]}
    children = {}
    for node in project["nodes"]:
        parent = node.get("parent") if node.get("parent") in nodes else None
        children.setdefault(parent, []).append(node)
    outgoing = {}
    for edge in project["edges"]:
        outgoing.setdefault(edge["source"], []).append(edge)
    tasks_at = {}
    for task in _ordered_tasks(project.get("tasks", [])):
        for anchor in task.get("anchors") or []:
            tasks_at.setdefault(anchor, []).append(task)
    lines = [f"# Map of {project['name']}", "",
             f"Revision {project['revision']}. Elements nest as on the map; arrows are listed at the element they "
             "start from. Assumptions are described in [assumptions.md](assumptions.md).", ""]

    def element(node, depth, seen):
        nonlocal lines
        if node["id"] in seen:
            return
        seen.add(node["id"])
        if node["type"] == "assumption":
            lines.append(f"{'  ' * max(depth - 2, 0)}- assumption [{node['label']}](assumptions.md#{node['id']})"
                         f" `{node['id']}`" + (f" ({node['status']})" if node.get("status") else ""))
            return
        if lines[-1].startswith(("- ", "  ")):
            lines.append("")
        lines += [f'<a id="{node["id"]}"></a>', f"{'#' * min(depth, 6)} {node['label']}", ""]
        facts = [f"`{node['id']}`", node["type"] + (f" ({node['diagram_kind']})" if node.get("diagram_kind") else "")]
        for field, label in (("owner", "owner"), ("actors", "actors"), ("tags", "tags")):
            value = node.get(field)
            if value:
                facts.append(f"{label}: " + (", ".join(value) if isinstance(value, list) else str(value)))
        lines += [" · ".join(facts), ""]
        if _block(node.get("description")):
            lines += [_block(node["description"]), ""]
        if node.get("assumptions"):
            lines += ["Assumptions of this element:"] + [f"- {_cell(text)}" for text in node["assumptions"]] + [""]
        for edge in outgoing.get(node["id"], []):
            target = nodes.get(edge["target"], {}).get("label", edge["target"])
            detail = ", ".join(_cell(part) for part in (edge.get("label"), edge.get("condition")) if part)
            lines.append(f"- → [{target}](#{edge['target']})" + (f" ({detail})" if detail else "")
                         + (f": {_cell(edge['description'])}" if edge.get("description") else ""))
        if outgoing.get(node["id"]):
            lines.append("")
        for task in tasks_at.get(node["id"], []):
            lines.append(f"- task [{_cell(task['label'])}](tasks/{_file_id(task['id'])}.md) "
                         f"({TASK_STATUS.get(task.get('status'), task.get('status'))})")
        if tasks_at.get(node["id"]):
            lines.append("")
        for child in children.get(node["id"], []):
            element(child, depth + 1, seen)

    seen = set()
    for node in children.get(None, []):
        element(node, 2, seen)
    return "\n".join(lines).rstrip() + "\n"


# --- tasks ----------------------------------------------------------------------------------------------------------


def _task_index(project, tasks):
    nodes = {node["id"]: node for node in project["nodes"]}
    lines = [f"# Tasks of {project['name']}", "",
             "Grouped by status; To do is in the order agents take the work. Each task has its own file with the "
             "description, the acceptance criterion and the log.", ""]
    for status in TASK_ORDER:
        group = [task for task in tasks if task.get("status") == status]
        if not group:
            continue
        lines += [f"## {TASK_STATUS[status]} ({len(group)})", "", "| Task | Assignee | Priority | Map elements |",
                  "|---|---|---|---|"]
        for task in group:
            anchors = ", ".join(f"[{_cell(nodes.get(a, {}).get('label', a))}](map.md#{a})"
                                for a in task.get("anchors") or [])
            lines.append(f"| [{_cell(task['label'])}](tasks/{_file_id(task['id'])}.md) `{task['id']}` | "
                         f"{_cell(task.get('owner') or '')} | {_cell(task.get('priority') or '')} | {anchors} |")
        lines.append("")
    trash = project.get("trash") or []
    if trash:
        lines += ["## Deleted", "", "Kept in the trash for 30 days and in project.json.", ""]
        for task in sorted(trash, key=lambda item: item["id"]):
            lines.append(f"- `{task['id']}` {_cell(task['label'])}, deleted by {task.get('deleted_by', '?')} "
                         f"on {_date(task.get('deleted_at'))}")
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def _task(project, task):
    nodes = {node["id"]: node for node in project["nodes"]}
    tasks = {item["id"]: item for item in project.get("tasks", [])}
    status = TASK_STATUS.get(task.get("status"), task.get("status"))
    lines = [f"# {task['label']}", "", f"`{task['id']}` · **{status}**", ""]
    facts = [("Assignee", task.get("owner")), ("Reviewer", task.get("reviewer")), ("Created by", task.get("created_by")),
             ("Priority", task.get("priority")), ("Labels", ", ".join(task.get("labels") or [])),
             ("Start", task.get("start")), ("Due", task.get("due")),
             ("Accepted", f"{task['accepted_by']}, {_date(task.get('accepted_at'))}" if task.get("accepted_by") else "")]
    lines += [f"- {name}: {_cell(value)}" for name, value in facts if value]
    anchors = ", ".join(f"[{_cell(nodes.get(a, {}).get('label', a))}](../map.md#{a})" for a in task.get("anchors") or [])
    lines.append(f"- Map elements: {anchors}")
    if task.get("depends"):
        lines.append("- Requires: " + ", ".join(
            f"[{_cell(tasks.get(d, {}).get('label', d))}]({_file_id(d)}.md)" for d in task["depends"]))
    lines.append("")
    for title, field in (("Description", "description"), ("Acceptance criterion", "criteria")):
        if _block(task.get(field)):
            lines += [f"## {title}", "", _block(task[field]), ""]
    if task.get("checklist"):
        lines += ["## Steps", ""] + [f"- [{'x' if item.get('done') else ' '}] {_cell(item.get('text'))}"
                                     for item in task["checklist"]] + [""]
    if _block(task.get("result")):
        lines += ["## Result", "", _block(task["result"]), ""]
    code = task.get("code") or {}
    if code:
        lines += ["## Changes in code", ""]
        lines += [f"- commit {_cell(commit)}" for commit in code.get("commits") or []]
        if code.get("pull_request"):
            lines.append(f"- pull request {_cell(code['pull_request'])}")
        if _block(code.get("summary")):
            lines += ["", _block(code["summary"])]
        lines.append("")
    if _block(task.get("review_feedback")):
        lines += ["## Requested changes", "", _block(task["review_feedback"]), ""]
    log = [event for event in project.get("history", []) if event.get("task_id") == task["id"]]
    if log:
        lines += ["## Log", ""]
        for event in log:
            lines += _log_entry(event) + [""]
    return "\n".join(lines).rstrip() + "\n"


def _log_entry(event):
    head = f"**{_date(event.get('time'))} · {event.get('actor', '?')}**"
    kind = event.get("event")
    if kind == "task_comment":
        label = event.get("kind") or "comment"
        extra = [label] + ([f"{event['minutes']} min"] if event.get("minutes") else [])
        if event.get("reply_to"):
            extra.append(f"reply to {event['reply_to']}")
        if event.get("edited_at"):
            extra.append("edited")
        text = "*(deleted)*" if event.get("deleted_at") else _block(event.get("comment"))
        return [f"{head} · {', '.join(extra)} · `{event.get('comment_id', '')}`", "", _quote(text)]
    detail = EVENT_TEXT.get(kind, kind)
    if kind == "task_edited" and event.get("fields"):
        detail += " " + ", ".join(event["fields"])
    if kind in ("task_moved", "task_status") and event.get("status"):
        detail += f" to {TASK_STATUS.get(event['status'], event['status'])}"
    if kind == "task_checked":
        detail += f" ({'done' if event.get('done') else 'not done'}): {_cell(event.get('text'))}"
    lines = [f"{head} · {detail}"]
    for field in ("result", "feedback", "reason", "note", "summary"):
        if _block(event.get(field)):
            lines += ["", _quote(_block(event[field]))]
    if kind == "task_agent_review" and event.get("verdict"):
        lines[0] += f": {event['verdict']}"
    return lines


def _quote(text):
    return "\n".join("> " + line if line else ">" for line in text.splitlines()) if text else ">"


# --- history and drafts ---------------------------------------------------------------------------------------------


def _history(data):
    project = data["project"]
    lines = [f"# History of {project['name']}", "",
             "Every event of the project, oldest first. The task files show the log of each task in full.", ""]
    for event in project.get("history", []):
        kind = event.get("event")
        subject = event.get("label") or event.get("task_id") or event.get("proposal_id") or ""
        text = f"- {_date(event.get('time'))} · r{event.get('revision')} · {event.get('actor', '?')} · " \
               f"{EVENT_TEXT.get(kind, kind)}"
        if event.get("task_id"):
            text += f" · [{_cell(subject)}](tasks/{_file_id(event['task_id'])}.md)"
        elif subject:
            text += f" · {_cell(subject)}"
        lines.append(text)
        if kind in ("approved", "rejected"):
            if _block(event.get("reason")):
                lines.append(f"  - reason: {_cell(event['reason'])}")
            for change in event.get("changes") or []:
                after = change.get("after") or change.get("before") or {}
                lines.append(f"  - {change.get('kind', 'element')} `{change.get('id')}` "
                             f"{_cell(after.get('label', ''))}: {_change_kind(change)}")
    lines += ["", "## Drafts", "",
              "Proposed changes of the map, with every version and the review decisions.", ""]
    for draft in data["drafts"]:
        latest = draft["versions"][-1]["body"] if draft["versions"] else {}
        lines += [f"### {_cell(latest.get('reason')) or draft['id']}", "",
                  f"`{draft['id']}` · **{draft['status']}** · {len(draft['versions'])} version(s) · "
                  f"by {latest.get('author', '?')} · updated {_date(draft['updated'])}", ""]
        for decision in draft["decisions"]:
            lines.append(f"- version {decision['number']}: {decision['action']} by {decision['reviewer']}, "
                         f"{_date(decision['at'])}" + (f": {_cell(decision['feedback'])}" if decision["feedback"]
                                                       else ""))
        if _block(draft.get("feedback")):
            lines.append(f"- feedback: {_cell(draft['feedback'])}")
        lines.append("")
    questions = project.get("questions") or []
    if questions:
        lines += ["## Questions to the owner", ""]
        for item in questions:
            lines.append(f"- **{item.get('status', '?')}** · {item.get('asked_by', '?')}, {_date(item.get('asked_at'))}:"
                         f" {_cell(item.get('question'))}")
            if _block(item.get("answer")):
                lines.append(f"  - answer: {_cell(item['answer'])}")
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


# --- writing ----------------------------------------------------------------------------------------------------------


def write(directory, contents):
    """Write the files to a directory and remove the files of an earlier export that are gone.

    Only a new or empty directory, or one with an earlier export (project.json), is written to, so an export never
    overwrites someone's own files. Returns the paths that changed, in order."""
    root = Path(directory)
    if root.exists() and any(root.iterdir()) and not (root / MARKER).is_file():
        raise store.Conflict(_("{path} already holds other files. Export into an empty directory or into an earlier "
                               "export.", path=root))
    changed = []
    old = {path.relative_to(root).as_posix() for path in root.rglob("*.md")} if root.exists() else set()
    for name in sorted(contents):
        path = root / name
        data = contents[name].encode("utf-8")
        if path.is_file() and path.read_bytes() == data:
            continue
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        changed.append(name)
    for name in sorted(old - set(contents)):
        if name.count("/") <= 1:  # README.md and the like, or tasks/<id>.md: what an export writes
            (root / name).unlink()
            changed.append(name)
    return changed


def zip_bytes(contents, prefix=DIRECTORY):
    """The files in a zip whose paths unpack into docs/export at the root of a repository. Fixed dates keep the
    archive the same for the same project."""
    buffer = io.BytesIO()
    with zipfile.ZipFile(buffer, "w", zipfile.ZIP_DEFLATED) as archive:
        for name in sorted(contents):
            info = zipfile.ZipInfo(f"{prefix}/{name}", date_time=(1980, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            archive.writestr(info, contents[name].encode("utf-8"))
    return buffer.getvalue()


# --- the project's repository on this machine -----------------------------------------------------------------------


def search_roots(own_checkout):
    """Directories with repositories to look in: TENETMAP_REPOS (separated by the path separator), otherwise the
    directory that holds the server's own checkout when it runs from one. In a container there is none."""
    value = os.environ.get("TENETMAP_REPOS")
    if value is not None:
        return [Path(item) for item in value.split(os.pathsep) if item]
    own = Path(own_checkout)
    return [own.parent] if (own / ".git").exists() else []


def _origin(path):
    """owner/name of a GitHub remote of a checkout, read from .git/config without running git."""
    config = path / ".git" / "config"
    try:
        text = config.read_text(encoding="utf-8", errors="replace")
    except OSError:
        return set()
    found = set()
    for url in re.findall(r"^\s*url\s*=\s*(\S+)", text, re.M):
        match = re.search(r"github\.com[:/]+([^/\s]+/[^/\s]+?)(?:\.git)?/?$", url)
        if match:
            found.add(match.group(1).casefold())
    return found


def checkout(project_id, own_checkout):
    """A local checkout of one of the project's repositories (Settings of the project), or None."""
    wanted = [entry["repo"].casefold() for entry in project_settings.repos(project_id)]
    if not wanted:
        return None
    candidates = []
    for root in search_roots(own_checkout):
        try:
            candidates += sorted(path for path in root.iterdir() if (path / ".git").is_dir())
        except OSError:
            continue
    for repo in wanted:  # the owner's order: the first repository is the main one
        for path in candidates:
            if repo in _origin(path):
                return path
    return None


def save_to_repository(project_id, own_checkout):
    """Write the export into docs/export of the project's repository on this machine. Without one, saved=False and
    the browser downloads the zip instead."""
    store._id(project_id)
    contents = files(project_id)
    path = checkout(project_id, own_checkout)
    if path is None:
        return dict(saved=False, reason=_("The server has no checkout of the project's repository, so the "
                                          "browser downloads the export."))
    changed = write(path / DIRECTORY, contents)
    return dict(saved=True, directory=str(path / DIRECTORY), files=len(contents), changed=changed)
