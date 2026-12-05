"""Transactional storage shared by the human reviewer and the MCP server."""

from collections import Counter
from contextlib import contextmanager
from copy import deepcopy
from datetime import date, datetime, timezone
import json
import math
import os
from pathlib import Path
import re
import sqlite3
import threading
import uuid

from i18n import N_, _, _n


class Conflict(ValueError):
    """The operation was valid against an earlier state."""


class NotFound(ValueError):
    """The project, proposal or element does not exist."""


INIT_LOCK = threading.Lock()
INITIALIZED = set()
KINDS = {"node": "nodes", "edge": "edges", "task": "tasks"}
NODE_TYPES = {"action", "start", "end", "blocked_end", "decision", "group", "note", "assumption", "diagram"}
DIAGRAM_KINDS = {"flow", "assumptions", "sequence"}
TASK_STATES = {"todo", "in_progress", "blocked", "review", "done"}
TASK_COMMENT_KINDS = {"comment", "progress", "summary", "finding", "decision"}
# Priority of a task, most pressing first. A task without one has none.
TASK_PRIORITIES = ("urgent", "high", "medium", "low")
MAX_TASK_LABELS, MAX_TASK_LABEL = 12, 40
MAX_CHECKLIST, MAX_CHECKLIST_TEXT = 50, 300
MAX_TASK_PULLS = 20
# A pull request on GitHub: its address in the browser, or owner/name#number.
_GITHUB_REPO = r"[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}"
PULL_URL = re.compile(rf"https?://(?:www\.)?github\.com/({_GITHUB_REPO})/pull/([1-9]\d{{0,8}})(?:[/?#]\S*)?")
PULL_REF = re.compile(rf"({_GITHUB_REPO})#([1-9]\d{{0,8}})")
FINAL_STATES = {"approved", "rejected"}
ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.:-]{0,119}")
NODE_FIELDS = {"label", "type", "x", "y", "description", "assumptions", "parent", "owner", "sequence", "diagram_kind", "tags", "actors",
               "status", "superseded_by", "rationale", "decided"}
# An assumption binds agents while accepted (no status). proposed is a visible candidate, superseded is history.
RULE_STATUSES = ("accepted", "proposed", "superseded")
DECISION_FIELDS = ("status", "superseded_by", "rationale", "decided")
EDGE_FIELDS = {"label", "source", "target", "condition", "description", "assumptions", "relation"}
MIN_PARTICIPANTS, MAX_PARTICIPANTS = 2, 8
MAX_MESSAGES = 40
MAX_PARTICIPANT_NAME = 60
MAX_MESSAGE_LABEL = 160
MAX_NODE_NAMES, MAX_NODE_NAME_LENGTH = 32, 48
# Browser actions are recorded under this name until the owner gives theirs (team.set_owner).
LOCAL_REVIEWER = "Local reviewer"
# The same name before the interface spoke English. Drafts saved under it still come from the local editor.
FORMER_LOCAL_REVIEWER = "Recenzent lokalny"
OWNER_ID = "owner"


def _now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def _json(value):
    return json.dumps(value, ensure_ascii=False, allow_nan=False, separators=(",", ":"))


def _text(value, label, required=True):
    if not isinstance(value, str) or len(value) > 16000 or (required and not value.strip()):
        raise ValueError(_("Invalid field “{field}”.", field=label))
    return value


def _id(value):
    if not isinstance(value, str) or not ID.fullmatch(value):
        raise ValueError(_("An ID needs 1–120 ASCII letters, digits or the characters . _ : -."))
    return value


def _number(value, label):
    if type(value) not in (int, float) or abs(value) > 10000000 or not math.isfinite(value):
        raise ValueError(_("Invalid coordinate {name}.", name=label))


def _revision(value):
    if type(value) is not int or value < 0:
        raise ValueError(_("A revision or version number must be a whole number of at least 0."))


def _ids(values):
    if not isinstance(values, list):
        raise ValueError(_("Expected a list of IDs."))
    result = [_id(value) for value in values]
    if len(set(result)) != len(result):
        raise ValueError(_("Repeated IDs."))
    return result


def _blank(key, name):
    return dict(id=key, name=name, revision=0, nodes=[], edges=[], tasks=[], history=[])


def _save(db, data):
    db.execute(
        """INSERT INTO projects(id,name,revision,body) VALUES(?,?,?,?)
           ON CONFLICT(id) DO UPDATE SET name=excluded.name,revision=excluded.revision,body=excluded.body""",
        (data["id"], data["name"], data["revision"], _json(data)),
    )


def _members_table(db):
    """Schema 2: people and agent connections, see team.py. Tokens are stored as SHA-256 digests."""
    db.execute("""CREATE TABLE IF NOT EXISTS members(
               id TEXT PRIMARY KEY,name TEXT NOT NULL,kind TEXT NOT NULL,guardian TEXT,environment TEXT,
               project_id TEXT,token_hash TEXT UNIQUE,builtin INTEGER NOT NULL DEFAULT 0,
               internal INTEGER NOT NULL DEFAULT 0,created TEXT NOT NULL,revoked TEXT,last_seen TEXT)""")


def _hook_sessions_table(db):
    """Schema 3: the map revision each agent session last saw, for the session hooks in agent_hooks.py."""
    db.execute("""CREATE TABLE IF NOT EXISTS hook_sessions(
               project_id TEXT NOT NULL,session_id TEXT NOT NULL,client TEXT NOT NULL,revision INTEGER NOT NULL,
               started_at TEXT NOT NULL,seen_at TEXT NOT NULL,PRIMARY KEY(project_id,session_id))""")


def _drop_github_mirror(db):
    """Schema 4: tasks are no longer mirrored as GitHub issues. The tables of the mirror go, and so does the
    access token each connection stored: the freed pages are overwritten, so the token does not stay in the file."""
    db.execute("PRAGMA secure_delete=ON")
    for table in ("github_config", "github_issues", "github_labels", "github_comments", "github_writes",
                  "github_worker"):
        db.execute(f"DROP TABLE IF EXISTS {table}")


def _github_pulls_tables(db):
    """Schema 5: pull requests at tasks, see github_pulls.py. github_access keeps the read-only token of a project.
    The other two tables are a copy of what GitHub says about its repositories and can be read from it again."""
    db.execute("""CREATE TABLE IF NOT EXISTS github_access(
               project_id TEXT PRIMARY KEY,token TEXT NOT NULL,login TEXT NOT NULL DEFAULT '',
               scopes TEXT,saved_at TEXT NOT NULL)""")
    db.execute("""CREATE TABLE IF NOT EXISTS github_repos(
               project_id TEXT NOT NULL,repo TEXT NOT NULL,state TEXT NOT NULL DEFAULT '{}',
               PRIMARY KEY(project_id,repo))""")
    db.execute("""CREATE TABLE IF NOT EXISTS github_pulls(
               project_id TEXT NOT NULL,repo TEXT NOT NULL,number INTEGER NOT NULL,data TEXT NOT NULL,
               PRIMARY KEY(project_id,repo,number))""")


# MIGRATIONS[n] upgrades a database from schema n - 1 to n, inside the initialization transaction.
MIGRATIONS = {2: _members_table, 3: _hook_sessions_table, 4: _drop_github_mirror, 5: _github_pulls_tables}
SCHEMA_VERSION = max(MIGRATIONS)


def _initialize(db, path):
    with INIT_LOCK:
        if path in INITIALIZED and db.execute("PRAGMA user_version").fetchone()[0] == SCHEMA_VERSION:
            return
        db.execute("PRAGMA journal_mode=WAL")
        db.execute("BEGIN IMMEDIATE")
        db.execute("CREATE TABLE IF NOT EXISTS generation (id INTEGER PRIMARY KEY, value INTEGER NOT NULL)")
        db.execute("INSERT OR IGNORE INTO generation VALUES (1, 0)")
        db.execute("CREATE TABLE IF NOT EXISTS projects(id TEXT PRIMARY KEY,name TEXT,revision INTEGER,body TEXT NOT NULL)")
        db.execute("""CREATE TABLE IF NOT EXISTS proposals(
                   id TEXT PRIMARY KEY,project_id TEXT NOT NULL,version INTEGER NOT NULL,
                   status TEXT NOT NULL,feedback TEXT NOT NULL,updated TEXT NOT NULL)""")
        db.execute("""CREATE TABLE IF NOT EXISTS versions(
                   proposal_id TEXT NOT NULL,number INTEGER NOT NULL,body TEXT NOT NULL,
                   PRIMARY KEY(proposal_id,number))""")
        db.execute("""CREATE TABLE IF NOT EXISTS decisions(
                   proposal_id TEXT NOT NULL,number INTEGER NOT NULL,action TEXT NOT NULL,
                   reviewer TEXT NOT NULL,feedback TEXT NOT NULL,at TEXT NOT NULL,revision INTEGER)""")
        db.execute("""CREATE TABLE IF NOT EXISTS results(
                   project_id TEXT,actor TEXT,request_id TEXT,task_id TEXT,result TEXT,
                   PRIMARY KEY(project_id,actor,request_id))""")
        if db.execute("PRAGMA user_version").fetchone()[0] == 0:
            from seed import demo
            data = demo()
            data.setdefault("history", [])
            data.setdefault("revision", 1)
            _save(db, data)
            db.execute("PRAGMA user_version=1")
        version = db.execute("PRAGMA user_version").fetchone()[0]
        if version > SCHEMA_VERSION:
            raise RuntimeError(_("The database has schema {version}, and this version of Tenetmap supports schema {supported}.",
                                 version=version, supported=SCHEMA_VERSION))
        for number in range(version + 1, SCHEMA_VERSION + 1):
            MIGRATIONS[number](db)
            db.execute(f"PRAGMA user_version={number}")
        db.commit()
        INITIALIZED.add(path)


