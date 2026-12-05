"""Write steps.json for the parity test of the inboxes and the project settings: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


step("inbox.waiting", owner="Anna")
step("agent_inbox.inbox", project_id=P, name="Claude")
step("agent_inbox.inbox", project_id=P, name="Codex")
step("team.set_owner", name="Anna")
step("team.add_member", kind="agent", name="Codex")
step("team.add_member", kind="agent", name="Claude")
step("team.add_member", kind="human", name="Marek")
step("store.map_data", "m", project_id=P)
step("store.propose", project_id=P, base_revision=ref("m", "revision"), author="Codex", reason="Rename",
     operations=[{"op": "update", "kind": "node", "id": "done", "values": {"label": "End"}}])
step("store.propose", project_id=P, base_revision=ref("m", "revision"), author="Codex", reason="",
     operations=[{"op": "update", "kind": "node", "id": "done", "values": {"label": "End"}}])
step("team.add_task", project_id=P, actor="Anna", label="For Codex", anchors=["cart"], owner="Codex", priority="high",
     due="2026-12-24")
step("team.add_task", project_id=P, actor="Anna", label="For Codex too", anchors=["cart"], owner="Codex")
step("team.move_task", project_id=P, task_id="t-copy", actor="Anna", status="in_progress",
     feedback="Shorter text,\n please " + "x" * 300)
step("team.propose_task_change", project_id=P, task_id="t-retry", actor="Codex", values={"label": "Retry"})
step("team.ask_owner", project_id=P, actor="Codex", question="Which bank?", request_id="r1", element_id="authorize")
step("team.ask_owner", project_id=P, actor="Codex", question="", request_id="r2", task_id="t-retry")
step("team.add_comment", project_id=P, task_id="t-retry", actor="Anna", comment="@Codex and @Claude look " + "y" * 300)
step("team.edit_task", project_id=P, task_id="t-auth", actor="Anna", values={"reviewer": "Marek"})
step("inbox.waiting", owner="Anna")
step("inbox.waiting", owner="Marek")
for name in ("Codex", "Claude", "Marek"):
    step("agent_inbox.inbox", "in-" + name, project_id=P, name=name)
    step("agent_inbox.markdown", items=ref("in-" + name), name=name)
    step("agent_inbox.markdown", items=ref("in-" + name), name=name, intro="Since the last prompt:")
for i in range(9):
    step("team.add_task", project_id=P, actor="Anna", label=f"Bulk {i}", anchors=["cart"], owner="Codex")
step("agent_inbox.inbox", "bulk", project_id=P, name="Codex")
step("agent_inbox.markdown", items=ref("bulk"), name="Codex")
step("agent_inbox.markdown", items=[], name="Codex")
step("inbox.waiting", owner="Nobody")

step("project_settings.view", project_id=P)
step("project_settings.view", project_id="missing")
step("project_settings.view", project_id="bad id")
step("project_settings.repos", project_id="missing")
step("project_settings.save", project_id=P, data={"repos": [
    {"repo": "https://github.com/arkadiusz-bach/tenetmap.git/", "purpose": "  The   app ", "branch": "main"},
    {"repo": "www.github.com/o/infra", "purpose": None},
    {"repo": "o/r.git"},
    {"repo": "O/R2", "branch": "release/1.x"}]})
step("project_settings.repos", project_id=P)
step("project_settings.save", project_id=P, data={"repos": [{"repo": "o/r"}, {"repo": "O/R"}]})
step("project_settings.save", project_id=P, data={"repos": [{"repo": "nope"}]}, lang="pl")
step("project_settings.save", project_id=P, data={"repos": ["o/r"]})
step("project_settings.save", project_id=P, data={"repos": [{"repo": "o/r", "purpose": "p" * 201}]})
for b in ("a..b", "x/", "x.", "-x", "ok_1/2"):
    step("project_settings.save", project_id=P, data={"repos": [{"repo": "o/r", "branch": b}]})
step("project_settings.save", project_id=P, data={"repos": "x"})
step("project_settings.save", project_id=P, data={"repos": [{"repo": f"o/r{i}"} for i in range(21)]})
step("project_settings.save", project_id="missing", data={"repos": []})
step("project_settings.view", project_id=P)
step("project_settings.forget", project_id=P)
step("project_settings.view", project_id=P)
for value in ("https://github.com/a/b", "http://www.github.com/a/b.git//", " a/b ", None, 5, "github.com/a/b/tree/x"):
    step("project_settings.repo_name", value=value)
print(json.dumps(steps, ensure_ascii=False, indent=1))
