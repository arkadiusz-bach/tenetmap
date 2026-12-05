"""Members and the owner's decisions on work.

Members are the local owner, other people work can be assigned to, and agent connections. A
connection is one agent setup, e.g. "Claude · Linux · shop": a name, where the agent runs, an
optional single project and its own bearer token. Only the token's SHA-256 digest is stored, so a
lost token is replaced, never shown again.

Tasks live in the project document (store.py). Agents create and claim them and submit results over
MCP, usually at the owner's request in a terminal. The owner follows the work at the map and decides
on submitted results here: only a person closes a task.

Questions live next to the tasks. When the map does not settle a decision, an agent asks the owner
(ask_owner) instead of guessing, and reads the answer later over MCP.
"""

from datetime import datetime, timedelta, timezone
import hashlib
import re
import uuid
import secrets
import unicodedata

from i18n import N_, _
import store

MEMBER_KINDS = ("human", "agent")
MAX_MEMBER_NAME, MAX_MEMBER_TEXT = 60, 200
SEEN_EVERY = 60  # seconds between last_seen writes; it only shows whether a connection is in use


def _digest(token):
    return hashlib.sha256(token.encode()).hexdigest()


def new_token(nbytes=32):
    """A random token that never starts with "-", so that a command line never takes it for an option."""
    while True:
        token = secrets.token_urlsafe(nbytes)
        if not token.startswith("-"):
            return token


def _name(value):
    name = value.strip() if isinstance(value, str) else ""
    if not 1 <= len(name) <= MAX_MEMBER_NAME or not name.isprintable():
        raise ValueError(_("A member name needs 1 to {limit} characters.", limit=MAX_MEMBER_NAME))
    return name


def _member_name(value):
    name = _name(value)
    if name.casefold() in (store.LOCAL_REVIEWER.casefold(), store.FORMER_LOCAL_REVIEWER.casefold()):
        raise ValueError(_("The name “{name}” stands for a browser where nobody gave a name.",
                           name=store.LOCAL_REVIEWER))
    return name


def _optional_text(value, label):
    if value is None:
        return None
    if not isinstance(value, str) or len(value) > MAX_MEMBER_TEXT:
        raise ValueError(_("The field “{field}” takes text of up to {limit} characters.", field=_(label),
                           limit=MAX_MEMBER_TEXT))
    return value.strip() or None


def _member(row):
    item = {key: row[key] for key in ("id", "name", "kind", "guardian", "environment", "project_id",
                                      "created", "revoked", "last_seen")}
    item.update(builtin=bool(row["builtin"]), internal=bool(row["internal"]), has_token=bool(row["token_hash"]))
    return item


def _row(db, member_id):
    row = db.execute("SELECT * FROM members WHERE id=?", (store._id(member_id),)).fetchone()
    if row is None:
        raise store.NotFound(_("Member {id} not found.", id=member_id))
    return row


def _unique(db, name, member_id=None):
    for row in db.execute("SELECT id,name FROM members"):
        if row["id"] != member_id and row["name"].casefold() == name.casefold():
            raise store.Conflict(_("A member named “{name}” already exists.", name=row["name"]))


def _key(db, name):
    """A readable, unique ID derived from the name, e.g. claude-linux-shop."""
    ascii_name = unicodedata.normalize("NFKD", name.replace("ł", "l").replace("Ł", "L"))
    base = re.sub(r"[^a-z0-9]+", "-", ascii_name.encode("ascii", "ignore").decode().lower()).strip("-")[:40]
    base = base or "member"
    key, number = base, 2
    while key == store.OWNER_ID or db.execute("SELECT 1 FROM members WHERE id=?", (key,)).fetchone():
        key, number = f"{base}-{number}", number + 1
    return key


def members():
    """Everyone who can act on maps, people first. Tokens are never returned, only whether one is set."""
    with store._transaction() as db:
        return [_member(row) for row in db.execute("SELECT * FROM members ORDER BY kind='agent',created,rowid")]


def owner_name():
    """The name browser actions are recorded under: the owner's, or the generic reviewer until it is set."""
    with store._transaction() as db:
        row = db.execute("SELECT name FROM members WHERE id=?", (store.OWNER_ID,)).fetchone()
    return row["name"] if row else store.LOCAL_REVIEWER


def set_owner(name):
    """Name the person at the local map. Later decisions, tasks and history carry this name."""
    name = _member_name(name)
    with store._transaction(True) as db:
        _unique(db, name, store.OWNER_ID)
        db.execute("""INSERT INTO members(id,name,kind,created) VALUES(?,?,'human',?)
                      ON CONFLICT(id) DO UPDATE SET name=excluded.name,revoked=NULL""",
                   (store.OWNER_ID, name, store._now()))
        return _member(_row(db, store.OWNER_ID))


