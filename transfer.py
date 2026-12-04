"""Export a project to one JSON document and import such a document into another database.

The document holds what belongs to the project: the map with its tasks, questions and history, every
draft with all its versions and review decisions, and the stored task results. It never holds agent
connections or tokens. Those belong to one installation, and the history names people and agents by name.
"""

import copy
import json
import uuid

from i18n import _, _n
import store

FORMAT = "tenetmap-project"
FORMAT_VERSION = 1
MAX_BYTES = 64_000_000  # the largest document the server accepts for import
DRAFT_STATES = {"pending", "changes_requested", "approved", "rejected"}
DECISIONS = {"approve", "reject", "request_changes"}


def export_project(project_id):
    """The project as a document that import_project accepts."""
    with store._transaction() as db:
        project = store._project(db, project_id)
        drafts = []
        rows = db.execute("SELECT id,version,status,feedback,updated FROM proposals WHERE project_id=? ORDER BY rowid",
                          (project_id,)).fetchall()
        for row in rows:
            versions = [dict(number=v["number"], body=json.loads(v["body"])) for v in db.execute(
                "SELECT number,body FROM versions WHERE proposal_id=? ORDER BY number", (row["id"],))]
            decisions = [dict(d) for d in db.execute(
                "SELECT number,action,reviewer,feedback,at,revision FROM decisions WHERE proposal_id=? ORDER BY rowid",
                (row["id"],))]
            drafts.append(dict(dict(row), versions=versions, decisions=decisions))
        results = [dict(r) for r in db.execute(
            "SELECT actor,request_id,task_id,result FROM results WHERE project_id=? ORDER BY rowid", (project_id,))]
    return dict(format=FORMAT, format_version=FORMAT_VERSION, exported_at=store._now(), schema=store.SCHEMA_VERSION,
                project=project, drafts=drafts, results=results)


def import_project(document, project_id=None, name=None, dry_run=False):
    """Add an exported project to this database. An existing project is never replaced.

    project_id imports a copy under another id. Its drafts then get new ids, so the copy can sit next to
    the original in one database. name renames the imported project. dry_run only checks the document.
    """
    project, drafts, results = _checked(copy.deepcopy(document))
    source = project["id"]
    target = source if project_id is None else store._id(project_id)
    if name is not None:
        project["name"] = store._text(name, "name").strip()
    if target != source:
        # Draft ids are global. History and questions refer to them, so every reference moves with the draft.
        renames = {draft["id"]: uuid.uuid4().hex for draft in drafts}
        project, drafts = _replace(project, renames), _replace(drafts, renames)
        project["id"] = target
        for draft in drafts:
            for version in draft["versions"]:
                version["body"]["project_id"] = target
    with store._transaction(write=not dry_run) as db:
        if db.execute("SELECT 1 FROM projects WHERE id=?", (target,)).fetchone():
            raise store.Conflict(_("Project {project} already exists. Import a copy under another project ID "
                                   "or delete the existing project first.", project=target))
        taken = sum(db.execute("SELECT 1 FROM proposals WHERE id=?", (draft["id"],)).fetchone() is not None
                    for draft in drafts)
        if taken:
            raise store.Conflict(_n("{count} draft from this file already belongs to another project in this "
                                    "database. Import a copy under another project ID.",
                                    "{count} drafts from this file already belong to another project in this "
                                    "database. Import a copy under another project ID.", taken))
        if not dry_run:
            store._save(db, project)
            for draft in drafts:
                db.execute("INSERT INTO proposals VALUES(?,?,?,?,?,?)", (draft["id"], target, draft["version"],
                                                                        draft["status"], draft["feedback"],
                                                                        draft["updated"]))
                for version in draft["versions"]:
                    db.execute("INSERT INTO versions VALUES(?,?,?)",
                               (draft["id"], version["number"], store._json(version["body"])))
                for decision in draft["decisions"]:
                    db.execute("INSERT INTO decisions VALUES(?,?,?,?,?,?,?)",
                               (draft["id"], *(decision[key] for key in ("number", "action", "reviewer", "feedback",
                                                                         "at", "revision"))))
            for result in results:
                db.execute("INSERT INTO results VALUES(?,?,?,?,?)",
                           (target, result["actor"], result["request_id"], result["task_id"], result["result"]))
    return dict(summary(project, drafts, results), imported=not dry_run, new_draft_ids=target != source)


def summary(project, drafts, results):
    """Counts that tell the owner what a document holds."""
    return dict(project_id=project["id"], name=project["name"], revision=project["revision"],
                nodes=len(project["nodes"]), edges=len(project["edges"]), tasks=len(project["tasks"]),
                history=len(project["history"]), drafts=len(drafts),
                pending=sum(draft["status"] == "pending" for draft in drafts), results=len(results))


