"""Steps of the parity test of github_pulls that are not calls of one function of the server."""
import json
import os
import re
import urllib.parse
import urllib.request

import github_pulls
import store


def control(op, **args):
    query = urllib.parse.quote(json.dumps({"op": op, "args": args}))
    url = os.environ["TENETMAP_GITHUB_API"] + "/_control?q=" + query
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(url) as answer:
        return json.loads(answer.read())["ok"]


def summary(project_id):
    return github_pulls.summary(project_id, store.map_data(project_id)["tasks"])


def task_pulls(project_id, task_id):
    return github_pulls.task_pulls(project_id, store._task(store.map_data(project_id), task_id))


def _steady(value):
    """The stored copy without the times this machine's clock wrote."""
    if isinstance(value, dict):
        return {k: _steady(v) for k, v in value.items() if k not in ("next_at", "checked_at", "since", "at")}
    if isinstance(value, list):
        return [_steady(v) for v in value]
    return value


def copy(project_id):
    with github_pulls._db() as db:
        states = github_pulls._states(db, project_id)
        cached = github_pulls._cached(db, project_id)
    return {"states": _steady(states), "pulls": [[key, number, _steady(pull)] for (key, number), pull in cached.items()]}