def add_member(kind, name, guardian=None, environment=None, project_id=None):
    """Add a person to assign work to, or an agent connection. Returns (member, token or None).

    The token is returned once; afterwards only its digest exists. project_id limits a connection
    to one project. guardian names the person responsible for an agent.
    """
    if kind not in MEMBER_KINDS:
        raise ValueError(_("A member is a person (human) or an agent connection (agent)."))
    name = _member_name(name)
    guardian = _optional_text(guardian, N_("Guardian"))
    environment = _optional_text(environment, N_("Environment"))
    project_id = project_id or None
    if kind == "human" and (environment or project_id):
        raise ValueError(_("Only an agent connection has an environment and a project."))
    token = new_token() if kind == "agent" else None
    with store._transaction(True) as db:
        if project_id is not None:
            store._project(db, project_id)
        _unique(db, name)
        key = _key(db, name)
        db.execute("""INSERT INTO members(id,name,kind,guardian,environment,project_id,token_hash,created)
                      VALUES(?,?,?,?,?,?,?,?)""",
                   (key, name, kind, guardian, environment, project_id, token and _digest(token), store._now()))
        return _member(_row(db, key)), token


def issue_token(member_id):
    """Give an agent connection a new token. The previous one stops working immediately."""
    token = new_token()
    with store._transaction(True) as db:
        row = _row(db, member_id)
        if row["kind"] != "agent":
            raise ValueError(_("Only an agent connection has a token."))
        if row["internal"]:
            raise ValueError(_("The server manages the token of the agent panel."))
        db.execute("UPDATE members SET token_hash=?,revoked=NULL WHERE id=?", (_digest(token), row["id"]))
        return _member(_row(db, row["id"])), token


def revoke_member(member_id):
    """Switch a member off: an agent's token stops working, a person leaves the assignee lists.

    Their tasks and history stay as they are.
    """
    with store._transaction(True) as db:
        row = _row(db, member_id)
        if row["id"] == store.OWNER_ID or row["internal"]:
            raise ValueError(_("This member cannot be switched off."))
        db.execute("UPDATE members SET revoked=? WHERE id=? AND revoked IS NULL", (store._now(), row["id"]))
        return _member(_row(db, row["id"]))


def restore_member(member_id):
    """Bring a person back. An agent connection comes back with a new token (issue_token)."""
    with store._transaction(True) as db:
        row = _row(db, member_id)
        if row["kind"] != "human":
            raise ValueError(_("An agent connection comes back with a new token."))
        db.execute("UPDATE members SET revoked=NULL WHERE id=?", (row["id"],))
        return _member(_row(db, row["id"]))


def register_builtin(key, name, token, internal=False):
    """Mirror a built-in agent whose token is a file in the server's state directory.

    The file holds the valid token, except after the owner revoked the agent: that survives restarts.
    internal marks the panel's own identities, which the owner cannot revoke or reissue.
    """
    digest = _digest(token)
    with store._transaction(True) as db:
        row = db.execute("SELECT * FROM members WHERE id=?", (store._id(key),)).fetchone()
        if row is None:
            db.execute("""INSERT INTO members(id,name,kind,token_hash,builtin,internal,created)
                          VALUES(?,?,'agent',?,1,?,?)""", (key, name, digest, int(internal), store._now()))
        elif not row["builtin"]:
            raise store.Conflict(_("ID {id} already belongs to another member.", id=key))
        elif row["revoked"] is None and row["token_hash"] != digest:
            db.execute("UPDATE members SET token_hash=? WHERE id=?", (digest, key))


def connection(token):
    """The active agent connection holding this bearer token, as dict(id, name, project_id, last_seen), or None.

    Unlike authenticate, it does not mark the connection as in use, so `tenetmap doctor` can check a token
    without hiding whether the agent itself ever connected.
    """
    if not isinstance(token, str) or not token:
        return None
    with store._transaction() as db:
        row = db.execute("""SELECT id,name,project_id,last_seen FROM members
                            WHERE token_hash=? AND kind='agent' AND revoked IS NULL""", (_digest(token),)).fetchone()
    return None if row is None else dict(row)


def authenticate(token):
    """The active agent connection holding this bearer token, as dict(id, name, project_id), or None."""
    row = connection(token)
    if row is None:
        return None
    seen = row["last_seen"]
    if not seen or (datetime.now(timezone.utc) - datetime.fromisoformat(seen)).total_seconds() >= SEEN_EVERY:
        with store._transaction(True) as db:
            db.execute("UPDATE members SET last_seen=? WHERE id=?", (store._now(), row["id"]))
    return dict(id=row["id"], name=row["name"], project_id=row["project_id"])


def member_name(name, kind=None):
    """The exact name of an active member (any letter case accepted), for work assigned over MCP."""
    wanted = _name(name).casefold()
    with store._transaction() as db:
        for row in db.execute("SELECT name,kind FROM members WHERE revoked IS NULL AND internal=0"):
            if row["name"].casefold() == wanted and kind in (None, row["kind"]):
                return row["name"]
    if kind == "human":
        raise ValueError(_("There is no active person named “{name}”. Names are in the Members view.", name=name))
    raise ValueError(_("There is no active member named “{name}”. Names are in the Members view.", name=name))


# Tasks: the owner's side. Agents create, claim and submit tasks over MCP (store.py); the owner decides.