@contextmanager
def _transaction(write=False):
    default = Path(__file__).resolve().parent / ".local/map.sqlite3"
    path = Path(os.environ.get("MAP_DB", default)).resolve()
    path.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(path, timeout=15, isolation_level=None)
    db.row_factory = sqlite3.Row
    try:
        _initialize(db, path)
        db.execute("BEGIN IMMEDIATE" if write else "BEGIN")
        previous = db.total_changes
        yield db
        if write and db.total_changes > previous:
            db.execute("UPDATE generation SET value=value+1 WHERE id=1")
        db.commit()
    finally:
        db.close()  # Closing an uncommitted transaction rolls it back.


def _project(db, key):
    row = db.execute("SELECT body FROM projects WHERE id=?", (_id(key),)).fetchone()
    if not row:
        raise NotFound(_("Map {project} not found.", project=key))
    return json.loads(row["body"])


def projects():
    with _transaction() as db:
        return [dict(row) for row in db.execute("SELECT id,name,revision FROM projects ORDER BY rowid")]


def delete_project(project_id, expected_revision, confirmed_name):
    _id(project_id)
    _revision(expected_revision)
    _text(confirmed_name, "confirmed_name")
    with _transaction(True) as db:
        project = db.execute("SELECT name,revision FROM projects WHERE id=?", (project_id,)).fetchone()
        if project is None:
            raise NotFound(_("Map {project} not found.", project=project_id))
        if project["revision"] != expected_revision:
            raise Conflict(_("The project changed after you confirmed. Refresh it before you delete it."))
        if project["name"] != confirmed_name:
            raise ValueError(_("The name in the confirmation differs from the name of the project."))

        db.execute("""DELETE FROM decisions WHERE proposal_id IN
                   (SELECT id FROM proposals WHERE project_id=?)""", (project_id,))
        db.execute("""DELETE FROM versions WHERE proposal_id IN
                   (SELECT id FROM proposals WHERE project_id=?)""", (project_id,))
        db.execute("DELETE FROM proposals WHERE project_id=?", (project_id,))
        db.execute("DELETE FROM results WHERE project_id=?", (project_id,))
        db.execute("DELETE FROM members WHERE project_id=?", (project_id,))
        db.execute("DELETE FROM projects WHERE id=?", (project_id,))
        return {"deleted_id": project_id}


def _diagram_directory(project):
    diagrams = [dict(id=None, label=_("Main map"), kind="flow", parent_id=None, tags=[], actors=[])]
    parents = {node.get("parent") for node in project["nodes"]}
    for node in project["nodes"]:
        hub = is_assumption_collection(node)
        if node["type"] == "diagram" or hub or node["id"] in parents:
            kind = node.get("diagram_kind") or ("assumptions" if hub else "flow")
            diagrams.append(dict(id=node["id"], label=node["label"], kind=kind, parent_id=node.get("parent"),
                                 tags=node.get("tags", []), actors=node.get("actors", [])))
    return dict(project_id=project["id"], main_diagram_id=None, diagrams=diagrams)


def list_project_diagrams(project_id):
    with _transaction() as db:
        return _diagram_directory(_project(db, project_id))


# Names that make an ordinary root node the global assumption collection of the project, in English and in Polish.
# src/assumptions.mjs keeps the same list.
ASSUMPTION_COLLECTION_NAMES = ("assumptions", "project assumptions", "general assumptions",
                               "założenia", "założenia projektu", "założenia ogólne")


def is_assumption_collection(node):
    if node.get("type") == "diagram":
        return node.get("diagram_kind") == "assumptions"
    return node.get("label", "").strip().casefold() in ASSUMPTION_COLLECTION_NAMES


def _project_assumptions(nodes, edges):
    hubs = {n["id"] for n in nodes if n.get("parent") is None and is_assumption_collection(n)}
    groups_by_parent = {}
    for node in nodes:
        if node["type"] == "group" and not is_assumption_collection(node):
            groups_by_parent.setdefault(node.get("parent"), []).append(node["id"])
    containers = set(hubs)
    pending = list(hubs)
    while pending:
        for group in groups_by_parent.get(pending.pop(), []):
            if group not in containers:
                containers.add(group)
                pending.append(group)
    included = {n["id"] for n in nodes if n["type"] == "assumption"
                and (n.get("parent") is None or n["parent"] in containers)}
    for edge in edges:
        if edge.get("relation") == "assumption" and edge["source"] != edge["target"]:
            if edge["source"] in hubs:
                included.add(edge["target"])
            if edge["target"] in hubs:
                included.add(edge["source"])
    return [
        {"id": node["id"], "label": node["label"], "description": node.get("description", ""),
         **({"status": node["status"]} if node.get("status") else {})}
        for node in nodes if node["id"] in included
    ]


def _binding(node):
    return node.get("status") in (None, "accepted")


def map_data(project_id):
    with _transaction() as db:
        project = _project(db, project_id)
    project.update(_diagram_directory(project),
                   project_assumptions=_project_assumptions(project["nodes"], project["edges"]))
    return project


def ui_snapshot(project_id, since=None):
    """Read one consistent generation, sending draft details only when a reviewer opens them."""
    with _transaction() as db:
        generation = db.execute("SELECT value FROM generation WHERE id=1").fetchone()[0]
        if str(generation) == since:
            return dict(unchanged=True, generation=generation)
        projects = [dict(row) for row in db.execute("SELECT id,name,revision FROM projects ORDER BY rowid")]
        project = _project(db, project_id) if any(p["id"] == project_id for p in projects) else None
        if project:
            for task in project["tasks"]:
                drift = _task_drift(project, task)  # Reads the full history, so before it is trimmed.
                if drift:
                    task["rules_drift"] = drift
            for event in project["history"]:
                event.pop("changes", None)  # The full diff is available via its proposal_id.
        proposals = [dict(row) for row in db.execute("""
            SELECT p.id,p.project_id,p.version,p.status,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author,json_extract(v.body,'$.project_name') AS project_name,
                   json_array_length(v.body,'$.rule_changes') AS rule_changes,json_extract(v.body,'$.source') AS source
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            ORDER BY p.updated DESC,p.rowid DESC""")]
        for item in proposals:
            if item["status"] == "pending" and item["project_id"] == project_id:
                item["elements"] = _draft_elements(db, item["id"], item["version"])
        return dict(projects=projects, project=project, proposals=proposals,
                    generation=generation, requested_id=project_id)


def _draft_elements(db, proposal_id, number):
    """Elements a waiting draft changes, so the map can mark them: nodes, edges and the anchors of tasks it relinks.
    A new element is not on the map before approval, so a new arrow also names the steps it joins and a new step
    its group: the draft shows where it attaches."""
    rows = db.execute("""
        SELECT json_extract(c.value,'$.kind') AS kind,json_extract(c.value,'$.id') AS id,
               json_extract(c.value,'$.before') IS NULL AS added,json_extract(c.value,'$.after.source') AS source,
               json_extract(c.value,'$.after.target') AS target,json_extract(c.value,'$.after.parent') AS parent,
               json_extract(c.value,'$.before.anchors') AS before,json_extract(c.value,'$.after.anchors') AS after
        FROM versions v,json_each(v.body,'$.changes') c WHERE v.proposal_id=? AND v.number=?""", (proposal_id, number))
    elements = []
    for row in rows:
        if row["kind"] == "task":
            before, after = (set(json.loads(value or "[]")) for value in (row["before"], row["after"]))
            elements += sorted(before ^ after)
        else:
            elements.append(row["id"])
            if row["added"]:
                elements += [key for key in (row["source"], row["target"], row["parent"]) if key]
    return list(dict.fromkeys(elements))


def _index(items):
    return {item["id"]: item for item in items}


def _validate_tree(nodes):
    done = set()
    for node in nodes.values():
        path = set()
        current = node
        while current and current["id"] not in done:
            key = current["id"]
            if key in path:
                raise ValueError(_("Nesting the nodes makes a cycle at {id}.", id=key))
            path.add(key)
            parent = current.get("parent")
            if parent is None:
                break
            if parent not in nodes:
                raise ValueError(_("Parent node {id} not found.", id=parent))
            current = nodes[parent]
        done.update(path)


def _sequence_text(value, limit, field):
    if not isinstance(value, str) or len(value) > limit or not any(
        ch.isprintable() and not ch.isspace() for ch in value
    ):
        raise ValueError(_("{field} needs visible text of up to {limit} characters.", field=_(field), limit=limit))


def _validate_sequence(sequence):
    if sequence is None:
        return
    if not isinstance(sequence, dict) or set(sequence) != {"participants", "messages"}:
        raise ValueError(_("A sequence diagram needs the fields participants and messages."))
    participants = sequence["participants"]
    if not isinstance(participants, list) or not MIN_PARTICIPANTS <= len(participants) <= MAX_PARTICIPANTS:
        raise ValueError(_("A sequence diagram needs {min} to {max} participants.", min=MIN_PARTICIPANTS,
                           max=MAX_PARTICIPANTS))
    for participant in participants:
        _sequence_text(participant, MAX_PARTICIPANT_NAME, N_("The name of a participant"))
    if len({name.strip() for name in participants}) != len(participants):
        raise ValueError(_("The participants of a sequence diagram need different names."))
    messages = sequence["messages"]
    if not isinstance(messages, list) or not 1 <= len(messages) <= MAX_MESSAGES:
        raise ValueError(_("A sequence diagram needs 1 to {max} messages.", max=MAX_MESSAGES))
    for message in messages:
        if not isinstance(message, dict) or set(message) != {"from", "to", "label"}:
            raise ValueError(_("A message of a sequence needs the fields from, to and label."))
        if message["from"] not in participants or message["to"] not in participants:
            raise ValueError(_("The sender and the recipient of a message must be participants of the sequence."))
        _sequence_text(message["label"], MAX_MESSAGE_LABEL, N_("The text of a message"))


