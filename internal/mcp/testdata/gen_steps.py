"""Write steps.json for the parity test of the MCP endpoint: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"
URL = "http://127.0.0.1:8765/"
M = "io.modelcontextprotocol/"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


counter = [0]


def raw(message, headers=None, actor="Claude", scope=None, _ref=None, lang="en"):
    step("mcp_transport.handle_http", _ref, lang=lang, message=message, headers=headers or {}, actor=actor,
         base_url=URL, scope=scope)


def rpc(method, params=None, _ref=None, actor="Claude", scope=None, lang="en"):
    counter[0] += 1
    message = {"jsonrpc": "2.0", "id": counter[0], "method": method}
    if params is not None:
        message["params"] = params
    raw(message, actor=actor, scope=scope, _ref=_ref, lang=lang)


def tool(name, _ref=None, actor="Claude", scope=None, lang="en", **arguments):
    rpc("tools/call", {"name": name, "arguments": arguments}, _ref, actor, scope, lang)


def modern(method, params=None, headers=None, _ref=None):
    counter[0] += 1
    params = dict(params or {})
    params.setdefault("_meta", {M + "protocolVersion": "2026-07-28", M + "clientCapabilities": {}})
    sent = {"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": method}
    if method in ("tools/call", "prompts/get"):
        sent["Mcp-Name"] = params.get("name")
    sent.update(headers or {})
    raw({"jsonrpc": "2.0", "id": counter[0], "method": method, "params": params},
        {k: v for k, v in sent.items() if v is not None})


step("team.set_owner", name="Anna")
for name in ("Claude", "Codex"):
    step("team.add_member", kind="agent", name=name)
step("team.add_member", kind="human", name="Ola")

# JSON-RPC
raw(None)
raw([1])
raw({"jsonrpc": "1.0", "id": 1, "method": "ping"})
raw({"jsonrpc": "2.0", "id": True, "method": "ping"})
raw({"jsonrpc": "2.0", "id": 1.5, "method": "ping"})
raw({"jsonrpc": "2.0", "id": 1, "method": 5})
raw({"jsonrpc": "2.0", "method": "notifications/initialized"})
raw({"jsonrpc": "2.0", "id": "a", "method": "ping", "params": []})
raw({"jsonrpc": "2.0", "id": "a", "method": "ping", "params": None})
rpc("initialize", {})
rpc("initialize", {"protocolVersion": "2025-06-18"})
rpc("initialize", {"protocolVersion": "1999-01-01"})
rpc("ping")
rpc("tools/list")
rpc("prompts/list")
rpc("nope")
rpc("prompts/get", {"name": "nope"})
rpc("prompts/get", {"name": "review_queue"})
rpc("prompts/get", {"name": "review_queue", "arguments": {"project_id": P}})
rpc("prompts/get", {"name": "review_queue", "arguments": {"project_id": ""}})
rpc("prompts/get", {"name": "work_queue"})
rpc("prompts/get", {"name": "work_queue", "arguments": {"project_id": P}})
rpc("prompts/get", {"name": "review_task", "arguments": {"project_id": P}})
rpc("prompts/get", {"name": "review_task", "arguments": {"project_id": P, "task_id": "t-1", "stage": "x"}})
rpc("prompts/get", {"name": "review_task", "arguments": {"project_id": P, "task_id": 7, "stage": "plan"}})
rpc("prompts/get", {"name": "review_task", "arguments": {"project_id": P, "task_id": "t-1", "stage": None}})
rpc("tools/call", {"name": "nope"})
rpc("tools/call", {"name": 5})
rpc("tools/call", {"name": "list_projects", "arguments": None})
rpc("tools/call", {"name": "list_projects"})

# Arguments
tool("get_project_map")
tool("get_project_map", project_id=5)
tool("get_project_map", project_id=P, max_depth=-1)
tool("get_project_map", project_id=P, max_depth=1.0)
tool("get_project_map", project_id=P, max_depth=True)
tool("get_project_map", project_id=P, extra=1)
tool("list_work", project_id=P, status="nope")
tool("propose_task_change", project_id=P, task_id="t-retry", values={"labels": [1, 2], "priority": "nope"})
tool("propose_task_change", project_id=P, task_id="t-retry", values={"anchors": [1]})
tool("propose_map_change", project_id=P, base_revision=1, reason="x", operations=[{"op": "add", "kind": "node"}])
tool("propose_map_change", project_id=P, base_revision=1, reason="x",
     operations=[{"op": "add", "kind": "node", "id": "n", "values": {"relation": "x", "x": 1, "y": 2.5}}])
tool("check_change", project_id=P, description="x", limit=-3)
tool("comment_task", project_id=P, task_id="t-auth", comment="x", minutes=0)

# Every tool
tool("list_projects")
tool("list_projects", scope=P)
tool("list_projects", scope="other")
tool("list_project_diagrams", project_id=P)
tool("list_project_diagrams", project_id=P, scope="other")
tool("list_project_diagrams", project_id="missing")
tool("get_project_map", project_id=P)
for depth in (0, 1, 2, 5):
    tool("get_project_map", project_id=P, max_depth=depth)
tool("get_submap", project_id=P)
tool("get_submap", project_id=P, parent_id="payment")
tool("get_submap", project_id=P, parent_id=None)
tool("get_rules", project_id=P)
tool("get_rules", project_id=P, full=True)
tool("get_rules", project_id=P, query="payment", lang="pl")
tool("get_rules", project_id=P, ids=["nope"])
tool("get_rules", project_id=P, since_revision=0)
tool("check_change", project_id=P, description="Retry a declined card payment three times")
tool("check_change", project_id=P, description="Retry a declined card payment", element_ids=["payment"], limit=2)
tool("get_element_context", project_id=P, element_id="payment")
tool("get_element_context", project_id=P, element_id="nope")
tool("list_work", project_id=P)
tool("list_work", project_id=P, status="review")
tool("list_work", project_id=P, mine=True, actor="Codex")
tool("list_work", project_id=P, owner="Claude", mine=False)
tool("get_task", project_id=P, task_id="t-auth")
tool("get_task", project_id=P, task_id="nope")
tool("create_task", project_id=P, task_id="T-1", label="New work", anchors=["payment"], owner="claude",
     reviewer="ola", priority="high", labels=["x"], checklist=["one", "two"], start="2026-12-01", due="2026-12-24",
     description="What", criteria="How")
tool("create_task", project_id=P, task_id="T-5", label="Later", anchors=["payment"], depends=["t-auth"])
tool("claim_task", project_id=P, task_id="T-5")
tool("create_task", project_id=P, task_id="T-2", label="Bad owner", anchors=["payment"], owner="Nobody")
tool("create_task", project_id=P, task_id="T-3", label="Agent reviewer", anchors=["payment"], reviewer="Codex")
tool("create_task", project_id=P, task_id="T-4", label="No anchors", anchors=[])
tool("claim_task", project_id=P, task_id="T-1")
tool("claim_task", project_id=P, task_id="T-1", actor="Codex")
tool("update_task", project_id=P, task_id="T-1")
tool("update_task", project_id=P, task_id="T-1", status="blocked", note="Waiting")
tool("update_task", project_id=P, task_id="T-1", status="in_progress")
tool("get_task", "task", project_id=P, task_id="T-1")
tool("check_item", project_id=P, task_id="T-1", item_id="i-nope", done=True)
tool("comment_task", "c1", project_id=P, task_id="T-1", comment="Started, @Codex please look", kind="finding",
     minutes=5)
tool("comment_task", project_id=P, task_id="T-1", comment="x", kind="nope")
tool("list_mentions", actor="Codex")
tool("list_mentions", "mentions", project_id=P, actor="Codex", all=True)
tool("list_mentions", actor="Codex", scope=P)
tool("ack_mention", project_id=P, task_id="T-1", comment_id="c-000000000000", state="seen", actor="Codex")
tool("link_pull_request", project_id=P, task_id="T-1", pull_request="anna/shop#3")
tool("link_pull_request", project_id=P, task_id="T-1", pull_request="nope")
tool("get_task", project_id=P, task_id="T-1")
tool("get_inbox", project_id=P, actor="Codex")
tool("get_inbox", project_id=P)
tool("propose_task_change", project_id=P, task_id="T-1", values={"label": "Better"}, reason="Clearer", actor="Codex")
tool("propose_task_change", project_id=P, task_id="T-1", values={"priority": None, "pulls": ["anna/shop#4"]},
     actor="Codex")
tool("list_reviews", actor="Codex")
tool("list_reviews", project_id=P, stage="plan", actor="Codex")
tool("list_reviews", actor="Codex", scope="other")
tool("get_review_brief", project_id=P, task_id="t-copy", actor="Codex")
tool("submit_review", project_id=P, task_id="t-copy", stage="result", verdict="ok", summary="Fine",
     findings=["One"], actor="Codex")
tool("submit_review", project_id=P, task_id="t-copy", stage="result", verdict="nope", summary="Fine", actor="Codex")
tool("record_result", project_id=P, task_id="T-1", result="Done", request_id="r1",
     code={"commits": ["abc1234 Fix"], "pull_request": "https://github.com/anna/shop/pull/3", "summary": "Tests"})
tool("record_result", project_id=P, task_id="T-1", result="Done", request_id="r1", code={"other": 1})
tool("ask_owner", "q", project_id=P, question="Which bank?", request_id="q1", element_id="payment",
     options=["A", "B"], context="Both work")
tool("ask_owner", project_id=P, question="Which?", request_id="q2")
tool("get_question", project_id=P, question_id="q-00000000")
tool("list_questions", project_id=P)
tool("list_questions", project_id=P, mine=True, actor="Codex")
tool("list_questions", project_id=P, status="open", mine=False)
tool("list_questions", project_id=P, status="nope")
step("store.map_data", "m", project_id=P)
tool("propose_map_change", "draft", project_id=P, base_revision=ref("m", "revision"), reason="Rename",
     operations=[{"op": "update", "kind": "node", "id": "payment", "values": {"label": "Card payment"}}])
tool("propose_map_change", project_id="fresh", project_name="Fresh", base_revision=0, reason="New",
     operations=[{"op": "add", "kind": "node", "id": "a", "values": {"label": "A", "type": "process", "x": 0, "y": 0}}])
tool("propose_map_change", project_id=P, base_revision=0, reason="Old", operations=[])
tool("list_change_proposals")
tool("list_change_proposals", project_id=P)
tool("list_change_proposals", scope=P)
tool("list_change_proposals", project_id="fresh", scope=P)
tool("list_project_diagrams", project_id="fresh")

# The 2026-07-28 revision
modern("server/discover")
modern("tools/list")
modern("ping")
modern("prompts/list")
modern("prompts/get", {"name": "work_queue", "arguments": {"project_id": P}})
modern("tools/call", {"name": "list_projects", "arguments": {}})
modern("tools/call", {"name": "list_projects", "arguments": {}}, {"Mcp-Name": "=?base64?bGlzdF9wcm9qZWN0cw==?="})
modern("tools/call", {"name": "list_projects", "arguments": {}}, {"Mcp-Name": "=?base64?bGlzd?="})
modern("tools/call", {"name": "list_projects", "arguments": {}}, {"Mcp-Name": "=?base64?/w==?="})
modern("tools/call", {"name": "list_projects", "arguments": {}}, {"Mcp-Name": "get_task"})
modern("tools/call", {"name": "list_projects"}, {"Mcp-Name": None})
modern("tools/call", {"name": "nope"})
modern("tools/call", {"name": "get_task", "arguments": {}})
modern("nope")
modern("ping", headers={"Mcp-Method": "tools/list"})
modern("ping", headers={"MCP-Protocol-Version": None})
modern("ping", headers={"mcp-method": None})
modern("ping", {"_meta": {M + "protocolVersion": "2025-06-18", M + "clientCapabilities": {}}})
modern("ping", {"_meta": {M + "protocolVersion": "2026-07-28"}})
modern("ping", {"_meta": {}})
modern("ping", {"_meta": []})
raw({"jsonrpc": "2.0", "id": 9, "method": "ping"}, {"MCP-Protocol-Version": "2030-01-01"})
raw({"jsonrpc": "2.0", "id": True, "method": "ping"}, {"MCP-Protocol-Version": "2030-01-01"})
raw([], {"MCP-Protocol-Version": "2030-01-01"})
raw([], {"MCP-Protocol-Version": "2026-07-28"})
raw({"jsonrpc": "2.0", "id": 9, "method": "ping"}, {"MCP-Protocol-Version": "2026-07-28"})
raw({"jsonrpc": "2.0", "method": "ping", "params": {"_meta": {M + "protocolVersion": "2026-07-28"}}})
raw({"jsonrpc": "1.0", "id": 1, "method": "ping", "params": {"_meta": {M + "protocolVersion": "2026-07-28"}}})
raw({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-03-26"}},
    {"MCP-Protocol-Version": "2026-07-28"})
raw({"jsonrpc": "2.0", "id": 1.5, "method": "ping", "params": {"_meta": {M + "protocolVersion": "2026-07-28"}}})

print(json.dumps(steps, ensure_ascii=False, indent=1))
