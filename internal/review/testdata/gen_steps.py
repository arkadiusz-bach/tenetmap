"""Write steps.json for the parity test of the agent reviews: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


step("team.set_owner", name="Anna")
for name in ("Codex", "Claude"):
    step("team.add_member", kind="agent", name=name)
step("agent_review.queue", project_id=P, actor="Reviewer")
step("agent_review.queue", project_id=None, actor="Reviewer")
step("agent_review.queue", project_id=None, actor="Reviewer", scope=P)
step("agent_review.queue", project_id=None, actor="Reviewer", scope="other")
step("agent_review.queue", project_id=P, actor="Reviewer", stage="nope")
step("agent_review.queue", project_id=P, actor="Reviewer", stage="nope", lang="pl")
step("team.add_task", project_id=P, actor="Codex", label="By Codex", anchors=["cart"], owner="Claude")
step("team.add_task", project_id=P, actor="Anna", label="Owned by Reviewer", anchors=["cart"], owner="Reviewer")
step("store.claim_task", project_id=P, task_id="t-retry", actor="Claude")
step("store.record_result", project_id=P, task_id="t-retry", actor="Claude", result="Done", request_id="r1",
     code={"commits": ["abc1234 Fix"], "summary": "Retries"})
step("agent_review.queue", project_id=P, actor="Reviewer")
step("agent_review.queue", project_id=P, actor="Codex")
step("agent_review.queue", project_id=P, actor="Claude")
step("agent_review.queue", project_id=P, actor="Reviewer", stage="result")
step("agent_review.queue", project_id=P, actor="Reviewer", stage="plan")
step("agent_review.brief", project_id=P, task_id="t-retry", actor="Reviewer")
step("agent_review.brief", project_id=P, task_id="t-auth", actor="Reviewer")
step("agent_review.brief", project_id=P, task_id="t-auth", actor="Reviewer", stage="result")
step("agent_review.brief", project_id=P, task_id="t-auth", actor="Reviewer", stage="x")
step("agent_review.brief", project_id=P, task_id="nope", actor="Reviewer")
step("agent_review.brief", project_id="missing", task_id="t-auth", actor="Reviewer")
# submit: validation
step("agent_review.submit", project_id=P, task_id="t-retry", actor="", stage="result", verdict="ok", summary="x")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="x", verdict="ok", summary="x")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="meh",
     summary="x", lang="pl")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary=None)
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x", findings="one")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x", findings=["  "])
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x", findings=["y" * 601])
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x", findings=["p"] * 21)
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x", findings=[1])
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Claude", stage="result", verdict="ok",
     summary="x")
step("agent_review.submit", project_id=P, task_id="t-auth", actor="Reviewer", stage="result", verdict="ok",
     summary="x")
step("agent_review.submit", project_id=P, task_id="nope", actor="Reviewer", stage="plan", verdict="ok", summary="x")
# submit: stored
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="concerns",
     summary="  Mostly fine " + "s" * 2100, findings=["  Add a test  ", "Rename x"])
step("agent_review.submit", project_id=P, task_id="t-auth", actor="Reviewer", stage="plan", verdict="blocking",
     summary="Unclear", findings=None)
step("agent_review.queue", project_id=P, actor="Reviewer")
step("agent_review.queue", project_id=None, actor="Reviewer")
step("agent_review.queue", project_id=P, actor="Other")
for i in range(11):
    step("agent_review.submit", project_id=P, task_id="t-auth", actor="R%d" % i, stage="plan", verdict="ok",
         summary="ok %d" % i, findings=[])
step("team.get_task", project_id=P, task_id="t-auth")
step("store.map_data", project_id=P)
step("team.move_task", project_id=P, task_id="t-retry", actor="Anna", status="done")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="plan", verdict="ok", summary="x")
step("agent_review.submit", project_id=P, task_id="t-retry", actor="Reviewer", stage="result", verdict="ok",
     summary="x")
step("agent_review.queue", project_id=P, actor="Reviewer")

print(json.dumps(steps, ensure_ascii=False, indent=1))