def _review(data, task, actor, decision, feedback):
    feedback = feedback.strip()
    if decision not in ("accept", "request_changes"):
        raise ValueError(_("Unknown decision on a result."))
    if decision == "request_changes" and not feedback:
        raise ValueError(_("Write what needs to change."))
    if task["status"] != "review":
        raise store.Conflict(_("This task does not wait for review. Refresh the view."))
    now = store._now()
    note = {"feedback": feedback} if feedback else {}
    if decision == "accept":
        task.update(status="done", accepted_by=actor, accepted_at=now, updated_at=now)
        task.pop("review_feedback", None)  # Settled; the history keeps it.
        store._history(data, "task_accepted", actor, task_id=task["id"], label=task["label"], **note)
    else:
        task.update(status="in_progress", review_feedback=feedback, updated_at=now)
        store._history(data, "task_changes_requested", actor, task_id=task["id"], label=task["label"], **note)


def _expected(task, expected_updated_at, message):
    if expected_updated_at is not None and task.get("updated_at") != expected_updated_at:
        raise store.Conflict(message)


def review_task(project_id, task_id, actor, decision, feedback="", expected_updated_at=None):
    """The owner's decision on a result that waits for review.

    accept closes the task as done. request_changes returns it to its assignee with the feedback,
    which an agent reads in list_work, get_task and get_element_context before a new record_result.
    """
    store._text(actor, "actor")
    store._text(feedback, "feedback", False)
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        if task["status"] == "review":
            _expected(task, expected_updated_at,
                      _("The assignee changed the result in the meantime. Read it again before you decide."))
        _review(data, task, actor, decision, feedback)
        store._save(db, data)
        return task


# The owner's board: tasks added, edited, moved between columns and reordered by a person in the app.
# A person still closes a task only by accepting its result, and only an assignee submits a result.

TASK_EDIT_FIELDS = ("label", "description", "criteria", "owner", "reviewer", "anchors", "depends", "priority", "labels",
                    "checklist", "start", "due", "pulls")
# Fields whose old and new values a task_edited event keeps in before_after ("changes" is taken: the diff of a map
# proposal, which the board does not get). Long texts and lists of steps only name the field.
SHORT_FIELDS = ("label", "owner", "reviewer", "priority", "labels", "start", "due", "anchors", "depends", "pulls")
TRASH_DAYS = 30
CHANGED_ELSEWHERE = N_("Someone changed this task in the meantime. Look at it again and repeat the change.")


def _person(name, kind=None):
    return member_name(name, kind) if name not in (None, "") else None


def _check_depends(data, task_id, depends):
    tasks = store._index(data["tasks"])
    if task_id in depends:
        raise ValueError(_("A task cannot depend on itself."))
    missing = [key for key in depends if key not in tasks]
    if missing:
        raise ValueError(_("These required tasks do not exist: {tasks}.", tasks=", ".join(missing)))
    # The new prerequisites must not lead back to this task.
    seen, stack = set(), list(depends)
    while stack:
        key = stack.pop()
        if key == task_id:
            raise ValueError(_("These prerequisites would make a cycle: the task would wait for itself."))
        if key not in seen:
            seen.add(key)
            stack.extend(tasks[key].get("depends", ()) if key in tasks else ())


def _check_anchors(data, anchors):
    if not anchors:
        raise ValueError(_("Pin the task to at least one element of the map."))
    elements = store._index(data["nodes"] + data["edges"])
    unknown = [key for key in anchors if key not in elements]
    if unknown:
        raise ValueError(_("These elements are not on the map: {ids}.", ids=", ".join(unknown)))


def _task_values(values):
    """Checked fields of a task as the owner edits them; None or an empty value clears an optional field."""
    if not isinstance(values, dict) or set(values) - set(TASK_EDIT_FIELDS):
        raise ValueError(_("Fields not allowed for {kind}.", kind="task"))
    result = {}
    for field, value in values.items():
        if field == "label":
            result[field] = store._text(value, "label").strip()
        elif field in ("description", "criteria"):
            result[field] = store._text(value or "", field, False).strip() or None
        elif field == "owner":
            result[field] = _person(value)
        elif field == "reviewer":
            result[field] = _person(value, "human")
        elif field in ("anchors", "depends"):
            result[field] = store._ids(value or [])
        elif field == "priority":
            result[field] = store._task_priority(value) if value else None
        elif field == "labels":
            result[field] = store._task_labels(value or []) or None
        elif field == "checklist":
            result[field] = store._task_checklist(value or []) or None
        elif field in ("start", "due"):
            result[field] = store._task_date(value, field) if value else None
        elif field == "pulls":
            result[field] = store._task_pulls(value or []) or None
    return result


def _new_task_id(data):
    # IDs of deleted tasks stay taken: the history still names them, and a new task must not inherit their events.
    taken = {item["id"] for item in data["tasks"] + data["nodes"] + data["edges"]}
    taken |= {event["task_id"] for event in data["history"] if isinstance(event.get("task_id"), str)}
    numbers = [int(match[1]) for key in taken if (match := re.fullmatch(r"T-(\d+)", key))]
    number = max(numbers, default=0) + 1
    while f"T-{number}" in taken:
        number += 1
    return f"T-{number}"


def _place(data, task, before=None):
    """Put a task right before another one in the board's order, or at the end of its column."""
    order = [item for item in store.task_queue(data["tasks"]) if item is not task]
    if before is not None:
        positions = [index for index, item in enumerate(order) if item["id"] == before]
        if not positions:
            raise store.NotFound(_("Task {id} not found.", id=before))
        index = positions[0]
    else:
        column = [index for index, item in enumerate(order) if item["status"] == task["status"]]
        index = column[-1] + 1 if column else len(order)
    order.insert(index, task)
    for rank, item in enumerate(order, 1):
        item["rank"] = rank


