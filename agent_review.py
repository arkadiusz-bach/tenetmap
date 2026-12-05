"""Reviews of tasks by an agent, besides the person who accepts the result.

The app does not run a reviewer itself. Each person starts their own reviewer in the agent they use (Claude Code,
Claude Desktop, Codex) and the map serves what it needs over MCP:

- the queue (list_reviews): tasks whose plan or result no agent has reviewed yet,
- the instructions, as MCP prompts (review_task, review_queue; Claude Code shows them as slash commands) and in
  the answer of get_review_brief for agents without prompts,
- submit_review, which keeps the verdict on the task and in its history (event task_agent_review).

Two stages: plan (a task in To do: is it clear, testable and true to the map's assumptions?) and result (a task in
To review: does the result meet the criterion and the assumptions, with tests and a description of the code
changes?). A review advises; only a person accepts a result and closes a task.
"""

from i18n import _
import store

STAGES = ("plan", "result")
VERDICTS = ("ok", "concerns", "blocking")
MAX_FINDINGS, MAX_FINDING = 20, 600
MAX_REVIEWS = 10  # kept on a task; the history keeps them all

COMMON = """You review a task of a project whose map is the source of truth for its assumptions (Tenetmap). You
advise; a person decides. Do not change the task, do not claim it and do not change the map. Read before you judge:
get_task (description, criteria, anchors, history, result, code), get_rules for the project, get_element_context for
each anchor, and check_change with the task's description to find the assumptions it may touch. Write your verdict
in the language the task is written in. Be concrete and short: name the assumption ids, files, tests or sentences
your findings are about, and say what to change. Findings are a list of separate points, most important first.
Verdict: ok (nothing important to fix), concerns (worth fixing, does not stop the work) or blocking (it would be wrong
to go on, e.g. it breaks a binding assumption, or the result does not do what the criterion asks).
Submit with submit_review(project_id, task_id, stage, verdict, summary, findings)."""

PLAN = """Stage: plan, before anyone works on the task. Check:
1. The description says what to do and why, clearly enough for an agent that knows only the map and the repository.
2. The acceptance criterion can be checked: a person can tell from a result whether it is met. Missing: concerns.
3. The anchors are the map elements the work belongs to; none is missing or wrong.
4. Nothing in the task contradicts a binding assumption (status active) of the map; quote the assumption.
5. It does not duplicate another task (list_work) and names the tasks it waits for in depends.
6. It is small enough to finish and review in one piece; if not, propose how to split it."""

RESULT = """Stage: result, before the person accepts it. The task is in To review. Check:
1. The result does what the description and the acceptance criterion ask; go through the criterion point by point.
2. It keeps the binding assumptions of the map, including ones changed since the work started (rules_drift).
3. Code: the task's code field lists the commits, the pull request and a summary of the changes. If you can read the
   repository, read the diff of those commits and run the tests that cover it; say which tests you ran and how they
   ended. If you cannot, say so and judge from what the assignee reported. A result without any description of what
   changed in the code, for a task that needed code, is concerns.
4. The checklist of the task is ticked, and open questions or mentions on it are answered.
5. What a person must still check by hand before accepting (UI, data, a deployment)."""

QUEUE = """Work through the review queue: call list_reviews (optionally with project_id), take the items one by one
in the order given and review each as its stage says (get_review_brief gives the instructions of one item). When the
queue is empty, say so and stop."""


def instructions(stage):
    return COMMON + "\n\n" + (PLAN if stage == "plan" else RESULT)


def _reviewed(task, stage):
    """Whether the task's current plan or result already has an agent's review."""
    for review in reversed(task.get("agent_reviews") or []):
        if review["stage"] != stage:
            continue
        if stage == "result":
            return review.get("request_id") == task.get("result_request_id")
        return review["time"] >= (task.get("planned_at") or "")
    return False


def _due(task, actor):
    """The stage of a task that waits for this reviewer, or None. Nobody reviews their own task."""
    if task.get("owner") == actor:
        return None
    if task["status"] == "review" and not _reviewed(task, "result"):
        return "result"
    if task["status"] == "todo" and task.get("created_by") != actor and not _reviewed(task, "plan"):
        return "plan"
    return None


def queue(project_id, actor, stage=None, scope=None):
    """Tasks waiting for a review by this agent: results first (a person waits for them), then plans, each in the
    order of the board."""
    if stage is not None and stage not in STAGES:
        raise ValueError(_("A review stage is plan or result."))
    ids = [project_id] if project_id else [item["id"] for item in store.projects() if scope in (None, item["id"])]
    items = []
    for pid in ids:
        data = store.map_data(pid)
        for task in store.task_queue(data["tasks"]):
            due = _due(task, actor)
            if due and stage in (None, due):
                items.append(dict(project_id=pid, task_id=task["id"], label=task["label"], stage=due,
                                  status=task["status"], owner=task.get("owner"), priority=task.get("priority")))
    items.sort(key=lambda item: item["stage"] != "result")
    return {"items": items, "how": QUEUE if items else _("No task waits for a review.")}


def brief(project_id, task_id, actor, stage=None):
    """What a reviewer needs for one task: the instructions of its stage and the task with its history."""
    import team
    data = store.map_data(project_id)
    task = store._task(data, task_id)
    stage = stage or ("result" if task["status"] == "review" else "plan")
    if stage not in STAGES:
        raise ValueError(_("A review stage is plan or result."))
    return {"stage": stage, "instructions": instructions(stage), **team.get_task(project_id, task_id)}


def submit(project_id, task_id, actor, stage, verdict, summary, findings=None):
    store._text(actor, "actor")
    if stage not in STAGES:
        raise ValueError(_("A review stage is plan or result."))
    if verdict not in VERDICTS:
        raise ValueError(_("A verdict is ok, concerns or blocking."))
    summary = store._text(summary, "summary").strip()[:2000]
    findings = findings or []
    if not isinstance(findings, list) or len(findings) > MAX_FINDINGS or not all(
            isinstance(item, str) and item.strip() and len(item) <= MAX_FINDING for item in findings):
        raise ValueError(_("Findings are a list of up to {count} short points.", count=MAX_FINDINGS))
    with store._transaction(True) as db:
        data = store._project(db, project_id)
        task = store._task(data, task_id)
        if task.get("owner") == actor:
            raise PermissionError(_("The assignee does not review their own task."))
        if stage == "result" and task["status"] != "review":
            raise store.Conflict(_("Only a result waiting in To review gets a review of its result."))
        if stage == "plan" and task["status"] == "done":
            raise store.Conflict(_("The task is done."))
        review = dict(stage=stage, reviewer=actor, verdict=verdict, summary=summary,
                      findings=[item.strip() for item in findings], time=store._now())
        if stage == "result":
            review["request_id"] = task.get("result_request_id")
        task["agent_reviews"] = [*(task.get("agent_reviews") or []), review][-MAX_REVIEWS:]
        # Not a change of the task itself, so updated_at stays and the owner's open edits do not clash with it.
        store._history(data, "task_agent_review", actor, task_id=task_id, label=task["label"],
                       **{key: value for key, value in review.items() if key not in ("reviewer", "time")})
        store._save(db, data)
        return review