def _replace(value, renames):
    if isinstance(value, str):
        return renames.get(value, value)
    if isinstance(value, list):
        return [_replace(item, renames) for item in value]
    if isinstance(value, dict):
        return {key: _replace(item, renames) for key, item in value.items()}
    return value


# --- checks: as strict as the app's own writes, so an import cannot leave a project the app cannot open ----------


def _checked(document):
    if not isinstance(document, dict) or document.get("format") != FORMAT:
        raise ValueError(_("This is not a Tenetmap project export."))
    version = document.get("format_version")
    if type(version) is not int or version < 1:
        raise ValueError(_("The export file gives no valid format version."))
    if version > FORMAT_VERSION:
        raise ValueError(_("The file comes from a newer Tenetmap (format {version}; this version reads "
                           "format {supported}). Update Tenetmap.", version=version, supported=FORMAT_VERSION))
    try:
        project = _project(document.get("project"))
        drafts = [_draft(item, project["id"]) for item in _list(document.get("drafts", []), "drafts")]
        results = [_result(item) for item in _list(document.get("results", []), "results")]
    except KeyError as error:
        raise ValueError(_("The export file lacks the field {field}.", field=error)) from None
    except (TypeError, AttributeError):
        raise ValueError(_("The export file has an invalid structure.")) from None
    ids = [draft["id"] for draft in drafts]
    if len(set(ids)) != len(ids):
        raise ValueError(_("The export file repeats draft IDs."))
    return project, drafts, results


def _list(value, label):
    if not isinstance(value, list) or not all(isinstance(item, dict) for item in value):
        raise ValueError(_("The field “{field}” in the export file should be a list of objects.", field=label))
    return value


def _indexed(items, label):
    table = {}
    for item in _list(items, label):
        key = store._id(item["id"])
        if key in table:
            raise ValueError(_("Item {id} appears twice in the export file.", id=key))
        table[key] = item
    return table


def _project(project):
    if not isinstance(project, dict):
        raise ValueError(_("The export file holds no project map."))
    store._id(project["id"])
    store._text(project["name"], "name")
    store._revision(project["revision"])
    for field in ("tasks", "history"):
        project.setdefault(field, [])  # maps seeded before tasks or history existed
    nodes, edges, tasks = (_indexed(project[field], field) for field in ("nodes", "edges", "tasks"))
    store._validate_elements(nodes, edges, tasks)
    for task in tasks.values():
        store._text(task["label"], "label")
        if task.get("status", "todo") not in store.TASK_STATES:
            raise ValueError(_("Task {id} has an unknown status.", id=task["id"]))
    _list(project["history"], "history")
    _list(project.get("questions", []), "questions")
    return project


def _draft(draft, project_id):
    key = store._id(draft["id"])
    store._revision(draft["version"])
    if draft["status"] not in DRAFT_STATES:
        raise ValueError(_("Draft {id} has an unknown status.", id=key))
    for field in ("feedback", "updated"):
        if not isinstance(draft[field], str):
            raise ValueError(_("Draft {id} has an invalid field “{field}”.", id=key, field=field))
    numbers = []
    for version in _list(draft["versions"], "versions"):
        body = version["body"]
        store._revision(version["number"])
        if (not isinstance(body, dict) or body.get("id") != key or body.get("project_id") != project_id
                or body.get("version") != version["number"]):
            raise ValueError(_("Version {number} of draft {id} does not match the draft or the project.",
                               number=version["number"], id=key))
        numbers.append(version["number"])
    if not numbers or min(numbers) < 1 or len(set(numbers)) != len(numbers) or max(numbers) != draft["version"]:
        raise ValueError(_("Draft {id} lacks some of its versions.", id=key))
    for decision in _list(draft["decisions"], "decisions"):
        store._revision(decision["number"])
        if decision["number"] not in numbers or decision["action"] not in DECISIONS:
            raise ValueError(_("A decision on draft {id} does not match its versions.", id=key))
        store._text(decision["reviewer"], "reviewer")
        store._text(decision["feedback"], "feedback", False)
        if not isinstance(decision["at"], str) or (decision["revision"] is not None
                                                   and type(decision["revision"]) is not int):
            raise ValueError(_("A decision on draft {id} has an invalid date or revision.", id=key))
    return dict(id=key, version=draft["version"], status=draft["status"], feedback=draft["feedback"],
                updated=draft["updated"], versions=draft["versions"], decisions=draft["decisions"])


def _result(result):
    store._id(result["request_id"])
    store._id(result["task_id"])
    if not all(isinstance(result[key], str) and result[key] for key in ("actor", "result")):
        raise ValueError(_("A task result in the export file has empty fields."))
    return dict(actor=result["actor"], request_id=result["request_id"], task_id=result["task_id"],
                result=result["result"])