def set_board(project_id, actor, wip=None, wip_per_owner=None):
    """The owner's work-in-progress limits. wip maps a column to its limit, which the board shows; wip_per_owner
    caps the tasks one assignee has in progress, and claim_task refuses one more."""
    store._text(actor, "actor")
    wip = wip or {}
    if not isinstance(wip, dict) or set(wip) - store.TASK_STATES:
        raise ValueError(_("Unknown task status."))
    for value in [*wip.values(), wip_per_owner]:
        if value is not None and (type(value) is not int or not 1 <= value <= 99):
            raise ValueError(_("A limit is a whole number from 1 to 99."))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        data["board"] = {"wip": {key: value for key, value in wip.items() if value}, "wip_per_owner": wip_per_owner}
        store._save(db, data)
        return store.board_settings(data)


def add_task(project_id, actor, label, anchors, before=None, **values):
    """A task the owner adds on the board. It gets the next free ID T-<n> and joins the end of To do,
    or the place before another task."""
    store._text(actor, "actor")
    values = _task_values({"label": label, "anchors": anchors, **values})
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        _check_anchors(data, values["anchors"])
        task_id = _new_task_id(data)
        _check_depends(data, task_id, values.get("depends") or [])
        task = dict(id=task_id, label=values["label"], status="todo", owner=values.get("owner"),
                    depends=values.get("depends") or [], anchors=values["anchors"], created_by=actor,
                    updated_at=store._now())
        task.update({key: value for key, value in values.items() if key not in task and value is not None})
        data["tasks"].append(task)
        _place(data, task, before)
        store._history(data, "task_created", actor, task_id=task_id, label=task["label"])
        store._save(db, data)
        return task


def _apply_edit(data, task, actor, values, **extra):
    """Checked values written to a task, with a task_edited event; the names of the changed fields."""
    if "anchors" in values:
        _check_anchors(data, values["anchors"])
    if "depends" in values:
        _check_depends(data, task["id"], values["depends"])
    if "owner" in values and not values["owner"] and task["status"] in ("in_progress", "review"):
        raise store.Conflict(_("A task in progress needs an assignee. Move it back to To do first."))
    merged = {**{key: task.get(key) for key in ("start", "due")}, **values}
    if merged.get("start") and merged.get("due") and merged["start"] > merged["due"]:
        raise ValueError(_("The start cannot come after the due date."))
    changed = [field for field in TASK_EDIT_FIELDS if field in values and values[field] != task.get(field)]
    if not changed:
        return changed
    before_after = {field: [task.get(field), values[field]] for field in changed if field in SHORT_FIELDS}
    for field in changed:
        if field == "owner" or values[field] is not None:
            task[field] = values[field] if field != "depends" else values[field] or []
        else:
            task.pop(field, None)
    task["updated_at"] = store._now()
    if set(changed) & {"label", "description", "criteria", "anchors", "depends"}:
        task["planned_at"] = task["updated_at"]  # The plan changed: an agent's review of it is out of date.
    if "owner" in changed:
        extra["owner"] = task.get("owner")
    store._history(data, "task_edited", actor, task_id=task["id"], label=task["label"], fields=changed,
                   before_after=before_after, **extra)
    return changed


def edit_task(project_id, task_id, actor, values, expected_updated_at=None):
    """The owner changes what a task says, who does and accepts it, where it sits on the map and what it waits for."""
    store._text(actor, "actor")
    values = _task_values(values)
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        _expected(task, expected_updated_at, _(CHANGED_ELSEWHERE))
        if _apply_edit(data, task, actor, values):
            store._save(db, data)
        return task


# Fields another member may propose to change in a task; the owner accepts or rejects the proposal.
PROPOSAL_FIELDS = ("label", "description", "criteria", "labels", "priority", "anchors", "depends", "start", "due",
                   "pulls")
MAX_PENDING_PROPOSALS = 20


def link_pull(project_id, task_id, actor, pull_request):
    """The assignee pins a pull request to their task, so its state shows there while the work goes on.
    The task history keeps it as an edit of the field pulls."""
    if not store.pull_ref(pull_request):
        raise ValueError(_("“{value}” is not a pull request. Give its address on GitHub or owner/name#number.",
                           value=str(pull_request)[:120]))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._owned_task(data, task_id, actor)
        if task["status"] == "done":
            raise store.Conflict(_("The task is done."))
        pulls = store._task_pulls([*(task.get("pulls") or []), pull_request])
        if _apply_edit(data, task, actor, {"pulls": pulls}):
            store._save(db, data)
        return task


def _proposal(task, proposal_id):
    for item in task.get("proposals") or []:
        if item["id"] == proposal_id:
            return item
    raise store.NotFound(_("Proposal {id} not found.", id=proposal_id))


