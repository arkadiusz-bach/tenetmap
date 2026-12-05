"""Write steps.json, the script of store calls the parity test runs: python3 gen_steps.py > steps.json.

Steps get names; ref(name, *path) points at a value in the result of a named step.
"""
import json

steps, names = [], {}
P = "orders"


def step(fn, name=None, lang="en", **args):
    if name:
        names[name] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


def node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"label": label, **values}}


def update(key, kind="node", **values):
    return {"op": "update", "kind": kind, "id": key, "values": values}


step("projects")
step("map_data", "map", project_id=P)
step("list_project_diagrams", project_id=P)
step("project_rules", project_id=P)
rules_ops = [
    node("rules", "Założenia", type="group", x=900, y=0),
    node("ad", "Decyzje", type="diagram", diagram_kind="assumptions", x=1200, y=0),
    node("a-dec", "Decyzja w diagramie", type="assumption", parent="ad", x=0, y=0, description="Krótko."),
    node("a-pay", "Płatność kartą wymaga autoryzacji", type="assumption", parent="rules", x=0, y=0,
         description="Każda płatność kartą przechodzi autoryzację w banku. Odmowa kończy zamówienie!\nZgoda zapisuje "
                     "wynik.  Bank odpowiada szybko?  Tak.",
         assumptions=["Bank odpowiada w 30 sekund", "Autoryzacja jest jednorazowa"], rationale="Ryzyko oszustw",
         decided="2026-11-30"),
    node("a-ship", "Shipping only after payment", type="assumption", parent="rules", x=260, y=0,
         description="Fulfillment starts after the payment is accepted.", status="proposed"),
    node("g-sec", "Bezpieczeństwo", type="group", parent="rules", x=0, y=200),
    node("a-sec", "Tokens are hashed", type="assumption", parent="g-sec", x=0, y=0,
         description="Agent tokens are stored as SHA-256 digests. " + "Long text about hashing and storage. " * 12),
    node("a-old", "Karta bez autoryzacji", type="assumption", parent="rules", x=520, y=0, status="superseded",
         superseded_by="a-pay"),
    node("a-free", "Free-standing rule", type="assumption", x=900, y=400, description="Outside any collection."),
    {"op": "add", "kind": "edge", "id": "e-rule", "values": {"source": "rules", "target": "a-free",
                                                             "relation": "assumption"}},
    update("cart", assumptions=["Koszyk ma co najmniej jedną pozycję", "Ceny z cennika"]),
    update("e-declined", kind="edge", assumptions=["Klient widzi powód odmowy"]),
]
step("propose", "p1", project_id=P, base_revision=ref("map", "revision"), operations=rules_ops, author="Claude",
     reason="Add rules")
step("decide", id=ref("p1", "id"), version=1, action="approve", reviewer="Anna", confirm_rules=False)
step("decide", id=ref("p1", "id"), version=1, action="approve", reviewer="Anna", confirm_rules=False, lang="pl")
step("decide", "d1", id=ref("p1", "id"), version=1, action="approve", reviewer="Anna", feedback="ok")
step("decide", id=ref("p1", "id"), version=1, action="approve", reviewer="Anna")
step("project_rules", project_id=P)
step("project_rules", project_id=P, full=True)
step("project_rules", project_id=P, ids=["g-sec"])
step("project_rules", project_id=P, ids=["a-ship", "a-old"])
step("project_rules", project_id=P, ids=["missing"])
step("project_rules", project_id=P, ids=["cart"], lang="pl")
step("project_rules", project_id=P, query="AUTORYZ")
step("project_rules", project_id=P, query="  ")
step("project_rules", project_id=P, since_revision=1)
step("project_rules", project_id=P, since_revision=-1)
step("project_rules", project_id=P, since_revision=2)
for lang in ("en", "pl"):
    step("rules_markdown", rules={"project_id": P}, lang=lang)
    step("rules_markdown", rules={"project_id": P, "full": True}, base_url="http://x:1/", lang=lang)
    step("rules_markdown", rules={"project_id": P, "since_revision": 1}, lang=lang)
    step("rules_markdown", rules={"project_id": P}, limit=900, lang=lang)
    step("rules_markdown", rules={"project_id": P, "full": True}, limit=700, lang=lang)
    step("rules_markdown", rules={"project_id": P, "full": True}, limit=200, lang=lang)
for text in ("Zmień autoryzację płatności kartą w banku", "Change how tokens are hashed and stored",
             "Popraw a-sec i a-ship oraz a-pay", "Bank odpowiada 30 sekund", "nic"):
    step("check_change", project_id=P, description=text)
