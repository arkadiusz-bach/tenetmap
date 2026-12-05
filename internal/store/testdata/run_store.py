"""Run a script of store calls with the Python store and print each result, for the Go parity test.

Usage: run_store.py ROOT < steps.json. MAP_DB names the database. Each step is {"fn", "args", "lang"}; an
argument {"$ref": [step, key...]} takes a value from the result of an earlier step.
"""
import json
import sys

sys.path.insert(0, sys.argv[1])
import i18n  # noqa: E402
import store  # noqa: E402


def resolve(value, results):
    if isinstance(value, dict):
        if set(value) == {"$ref"}:
            step, *path = value["$ref"]
            item = results[step]["ok"]
            for key in path:
                item = item[key]
            return item
        return {k: resolve(v, results) for k, v in value.items()}
    if isinstance(value, list):
        return [resolve(v, results) for v in value]
    return value


CALLS = {
    "projects": lambda a: store.projects(),
    "map_data": lambda a: store.map_data(**a),
    "list_project_diagrams": lambda a: store.list_project_diagrams(**a),
    "ui_snapshot": lambda a: store.ui_snapshot(**a),
    "delete_project": lambda a: store.delete_project(**a),
    "propose": lambda a: store.propose(**a),
    "decide": lambda a: store.decide(**a),
    "proposal": lambda a: store.proposal(**a),
    "proposals": lambda a: store.proposals(**a),
    "get_element_context": lambda a: store.get_element_context(**a),
    "project_rules": lambda a: store.project_rules(**a),
    "rules_markdown": lambda a: store.rules_markdown(store.project_rules(**a.pop("rules")), **a),
    "check_change": lambda a: store.check_change(**a),
    "check_markdown": lambda a: store.check_markdown(store.check_change(**a.pop("check")), **a),
    "get_submap": lambda a: store.get_submap(**a),
    "list_work": lambda a: store.list_work(**a),
    "create_task": lambda a: store.create_task(**a),
    "claim_task": lambda a: store.claim_task(**a),
    "update_task": lambda a: store.update_task(**a),
    "comment_task": lambda a: store.comment_task(**a),
    "record_result": lambda a: store.record_result(**a),
    "task_queue": lambda a: store.task_queue(store.map_data(a["project_id"])["tasks"]),
    "pull_ref": lambda a: list(store.pull_ref(a["value"]) or []) or None,
    "task_pulls": lambda a: store._task_pulls(a["values"]),
    "task_labels": lambda a: store._task_labels(a["values"]),
    "task_checklist": lambda a: [dict(i, id="ID") for i in store._task_checklist(a["items"])],
    "code": lambda a: store._code(a["value"]),
}


def kind(error):
    if isinstance(error, store.NotFound):
        return "not_found"
    if isinstance(error, store.Conflict):
        return "conflict"
    if isinstance(error, PermissionError):
        return "forbidden"
    if isinstance(error, ValueError):
        return "invalid"
    return type(error).__name__


results = []
for step in json.load(sys.stdin):
    i18n.use(step.get("lang", "en"))
    try:
        results.append({"ok": CALLS[step["fn"]](resolve(step.get("args", {}), results))})
    except Exception as error:  # noqa: BLE001 - every failure is part of the compared output
        results.append({"error": kind(error), "message": str(error)})
print(json.dumps(results, ensure_ascii=False))