def propose_task_change(project_id, task_id, actor, values, reason=""):
    """A member, usually an agent, proposes new values of a task's fields. Nothing changes until the owner
    accepts; the proposal keeps the values it replaces, so a field changed in the meantime makes it outdated."""
    store._text(actor, "actor")
    reason = store._text(reason or "", "reason", False).strip()[:2000]
    if not isinstance(values, dict) or not values or set(values) - set(PROPOSAL_FIELDS):
        raise ValueError(_("A proposal changes some of these fields: {fields}.", fields=", ".join(PROPOSAL_FIELDS)))
    values = _task_values(values)
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        if task["status"] == "done":
            raise store.Conflict(_("The task is done."))
        if "anchors" in values:
            _check_anchors(data, values["anchors"])
        if "depends" in values:
            _check_depends(data, task["id"], values["depends"])
        changes = {field: [task.get(field), value] for field, value in values.items() if value != task.get(field)}
        if not changes:
            raise ValueError(_("The proposal changes nothing: the task already says this."))
        pending = [item for item in task.get("proposals") or [] if item["state"] == "pending"]
        if len(pending) >= MAX_PENDING_PROPOSALS:
            raise store.Conflict(_("This task already has {count} proposals waiting for the owner.", count=len(pending)))
        proposal = dict(id="tp-" + uuid.uuid4().hex[:10], author=actor, time=store._now(), changes=changes,
                        state="pending")
        if reason:
            proposal["reason"] = reason
        task.setdefault("proposals", []).append(proposal)
        store._history(data, "task_change_proposed", actor, task_id=task["id"], label=task["label"],
                       proposal_id=proposal["id"], fields=list(changes), **({"reason": reason} if reason else {}))
        store._save(db, data)
        return proposal


def _outdated(task, proposal):
    return [field for field, (before, _after) in proposal["changes"].items() if task.get(field) != before]


def decide_task_change(project_id, task_id, proposal_id, actor, accept, note=""):
    """The owner accepts a proposal (its values are written as an edit by the owner, naming the author) or rejects
    it with an optional note. A proposal whose fields changed since it was made cannot be accepted."""
    store._text(actor, "actor")
    note = store._text(note or "", "note", False).strip()[:2000]
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        proposal = _proposal(task, proposal_id)
        if proposal["state"] != "pending":
            raise store.Conflict(_("This proposal was already decided."))
        if accept:
            stale = _outdated(task, proposal)
            if stale:
                raise store.Conflict(_("The task changed since the proposal was made ({fields}). Ask for a new one.",
                                       fields=", ".join(stale)))
            _apply_edit(data, task, actor, {field: after for field, (_before, after) in proposal["changes"].items()},
                        proposed_by=proposal["author"], proposal_id=proposal_id)
        proposal.update(state="accepted" if accept else "rejected", decided_by=actor, decided_at=store._now())
        if note:
            proposal["note"] = note
        store._history(data, "task_change_accepted" if accept else "task_change_rejected", actor, task_id=task["id"],
                       label=task["label"], proposal_id=proposal_id, author=proposal["author"],
                       **({"note": note} if note else {}))
        store._save(db, data)
        return task


def move_task(project_id, task_id, actor, status=None, before=None, feedback="", expected_updated_at=None):
    """A card moved on the board: to another column, to another place in the order, or both.

    Moving a result from To review to Done accepts it, and back to In progress asks for changes with the
    feedback. Only an assignee submits a result, so no card moves into To review, and a person closes a
    task only by accepting its result. Done reopens into To do, In progress or Blocked."""
    store._text(actor, "actor")
    store._text(feedback or "", "feedback", False)
    if status is not None and status not in store.TASK_STATES:
        raise ValueError(_("Unknown task status."))
    if before is not None:
        store._id(before)
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        _expected(task, expected_updated_at, _(CHANGED_ELSEWHERE))
        if before == task["id"]:
            before = None
        previous = task["status"]
        target = status or previous
        if target != previous:
            if previous == "review":
                if target not in ("done", "in_progress"):
                    raise store.Conflict(_("A result waits for review: accept it or ask for changes."))
                _review(data, task, actor, "accept" if target == "done" else "request_changes", feedback or "")
            elif target == "review":
                raise store.Conflict(_("Only the assignee submits a result for review."))
            elif target == "done":
                raise store.Conflict(_("A person closes a task by accepting its result in To review."))
            else:
                if target == "in_progress":
                    if not task.get("owner"):
                        raise store.Conflict(_("Assign the task to someone before it moves to In progress."))
                    store._prerequisites(data, task)
                event = "task_reopened" if previous == "done" else "task_updated"
                if previous == "done":
                    for field in ("accepted_by", "accepted_at"):
                        task.pop(field, None)
                task.update(status=target, updated_at=store._now())
                store._history(data, event, actor, task_id=task["id"], label=task["label"], before=previous,
                               after=target)
        _place(data, task, before)
        store._save(db, data)
        return task