step("check_change", project_id=P, description="Koszyk", element_ids=["cart", "e-declined"])
step("check_change", project_id=P, description="x", element_ids=["g-sec"])
step("check_change", project_id=P, description="x", element_ids=["nope"])
step("check_change", project_id=P, description="x", limit=0)
step("check_change", project_id=P, description="x", limit=31)
step("check_change", project_id=P, description="x", min_score=-1)
step("check_change", project_id=P, description="x", min_terms=0)
step("check_change", project_id=P, description="autoryzacja bank", min_score=2.5, min_terms=2)
step("check_change", project_id=P, description="")
for lang in ("en", "pl"):
    step("check_markdown", check={"project_id": P, "description": "autoryzacja kartą", "element_ids": ["cart"]},
         lang=lang)
    step("check_markdown", check={"project_id": P, "description": "nic"}, lang=lang)
    step("check_markdown", check={"project_id": P, "description": "autoryzacja tokens"}, limit=300, lang=lang)
for key in ("payment", "e-auth", "authorize-check", "a-pay", "missing", 5):
    step("get_element_context", project_id=P, element_id=key)
step("get_submap", project_id=P)
step("get_submap", project_id=P, parent_id="authorize")
step("get_submap", project_id=P, parent_id="rules")
step("get_submap", project_id=P, parent_id="missing")
step("get_submap", project_id="missing")

task = dict(project_id=P, task_id="t-new", label="Retry the bank", author="Claude", depends=["t-cart"],
            anchors=["payment", "a-pay"], description="  Goal  ", criteria=" ", priority="high",
            labels=["UI", "ui", " Back   end "], checklist=["a", {"text": " b  c ", "done": True, "id": "x1"}],
            start="2026-12-01")
step("create_task", **{**task, "due": "2026-13-01"})
step("create_task", **{**task, "priority": "now"})
step("create_task", **{**task, "labels": ["x"] * 13})
step("create_task", **{**task, "checklist": [{"text": "a", "extra": 1}]})
step("create_task", **{**task, "checklist": [{"text": "a", "id": "d"}, {"text": "b", "id": "d"}]})
step("create_task", "t-new", **task)
step("create_task", **task)
step("create_task", **{**task, "label": "Other"})
step("create_task", **{**task, "task_id": "t-x", "anchors": []})
step("create_task", **{**task, "task_id": "t-x", "anchors": ["nope", "nada"]})
step("create_task", **{**task, "task_id": "t-x", "depends": ["t-none"]})
step("create_task", **{**task, "task_id": "t-x", "depends": ["t-x"]})
step("create_task", **{**task, "task_id": "cart"})
step("create_task", **{**task, "task_id": "bad id"})
step("create_task", project_id=P, task_id="t-min", label="Minimal", author="Codex", anchors=["e-auth"], owner=" Ola ")
step("claim_task", project_id=P, task_id="t-new", actor="Claude")
step("claim_task", project_id=P, task_id="t-new", actor="Claude")
step("claim_task", project_id=P, task_id="t-new", actor="Other")
step("claim_task", project_id=P, task_id="t-ship", actor="Marek")
step("claim_task", project_id=P, task_id="t-min", actor="Ola")
step("claim_task", project_id=P, task_id="t-gone", actor="Ola")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="blocked", note="waiting")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="blocked", note="waiting")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="review")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="done")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="nope")
step("update_task", project_id=P, task_id="t-new", actor="Claude")
step("update_task", project_id=P, task_id="t-new", actor="Other", status="in_progress")
step("update_task", project_id=P, task_id="t-new", actor="Claude", status="in_progress")
step("update_task", project_id=P, task_id="t-min", actor="Ola", status="todo", note="hand back")
step("comment_task", project_id=P, task_id="t-new", actor="Codex", comment="  Found it  ", kind="finding",
     minutes=15, mentions=["Anna"])
step("map_data", "after-comment", project_id=P)
step("comment_task", project_id=P, task_id="t-new", actor="Anna", comment="Reply",
     reply_to=ref("after-comment", "history", -1, "comment_id"))
step("map_data", "after-reply", project_id=P)
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="Reply 2",
     reply_to=ref("after-reply", "history", -1, "comment_id"))
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="x", reply_to="c-000000000000")
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="x", kind="rant")
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="x", minutes=0, lang="pl")
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="x", minutes=2000)
step("comment_task", project_id=P, task_id="t-new", actor="Claude", comment="x", minutes=1.5)
step("map_data", "before-rule", project_id=P)
step("propose", "p2", project_id=P, base_revision=ref("before-rule", "revision"),
     operations=[update("a-pay", description="Nowy opis autoryzacji."), update("payment", assumptions=["Nowe"])],
     author="Anna", reason="Rewrite")
