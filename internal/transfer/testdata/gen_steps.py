"""Write steps.json for the parity test of export and import: python3 gen_steps.py > steps.json."""
import copy
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


D = "0123456789abcdef0123456789abcdef"
BASE = {
    "format": "tenetmap-project", "format_version": 1, "schema": 5,
    "project": {"id": "small", "name": "Small", "revision": 2,
                "nodes": [{"id": "a", "label": "A", "type": "start", "x": 0, "y": 0, "tags": [" x ", "X"]},
                          {"id": "b", "label": "B", "type": "action", "x": 100, "y": 0}],
                "edges": [{"id": "ab", "source": "a", "target": "b", "label": "go"}],
                "tasks": [{"id": "t-1", "label": "Do", "status": "todo", "anchors": ["a"]}],
                "history": [{"event": "approved", "proposal_id": D}], "questions": [{"id": "q-1", "draft_id": D}]},
    "drafts": [{"id": D, "version": 2, "status": "approved", "feedback": "", "updated": "2026-01-01",
                "versions": [{"number": 1, "body": {"id": D, "project_id": "small", "version": 1}},
                             {"number": 2, "body": {"id": D, "project_id": "small", "version": 2}}],
                "decisions": [{"number": 2, "action": "approve", "reviewer": "Anna", "feedback": "", "at": "x",
                               "revision": 2}]}],
    "results": [{"actor": "Claude", "request_id": "r1", "task_id": "t-1", "result": "Done"}],
}


def broken(change, lang="en"):
    doc = copy.deepcopy(BASE)
    change(doc)
    step("transfer.import_project", lang=lang, document=doc, dry_run=True)


def setp(path, value=None, delete=False):
    def change(doc):
        target = doc
        for key in path[:-1]:
            target = target[key]
        if delete:
            del target[path[-1]]
        else:
            target[path[-1]] = value
    return change


step("transfer.export_project", "orders", project_id=P)
step("transfer.export_project", project_id="missing")
step("transfer.import_project", document=ref("orders"))
step("transfer.import_project", document=ref("orders"), dry_run=True)
step("transfer.import_project", document=ref("orders"), project_id="bad id")
step("transfer.import_project", document=ref("orders"), project_id="orders-copy", name="  Copy  ")
step("transfer.import_project", document=ref("orders"), project_id="orders-2", name=" ")
step("transfer.export_project", project_id="orders-copy")
step("transfer.import_project", "small", document=BASE)
step("transfer.import_project", document=BASE)
step("transfer.import_project", document=BASE, project_id="small-2", dry_run=True)
step("transfer.import_project", document=BASE, project_id="small-3", name="Third")
step("transfer.export_project", project_id="small")
step("transfer.export_project", project_id="small-3")
step("transfer.import_project", document={**BASE, "project": {**BASE["project"], "id": "small-4"}})
step("transfer.import_project", document={**BASE, "project": {**BASE["project"], "id": "small-4"}}, lang="pl")

step("transfer.import_project", document=None)
step("transfer.import_project", document=[])
step("transfer.import_project", document={"format": "other"})
for version in (None, 0, True, 1.0, "1", 2):
    broken(setp(["format_version"], version))
broken(setp(["project"], None))
broken(setp(["project"], []))
for key in ("id", "name", "revision", "nodes", "edges"):
    broken(setp(["project", key], delete=True))
broken(setp(["project", "tasks"], delete=True))
broken(setp(["project", "history"], delete=True))
broken(setp(["project", "id"], "bad id"))
broken(setp(["project", "name"], ""))
broken(setp(["project", "revision"], -1))
broken(setp(["project", "revision"], 1.5))
broken(setp(["project", "nodes"], {}))
broken(setp(["project", "nodes"], [1]))
broken(setp(["project", "nodes", 0, "id"], "b"))
broken(setp(["project", "nodes", 0, "id"], delete=True))
broken(setp(["project", "tasks", 0, "id"], "a"))
broken(setp(["project", "nodes", 0, "type"], "nope"))
broken(setp(["project", "edges", 0, "target"], "z"))
broken(setp(["project", "tasks", 0, "label"], delete=True))
broken(setp(["project", "tasks", 0, "label"], " "))
broken(setp(["project", "tasks", 0, "status"], "nope"))
broken(setp(["project", "tasks", 0, "status"], ["todo"]))
broken(setp(["project", "tasks", 0, "status"], delete=True))
broken(setp(["project", "history"], "x"))
broken(setp(["project", "questions"], [1]))
broken(setp(["drafts"], {}))
broken(setp(["drafts"], delete=True))
broken(setp(["results"], delete=True))
broken(setp(["results"], [[]]))
for key in ("id", "version", "status", "feedback", "updated", "versions", "decisions"):
    broken(setp(["drafts", 0, key], delete=True))
broken(setp(["drafts", 0, "id"], "x y"))
broken(setp(["drafts", 0, "version"], "2"))
broken(setp(["drafts", 0, "status"], "nope"), lang="pl")
broken(setp(["drafts", 0, "status"], ["pending"]))
broken(setp(["drafts", 0, "feedback"], None))
broken(setp(["drafts", 0, "updated"], 5))
broken(setp(["drafts", 0, "versions"], [1]))
broken(setp(["drafts", 0, "versions", 0, "body"], delete=True))
broken(setp(["drafts", 0, "versions", 0, "number"], delete=True))
broken(setp(["drafts", 0, "versions", 0, "number"], -1))
broken(setp(["drafts", 0, "versions", 0, "body"], []))
broken(setp(["drafts", 0, "versions", 0, "body", "project_id"], "other"))
broken(setp(["drafts", 0, "versions", 0, "body", "version"], 3))
broken(setp(["drafts", 0, "versions"], []))
broken(setp(["drafts", 0, "version"], 3))
broken(setp(["drafts", 0, "versions", 1, "number"], 1))
broken(setp(["drafts", 0, "versions", 0], {"number": 0, "body": {"id": D, "project_id": "small", "version": 0}}))
for key in ("number", "action", "reviewer", "feedback", "at", "revision"):
    broken(setp(["drafts", 0, "decisions", 0, key], delete=True))
broken(setp(["drafts", 0, "decisions", 0, "number"], 5))
broken(setp(["drafts", 0, "decisions", 0, "action"], "nope"))
broken(setp(["drafts", 0, "decisions", 0, "action"], {}))
broken(setp(["drafts", 0, "decisions", 0, "reviewer"], ""))
broken(setp(["drafts", 0, "decisions", 0, "feedback"], None))
broken(setp(["drafts", 0, "decisions", 0, "at"], None))
broken(setp(["drafts", 0, "decisions", 0, "revision"], None))
broken(setp(["drafts", 0, "decisions", 0, "revision"], "2"))
broken(setp(["drafts", 0, "decisions", 0, "revision"], False))
broken(lambda doc: doc["drafts"].append(copy.deepcopy(doc["drafts"][0])))
for key in ("actor", "request_id", "task_id", "result"):
    broken(setp(["results", 0, key], delete=True))
broken(setp(["results", 0, "request_id"], "bad id"))
broken(setp(["results", 0, "actor"], ""))
broken(setp(["results", 0, "result"], 1))

print(json.dumps(steps, ensure_ascii=False, indent=1))