def delete_task(project_id, task_id, actor, expected_updated_at=None):
    """Remove a task the owner no longer wants. Tasks that require it must drop it first."""
    store._text(actor, "actor")
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        _expected(task, expected_updated_at, _(CHANGED_ELSEWHERE))
        dependents = [item["id"] for item in data["tasks"] if task["id"] in item.get("depends", ())]
        if dependents:
            raise store.Conflict(_("These tasks require this one: {tasks}. Remove it from their prerequisites first.",
                                   tasks=", ".join(dependents)))
        data["tasks"] = [item for item in data["tasks"] if item is not task]
        # The trash keeps a deleted task for TRASH_DAYS days, so the owner can restore it.
        now = store._now()
        cutoff = (datetime.now(timezone.utc) - timedelta(days=TRASH_DAYS)).isoformat(timespec="milliseconds")
        trash = [item for item in data.get("trash", []) if item.get("deleted_at", "") >= cutoff]
        trash.append({**task, "deleted_at": now, "deleted_by": actor})
        data["trash"] = trash
        store._history(data, "task_deleted", actor, task_id=task["id"], label=task["label"], status=task["status"])
        store._save(db, data)
        return {"deleted": task["id"]}


def restore_task(project_id, task_id, actor):
    """Bring a deleted task back from the trash. Map elements and prerequisites that are gone meanwhile are left out;
    a task with no element left on the map cannot come back."""
    store._text(actor, "actor")
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        trash = data.get("trash", [])
        found = [item for item in trash if item["id"] == task_id]
        if not found:
            raise store.NotFound(_("Task {id} is not in the trash.", id=task_id))
        task = dict(found[-1])
        if task_id in {item["id"] for item in data["tasks"] + data["nodes"] + data["edges"]}:
            raise store.Conflict(_("Another task or map element has this ID now."))
        elements = store._index(data["nodes"] + data["edges"])
        tasks = store._index(data["tasks"])
        task["anchors"] = [key for key in task.get("anchors", []) if key in elements]
        if not task["anchors"]:
            raise store.Conflict(_("The map elements of this task are gone, so it cannot come back."))
        task["depends"] = [key for key in task.get("depends", []) if key in tasks]
        for field in ("deleted_at", "deleted_by", "rank"):
            task.pop(field, None)
        task["updated_at"] = store._now()
        data["trash"] = [item for item in trash if item["id"] != task_id]
        data["tasks"].append(task)
        _place(data, task)
        store._history(data, "task_restored", actor, task_id=task["id"], label=task["label"], status=task["status"])
        store._save(db, data)
        return task


# Comments: replies, @mentions of members, and the author's own corrections.

def mentions_in(text):
    """Names of active members mentioned as @Name in a text, in the order of the member list."""
    found = []
    lowered = text.casefold()
    with store._transaction() as db:
        names = [row["name"] for row in db.execute("SELECT name FROM members WHERE revoked IS NULL AND internal=0")]
    for name in sorted(names, key=len, reverse=True):
        for match in re.finditer(re.escape("@" + name.casefold()), lowered):
            end, start = match.end(), match.start()
            if start and (lowered[start - 1].isalnum() or lowered[start - 1] in "._-"):
                continue  # Part of an e-mail address, not a mention.
            if (end == len(lowered) or not (lowered[end].isalnum() or lowered[end] == "_")) and name not in found:
                found.append(name)
    return found


def add_comment(project_id, task_id, actor, comment, kind="progress", minutes=None, reply_to=None):
    """A comment in a task's log, as a reply to another comment when reply_to names it. @Name mentions members."""
    store._text(comment, "comment")
    return store.comment_task(project_id, task_id, actor, comment, kind, minutes, reply_to=reply_to,
                              mentions=mentions_in(comment))


def _own_comment(data, task_id, comment_id, actor):
    store._task(data, task_id)
    event = store.task_comment(data, task_id, comment_id)
    if event.get("actor") != actor:
        raise PermissionError(_("Only the author of a comment can change it."))
    if event.get("deleted_at"):
        raise store.Conflict(_("This comment was deleted."))
    return event


def edit_comment(project_id, task_id, comment_id, actor, comment):
    store._text(actor, "actor")
    store._text(comment, "comment")
    mentions = mentions_in(comment)
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        event = _own_comment(data, task_id, comment_id, actor)
        event.update(comment=comment.strip(), edited_at=store._now())
        if mentions:
            event["mentions"] = mentions
        else:
            event.pop("mentions", None)
        store._save(db, data)
        return event


def delete_comment(project_id, task_id, comment_id, actor):
    """The text goes; the entry stays as “deleted”, so replies keep their place."""
    store._text(actor, "actor")
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        event = _own_comment(data, task_id, comment_id, actor)
        event.update(comment="", deleted_at=store._now())
        event.pop("mentions", None)
        store._save(db, data)
        return event


# Where a mention stands for one member: open, seen (they read it), answered (they replied in its thread) or done
# (they closed it without a reply). Agents check their mentions with list_mentions and mark them with ack_mention.
MENTION_STATES = ("seen", "done")


def mention_state(history, index, name):
    event = history[index]
    root = event.get("reply_to") or event.get("comment_id")
    for later in history[index + 1:]:
        if (later.get("event") == "task_comment" and later.get("actor") == name and not later.get("deleted_at")
                and later.get("task_id") == event["task_id"] and root and later.get("reply_to") == root):
            return "answered"
    return ((event.get("mention_states") or {}).get(name) or {}).get("state") or "open"