step("decide", "d2", id=ref("p2", "id"), version=1, action="approve", reviewer="Anna")
step("map_data", project_id=P)
step("ui_snapshot", "snap", project_id=P)
step("ui_snapshot", project_id=P, since="0")
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r1")
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r1",
     rules_revision=99)
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r1",
     rules_revision=ref("d2", "review", "revision"),
     code={"commits": [" abc123 Fix "], "pull_request": "https://github.com/o/r/pull/1", "summary": "  s  "})
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r1")
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Other", request_id="r1")
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r2", code={"x": 1})
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r2",
     code={"commits": ["ok", " "]})
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Done", request_id="r2",
     code={"pull_request": "ftp://x"})
step("record_result", project_id=P, task_id="t-new", actor="Claude", result="Again", request_id="r2",
     code={"summary": ""})
step("record_result", project_id=P, task_id="t-auth", actor="Codex", result="Done", request_id="r3")
step("list_work", project_id=P)
step("list_work", project_id=P, status="todo")
step("list_work", project_id=P, owner="Claude")
step("list_work", project_id=P, status="later")
step("task_queue", project_id=P)
step("ui_snapshot", "snap2", project_id=P)
step("ui_snapshot", project_id=P, since=ref("snap2", "generation"))

step("map_data", "m3", project_id=P)
step("propose", "p3", project_id=P, base_revision=ref("m3", "revision"),
     operations=[update("declined", x=33, y=44)], author="Codex", reason="Move")
step("decide", id=ref("p3", "id"), version=1, action="request_changes", reviewer="Anna", feedback="more")
step("decide", id=ref("p3", "id"), version=1, action="approve", reviewer="Anna")
step("propose", project_id=P, base_revision=ref("m3", "revision"), operations=[update("declined", x=35)],
     author="Other", reason="Move", proposal_id=ref("p3", "id"), expected_version=1)
step("propose", project_id=P, base_revision=ref("m3", "revision"), operations=[update("declined", x=35)],
     author="Codex", reason="Move", proposal_id=ref("p3", "id"), expected_version=2)
step("propose", "p3b", project_id=P, base_revision=ref("m3", "revision"),
     operations=[update("declined", x=35, y=44)], author="Codex", reason="Move 2", proposal_id=ref("p3", "id"),
     expected_version=1)
step("propose", "p4", project_id=P, base_revision=ref("m3", "revision"),
     operations=[update("cart", x=1, y=2), update("authorize-check", parent=None)], author="Anna", reason="Move cart")
step("decide", id=ref("p3", "id"), version=2, action="approve", reviewer="Anna")
step("decide", id=ref("p4", "id"), version=1, action="approve", reviewer="Anna")
step("decide", id=ref("p4", "id"), version=1, action="rebase", reviewer="Anna")
step("proposal", id=ref("p4", "id"), include_diagram=True)
step("decide", id=ref("p4", "id"), version=2, action="approve", reviewer="Anna")
step("proposal", id=ref("p3", "id"), version=1, include_diagram=True)
step("proposal", id=ref("p3", "id"), include_diagram=True)
step("proposal", id=ref("p4", "id"), version=1, include_diagram=True)
step("proposal", id=ref("p4", "id"), version=9)
step("proposal", id="0" * 32)
step("decide", id=ref("p4", "id"), version=2, action="reject", reviewer="Anna")
step("decide", id=ref("p4", "id"), version="2", action="reject", reviewer="Anna")
step("map_data", "m5", project_id=P)
step("propose", "p5", project_id=P, base_revision=ref("m5", "revision"), operations=[update("done", label="Koniec")],
     author="Local reviewer", reason="Rename", ui=True)
step("propose", project_id=P, base_revision=ref("m5", "revision"), operations=[update("done", label="Koniec!")],
     author="Arek", reason="Rename", ui=True, proposal_id=ref("p5", "id"), expected_version=1)
