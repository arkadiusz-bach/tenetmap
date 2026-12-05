"""Write steps.json, the script of team calls the parity test runs: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


# Members
step("members")
step("owner_name")
step("set_owner", name="Local reviewer")
step("set_owner", name=" ", lang="pl")
step("set_owner", name="Anna")
step("owner_name")
step("add_member", kind="human", name="anna")
step("add_member", kind="robot", name="X")
step("add_member", kind="human", name="Ola", environment="Linux")
step("add_member", kind="agent", name="Claude · Linux · shop", environment="  WSL  ", guardian="Anna",
     project_id=P)
step("add_member", "codex", kind="agent", name="Codex", project_id="")
step("add_member", kind="agent", name="Łukasz Żółć ąę", guardian="x" * 201)
step("add_member", kind="agent", name="Łukasz Żółć ąę", lang="pl")
step("add_member", kind="agent", name="lukasz zolc ae!")
step("add_member", kind="agent", name="owner")
step("add_member", kind="human", name="Marek")
step("add_member", kind="human", name="Ola")
step("add_member", kind="agent", name="Claude")
step("add_member", kind="agent", name="日本")
step("add_member", kind="agent", name="x" * 61)
step("add_member", kind="agent", name="tab\there")
step("add_member", kind="agent", name="Agent", project_id="missing")
step("members")
step("issue_token", member_id="ola")
step("issue_token", member_id="nobody")
step("issue_token", "codex2", member_id="codex")
step("connection", token=ref("codex", "token"))
step("connection", token=ref("codex2", "token"))
step("authenticate", token=ref("codex2", "token"))
step("authenticate", token="nope")
step("connection", token="")
step("revoke_member", member_id="owner")
step("revoke_member", member_id="marek")
step("revoke_member", member_id="marek")
step("restore_member", member_id="marek")
step("restore_member", member_id="codex")
step("register_builtin", key="panel", name="Panel", token="t" * 43, internal=True)
step("register_builtin", key="panel", name="Panel", token="u" * 43, internal=True)
step("register_builtin", key="codex", name="Codex", token="u" * 43)
step("issue_token", member_id="panel")
step("revoke_member", member_id="panel")
step("member_name", name="CLAUDE")
step("member_name", name="claude", kind="human")
step("member_name", name="Panel")
step("member_name", name="Nobody", lang="pl")
step("member_name", name="Nobody", kind="human")
step("members")

# The owner's board
step("set_board", project_id=P, actor="Anna", wip={"in_progress": 3, "review": 0}, wip_per_owner=2)
step("set_board", project_id=P, actor="Anna", wip={"in_progress": 3, "review": None, "todo": 5}, wip_per_owner=1)
step("store.map_data", project_id=P)
step("set_board", project_id=P, actor="Anna", wip={"later": 1})
step("set_board", project_id=P, actor="Anna", wip={"todo": 100})
step("set_board", project_id=P, actor="Anna", wip_per_owner=True)
step("set_board", project_id=P, actor="Anna", wip={"todo": 1.0})
step("add_task", "t1", project_id=P, actor="Anna", label=" Write the copy ", anchors=["declined"],
     description="  Why  ", owner="marek", priority="low", labels=["copy"], due="2026-12-24")
step("add_task", project_id=P, actor="Anna", label="Before", anchors=["cart"], before="t-retry", depends=["t-cart"],
     reviewer="anna", checklist=["one", "two"], pulls=["o/r#1"])
step("add_task", project_id=P, actor="Anna", label="X", anchors=[])
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], before="t-none")
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], reviewer="Claude")
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], owner="Nobody")
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], color="red")
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], depends=["t-none"])
step("add_task", project_id=P, actor="Anna", label="X", anchors=["cart"], start="2026-12-02", due="2026-12-01")
step("edit_task", project_id=P, task_id="T-1", actor="Anna",
     values={"label": "Copy", "description": None, "owner": "", "priority": "", "start": "2026-12-01",
             "depends": ["t-cart"]})
step("edit_task", project_id=P, task_id="T-1", actor="Anna", values={"label": "Copy"})
step("edit_task", project_id=P, task_id="T-1", actor="Anna", values={"label": "Copy 2"}, expected_updated_at="old")
step("edit_task", project_id=P, task_id="t-auth", actor="Anna", values={"owner": None})
step("edit_task", project_id=P, task_id="t-cart", actor="Anna", values={"depends": ["t-ship"]})
step("edit_task", project_id=P, task_id="t-auth", actor="Anna", values={"depends": ["t-ship"]})
step("edit_task", project_id=P, task_id="t-auth", actor="Anna", values={"anchors": ["gone"]})
step("edit_task", project_id=P, task_id="t-auth", actor="Anna", values={"owner": "codex", "labels": ["A", "a"]})
step("move_task", project_id=P, task_id="T-1", actor="Anna", status="in_progress")
step("move_task", project_id=P, task_id="T-1", actor="Anna", status="review")
step("move_task", project_id=P, task_id="T-1", actor="Anna", status="done")
step("move_task", project_id=P, task_id="T-1", actor="Anna", status="nope")
step("move_task", project_id=P, task_id="T-1", actor="Anna", before="t-auth")
step("move_task", project_id=P, task_id="T-1", actor="Anna", before="T-1")
step("move_task", project_id=P, task_id="t-copy", actor="Anna", status="todo")
step("move_task", project_id=P, task_id="t-copy", actor="Anna", status="in_progress")
step("move_task", project_id=P, task_id="t-copy", actor="Anna", status="in_progress", feedback="More tests")
step("store.record_result", project_id=P, task_id="t-copy", actor="Claude", result="Again", request_id="r1")
step("review_task", project_id=P, task_id="t-copy", actor="Anna", decision="accept", expected_updated_at="old")
step("review_task", project_id=P, task_id="t-copy", actor="Anna", decision="maybe")
step("review_task", project_id=P, task_id="t-copy", actor="Anna", decision="accept", feedback=" Fine ")
step("review_task", project_id=P, task_id="t-copy", actor="Anna", decision="accept")
step("move_task", project_id=P, task_id="t-copy", actor="Anna", status="blocked")
step("move_task", project_id=P, task_id="t-cart", actor="Anna", status="in_progress")
step("move_task", project_id=P, task_id="t-retry", actor="Anna", status="in_progress")
step("move_task", project_id=P, task_id="t-ship", actor="Anna", status="in_progress")
step("delete_task", project_id=P, task_id="t-auth", actor="Anna")
step("delete_task", project_id=P, task_id="T-2", actor="Anna", expected_updated_at="x")
step("delete_task", project_id=P, task_id="T-2", actor="Anna")
step("restore_task", project_id=P, task_id="T-9", actor="Anna")
step("restore_task", project_id=P, task_id="T-2", actor="Anna")
step("delete_task", project_id=P, task_id="T-2", actor="Anna")
step("add_task", project_id=P, actor="Anna", label="After delete", anchors=["cart"])

# Proposals of task changes
step("propose_task_change", "tp1", project_id=P, task_id="t-retry", actor="Codex",
     values={"label": "Retry twice", "priority": "urgent", "labels": []}, reason="  Because  ")
step("propose_task_change", project_id=P, task_id="t-retry", actor="Codex", values={})
step("propose_task_change", project_id=P, task_id="t-retry", actor="Codex", values={"owner": "x"})
step("propose_task_change", project_id=P, task_id="t-retry", actor="Codex", values={"label": "Retry the payment"})
step("propose_task_change", project_id=P, task_id="t-cart", actor="Codex", values={"label": "x"})
step("propose_task_change", "tp2", project_id=P, task_id="t-retry", actor="Codex", values={"anchors": ["payment"]})
step("decide_task_change", project_id=P, task_id="t-retry", proposal_id=ref("tp1", "id"), actor="Anna", accept=True,
     note=" ok ")
step("decide_task_change", project_id=P, task_id="t-retry", proposal_id=ref("tp1", "id"), actor="Anna", accept=True)
step("decide_task_change", project_id=P, task_id="t-retry", proposal_id="tp-none", actor="Anna", accept=False)
step("edit_task", project_id=P, task_id="t-retry", actor="Anna", values={"anchors": ["payment", "e-declined", "cart"]})
step("decide_task_change", project_id=P, task_id="t-retry", proposal_id=ref("tp2", "id"), actor="Anna", accept=True)
step("decide_task_change", project_id=P, task_id="t-retry", proposal_id=ref("tp2", "id"), actor="Anna", accept=False)

# Pull requests, comments and mentions
step("store.claim_task", project_id=P, task_id="t-retry", actor="Codex")
step("set_board", project_id=P, actor="Anna", wip_per_owner=None)
step("store.claim_task", project_id=P, task_id="t-retry", actor="Codex")
step("link_pull", project_id=P, task_id="t-retry", actor="Codex", pull_request="https://github.com/o/r/pull/7")
step("link_pull", project_id=P, task_id="t-retry", actor="Codex", pull_request="o/r#7")
step("link_pull", project_id=P, task_id="t-retry", actor="Anna", pull_request="o/r#8")
step("link_pull", project_id=P, task_id="t-retry", actor="Codex", pull_request="nope")
step("add_comment", "c1", project_id=P, task_id="t-retry", actor="Anna",
     comment="@codex please look, cc @Claude and anna@example.com and @Marek_x @MAREK.", kind="comment")
step("get_task", "g1", project_id=P, task_id="t-retry")
step("add_comment", project_id=P, task_id="t-retry", actor="Codex", comment="On it",
     reply_to=ref("g1", "history", -1, "comment_id"))
step("list_mentions", project_id=P, name="Codex")
step("list_mentions", project_id=None, name="Claude")
step("list_mentions", project_id=None, name="Claude", scope="other")
step("list_mentions", project_id=P, name="Codex", open_only=False)
step("open_agent_mentions", project_id=P)
step("ack_mention", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Claude",
     state="done")
step("ack_mention", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Ola")
step("ack_mention", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Claude",
     state="later")
step("open_agent_mentions", project_id=P)
step("edit_comment", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Anna",
     comment="  Now without mentions  ")
step("edit_comment", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Codex",
     comment="x")
step("delete_comment", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Anna")
step("delete_comment", project_id=P, task_id="t-retry", comment_id=ref("g1", "history", -1, "comment_id"), actor="Anna")
step("check_item", project_id=P, task_id="T-1", actor="Anna", item_id="x", done=True)
step("check_item", project_id=P, task_id="t-retry", actor="Codex", item_id="x", done=1)
step("edit_task", "with-list", project_id=P, task_id="t-retry", actor="Anna", values={"checklist": ["a", "b"]})
step("check_item", project_id=P, task_id="t-retry", actor="Codex", item_id=ref("with-list", "checklist", 0, "id"),
     done=True)
step("check_item", project_id=P, task_id="t-retry", actor="Codex", item_id=ref("with-list", "checklist", 0, "id"),
     done=True)
step("check_item", project_id=P, task_id="t-retry", actor="Anna", item_id=ref("with-list", "checklist", 1, "id"),
     done=True)
step("check_item", project_id=P, task_id="t-retry", actor="Anna", item_id=ref("with-list", "checklist", 1, "id"),
     done=True, owner=True)
step("get_task", project_id=P, task_id="t-retry")
step("get_task", project_id=P, task_id="t-gone")

# Questions
step("ask_owner", "q1", project_id=P, actor="Codex", question="  Should a declined card retry?  ", request_id="r1",
     element_id="declined", options=["Yes", "No"], context="Bank says so")
step("ask_owner", project_id=P, actor="Codex", question="Should a declined card retry?", request_id="r1",
     element_id="declined")
step("ask_owner", project_id=P, actor="Codex", question="Other?", request_id="r1", element_id="declined")
step("ask_owner", project_id=P, actor="Codex", question="Q", request_id="r2")
step("ask_owner", project_id=P, actor="Codex", question="Q", request_id="r2", element_id="nope")
step("ask_owner", project_id=P, actor="Codex", question="Q", request_id="r2", task_id="t-nope")
step("ask_owner", project_id=P, actor="Codex", question="Q", request_id="r2", task_id="t-retry",
     options=["a", "A"])
step("ask_owner", project_id=P, actor="Codex", question="Q " * 1001, request_id="r2", task_id="t-retry")
step("ask_owner", "q2", project_id=P, actor="Codex", question="Word " * 40, request_id="r3", task_id="t-retry")
step("list_questions", project_id=P)
step("list_questions", project_id=P, status="open", task_id="t-retry")
step("list_questions", project_id=P, status="closed")
step("get_question", project_id=P, question_id=ref("q1", "id"))
step("get_question", project_id=P, question_id=ref("q2", "id"))
step("get_question", project_id=P, question_id="q-00000000")
step("draft_rule", project_id=P, question_id=ref("q1", "id"), actor="Anna", text="Retry once")
step("answer_question", project_id=P, question_id=ref("q1", "id"), actor="Anna", decision="answer", text=" ")
step("answer_question", project_id=P, question_id=ref("q1", "id"), actor="Anna", decision="maybe")
step("answer_question", project_id=P, question_id=ref("q1", "id"), actor="Anna", decision="answer", text=" Once ")
step("answer_question", project_id=P, question_id=ref("q1", "id"), actor="Anna", decision="dismiss")
step("answer_question", project_id=P, question_id=ref("q2", "id"), actor="Anna", decision="dismiss")
step("draft_rule", project_id=P, question_id=ref("q2", "id"), actor="Anna", text="x")
step("draft_rule", project_id=P, question_id=ref("q1", "id"), actor="Anna", text="Retry once")
step("list_questions", project_id=P, asked_by="Codex", element_id="declined")
step("get_task", project_id=P, task_id="t-retry")
print(json.dumps(steps, ensure_ascii=False, indent=1))
