"""Run a script of calls to the Python modules of the server and print each result, for the Go parity tests.

Usage: run.py ROOT < steps.json. MAP_DB names the database. Each step is {"fn": "module.function", "args", "lang"};
an argument {"$ref": [step, key or index...]} takes a value from the result of an earlier step. A tuple result
becomes a list. The step "sleep" waits {"seconds"}. Errors are printed with the kind the Go server gives them.
"""
import importlib
import json
import sys
import time

sys.path.insert(0, sys.argv[1])
import i18n  # noqa: E402
import store  # noqa: E402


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
    if step["fn"] == "sleep":  # steps that compare times need them to differ
        time.sleep(step["args"]["seconds"])
        results.append({"ok": None})
        continue
    module, function = step["fn"].rsplit(".", 1)
    try:
        value = getattr(importlib.import_module(module), function)(**resolve(step.get("args", {}), results))
        results.append({"ok": list(value) if isinstance(value, tuple) else value})
    except Exception as error:  # noqa: BLE001 - every failure is part of the compared output
        results.append({"error": kind(error), "message": str(error)})
print(json.dumps(results, ensure_ascii=False))