step("decide", id=ref("p5", "id"), version=2, action="whatever", reviewer="Anna")
step("decide", id=ref("p5", "id"), version=2, action="reject", reviewer="Anna", feedback="no")
step("decide", id=ref("p5", "id"), version=2, action="reject", reviewer="Anna")
step("propose", project_id=P, base_revision=0, operations=[update("done", label="x")], author="A", reason="r")
bad = [
    [{"op": "remove", "kind": "node", "id": "fulfill"}],
    [{"op": "jump", "kind": "node", "id": "x"}],
    [{"op": "add", "kind": "task", "id": "t-z", "values": {}}],
    [update("cart", parent="cart")],
    [update("cart", parent="nope")],
    [update("cart", status="proposed")],
    [update("a-free", status="superseded", superseded_by="cart")],
    [update("a-free", superseded_by="a-pay")],
    [update("a-free", decided="2026-02-30")],
    [update("cart", tags=["A", "a", " b "], actors=["x" * 49])],
    [update("cart", tags=["A", "a", " b "])],
    [update("cart", label="Cart check")],
    [update("cart", color="red")],
    [node("seq", "Seq", type="diagram", diagram_kind="sequence", x=0, y=0,
          sequence={"participants": ["A", "B"], "messages": [{"from": "A", "to": "B", "label": "hi"}]}),
     node("seq-child", "Child", type="action", parent="seq", x=0, y=0)],
    [node("seq", "Seq", type="diagram", diagram_kind="sequence", x=0, y=0,
          sequence={"participants": ["A", "A"], "messages": []})],
    [node("seq", "Seq", type="diagram", diagram_kind="flow", x=0, y=0, sequence=None),
     node("in", "In", type="note", parent="ad", x=0, y=0)],
    [node("n1", "N", type="action", x="1", y=0)],
    [node("n1", "N", type="robot", x=1, y=0)],
    [node("cart", "Dup", type="action", x=1, y=0)],
    [update("t-retry", kind="task", anchors=[])],
    [update("t-retry", kind="task", anchors=["cart"])],
    [{"op": "remove", "kind": "edge", "id": "e-cart", "values": {"label": "x"}}],
    [{"op": "remove", "kind": "node", "id": "authorize"}],
    [],
    "x",
]
for ops in bad:
    step("propose", project_id=P, base_revision=ref("m5", "revision"), operations=ops, author="A", reason="r")
step("propose", project_id=P, base_revision=ref("m5", "revision"), operations=bad[0], author="A", reason="r",
     lang="pl")
step("propose", project_id=P, base_revision=ref("m5", "revision"), operations=bad[0], author=" ", reason="r")
step("propose", project_id=P, base_revision=-1, operations=bad[0], author="A", reason="r")
step("propose", "p6", project_id=P, base_revision=ref("m5", "revision"),
     operations=[{"op": "remove", "kind": "node", "id": "authorize"},
                 update("t-auth", kind="task", anchors=["payment"]),
                 update("t-min", kind="task", anchors=["cart"])], author="A", reason="Drop authorize")
step("decide", id=ref("p6", "id"), version=1, action="approve", reviewer="Anna")
step("propose", "pn", project_id="newp", base_revision=0, operations=[node("s", "Start", type="start", x=0, y=0)],
     author="A", reason="New", project_name="New project")
step("propose", project_id="newq", base_revision=0, operations=[node("s", "Start", type="start", x=0, y=0)],
     author="A", reason="New")
step("decide", id=ref("pn", "id"), version=1, action="approve", reviewer="Anna")
step("projects")
step("proposals", project_id=P)
step("proposals")
step("proposals", project_id="bad id")
step("ui_snapshot", project_id="newp")
step("ui_snapshot", project_id="none")
step("delete_project", project_id="newp", expected_revision=1, confirmed_name="Wrong")
step("delete_project", project_id="newp", expected_revision=0, confirmed_name="New project")
step("delete_project", project_id="nope", expected_revision=0, confirmed_name="New project")
step("delete_project", project_id="newp", expected_revision=1, confirmed_name="New project")
step("projects")
for value in ("https://github.com/o/r/pull/12", " o/r#3 ", "https://www.github.com/a-b/c.d/pull/9/files?x=1",
              "o/r#0", "https://github.com/o/r/issues/1", 5):
    step("pull_ref", value=value)
step("task_pulls", values=["o/r#1", "O/R#1", "https://github.com/x/y/pull/2"])
step("task_pulls", values=["nope" * 50])
step("task_labels", values=["  a  b ", "A B", "c"])
step("task_labels", values=["x" * 41])
step("task_checklist", items=["a", {"text": "b", "done": 1}])
step("code", value=None)
step("code", value={"summary": "", "commits": []})
print(json.dumps(steps, ensure_ascii=False, indent=1))
