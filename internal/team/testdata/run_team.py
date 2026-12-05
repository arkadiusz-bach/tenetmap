"""Run a script of team calls with team.py and print each result, for the Go parity test (see paritytest).

Usage: run_team.py ROOT < steps.json. MAP_DB names the database.
"""
import json
import sys

sys.path.insert(0, sys.argv[1])
import i18n  # noqa: E402
import store  # noqa: E402
import team  # noqa: E402


def resolve(value, results):
    if isinstance(value, dict):
        if set(value) == {"$ref"}:
            step, *path = value["$ref"]
            item = results[step].get("ok")
            for key in path:
                if item is None:
                    return None
                if isinstance(key, int) and not -len(item) <= key < len(item):
                    return None
                item = item[key]
            return item
        return {k: resolve(v, results) for k, v in value.items()}
    if isinstance(value, list):
        return [resolve(v, results) for v in value]
    return value


def pair(result):
    member, token = result
    return {"member": member, "token": token}


CALLS = {
    "add_member": lambda a: pair(team.add_member(**a)),
    "issue_token": lambda a: pair(team.issue_token(**a)),
    "register_builtin": lambda a: team.register_builtin(**a),
    "store.claim_task": lambda a: store.claim_task(**a),
    "store.record_result": lambda a: store.record_result(**a),
    "store.map_data": lambda a: store.map_data(**a),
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
    fn = step["fn"]
    call = CALLS.get(fn) or (lambda a, fn=fn: getattr(team, fn)(**a))
    try:
        results.append({"ok": call(resolve(step.get("args", {}), results))})
    except Exception as error:  # noqa: BLE001 - every failure is part of the compared output
        results.append({"error": kind(error), "message": str(error)})
print(json.dumps(results, ensure_ascii=False))