def _mentions(data, names, open_only):
    tasks = store._index(data["tasks"])
    history = data["history"]
    for index, event in enumerate(history):
        if event.get("event") != "task_comment" or event.get("deleted_at"):
            continue
        for name in event.get("mentions", ()):
            if name not in names:
                continue
            state = mention_state(history, index, name)
            if open_only and state not in ("open", "seen"):
                continue
            task = tasks.get(event["task_id"])
            yield dict(project_id=data["id"], task_id=event["task_id"], task_label=task["label"] if task else None,
                       task_status=task["status"] if task else "deleted", task_owner=task.get("owner") if task else None,
                       comment_id=event.get("comment_id"), reply_to=event.get("reply_to"), actor=event["actor"],
                       time=event["time"], comment=event["comment"], member=name, state=state,
                       answered=state == "answered")


def list_mentions(project_id, name, open_only=True, scope=None):
    """Comments that mention a member, newest first, in one project or (project_id None) in every project the
    connection may read. open_only keeps those still open or only seen: not answered in their thread, not done."""
    ids = [project_id] if project_id else [item["id"] for item in store.projects() if scope in (None, item["id"])]
    result = []
    for pid in ids:
        result.extend(_mentions(store.map_data(pid), {name}, open_only))
    result.sort(key=lambda item: item["time"], reverse=True)
    return result


def open_agent_mentions(project_id):
    """Open mentions of agent connections in a project, newest first, for the session hooks."""
    with store._transaction() as db:
        agents = {row["name"] for row in db.execute(
            "SELECT name FROM members WHERE revoked IS NULL AND internal=0 AND kind='agent'")}
    found = list(_mentions(store.map_data(project_id), agents, True))
    found.sort(key=lambda item: item["time"], reverse=True)
    return found


def ack_mention(project_id, task_id, comment_id, actor, state="seen"):
    """The mentioned member marks a mention as seen (they are on it) or done (handled without a reply)."""
    store._text(actor, "actor")
    if state not in MENTION_STATES:
        raise ValueError(_("A mention is marked as seen or done."))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        store._task(data, task_id)
        event = store.task_comment(data, task_id, comment_id)
        if actor not in event.get("mentions", ()):
            raise PermissionError(_("This comment does not mention you."))
        event.setdefault("mention_states", {})[actor] = {"state": state, "time": store._now()}
        store._save(db, data)
        return dict(comment_id=comment_id, member=actor, state=state)


def check_item(project_id, task_id, actor, item_id, done, owner=False):
    """Tick or untick one item of a task's checklist: the owner, or the task's assignee."""
    store._text(actor, "actor")
    if not isinstance(done, bool):
        raise ValueError(_("done is true or false."))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        if not owner and task.get("owner") != actor:
            raise PermissionError(_("Only the assignee can update this task."))
        if task["status"] == "done" and not owner:
            raise store.Conflict(_("A person has already accepted the result of this task."))
        items = [item for item in task.get("checklist", []) if item["id"] == item_id]
        if not items:
            raise store.NotFound(_("Checklist item {id} not found.", id=item_id))
        item = items[0]
        if item["done"] == done:
            return task
        item["done"] = done
        task["updated_at"] = store._now()
        store._history(data, "task_checked", actor, task_id=task["id"], item_id=item_id, text=item["text"], done=done)
        store._save(db, data)
        return task


def get_task(project_id, task_id):
    """One task with the map elements it is pinned to, its history and any rules changed under it."""
    data = store.map_data(project_id)
    task = store._task(data, task_id)
    elements = store._index(data["nodes"] + data["edges"])
    result = dict(project_id=project_id, revision=data["revision"], task=task,
                  anchors=[dict(id=key, label=elements[key].get("label") or key)
                           for key in task.get("anchors", ()) if key in elements],
                  history=[event for event in data["history"] if event.get("task_id") == task["id"]])
    drift = store._task_drift(data, task)
    if drift:
        result["rules_drift"] = drift
    return result


# Questions. A question is pinned to a map element or a task. The owner answers it in the app, or closes
# it without an answer. An answer guides the agent but binds only once the owner approves it on the map
# as an assumption, which draft_rule prepares as an ordinary draft for review.

QUESTION_STATES = ("open", "answered", "dismissed")
MAX_QUESTION, MAX_ANSWER, MAX_OPTION, MAX_OPTIONS = 2000, 4000, 200, 6


def _limited(value, label, limit, required=True):
    if value is None and not required:
        return None
    if not isinstance(value, str) or len(value) > limit or (required and not value.strip()):
        raise ValueError(_("The field “{field}” takes text of up to {limit} characters.", field=label, limit=limit))
    return value.strip() or None


def _excerpt(text, limit=120):
    text = " ".join(text.split())
    return text if len(text) <= limit else text[:limit - 1].rstrip() + "…"


def _question(data, question_id):
    store._id(question_id)
    for item in data.setdefault("questions", []):
        if item["id"] == question_id:
            return item
    raise store.NotFound(_("Question {id} not found.", id=question_id))


def _task_ref(item):
    """History fields that list a question's events in the history of its task."""
    return {"task_id": item["task_id"]} if item.get("task_id") else {}


def _options(options):
    if options is None:
        return []
    if not isinstance(options, list) or len(options) > MAX_OPTIONS:
        raise ValueError(_("Give at most {limit} suggested answers.", limit=MAX_OPTIONS))
    result = [_limited(option, "options", MAX_OPTION) for option in options]
    if len({option.casefold() for option in result}) != len(result):
        raise ValueError(_("The suggested answers must differ."))
    return result


