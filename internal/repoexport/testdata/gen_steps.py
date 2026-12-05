"""Write steps.json for the parity test of the repository export: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


def where(name):
    step("fsctl.path", "path:" + name, name=name)
    return ref("path:" + name)


step("repo_export.files", "plain", project_id=P)
step("repo_export.files", project_id="missing")
step("team.set_owner", name="Anna")
for name in ("Claude", "Codex"):
    step("team.add_member", kind="agent", name=name)
step("team.add_task", project_id=P, actor="Anna", label="Ship | it", anchors=["payment", "e-declined"],
     owner="Claude", priority="high", labels=["ops", "x"], checklist=["One", "Two"], due="2026-12-24",
     description="  First line\n\nSecond\r\nthird  ", criteria="It ships", depends=["t-auth"], start="2026-12-01")
step("team.add_task", project_id=P, actor="Anna", label="Ä task with ünicode/ id", anchors=["payment"])
step("store.claim_task", project_id=P, task_id="t-retry", actor="Claude")
step("team.add_comment", project_id=P, task_id="t-retry", actor="Claude", comment="Did a thing\n\n- one\n- two",
     kind="decision", minutes=15)
step("team.add_comment", "c", project_id=P, task_id="t-retry", actor="Anna", comment="@Claude why?")
step("team.add_comment", project_id=P, task_id="t-retry", actor="Claude", comment="Because", reply_to=ref("c", "id"))
step("team.delete_comment", project_id=P, task_id="t-retry", comment_id=ref("c", "id"), actor="Anna")
step("store.record_result", project_id=P, task_id="t-retry", actor="Claude", result="Retries work", request_id="r1",
     code={"commits": ["abc1234 Retry | twice"], "pull_request": "anna/shop#3", "summary": "Tests pass\n\nAll of them"})
step("team.review_task", project_id=P, task_id="t-retry", actor="Anna", decision="request_changes",
     feedback="Add a test")
step("team.move_task", project_id=P, task_id="t-ship", actor="Anna", status="todo")
step("team.delete_task", project_id=P, task_id="t-cart", actor="Anna")
step("team.ask_owner", project_id=P, actor="Codex", question="Which bank?", request_id="q1", element_id="payment")
step("store.map_data", "m", project_id=P)
step("store.propose", "draft", project_id=P, base_revision=ref("m", "revision"), author="Codex", reason="Rename | it",
     operations=[{"op": "update", "kind": "node", "id": "payment", "values": {"label": "Card payment", "x": 5}},
                 {"op": "add", "kind": "node", "id": "rule-new",
                  "values": {"label": "New rule", "type": "assumption", "x": 0, "y": 0, "status": "proposed",
                             "rationale": "Because", "decided": "2026-12-01", "assumptions": ["A | b", "c"]}},
                 {"op": "update", "kind": "node", "id": "order", "values": {"x": 99}}])
step("store.decide", id=ref("draft", "id"), version=ref("draft", "version"), action="approve",
     reviewer="Anna", feedback="Good")
step("store.map_data", "m2", project_id=P)
step("store.propose", "draft2", project_id=P, base_revision=ref("m2", "revision"), author="Codex", reason="",
     operations=[{"op": "remove", "kind": "node", "id": "rule-new"}])
step("store.decide", id=ref("draft2", "id"), version=ref("draft2", "version"), action="reject",
     reviewer="Anna", feedback="No")
step("repo_export.files", "busy", project_id=P)
step("repo_export.document", project_id=P)

# Writing
step("repo_export.write", directory=where("out"), contents=ref("busy"))
step("fsctl.listing", name="out")
step("repo_export.write", directory=where("out"), contents=ref("busy"))
step("repo_export.write", directory=where("out"), contents=ref("plain"))
step("fsctl.listing", name="out")
step("fsctl.put", name="mine/notes.txt", text="mine")
step("repo_export.write", directory=where("mine"), contents=ref("plain"))
step("fsctl.put", name="empty/.keep", text="")
step("repo_export.write", directory=where("empty"), contents=ref("plain"))
step("fsctl.zip_listing", contents=ref("busy"))
step("fsctl.zip_listing", contents=ref("plain"), prefix="x/y")

# The project's repository on this machine
step("repo_export.save_to_repository", project_id=P, own_checkout=where("nothing"))
step("repo_export.save_to_repository", project_id="bad id", own_checkout=where("nothing"))
step("project_settings.save", project_id=P, data={"repos": [{"repo": "anna/other"}, {"repo": "Anna/Shop"}]})
step("fsctl.put", name="repos/shop/.git/config",
     text='[core]\n\tbare = false\n[remote "origin"]\n\turl = git@github.com:anna/shop.git\n')
step("fsctl.put", name="repos/fork/.git/config", text='[remote "origin"]\n  url = https://github.com/anna/fork/\n')
step("fsctl.put", name="repos/plain/readme.md", text="x")
step("repo_export.save_to_repository", project_id=P, own_checkout=where("nothing"))
step("fsctl.listing", name="repos/shop/docs/export")
step("repo_export.save_to_repository", project_id=P, own_checkout=where("nothing"))
step("repo_export.save_to_repository", project_id=P, own_checkout=where("nothing"), lang="pl")

print(json.dumps(steps, ensure_ascii=False, indent=1))