def _validate_diagrams(nodes):
    for node in nodes.values():
        if node["type"] == "diagram":
            if not isinstance(node.get("diagram_kind"), str) or node["diagram_kind"] not in DIAGRAM_KINDS:
                raise ValueError(_("Give the kind of the diagram: flow, assumptions or sequence."))
            if node["diagram_kind"] != "sequence" and node.get("sequence") is not None:
                raise ValueError(_("Only a sequence diagram has messages."))
        elif "diagram_kind" in node:
            raise ValueError(_("Only a named diagram has the field diagram_kind."))
        parent = nodes.get(node.get("parent"), {})
        if parent.get("diagram_kind") == "sequence":
            raise ValueError(_("Write the content of a sequence diagram in its field sequence. Move its nodes to a flow "
                               "diagram."))
        if parent.get("diagram_kind") == "assumptions" and node["type"] not in {"assumption", "diagram"}:
            raise ValueError(_("An assumptions diagram holds only assumptions and named subdiagrams."))


def _normalize_node_names(values, field):
    if not isinstance(values, list) or len(values) > MAX_NODE_NAMES:
        raise ValueError(_("The field {field} needs a list of up to {limit} names.", field=field, limit=MAX_NODE_NAMES))
    names = {}
    for value in values:
        if not isinstance(value, str) or not 1 <= len(value.strip()) <= MAX_NODE_NAME_LENGTH:
            raise ValueError(_("A name in the field {field} needs 1 to {limit} characters without the spaces around it.",
                               field=field, limit=MAX_NODE_NAME_LENGTH))
        name = value.strip()
        names.setdefault(name.lower(), name)
    return list(names.values())


def _validate_decision(node, nodes):
    status, successor = node.get("status"), node.get("superseded_by")
    if status is not None and status not in RULE_STATUSES:
        raise ValueError(_("The status of an assumption is accepted, proposed or superseded."))
    if node["type"] != "assumption" and (status is not None or successor is not None):
        raise ValueError(_("Only an assumption has a status and a successor, and {id} is not one.", id=node["id"]))
    if successor is not None:
        if status != "superseded":
            raise ValueError(_("Assumption {id} has a successor, so it needs the status superseded.", id=node["id"]))
        if _id(successor) == node["id"] or nodes.get(successor, {}).get("type") != "assumption":
            raise ValueError(_("The successor of assumption {id} must be another assumption on the map, and "
                               "“{successor}” is not one.", id=node["id"], successor=successor))
    if node.get("rationale") is not None:
        _text(node["rationale"], "rationale", False)
    decided = node.get("decided")
    if decided is not None:
        try:
            date.fromisoformat(decided if isinstance(decided, str) and len(decided) == 10 else "")
        except ValueError:
            raise ValueError(_("The date of the decision has the format YYYY-MM-DD.")) from None


def _validate_elements(nodes, edges, tasks):
    if nodes.keys() & edges.keys() or tasks.keys() & (nodes.keys() | edges.keys()):
        raise ValueError(_("Nodes, arrows and tasks need different IDs."))
    for node in nodes.values():
        if not isinstance(node["type"], str) or node["type"] not in NODE_TYPES:
            raise ValueError(_("Unknown node type “{type}”.", type=node["type"]))
        _number(node["x"], "x")
        _number(node["y"], "y")
        if node.get("parent") is not None:
            _id(node["parent"])
        if node.get("owner") is not None:
            _text(node["owner"], "owner", False)
        _validate_decision(node, nodes)
        for field in ("tags", "actors"):
            if field in node:
                names = _normalize_node_names(node[field], field)
                if names:
                    node[field] = names
                else:
                    node.pop(field)
        _validate_sequence(node.get("sequence"))
    _validate_tree(nodes)
    _validate_diagrams(nodes)
    for edge in edges.values():
        if edge.get("relation") not in (None, "assumption"):
            raise ValueError(_("The relation of an arrow is assumption or null."))
        for key in ("source", "target"):
            if _id(edge.get(key)) not in nodes:
                raise ValueError(_("Arrow {id} points to node {node}, which does not exist.", id=edge["id"], node=edge[key]))
        _text(edge.get("condition", ""), "condition", False)
    for kind in (nodes, edges):
        for item in kind.values():
            _text(item["label"], "label", required=kind is nodes)
            _text(item.get("description", ""), "description", False)
            assumptions = item.get("assumptions", [])
            if not isinstance(assumptions, list):
                raise ValueError(_("Assumptions must be a list of texts."))
            for rule in assumptions:
                _text(rule, "assumptions")
    for task in tasks.values():
        for anchor in _ids(task.get("anchors", [])):
            if anchor not in nodes and anchor not in edges:
                raise ValueError(_("Element {anchor} of task {task} does not exist.", anchor=anchor, task=task["id"]))