def ask_owner(project_id, actor, question, request_id, element_id=None, task_id=None, options=None, context=None):
    """Store an agent's question to the owner. Repeating a request_id returns the stored question."""
    store._text(actor, "actor")
    store._id(request_id)
    question = _limited(question, "question", MAX_QUESTION)
    context = _limited(context, "context", MAX_ANSWER, required=False)
    options = _options(options)
    if element_id is None and task_id is None:
        raise ValueError(_("Pin the question to a map element (element_id) or a task (task_id)."))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        questions = data.setdefault("questions", [])
        for item in questions:
            if item["asked_by"] == actor and item["request_id"] == request_id:
                if (item["question"], item.get("element_id"), item.get("task_id")) != (question, element_id, task_id):
                    raise store.Conflict(_("This request_id already has another question. "
                                           "Send a new question with a new request_id."))
                return item
        if element_id is not None and store._id(element_id) not in store._index(data["nodes"] + data["edges"]):
            raise store.NotFound(_("Element {id} not found.", id=element_id))
        if task_id is not None:
            store._task(data, task_id)
        taken = {item["id"] for item in questions}
        key = "q-" + secrets.token_hex(4)
        while key in taken:
            key = "q-" + secrets.token_hex(4)
        item = dict(id=key, status="open", question=question, asked_by=actor, asked_at=store._now(),
                    revision=data["revision"], request_id=request_id)
        for field, value in (("element_id", element_id), ("task_id", task_id), ("context", context)):
            if value is not None:
                item[field] = value
        if options:
            item["options"] = options
        questions.append(item)
        store._history(data, "question_asked", actor, question_id=key, label=_excerpt(question), **_task_ref(item))
        store._save(db, data)
        return item


def list_questions(project_id, status=None, asked_by=None, element_id=None, task_id=None):
    """Questions in a project, oldest first, optionally narrowed by status, author, element or task."""
    if status is not None and status not in QUESTION_STATES:
        raise ValueError(_("Unknown question status."))
    with store._transaction() as db:
        data = store._project(db, project_id)
    return [item for item in data.get("questions", [])
            if status in (None, item["status"]) and asked_by in (None, item["asked_by"])
            and element_id in (None, item.get("element_id")) and task_id in (None, item.get("task_id"))]


def get_question(project_id, question_id):
    """One question with the map element and task it is pinned to."""
    with store._transaction() as db:
        data = store._project(db, project_id)
    item = _question(data, question_id)
    result = dict(project_id=project_id, revision=data["revision"], question=item)
    element = store._index(data["nodes"] + data["edges"]).get(item.get("element_id"))
    if element:
        result["element"] = dict(id=element["id"], label=element.get("label") or element["id"])
    task = store._index(data["tasks"]).get(item.get("task_id"))
    if task:
        result["task"] = dict(id=task["id"], label=task["label"], status=task["status"])
    return result


def answer_question(project_id, question_id, actor, decision, text=""):
    """The owner's answer to an open question, or its closing without an answer (dismiss) with an optional note."""
    store._text(actor, "actor")
    if decision not in ("answer", "dismiss"):
        raise ValueError(_("Unknown decision on a question."))
    text = _limited(text or "", "answer", MAX_ANSWER, required=decision == "answer")
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        item = _question(data, question_id)
        if item["status"] != "open":
            raise store.Conflict(_("This question is already closed. Refresh the view."))
        item.update(status="answered" if decision == "answer" else "dismissed", answered_by=actor,
                    answered_at=store._now())
        if text:
            item["answer"] = text
        store._history(data, "question_answered" if decision == "answer" else "question_dismissed", actor,
                       question_id=item["id"], label=_excerpt(item["question"]), **_task_ref(item))
        store._save(db, data)
        return item


def draft_rule(project_id, question_id, actor, text):
    """A map draft that adds the answer to the assumptions of the question's element.

    It goes through review like any draft from the map editor, so the answer binds agents only once
    the owner approves it. The question keeps the draft's id so the app can link to it.
    """
    rule = _limited(text, "assumption", MAX_ANSWER)
    data = store.map_data(project_id)
    item = _question(data, question_id)
    if item["status"] != "answered":
        raise store.Conflict(_("An assumption comes from an answer. Answer the question first."))
    nodes, edges = store._index(data["nodes"]), store._index(data["edges"])
    key = item.get("element_id")
    kind = "node" if key in nodes else "edge" if key in edges else None
    if kind is None:
        raise ValueError(_("The question is not pinned to an element that is on the map."))
    element = (nodes if kind == "node" else edges)[key]
    operation = dict(op="update", kind=kind, id=key, values=dict(assumptions=[*element.get("assumptions", []), rule]))
    proposal = store.propose(project_id, data["revision"], [operation], actor,
                             _("Assumption from the answer to a question: {question}",
                               question=_excerpt(item["question"])), ui=True)
    with store._transaction(True) as db:
        current = store._project(db, project_id)
        _question(current, question_id)["draft_id"] = proposal["id"]
        store._save(db, current)
    return proposal