def _new_element(kind, key, count):
    if kind == "node":
        return dict(id=key, label="", type="action", x=(count % 4) * 260,
                    y=(count // 4) * 150, description="", assumptions=[], parent=None, owner=None)
    return dict(id=key, label="", condition="", description="", assumptions=[])


def _apply(data, operations):
    if not isinstance(operations, list) or not 1 <= len(operations) <= 10000:
        raise ValueError(_("Give 1 to 10000 operations."))
    before = {kind: _index(data[field]) for kind, field in KINDS.items()}
    tables = deepcopy(before)
    for op in operations:
        if not isinstance(op, dict):
            raise ValueError(_("An operation must be an object."))
        kind, action, key = op.get("kind"), op.get("op"), _id(op.get("id"))
        if not isinstance(kind, str) or kind not in KINDS or action not in ("add", "remove", "update"):
            raise ValueError(_("Unknown kind of operation."))
        table = tables[kind]
        values = op.get("values", {})
        allowed = {"node": NODE_FIELDS, "edge": EDGE_FIELDS, "task": {"anchors"}}[kind]
        if not isinstance(values, dict) or set(values) - allowed:
            raise ValueError(_("Fields not allowed for {kind}.", kind=kind))
        if kind == "task" and action != "update":
            raise ValueError(_("On the map you can only change the anchors of an existing task."))
        if action == "add":
            if key in table:
                raise Conflict(_("Element {id} already exists.", id=key))
            table[key] = _new_element(kind, key, len(table))
        elif key not in table:
            raise Conflict(_("Element {id} no longer exists.", id=key))
        if action == "remove":
            if values:
                raise ValueError(_("Removing an element takes no other fields."))
            del table[key]
        else:
            table[key].update(values)
            if kind == "node" and table[key].get("sequence") is None:
                # Omitted fields on existing maps and an explicit clear have the same meaning.
                table[key].pop("sequence", None)
            if kind == "edge" and table[key].get("relation") is None:
                table[key].pop("relation", None)
            if kind == "node":
                # Accepted is the default state, so it is stored as an absent status, like other cleared fields.
                for field in DECISION_FIELDS:
                    if table[key].get(field) in (None, "") or (field == "status" and table[key][field] == "accepted"):
                        table[key].pop(field, None)
    nodes, edges, tasks = (tables[kind] for kind in KINDS)
    removed_nodes = before["node"].keys() - nodes.keys()
    # Existing descendants, incident edges and their task anchors appear explicitly in the diff.
    descendants = {}
    for key, node in nodes.items():
        parent = node.get("parent")
        if parent is not None:
            descendants.setdefault(_id(parent), []).append(key)
    queue = list(removed_nodes)
    while queue:
        for child in descendants.get(queue.pop(), []):
            removed_nodes.add(child)
            del nodes[child]
            queue.append(child)
    for key, edge in list(edges.items()):
        if _id(edge.get("source")) in removed_nodes or _id(edge.get("target")) in removed_nodes:
            del edges[key]
    removed = removed_nodes | (before["edge"].keys() - edges.keys())
    for task in tasks.values():
        task["anchors"] = [x for x in _ids(task.get("anchors", [])) if x not in removed]
    # An open task always stays pinned to the map, so nobody works on something the map does not show.
    orphaned = [key for key, task in tasks.items() if not task["anchors"] and task.get("status") != "done"
                and before["task"].get(key, {}).get("anchors")]
    if orphaned:
        raise ValueError(_("Tasks {tasks} would lose their place on the map. First pin them to another element of the "
                           "map or finish them.", tasks=", ".join(orphaned)))
    _validate_elements(nodes, edges, tasks)
    changes = []
    for kind, table in tables.items():
        previous = before[kind]
        for key in dict.fromkeys([*previous, *table]):
            old, new = previous.get(key), table.get(key)
            if old != new:
                changes.append({"kind": kind, "id": key, "before": old, "after": new})
        data[KINDS[kind]] = list(table.values())
    if not changes:
        raise ValueError(_("The proposal has no changes."))
    return changes


def _proposal(db, key, version=None):
    row = db.execute("SELECT * FROM proposals WHERE id=?", (_id(key),)).fetchone()
    if not row:
        raise NotFound(_("Proposal {id} not found.", id=key))
    number = row["version"] if version is None else version
    payload = db.execute("SELECT body FROM versions WHERE proposal_id=? AND number=?", (key, number)).fetchone()
    if not payload:
        raise NotFound(_("Version {number} not found.", number=number))
    data = json.loads(payload["body"])
    if "rule_changes" not in data:
        # Versions stored before rule tracking: judge each changed element on its own.
        data["rule_changes"] = _rule_impact_from_changes(data.get("changes", []))
    decision = db.execute(
        """SELECT action,reviewer,feedback,at,revision FROM decisions
           WHERE proposal_id=? AND number=? ORDER BY rowid DESC LIMIT 1""", (key, number)
    ).fetchone()
    if decision:
        data.update(review=dict(decision), feedback=decision["feedback"])
    if number == row["version"]:
        data.update(status=row["status"], feedback=row["feedback"], updated_at=row["updated"])
    else:
        data.update(status="superseded", updated_at=data["created_at"])
    return data


def _movement_review_base(db, item):
    """Recover the diagram used by an older move proposal, including its unchanged parents."""
    for change in item["changes"]:
        before, after = change.get("before"), change.get("after")
        if (change["kind"] == "node" and before and after
                and any(before.get(key) != after.get(key) for key in ("x", "y", "parent"))):
            break
    else:
        return None

    project = _base(db, item["project_id"], item.get("project_name"))
    revision = project["revision"]
    target = item["base_revision"]
    if revision == target and item["status"] in ("pending", "changes_requested"):
        return None
    tables = {field: _index(project[field]) for field in KINDS.values()}
    for event in reversed(project["history"]):
        if revision <= target:
            break
        if event.get("event") != "approved":
            continue
        if event.get("revision") != revision or "changes" not in event:
            return None
        for change in reversed(event["changes"]):
            table = tables[KINDS[change["kind"]]]
            if change["before"] is None:
                table.pop(change["id"], None)
            else:
                table[change["id"]] = change["before"]
        revision -= 1
    if revision != target:
        return None
    return {**_blank(project["id"], project["name"]), "revision": target,
            **{field: list(table.values()) for field, table in tables.items()}}


def proposal(id, version=None, *, include_diagram=False):
    with _transaction() as db:
        item = _proposal(db, id, version)
        if include_diagram:
            base = _movement_review_base(db, item)
            if base is not None:
                item["diagram_base"] = base
        return item


def proposals(project_id=None):
    with _transaction() as db:
        sql = "SELECT id FROM proposals"
        args = ()
        if project_id is not None:
            sql += " WHERE project_id=?"
            args = (_id(project_id),)
        return [_proposal(db, row["id"]) for row in db.execute(sql + " ORDER BY updated DESC,rowid DESC", args)]


def _check_version(old, version):
    _revision(version)
    if version != old["version"]:
        raise Conflict(_("A newer version of the draft exists. Open the current comparison."))
    if old["status"] in FINAL_STATES:
        raise Conflict(_("This proposal is already decided."))


def _base(db, key, name):
    try:
        return _project(db, key)
    except NotFound:
        if not name:
            raise
        _text(name, "project_name")
        return _blank(key, name)


def _store_version(db, item):
    db.execute("INSERT INTO versions VALUES(?,?,?)", (item["id"], item["version"], _json(item)))
    db.execute(
        """INSERT INTO proposals VALUES(?,?,?,?,?,?)
           ON CONFLICT(id) DO UPDATE SET version=excluded.version,status=excluded.status,
               feedback=excluded.feedback,updated=excluded.updated""",
        (item["id"], item["project_id"], item["version"], "pending", "", item["created_at"]),
    )
    return _proposal(db, item["id"])


def propose(project_id, base_revision, operations, author, reason, proposal_id=None,
            expected_version=None, project_name=None, *, ui=False):
    """Store a draft for review. ui marks a draft from the map editor in the local browser.

    Its author is the owner's name at that time, so after a rename the owner still continues it.
    """
    _revision(base_revision)
    _text(author, "author")
    _text(reason, "reason")
    with _transaction(True) as db:
        number = 1
        if proposal_id is not None:
            old = _proposal(db, proposal_id)
            _check_version(old, expected_version)
            own = old["author"] == author or (ui and _from_ui(old))
            if not own or old["project_id"] != project_id:
                raise PermissionError(_("Only its author can revise a draft, in the same project."))
            project_name = old["project_name"]
            number = old["version"] + 1
        data = _base(db, project_id, project_name)
        if data["revision"] != base_revision:
            raise Conflict(_("The map is already at revision {revision}. Get the current map and compare the changes.",
                             revision=data["revision"]))
        changes, rule_changes = _apply_with_impact(data, operations)
        item = dict(id=proposal_id or uuid.uuid4().hex, project_id=project_id, project_name=data["name"],
                    base_revision=base_revision, version=number, author=author, reason=reason,
                    operations=operations, changes=changes, rule_changes=rule_changes,
                    feedback="", created_at=_now())
        if ui:
            item["source"] = "ui"
        return _store_version(db, item)


def _from_ui(item):
    """A draft from the local map editor, including drafts saved before drafts recorded a source."""
    return item.get("source") == "ui" or item["author"] in (LOCAL_REVIEWER, FORMER_LOCAL_REVIEWER)


def _apply_with_impact(data, operations):
    before_nodes, before_edges = deepcopy(data["nodes"]), deepcopy(data["edges"])
    changes = _apply(data, operations)
    return changes, _rule_impact(before_nodes, before_edges, data["nodes"], data["edges"], changes)


def _history(data, event, actor, **fields):
    data["history"].append(dict(event=event, actor=actor, time=_now(), revision=data["revision"], **fields))


def decide(id, version, action, reviewer, feedback="", confirm_rules=True):
    """Record a reviewer decision.

    confirm_rules: the reviewer explicitly accepted that this version changes binding assumptions.
    The browser API passes the reviewer's checkbox; approving such a version without it is refused.
    """
    _text(reviewer, "reviewer")
    _text(feedback, "feedback", False)
    with _transaction(True) as db:
        item = _proposal(db, id)
        _check_version(item, version)
        if action == "rebase":
            # Never reinterpret a new project proposal against another project with the same ID.
            data = _base(db, item["project_id"], item["project_name"])
            if item["base_revision"] == 0 and data["revision"] != 0:
                raise Conflict(_("The ID of the new map is already taken. Create the draft with another ID."))
            if item["status"] != "pending":
                raise Conflict(_("The author has to send a revised draft first."))
            changes, rule_changes = _apply_with_impact(data, item["operations"])
            item.update(base_revision=data["revision"], changes=changes, rule_changes=rule_changes,
                        version=version + 1, created_at=_now())
            for key in ("review", "status", "updated_at"):
                item.pop(key, None)
            return _store_version(db, item)
        states = {"approve": "approved", "reject": "rejected", "request_changes": "changes_requested"}
        if action not in states:
            raise ValueError(_("Unknown decision."))
        revision = None
        if action == "approve":
            if item["status"] != "pending":
                raise Conflict(_("This version waits for changes from its author."))
            if item["rule_changes"] and not confirm_rules:
                raise ValueError(_("This version changes assumptions ({count}). Confirm the change of the assumptions "
                                   "before you approve it.", count=len(item["rule_changes"])))
            data = _base(db, item["project_id"], item["project_name"])
            if data["revision"] != item["base_revision"]:
                raise Conflict(_("The map has changed. Refresh the comparison before you approve."))
            changes = _apply(data, item["operations"])
            if changes != item["changes"]:
                raise Conflict(_("Related data has changed. Refresh the comparison before you approve."))
            data["revision"] += 1
            revision = data["revision"]
            _history(data, "approved", reviewer, proposal_id=id, version=version,
                     author=item["author"], reviewer=reviewer, reason=item["reason"], changes=changes,
                     rule_changes=[{k: c[k] for k in ("id", "label", "scope", "action")} for c in item["rule_changes"]])
            _save(db, data)
        at = _now()
        db.execute("INSERT INTO decisions VALUES(?,?,?,?,?,?,?)", (id, version, action, reviewer, feedback, at, revision))
        db.execute("UPDATE proposals SET status=?,feedback=?,updated=? WHERE id=?", (states[action], feedback, at, id))
        return _proposal(db, id)


def _assumptions(data, key, item):
    version = 1
    rules = item.get("assumptions", [])
    for event in data["history"]:
        for change in event.get("changes", []):
            if change["id"] != key:
                continue
            before, after = change.get("before") or {}, change.get("after") or {}
            if before.get("assumptions") != after.get("assumptions"):
                version = event["revision"]
    return {"revision": version, "values": rules}


def get_element_context(project_id, element_id):
    data = map_data(project_id)
    nodes, edges = _index(data["nodes"]), _index(data["edges"])
    kind = "node" if element_id in nodes else "edge"
    item = (nodes if kind == "node" else edges).get(_id(element_id))
    if item is None:
        raise NotFound(_("Element {id} not found.", id=element_id))
    if kind == "edge":
        connected = [item]
        neighbors = [nodes[item["source"]], nodes[item["target"]]]
        group_nodes = neighbors
    else:
        connected = [e for e in edges.values() if element_id in (e["source"], e["target"])]
        adjacent = dict.fromkeys(n for e in connected for n in (e["source"], e["target"]) if n != element_id)
        neighbors = [nodes[n] for n in adjacent]
        group_nodes = [item]
    paths = {}
    for node in group_nodes:
        path = []
        ancestor = node.get("parent")
        while ancestor:
            path.append(ancestor)
            ancestor = nodes[ancestor].get("parent")
        paths[node["id"]] = list(reversed(path))
    return dict(project_id=project_id, revision=data["revision"], kind=kind, element=item, group_paths=paths,
                neighbors=neighbors, edges=connected, assumptions=_assumptions(data, element_id, item),
                project_assumptions=data["project_assumptions"],
                tasks=[task for task in data["tasks"] if element_id in task["anchors"]])


RULE_FIELDS = ("label", "type", "description", "assumptions", *DECISION_FIELDS)


def _rule_fields(item):
    return {key: (item or {}).get(key) for key in RULE_FIELDS} if item else None


def _changed_revisions(history):
    """Last accepted revision that changed each rule, and rules removed from the binding set.

    Layout-only edits (x, y, tags, moves inside a collection) do not count as a rule change.
    Events approved before rule tracking fall back to comparing each element's rule fields.
    """
    changed, removed = {}, {}
    for event in history:
        if "rule_changes" in event:
            # Recorded at approval with full membership rules (moving a group out of a collection counts).
            for item in event["rule_changes"]:
                if item["scope"] != "project":
                    continue
                changed[item["id"]] = event["revision"]
                if item["action"] == "removed":
                    removed[item["id"]] = dict(id=item["id"], label=item["label"],
                                               removed_revision=event["revision"])
                else:
                    removed.pop(item["id"], None)
            continue
        for change in event.get("changes", ()):
            before, after = change.get("before"), change.get("after")
            if _rule_fields(before) == _rule_fields(after):
                continue
            changed[change["id"]] = event["revision"]
            was_rule = (before or {}).get("type") == "assumption"
            is_rule = (after or {}).get("type") == "assumption"
            if was_rule and not is_rule:
                removed[change["id"]] = dict(id=change["id"], label=before.get("label", ""),
                                             removed_revision=event["revision"])
            elif is_rule:
                removed.pop(change["id"], None)
    return changed, removed


def _ancestors(nodes, key):
    path, parent = [], nodes[key].get("parent")
    while parent:
        path.append(parent)
        parent = nodes[parent].get("parent")
    return list(reversed(path))


def _status_fields(nodes, node):
    fields = dict(status=node["status"])
    if node.get("superseded_by"):
        fields.update(superseded_by=node["superseded_by"], superseded_by_label=nodes[node["superseded_by"]]["label"])
    return fields


def _rules(data, ids=None, since_revision=None, query=None, full=False):
    """Project assumptions of one accepted project state (see project_rules).

    rules lists binding assumptions. Proposed and superseded ones go to not_binding, or into rules with
    their status when ids or query asks for them; since_revision reports them together with removed rules.
    """
    nodes = _index(data["nodes"])
    changed, removed = _changed_revisions(data["history"])
    members = [rule["id"] for rule in _project_assumptions(data["nodes"], data["edges"])]
    wanted = None
    if ids is not None:
        wanted = set()
        for key in _ids(ids):
            covered = {rule for rule in members if rule == key or key in _ancestors(nodes, rule)}
            if not covered:
                raise NotFound(_("“{id}” is neither an assumption of the project nor a group of assumptions.", id=key))
            wanted |= covered
    if query is not None:
        _text(query, "query")
        needle = query.strip().casefold()
    explicit = ids is not None or query is not None
    rules, retired = [], []
    for key in members:
        node = nodes[key]
        revision = changed.get(key, 0)
        if since_revision is not None and revision <= since_revision:
            continue
        if wanted is not None and key not in wanted:
            continue
        if query is not None:
            text = " ".join([node["label"], node.get("description", ""), *node.get("assumptions", []),
                             node.get("rationale", "")])
            if needle not in text.casefold():
                continue
        if not _binding(node) and not explicit:
            stamp = "removed_revision" if since_revision is not None else "changed_revision"
            retired.append(dict(id=key, label=node["label"], **{stamp: revision}, **_status_fields(nodes, node)))
            continue
        trail = _ancestors(nodes, key)
        item = dict(id=key, label=node["label"], group_id=trail[-1] if trail else None,
                    path=[nodes[parent]["label"] for parent in trail], changed_revision=revision)
        if not _binding(node):
            item.update(_status_fields(nodes, node))
        if full or explicit:
            item.update(description=node.get("description", ""), assumptions=node.get("assumptions", []))
            item.update({field: node[field] for field in ("rationale", "decided") if node.get(field)})
        rules.append(item)
    result = dict(project_id=data["id"], name=data["name"], revision=data["revision"],
                  total=sum(_binding(nodes[key]) for key in members), count=len(rules), rules=rules)
    if since_revision is not None:
        result["since_revision"] = since_revision
        result["removed"] = [item for key, item in removed.items()
                             if item["removed_revision"] > since_revision and key not in members] + retired
    elif retired:
        result["not_binding"] = retired
    return result


def project_rules(project_id, ids=None, since_revision=None, query=None, full=False):
    """Binding project assumptions for agents.

    Without arguments: a compact index. ids accepts rule ids or ids of groups that contain rules
    and returns full text. query searches rule text. since_revision lists rules whose text changed
    after that revision, plus rules removed since then.
    """
    if since_revision is not None:
        _revision(since_revision)
    return _rules(map_data(project_id), ids, since_revision, query, full)


STATUS_NOTES = {"proposed": N_("proposal, not binding"), "superseded": N_("superseded")}
STATUS_HEADS = {"proposed": N_("PROPOSAL"), "superseded": N_("SUPERSEDED")}


def _status_note(rule):
    status = rule.get("status")
    if status not in STATUS_NOTES:
        return ""
    if rule.get("superseded_by"):  # only a superseded rule has a successor
        successor = f"`{rule['superseded_by']}` {rule.get('superseded_by_label', '')}".rstrip()
        return " (" + _("superseded by {successor}", successor=successor) + ")"
    note = STATUS_NOTES[status]
    return f" ({_(note)})"


def _rule_lines(rule, full):
    if not full:
        return [f"- {rule['label']}{_status_note(rule)}"]
    lines = [f"- `{rule['id']}` {rule['label']}{_status_note(rule)}"]
    if rule.get("description"):
        lines.append(f"  {rule['description']}")
    lines += [f"  - {text}" for text in rule.get("assumptions", ())]
    if rule.get("rationale"):
        lines.append("  " + _("Rationale: {text}", text=rule["rationale"]))
    if rule.get("decided"):
        lines.append("  " + _("Decided on: {date}", date=rule["decided"]))
    return lines


def rules_markdown(rules, base_url=None, limit=None):
    """Render project_rules() for an agent session. limit caps the text for hook outputs."""
    full = any("description" in rule for rule in rules["rules"])
    project = rules["project_id"]
    since = rules.get("since_revision")
    fetch = "http://127.0.0.1:8765" if not base_url else base_url.rstrip("/")
    binding = _(
        "The project map in Tenetmap is the source of truth, not the code or .md files. Do not change or work "
        "around these assumptions on your own. When a task needs to depart from an assumption, stop: ask a person "
        "or propose a change of the map with MCP `propose_map_change`."
    )
    if since is not None:
        head = ["# " + _("Changed assumptions of the project “{name}” · revisions {since} → {revision}",
                         name=rules["name"], since=since, revision=rules["revision"]), "", binding, ""]
    elif full:
        head = ["# " + _("Assumptions of the project “{name}” · {count} of {total} · revision {revision}",
                         name=rules["name"], count=rules["count"], total=rules["total"], revision=rules["revision"]),
                "", binding, ""]
    else:
        head = [
            "# " + _("Assumptions of the project “{name}” · Tenetmap, revision {revision}", name=rules["name"],
                     revision=rules["revision"]),
            "",
            _("Binding assumptions: {count}.", count=rules["total"]) + " " + binding
            + (" " + _("The proposals and superseded assumptions in the list at the end are not binding.")
               if rules.get("not_binding") else ""),
            "",
            _("Before you change something in the area of a group below, read the full text of its assumptions: MCP "
              "`get_rules` with `ids` = [ID of the group or the assumption] or `curl -s '{rules_url}'`. Search: "
              "`query` in MCP or `&q=word`. Before a specific change, describe it in MCP `check_change` or "
              "`curl -sG {check_url} -d project={project} -d format=md --data-urlencode 'text=DESCRIPTION OF THE "
              "CHANGE'`: you get the assumptions it may touch. Map: {map_url}",
              rules_url=f"{fetch}/api/rules?project={project}&format=md&ids=ID", check_url=f"{fetch}/api/check",
              project=project, map_url=f"{fetch}/?project={project}"),
            "",
        ]
    groups = {}
    for rule in rules["rules"]:
        groups.setdefault(rule["group_id"], []).append(rule)
    paths = [rule["path"] for rule in rules["rules"] if rule["path"]]
    common = 1 if paths and len({tuple(p[:1]) for p in paths}) == 1 and all(len(p) > 1 for p in paths) else 0

    def heading(group, items):
        if group is None:
            return "## " + _("On the main map")
        return f"## {' › '.join(items[0]['path'][common:])} · `{group}`"

    def body(detail, labels=True):
        lines = []
        for group, items in groups.items():
            if labels or group is None:
                lines += ["", heading(group, items)]
                for rule in items:
                    lines += _rule_lines(rule, detail) if group is not None or detail else [f"- `{rule['id']}` {rule['label']}"]
            else:
                lines += [heading(group, items) + f" — {len(items)}"]
        for item in rules.get("removed", ()):
            if item.get("status"):
                head = STATUS_HEADS[item["status"]]
                lines.append("- " + _("{status} since revision {revision}:", status=_(head),
                                      revision=item["removed_revision"])
                             + f" `{item['id']}` {item['label']}{_status_note(item)}")
            else:
                lines.append("- " + _("REMOVED in revision {revision}:", revision=item["removed_revision"])
                             + f" `{item['id']}` {item['label']}")
        retired = rules.get("not_binding", ())
        if retired and labels:
            lines += ["", "## " + _("Not binding ({count})", count=len(retired))]
            lines += [f"- `{item['id']}` {item['label']}{_status_note(item)}" for item in retired]
        elif retired:
            lines.append("## " + _("Not binding — {count}", count=len(retired)))
        return lines

    text = "\n".join(head + body(full)).rstrip() + "\n"
    if limit is None or len(text) <= limit:
        return text
    note = [_("The full list exceeds {limit} characters. A summary follows; get the rest with `ids` or `query`.",
              limit=limit), ""]
    for attempt in ((False, True), (False, False)):
        text = "\n".join(head + note + body(*attempt)).rstrip() + "\n"
        if len(text) <= limit:
            return text
    return text[: max(0, limit - 40)].rsplit("\n", 1)[0] + "\n… (" + _("list shortened") + ")\n"


# Words that carry no meaning for matching rules: Polish and English function words and the verbs
# people use to ask for a change ("zmień", "dodaj").
CHECK_STOPWORDS_TEXT = """
a aby albo ale ani bez bo by być był była było były będzie co czy czyli dla do gdy gdyby gdzie go i ich im
jak jaki jaka jakie jako je jego jej jest jeśli jeżeli już każdy każda każde kiedy kto która które który
którzy ma mają mam mamy może można musi na nad nam nas nic nie niech niż o od on ona one oni oraz po pod
podczas przed przez przy się są ta tak także te tego tej ten teraz to tu tutaj tym tylko u w we więc wszystko
z za ze że żeby też jeszcze również bardzo coś trzeba proszę chcę chce zrób zrobić dodaj dodać zmień zmienić
usuń usunąć popraw poprawić napisz sprawdź ustaw zobacz daj niech
the and or for with of to in on is are be this that it as at by from an please add change make fix remove
"""
CHECK_STOPWORDS = frozenset(CHECK_STOPWORDS_TEXT.split())
CHECK_MAX_TERMS = 80


def _words(text):
    return re.findall(r"\w+", (text or "").casefold())


def _content_words(text):
    return [word for word in _words(text)
            if word not in CHECK_STOPWORDS and (len(word) >= 3 or word.isdigit())]


def _query_terms(text):
    return list(dict.fromkeys(_content_words(text)))[:CHECK_MAX_TERMS]


def _same_word(a, b):
    """Equal words, or a shared stem long enough to cover Polish inflection (zgoda, zgody, zgodzie)."""
    if a == b:
        return True
    shorter = min(len(a), len(b))
    if shorter < 4 or a.isdigit() or b.isdigit():
        return False
    need = 4 if shorter <= 6 else min(shorter - 2, 8)
    return a[:need] == b[:need]


def _rule_passages(node):
    """Description sentences and assumption items: the fragments check_change quotes."""
    sentences = re.split(r"(?<=[.!?])\s+|\n+", node.get("description", ""))
    return [text.strip() for text in [*sentences, *node.get("assumptions", ())] if text.strip()]


def _excerpt(text, terms, width=240):
    if len(text) <= width:
        return text
    words = [m for m in re.finditer(r"\w+", text)
             if m.group().casefold() not in CHECK_STOPWORDS
             and any(_same_word(t, m.group().casefold()) for t in terms)]
    start = max(0, (words[0].start() if words else 0) - width // 3)
    start = text.rfind(" ", 0, start) + 1 if start else 0
    end = min(len(text), start + width)
    if end < len(text):
        end = text.rfind(" ", start, end) if text.rfind(" ", start, end) > start else end
    return ("…" if start else "") + text[start:end].strip() + ("…" if end < len(text) else "")


def _snippets(node, terms, count=3):
    ranked = []
    for order, passage in enumerate(_rule_passages(node)):
        words = _content_words(passage)
        hits = [t for t in terms if any(_same_word(t, w) for w in words)]
        if hits or not terms:
            ranked.append((-len(hits), order, passage))
    return [_excerpt(passage, terms) for *_rank, passage in sorted(ranked)[:count]]


def check_change(project_id, description, element_ids=None, limit=8, min_score=0.45, min_terms=1):
    """Binding rules a planned change may touch, ranked by word overlap (BM25 with Polish stems).

    element_ids adds the rules inside those map elements and the assumptions written on the elements
    and their parents. Rule ids quoted in the description are always included. The result points the
    agent at rules to read; it does not judge whether the change complies with them. Scores are divided
    by the weight of a word found in a single rule, so 1.0 is roughly one rare word and thresholds do not
    depend on the number of rules. Hooks that run on every prompt raise min_score and min_terms to stay
    quiet when nothing clearly matches.
    """
    _text(description, "description")
    if not isinstance(limit, int) or not 1 <= limit <= 30:
        raise ValueError(_("limit takes values from 1 to 30."))
    if not isinstance(min_score, (int, float)) or min_score < 0:
        raise ValueError(_("min_score cannot be negative."))
    if not isinstance(min_terms, int) or min_terms < 1:
        raise ValueError(_("min_terms takes values from 1."))
    data = map_data(project_id)
    nodes = _index(data["nodes"])
    elements = {**_index(data["edges"]), **nodes}
    binding = [rule["id"] for rule in _project_assumptions(data["nodes"], data["edges"]) if _binding(nodes[rule["id"]])]
    paths = {key: _ancestors(nodes, key) for key in binding}

    direct, notes = {}, []
    for key in _ids(element_ids or []):
        if key not in elements:
            raise NotFound(_("Element {id} not found.", id=key))
        for rule in binding:
            if rule == key or key in paths[rule]:
                direct.setdefault(rule, "element")
        chain = [key, *reversed(_ancestors(nodes, key))] if key in nodes else [key]
        for item_id in chain:
            item = elements[item_id]
            if item.get("assumptions") and all(note["id"] != item_id for note in notes):
                notes.append(dict(id=item_id, label=item.get("label") or item_id, assumptions=item["assumptions"]))
    for token in re.findall(r"[A-Za-z0-9][A-Za-z0-9_.:-]{2,119}", description):
        if token in paths:
            direct.setdefault(token, "id")

    bags = {}
    for key in binding:
        node, bag = nodes[key], Counter()
        for word in _content_words(node["label"]):
            bag[word] += 3
        for parent in paths[key]:
            bag.update(_content_words(nodes[parent]["label"]))
        for passage in _rule_passages(node):
            bag.update(_content_words(passage))
        bags[key] = bag
    lengths = {key: sum(bag.values()) or 1 for key, bag in bags.items()}
    average = sum(lengths.values()) / len(lengths) if lengths else 1
    vocabulary, stems = {}, {}
    for key, bag in bags.items():
        for word in bag:
            vocabulary.setdefault(word, set()).add(key)
    for word in vocabulary:
        if len(word) >= 4 and not word.isdigit():
            stems.setdefault(word[:4], []).append(word)

    scores, matched = Counter(), {}
    total = len(bags)
    rare = math.log(1 + (total - 0.5) / 1.5) or 1  # idf of a word that occurs in one rule
    for term in _query_terms(description):
        if len(term) < 4 or term.isdigit():
            words = [term] if term in vocabulary else []
        else:
            words = [word for word in stems.get(term[:4], ()) if _same_word(term, word)]
        hit = set().union(*(vocabulary[word] for word in words)) if words else set()
        if not hit:
            continue
        idf = math.log(1 + (total - len(hit) + 0.5) / (len(hit) + 0.5)) / rare
        for key in hit:
            frequency = sum(bags[key][word] for word in words)
            scores[key] += idf * frequency * 2.2 / (frequency + 1.2 * (0.25 + 0.75 * lengths[key] / average))
            matched.setdefault(key, []).append(term)

    order = {key: index for index, key in enumerate(binding)}
    ranked = sorted(scores, key=lambda key: (-scores[key], order[key]))
    top = scores[ranked[0]] if ranked else 0
    found = [key for key in ranked if key not in direct and len(matched[key]) >= min_terms
             and scores[key] >= max(min_score, 0.35 * top)]
    rules = []
    for key in [*direct, *found][:max(limit, len(direct))]:
        node, terms = nodes[key], matched.get(key, [])
        trail = paths[key]
        rules.append(dict(id=key, label=node["label"], group_id=trail[-1] if trail else None,
                          path=[nodes[parent]["label"] for parent in trail], reason=direct.get(key, "text"),
                          score=round(scores.get(key, 0.0), 2), matched=terms, snippets=_snippets(node, terms)))
    return dict(project_id=project_id, revision=data["revision"], total=len(binding), rules=rules,
                element_assumptions=notes)


def check_markdown(result, base_url=None, limit=None):
    """Render check_change() for a hook or a terminal."""
    fetch = "http://127.0.0.1:8765" if not base_url else base_url.rstrip("/")
    project = result["project_id"]
    ids = ",".join(rule["id"] for rule in result["rules"])
    lines = [
        "# " + _("Assumptions of the map this change may touch · revision {revision}", revision=result["revision"]),
        "",
        _("This matches words; it does not judge compliance. Read the full text of these assumptions and check your "
          "plan against them: MCP `get_rules` with `ids` or `curl -s '{rules_url}'`. When the plan breaks an "
          "assumption, stop: ask a person or propose a change of the map with MCP `propose_map_change`.",
          rules_url=f"{fetch}/api/rules?project={project}&format=md&ids={ids}"),
        "",
    ]
    if not result["rules"] and not result["element_assumptions"]:
        lines.append(_("No assumption matches the description. When the change concerns the rules of the product, "
                       "look through the list with `get_rules`."))
    for rule in result["rules"]:
        where = " › ".join(rule["path"][1:] if len(rule["path"]) > 1 else rule["path"])
        head = f"- `{rule['id']}` **{rule['label']}**" + (f" ({where})" if where else "")
        if rule["reason"] == "element":
            head += " — " + _("in the changed element")
        elif rule["matched"]:
            head += " — " + _("matches: {words}", words=", ".join(rule["matched"][:6]))
        lines.append(head)
        lines += [f"  > {snippet}" for snippet in rule["snippets"]]
    for item in result["element_assumptions"]:
        lines.append("- " + _("Assumptions of the element {element}:", element=f"`{item['id']}` {item['label']}"))
        lines += [f"  - {text}" for text in item["assumptions"]]
    text = "\n".join(lines).rstrip() + "\n"
    if limit is None or len(text) <= limit:
        return text
    return text[: max(0, limit - 40)].rsplit("\n", 1)[0] + "\n… (" + _("list shortened") + ")\n"


def _rule_impact(before_nodes, before_edges, after_nodes, after_edges, changes):
    """Which binding assumptions a change set adds, removes or rewrites.

    Project scope: rules returned by get_rules. Element scope: the assumptions list of a step or arrow.
    """
    before_rules = {r["id"] for r in _project_assumptions(before_nodes, before_edges)}
    after_rules = {r["id"] for r in _project_assumptions(after_nodes, after_edges)}
    before_index, after_index = _index(before_nodes), _index(after_nodes)
    impact = []
    for key in dict.fromkeys([*before_index, *after_index]):
        if key not in before_rules and key not in after_rules:
            continue
        old, new = before_index.get(key), after_index.get(key)
        if key not in before_rules:
            action, fields = "added", []
        elif key not in after_rules:
            action, fields = "removed", []
        else:
            fields = [f for f in RULE_FIELDS if (old or {}).get(f) != (new or {}).get(f)]
            if not fields:
                continue
            action = "updated"
        impact.append(dict(id=key, kind="node", scope="project", action=action, fields=fields,
                           label=(new or old)["label"]))
    for change in changes:
        if change["kind"] not in ("node", "edge") or change["id"] in before_rules | after_rules:
            continue
        old, new = change.get("before") or {}, change.get("after") or {}
        if old.get("assumptions", []) == new.get("assumptions", []):
            continue
        action = "added" if not old.get("assumptions") else "removed" if not new.get("assumptions") else "updated"
        impact.append(dict(id=change["id"], kind=change["kind"], scope="element", action=action,
                           fields=["assumptions"], label=(new or old).get("label", "") or change["id"]))
    return impact


def _rule_impact_from_changes(changes):
    """Approximate _rule_impact from a stored diff alone, for versions saved before rule tracking."""
    impact = []
    for change in changes:
        if change["kind"] not in ("node", "edge"):
            continue
        old, new = change.get("before") or {}, change.get("after") or {}
        if "assumption" in (old.get("type"), new.get("type")):
            if old.get("type") != "assumption":
                action, fields = "added", []
            elif new.get("type") != "assumption":
                action, fields = "removed", []
            else:
                fields = [f for f in RULE_FIELDS if old.get(f) != new.get(f)]
                action = "updated"
            if fields or action != "updated":
                impact.append(dict(id=change["id"], kind=change["kind"], scope="project", action=action,
                                   fields=fields, label=(new or old).get("label", "")))
        elif old.get("assumptions", []) != new.get("assumptions", []):
            action = "added" if not old.get("assumptions") else "removed" if not new.get("assumptions") else "updated"
            impact.append(dict(id=change["id"], kind=change["kind"], scope="element", action=action,
                               fields=["assumptions"], label=(new or old).get("label", "") or change["id"]))
    return impact


def _rule_drift(data, task, baseline):
    """Rules that changed after the revision an agent last read them, for one claimed task."""
    drift = []
    current = _rules(data, since_revision=baseline)
    for rule in current["rules"]:
        drift.append(dict(id=rule["id"], label=rule["label"], scope="project", changed_revision=rule["changed_revision"]))
    for item in current["removed"]:
        drift.append(dict(id=item["id"], label=item["label"], scope="project", changed_revision=item["removed_revision"]))
    elements = _index(data["nodes"] + data["edges"])
    for anchor in task.get("anchors", ()):
        if anchor not in elements:
            continue
        rules = _assumptions(data, anchor, elements[anchor])
        if rules["revision"] > baseline:
            drift.append(dict(id=anchor, label=elements[anchor].get("label", ""), scope="element",
                              changed_revision=rules["revision"]))
    return drift


def _task_drift(data, task):
    """Rules changed after the revision the task's assignee worked from. Empty for idle tasks."""
    baseline = max(task.get("claimed_revision") or 0, task.get("rules_revision") or 0)
    if task["status"] not in ("in_progress", "review", "blocked") or not baseline:
        return []
    return _rule_drift(data, task, baseline)


def get_submap(project_id, parent_id=None):
    """Return one level of the accepted flow, preserving project IDs and local coordinates."""
    data = map_data(project_id)
    all_nodes = _index(data["nodes"])
    if parent_id is not None and _id(parent_id) not in all_nodes:
        raise NotFound(_("Parent node {id} not found.", id=parent_id))
    nodes = [node for node in all_nodes.values() if node.get("parent") == parent_id]
    child_counts = {node["id"]: 0 for node in nodes}
    for node in all_nodes.values():
        parent = node.get("parent")
        if parent in child_counts:
            child_counts[parent] += 1
    edges, boundary_edges = [], []
    for edge in data["edges"]:
        has_source = edge["source"] in child_counts
        has_target = edge["target"] in child_counts
        if has_source and has_target:
            edges.append(edge)
        elif has_source or has_target:
            boundary_edges.append(edge)
    breadcrumbs = []
    key = parent_id
    while key is not None:
        node = all_nodes[key]
        breadcrumbs.append({"id": key, "label": node["label"]})
        key = node.get("parent")
    breadcrumbs.reverse()
    return dict(project_id=project_id, revision=data["revision"], parent_id=parent_id, breadcrumbs=breadcrumbs,
                nodes=nodes, edges=edges, boundary_edges=boundary_edges, child_counts=child_counts,
                project_assumptions=data["project_assumptions"])


def task_queue(tasks):
    """Tasks in the order the owner set on the board: by rank, and a task without one by its place in the list.
    In To do it is the queue agents take work from, first task first."""
    return [pair[1] for pair in sorted(enumerate(tasks), key=lambda pair: (pair[1].get("rank", pair[0]), pair[0]))]


def _next_rank(tasks):
    return max((task.get("rank", index) for index, task in enumerate(tasks)), default=0) + 1


def _task_priority(value):
    if value not in TASK_PRIORITIES:
        raise ValueError(_("The priority of a task is one of: {values}.", values=", ".join(TASK_PRIORITIES)))
    return value


def _task_date(value, field):
    """A day of a task (start, due) as YYYY-MM-DD."""
    try:
        if isinstance(value, str) and len(value) == 10:
            date.fromisoformat(value)
            return value
    except ValueError:
        pass
    raise ValueError(_("The date “{field}” has the format YYYY-MM-DD.", field=field))


def board_settings(data):
    """Work-in-progress limits the owner set: per column, and per assignee for tasks in progress."""
    board = data.get("board") or {}
    return {"wip": dict(board.get("wip") or {}), "wip_per_owner": board.get("wip_per_owner")}


def _task_labels(values):
    """Labels of a task: short names, repeated ones (in any letter case) given once."""
    if not isinstance(values, list) or len(values) > MAX_TASK_LABELS:
        raise ValueError(_("A task has at most {count} labels.", count=MAX_TASK_LABELS))
    result = []
    for value in values:
        if not isinstance(value, str) or not value.strip() or len(value.strip()) > MAX_TASK_LABEL:
            raise ValueError(_("A label has 1 to {count} characters.", count=MAX_TASK_LABEL))
        name = " ".join(value.split())
        if name.casefold() not in {known.casefold() for known in result}:
            result.append(name)
    return result


def pull_ref(value):
    """(repository, number) of a pull request given by its address on GitHub or as owner/name#number, else None."""
    if not isinstance(value, str):
        return None
    match = PULL_URL.fullmatch(value.strip()) or PULL_REF.fullmatch(value.strip())
    return (match[1], int(match[2])) if match else None


def _task_pulls(values):
    """Pull requests pinned to a task by hand, each kept as owner/name#number; a repeated one is given once."""
    if not isinstance(values, list) or len(values) > MAX_TASK_PULLS:
        raise ValueError(_("A task has at most {count} pull requests.", count=MAX_TASK_PULLS))
    result = []
    for value in values:
        ref = pull_ref(value)
        if not ref:
            raise ValueError(_("“{value}” is not a pull request. Give its address on GitHub or owner/name#number.",
                               value=str(value)[:120]))
        name = f"{ref[0]}#{ref[1]}"
        if name.casefold() not in {known.casefold() for known in result}:
            result.append(name)
    return result


def list_work(project_id, status=None, owner=None):
    if status is not None and status not in TASK_STATES:
        raise ValueError(_("Unknown task status."))
    data = map_data(project_id)
    return [task for task in task_queue(data["tasks"])
            if (not status or task["status"] == status) and (owner is None or task.get("owner") == owner)]


def _task(data, task_id):
    result = _index(data["tasks"]).get(_id(task_id))
    if result is None:
        raise NotFound(_("Task {id} not found.", id=task_id))
    return result


def create_task(project_id, task_id, label, author, depends=None, *, anchors=None, description=None,
                criteria=None, owner=None, reviewer=None, priority=None, labels=None, checklist=None, start=None,
                due=None):
    """Create a task over MCP. anchors pin it to at least one map element (node or edge), so every task
    belongs to a visible part of the project. owner assigns it to a member, who claims it to start; criteria tell
    the reviewer when to accept the result. Repeating the same call returns the same task."""
    _id(task_id)
    anchors = _ids([] if anchors is None else anchors)
    _text(label, "label")
    _text(author, "author")
    depends = _ids([] if depends is None else depends)
    details = {}
    for field, value in (("description", description), ("criteria", criteria)):
        if value is not None and _text(value, field, False).strip():
            details[field] = value.strip()
    for field, value in (("owner", owner), ("reviewer", reviewer)):
        if value is not None:
            details[field] = _text(value, field).strip()
    if priority is not None:
        details["priority"] = _task_priority(priority)
    if labels:
        details["labels"] = _task_labels(labels)
    if checklist:
        details["checklist"] = _task_checklist(checklist)
    for field, value in (("start", start), ("due", due)):
        if value:
            details[field] = _task_date(value, field)
    with _transaction(True) as db:
        data = _project(db, project_id)
        tasks = _index(data["tasks"])
        existing = tasks.get(task_id)
        if existing:
            if (existing.get("created_by"), existing["label"], existing["depends"]) == (author, label, depends):
                return existing
            raise Conflict(_("Another task has this ID."))
        if task_id in _index(data["nodes"]) or task_id in _index(data["edges"]):
            raise Conflict(_("This ID belongs to an element of the map."))
        if task_id in depends:
            raise ValueError(_("A task cannot depend on itself."))
        missing = [key for key in depends if key not in tasks]
        if missing:
            raise ValueError(_("These required tasks do not exist: {tasks}. A task can depend only on existing tasks, "
                               "so dependencies never make a cycle.", tasks=", ".join(missing)))
        if not anchors:
            raise ValueError(_("Pin the task to at least one element of the map (anchors: the ID of a node or an "
                               "arrow). A task without a place on the map cannot be created."))
        elements = _index(data["nodes"] + data["edges"])
        unknown = [key for key in anchors if key not in elements]
        if unknown:
            raise ValueError(_("These elements are not on the map: {ids}. Read the map with get_project_map and give "
                               "existing IDs.", ids=", ".join(unknown)))
        task = dict(id=task_id, label=label, status="todo", owner=None, depends=depends,
                    anchors=anchors, created_by=author, updated_at=_now(), rank=_next_rank(data["tasks"]))
        task.update(details)
        data["tasks"].append(task)
        _history(data, "task_created", author, task_id=task_id, label=label)
        _save(db, data)
        return task


def _prerequisites(data, task):
    tasks = _index(data["tasks"])
    unfinished = [key for key in task["depends"] if tasks[key]["status"] != "done"]
    if unfinished:
        raise Conflict(_("Finish these tasks first: {tasks}.", tasks=", ".join(unfinished)))


def claim_task(project_id, task_id, actor):
    _text(actor, "actor")
    with _transaction(True) as db:
        data = _project(db, project_id)
        task = _task(data, task_id)
        if task.get("owner") == actor and task["status"] == "in_progress":
            return task
        if task.get("owner") not in (None, "", actor):
            raise Conflict(_("The task already has an assignee: {name}.", name=task["owner"]))
        if task["status"] != "todo":
            raise Conflict(_("The task is not available to claim."))
        _prerequisites(data, task)
        limit = board_settings(data)["wip_per_owner"]
        if limit:
            busy = [item["id"] for item in data["tasks"] if item.get("owner") == actor and item["status"] == "in_progress"]
            if len(busy) >= limit:
                raise Conflict(_("The owner set a limit of tasks in progress per assignee: {limit}. Yours: {tasks}. "
                                 "Finish or hand back one of them first.", limit=limit, tasks=", ".join(busy)))
        elements = _index(data["nodes"] + data["edges"])
        rules = {key: _assumptions(data, key, elements[key]) for key in task["anchors"]}
        task.update(owner=actor, status="in_progress", updated_at=_now(),
                    claimed_revision=data["revision"], claimed_assumptions=rules)
        _history(data, "task_claimed", actor, task_id=task_id)
        _save(db, data)
        return task


def _owned_task(data, task_id, actor):
    _text(actor, "actor")
    task = _task(data, task_id)
    if task.get("owner") != actor:
        raise PermissionError(_("Only the assignee can update this task."))
    return task


def update_task(project_id, task_id, actor, status=None, note=None):
    if status is None and note is None:
        raise ValueError(_("Give a status or the text of the update."))
    if status is not None and status not in TASK_STATES:
        raise ValueError(_("Unknown task status."))
    if status == "review":
        raise ValueError(_("record_result submits a result for review: it saves the result and checks for changed "
                           "assumptions."))
    if status == "done":
        raise PermissionError(_("A person finishes a task by accepting its result. Submit the result with "
                                "record_result."))
    if note is not None:
        _text(note, "note", False)
    with _transaction(True) as db:
        data = _project(db, project_id)
        task = _owned_task(data, task_id, actor)
        if task["status"] == "done":
            raise Conflict(_("A person has already accepted the result of this task."))
        new_status = status or task["status"]
        if new_status in ("in_progress", "review", "done"):
            _prerequisites(data, task)
        if new_status == task["status"] and (note is None or note == task.get("note", "")):
            return task
        previous = task["status"]
        task.update(status=new_status, updated_at=_now())
        if new_status == "todo":
            task["owner"] = None
        if note is not None:
            task["note"] = note
        _history(data, "task_updated", actor, task_id=task_id, before=previous, after=new_status, note=note)
        _save(db, data)
        return task


def comment_task(project_id, task_id, actor, comment, kind="progress", minutes=None, *, reply_to=None, mentions=None):
    """Add an entry to a task's work log: what the agent did, found or decided while working.
    minutes is the time spent on the step being described. Any project member, the owner too,
    may comment; the log stays in the task history next to status changes."""
    _text(actor, "actor")
    _text(comment, "comment")
    if kind not in TASK_COMMENT_KINDS:
        raise ValueError(_("The kind of a comment is one of: {kinds}.", kinds=", ".join(sorted(TASK_COMMENT_KINDS))))
    if minutes is not None and (type(minutes) is not int or not 0 < minutes <= 24 * 60):
        raise ValueError(_("Give the time of work in minutes, from 1 to 1440."))
    extra = {"minutes": minutes} if minutes else {}
    if mentions:
        extra["mentions"] = list(mentions)
    with _transaction(True) as db:
        data = _project(db, project_id)
        task = _task(data, task_id)
        if reply_to is not None:
            # A reply answers a comment of the same task; a reply to a reply joins the same thread.
            parent = task_comment(data, task["id"], reply_to)
            extra["reply_to"] = parent.get("reply_to") or parent["comment_id"]
        task["updated_at"] = _now()
        _history(data, "task_comment", actor, task_id=task["id"], comment=comment.strip(), kind=kind,
                 status=task["status"], comment_id="c-" + uuid.uuid4().hex[:12], **extra)
        _save(db, data)
        return task


def task_comment(data, task_id, comment_id):
    """A comment of a task by its ID. Comments written before comments had IDs cannot be addressed."""
    _id(comment_id)
    for event in data["history"]:
        if event.get("event") == "task_comment" and event.get("task_id") == task_id and event.get("comment_id") == comment_id:
            return event
    raise NotFound(_("Comment {id} not found.", id=comment_id))


def _task_checklist(items):
    """Items of a task's checklist: {id, text, done}. A new item without an ID gets one."""
    if not isinstance(items, list) or len(items) > MAX_CHECKLIST:
        raise ValueError(_("A checklist has at most {count} items.", count=MAX_CHECKLIST))
    result, seen = [], set()
    for item in items:
        if isinstance(item, str):
            item = {"text": item}
        if not isinstance(item, dict) or set(item) - {"id", "text", "done"}:
            raise ValueError(_("A checklist item is a text, or an object with id, text and done."))
        text = item.get("text")
        if not isinstance(text, str) or not text.strip() or len(text.strip()) > MAX_CHECKLIST_TEXT:
            raise ValueError(_("A checklist item has 1 to {count} characters.", count=MAX_CHECKLIST_TEXT))
        key = _id(item["id"]) if item.get("id") else "i-" + uuid.uuid4().hex[:10]
        if key in seen:
            raise ValueError(_("Repeated IDs."))
        seen.add(key)
        result.append({"id": key, "text": " ".join(text.split()), "done": item.get("done") is True})
    return result


def _code(value):
    """What changed in the code for a result: commits, a pull request and a summary of the diff."""
    if value is None:
        return None
    if not isinstance(value, dict) or set(value) - {"commits", "pull_request", "summary"}:
        raise ValueError(_("code takes commits, pull_request and summary."))
    commits = value.get("commits") or []
    if not isinstance(commits, list) or len(commits) > 50 or not all(
            isinstance(item, str) and item.strip() and len(item) <= 300 for item in commits):
        raise ValueError(_("commits is a list of up to 50 lines such as “abc1234 Fix the retry limit”."))
    pull = value.get("pull_request")
    if pull is not None and (not isinstance(pull, str) or len(pull) > 500 or not pull.startswith(("https://", "http://"))):
        raise ValueError(_("pull_request is the address of the pull request."))
    summary = _text(value.get("summary") or "", "summary", False).strip()[:8000]
    code = {key: item for key, item in (("commits", [c.strip() for c in commits]), ("pull_request", pull),
                                        ("summary", summary)) if item}
    return code or None


def record_result(project_id, task_id, actor, result, request_id, rules_revision=None, code=None):
    """Submit a claimed task for review.

    Binding assumptions may change while an agent works. When rules that may apply changed after
    the revision the agent last read (claim time, or rules_revision), the result is refused until
    the agent re-reads them, checks its work and resubmits with rules_revision set to the current revision.
    """
    _id(request_id)
    _text(actor, "actor")
    _text(result, "result")
    code = _code(code)
    if rules_revision is not None:
        _revision(rules_revision)
    with _transaction(True) as db:
        data = _project(db, project_id)
        existing = db.execute(
            "SELECT task_id,result FROM results WHERE project_id=? AND actor=? AND request_id=?",
            (project_id, actor, request_id),
        ).fetchone()
        if existing:
            if existing["task_id"] != task_id or existing["result"] != result:
                raise Conflict(_("This request ID was used for another result."))
            return _task(data, task_id)
        task = _owned_task(data, task_id, actor)
        if task["status"] not in ("in_progress", "review"):
            raise Conflict(_("Claim the task before you submit a result."))
        _prerequisites(data, task)
        if rules_revision is not None and rules_revision > data["revision"]:
            raise ValueError(_("The map is at revision {revision}, not {requested}.", revision=data["revision"],
                               requested=rules_revision))
        baseline = max(task.get("claimed_revision", data["revision"]), task.get("rules_revision") or 0,
                       rules_revision or 0)
        drift = _rule_drift(data, task, baseline)
        if drift:
            listed = "; ".join(f"{d['label']} ({d['id']}, r{d['changed_revision']})" for d in drift[:10])
            if len(drift) > 10:
                listed = _n("{rules} and {count} other", "{rules} and {count} others", len(drift) - 10, rules=listed)
            raise Conflict(_(
                "Assumptions changed after revision {baseline}: {rules}. Read them with get_rules and ids, check the "
                "result against them and submit it again with rules_revision={revision}.",
                baseline=baseline, rules=listed, revision=data["revision"]))
        db.execute("INSERT INTO results VALUES(?,?,?,?,?)", (project_id, actor, request_id, task_id, result))
        task.update(result=result, status="review", updated_at=_now(), rules_revision=baseline,
                    result_request_id=request_id)
        if code:
            task["code"] = code
        else:
            task.pop("code", None)
        _history(data, "task_result", actor, task_id=task_id, result=result, request_id=request_id,
                 **({"code": code} if code else {}))
        _save(db, data)
        return task
