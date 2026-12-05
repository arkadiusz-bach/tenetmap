"""Write requests.json, the script of the HTTP parity test: python3 gen_requests.py > requests.json.

Each request is {"method", "path", "headers", "body"} (body: a JSON value, or {"raw": text}). In every string,
{host} is 127.0.0.1:PORT of the server, {token:NAME} the token of a built-in agent and {ref:N:key.key} a value of
the JSON answer to request N, {pad:N} N spaces; a whole JSON string "{ref:N:key}" in a body becomes that value with its type.
"""
import json

requests = []
HOST = "{host}"
LOCAL = {"Origin": "http://{host}"}
JSON = {"Content-Type": "application/json"}
WRITE = {**LOCAL, **JSON}
AGENT = {"Authorization": "Bearer {token:agent}"}
MCP = {**JSON, **AGENT, "Accept": "application/json, text/event-stream"}


def req(method, path, headers=None, body=None, binary=False):
    requests.append({"method": method, "path": path, "headers": headers or {}, "body": body, "binary": binary})
    return len(requests) - 1


def get(path, headers=None, **kw):
    return req("GET", path, headers, **kw)


def post(path, body, headers=WRITE, **kw):
    return req("POST", path, headers, body, **kw)


def ref(n, path):
    return "{ref:%d:%s}" % (n, path)


# --- the local-only rule, methods, assets ----------------------------------------------------------------------------
get("/healthz")
get("/healthz", {"Host": "example.com"})
get("/healthz", {"Host": "localhost:{port}"})
get("/healthz", {"Origin": "http://evil.example"})
get("/healthz", {"Origin": "http://localhost:{port}"})
get("/healthz", {"Origin": "{host}"})
get("/healthz", {"Accept-Language": "pl", "Host": "example.com"})
get("/healthz", {"Cookie": "a=b; tenetmap_lang=pl", "Host": "example.com"})
req("DELETE", "/mcp")
req("DELETE", "/api/state", {"Accept-Language": "pl-PL,pl;q=0.9"})
req("PUT", "/api/state")
req("PATCH", "/x")
get("/")
get("/style.css")
get("/mark.svg")
get("/nothing")
get("/nothing", {"Accept-Language": "pl"})
get("/locales/pl.json")
get("/locales/en.json")
get("/locales/xx.json")
get("/tenetmap.py")
get("/.well-known/oauth-authorization-server")
get("/register")
post("/token", {})

# --- MCP -------------------------------------------------------------------------------------------------------------
get("/mcp")
post("/mcp", {"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, JSON)
post("/mcp", {"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, {**JSON, "Authorization": "Bearer wrong"})
post("/mcp", {"raw": "{not json"}, MCP)
post("/mcp", {"jsonrpc": "2.0", "id": 1}, {**AGENT, "Content-Type": "text/plain"})
post("/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
    "protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}}},
     {**MCP, "MCP-Protocol-Version": "2025-11-25"})
post("/mcp", {"jsonrpc": "2.0", "method": "notifications/initialized"}, {**MCP, "MCP-Protocol-Version": "2025-11-25"})
post("/mcp", {"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {
    "name": "list_work", "arguments": {"project_id": "orders"}}}, {**MCP, "MCP-Protocol-Version": "2025-11-25"})
post("/mcp", {"jsonrpc": "2.0", "id": 3, "method": "tools/list"}, {**MCP, "MCP-Protocol-Version": "1999-01-01"})

# --- reading ---------------------------------------------------------------------------------------------------------
state = get("/api/state")
get("/api/state?project=nothing")
get("/api/state?project=orders&since=" + ref(state, "generation"))
get("/api/state?project=orders&since=", AGENT)
get("/api/rules?project=orders")
get("/api/rules?project=orders&format=md")
get("/api/rules?project=orders&format=md&limit=300")
get("/api/rules?project=orders&ids=,a-card,,nothing&full=1")
get("/api/rules?project=orders&since=0")
get("/api/rules?project=orders&since=abc")
get("/api/rules?project=orders&q=karta+p%C5%82atno%C5%9B%C4%87&format=md")
get("/api/rules?project=nothing")
get("/api/rules")
get("/api/check?project=orders&text=payment+card")
get("/api/check?project=orders&text=payment+card&format=md&chars=200")
get("/api/check?project=orders&text=card&limit=1&min_score=0.1&min_terms=1&ids=cart")
get("/api/check?project=orders&text=card&min_score=abc")
get("/api/check?project=orders&text=card&limit=x%zz")
for route in ("/api/agents", "/api/assistant/conversation?id=c-1", "/api/assistant/history",
              "/api/assistant?id=x", "/api/agents/login", "/api/inbox", "/api/project/settings?project=orders",
              "/api/github?project=orders", "/api/project/export?project=orders",
              "/api/project/export/files?project=orders", "/api/project/export/zip?project=orders"):
    get(route, AGENT)
    get(route, binary="/zip" in route)
get("/api/assistant/conversation?id=bad%20id")
get("/api/assistant/conversation")
get("/api/assistant/history?limit=x")
get("/api/assistant?id=x&after=y")
get("/api/project/settings?project=nothing")
get("/api/project/settings")
get("/api/github?project=nothing")
get("/api/project/export?project=nothing")
get("/api/project/export/files?project=nothing")
get("/api/proposal?id=nothing")
get("/api/proposal")
get("/api/connection", AGENT)
get("/api/connection", {"Authorization": "Bearer wrong"})
get("/api/connection")
get("/api/hook/status?project=orders")
get("/api/hook/status")

# --- writing: the checks before any route ----------------------------------------------------------------------------
post("/api/nothing", {})
post("/api/nothing", {}, LOCAL)
post("/api/nothing", {"raw": ""})
post("/api/nothing", {"raw": "[1, 2]"})
# Broken JSON gets 400 from both, but Go's decoder words the reason differently, so it is left out here.
post("/api/nothing", {"raw": "{pad:3999998}{}"})  # 4 000 000 bytes, the most a request may have
# A larger body is refused without being read, so the client may see a broken pipe instead of the answer.
post("/api/nothing", {}, JSON)
post("/api/nothing", {}, {**WRITE, **AGENT})
post("/api/nothing", {}, {**JSON, "Origin": "http://localhost:{port}"})
post("/api/decision", {})
post("/api/decision", {"id": "nothing", "version": 1, "action": "approve"})

# --- drafts ----------------------------------------------------------------------------------------------------------
draft = post("/api/propose", {"project_id": "orders", "base_revision": 1, "reason": "Nowy krok", "operations": [
    {"op": "add", "kind": "node", "id": "n-check", "values": {"label": "Sprawdź", "type": "action", "x": 30, "y": 600}},
    {"op": "add", "kind": "edge", "id": "e-check", "values": {"source": "cart", "target": "n-check", "label": ""}}]})
get("/api/proposal?id=" + ref(draft, "id"))
post("/api/propose", {"project_id": "orders", "base_revision": 1, "operations": []})
post("/api/decision", {"id": ref(draft, "id"), "version": ref(draft, "version"), "action": "approve"},
     {**WRITE, "Accept-Language": "pl"})
post("/api/decision", {"id": ref(draft, "id"), "version": ref(draft, "version"), "action": "approve",
                       "confirm_rules": True})
get("/api/state?project=orders")

# --- tasks, questions, members ---------------------------------------------------------------------------------------
task = post("/api/task", {"action": "create", "project_id": "orders", "label": "Sprawdzić stany", "anchors": ["n-check"],
                          "description": "Opis", "priority": "high", "nonsense": 1})
tid = ref(task, "id")
post("/api/task", {"action": "create", "project_id": "orders", "label": "", "anchors": []})
post("/api/task", {"action": "comment", "project_id": "orders", "task_id": tid, "comment": "Uwaga @Claude MCP"})
post("/api/task", {"action": "comment", "project_id": "orders", "task_id": tid})
post("/api/task", {"action": "move", "project_id": "orders", "task_id": tid, "status": "in_progress"})
edited = post("/api/task", {"action": "edit", "project_id": "orders", "task_id": tid, "values": {
    "criteria": "Testy", "owner": "Claude MCP", "checklist": [{"text": "Krok"}]}})
post("/api/task", {"action": "edit", "project_id": "orders", "task_id": tid, "values": {"criteria": "Stare"},
                   "expected_updated_at": "2020-01-01T00:00:00.000+00:00"})
post("/api/task", {"action": "move", "project_id": "orders", "task_id": tid, "status": "in_progress"})
post("/api/task", {"action": "move", "project_id": "orders", "task_id": tid, "status": "review"})
post("/api/task", {"action": "board", "project_id": "orders", "wip": 3})
post("/api/task", {"action": "board", "project_id": "orders", "wip": "many"})
post("/api/task", {"action": "check", "project_id": "orders", "task_id": tid, "item_id": ref(edited, "checklist.0.id"),
                   "done": True})
post("/api/task", {"action": "review", "project_id": "orders", "task_id": tid, "decision": "changes",
                   "feedback": "Popraw"})
post("/api/task", {"action": "move", "project_id": "orders", "task_id": tid, "status": "review"})
post("/api/task", {"action": "review", "project_id": "orders", "task_id": tid, "decision": "accept"})
post("/api/task", {"action": "comment", "project_id": "orders", "task_id": "t-copy", "comment": "Pytanie"})
comment = get("/api/state?project=orders")
post("/api/task", {"action": "edit_comment", "project_id": "orders", "task_id": "t-copy",
                   "comment_id": ref(comment, "project.history.-1.comment_id"), "comment": "Pytanie 2"})
post("/api/task", {"action": "delete_comment", "project_id": "orders", "task_id": "t-copy",
                   "comment_id": ref(comment, "project.history.-1.comment_id")})
post("/api/task", {"action": "delete", "project_id": "orders", "task_id": tid})
post("/api/task", {"action": "restore", "project_id": "orders", "task_id": tid})
post("/api/task", {"action": "fly", "project_id": "orders"})
post("/api/task", {"action": "move", "task_id": tid})
post("/api/question", {"action": "answer", "project_id": "orders", "question_id": "q-nothing", "text": "Tak"})
post("/api/question", {"action": "draft_rule", "project_id": "orders", "question_id": "q-nothing"})
post("/api/question", {"action": "guess"})
post("/api/members", {"action": "owner", "name": "Arek"})
added = post("/api/members", {"action": "add", "kind": "agent", "name": "Robot", "project_id": "orders"})
post("/api/members", {"action": "add", "kind": "human", "name": "Ola"})
post("/api/members", {"action": "token", "id": ref(added, "member.id")})
post("/api/members", {"action": "revoke", "id": ref(added, "member.id")})
post("/api/members", {"action": "restore", "id": ref(added, "member.id")})
post("/api/members", {"action": "token", "id": "agent"})
get("/api/connection", AGENT)
post("/api/members", {"action": "fly"})
get("/api/inbox")

# --- settings, GitHub, agents, panel ---------------------------------------------------------------------------------
post("/api/project/settings", {"project_id": "orders", "repos": [{"repo": "acme/shop", "purpose": "Sklep"}]})
post("/api/project/settings", {"project_id": "nothing", "repos": []})
get("/api/project/settings?project=orders")
post("/api/github", {"project_id": "nothing"})
post("/api/github", {"project_id": "orders", "action": "fly"})
post("/api/agents/login", {"provider": "claude"})
post("/api/agents/login", {})
post("/api/agents/logout", {"provider": "openai"})
post("/api/agents/login/cancel", {})
post("/api/assistant", {"provider": "Nobody"})
post("/api/assistant", {"provider": "Local demo", "message": "x"})
post("/api/assistant", {"provider": "Claude", "project_id": "orders", "message": "x"})
post("/api/assistant/cancel", {"id": "nothing"})
post("/api/plan", {"provider": "Nobody"})
plan = post("/api/plan", {"provider": "Local demo", "project_id": "orders", "base_revision": 2, "selected": "cart",
                          "prompt": "Add step Pakowanie"})
post("/api/plan", {"provider": "Local demo", "project_id": "orders", "base_revision": 1, "prompt": "add step X"})
get("/api/proposal?id=" + ref(plan, "id"))

# --- hooks -----------------------------------------------------------------------------------------------------------
hook = {"session_id": "s-1", "hook_event_name": "SessionStart", "cwd": "/repo"}
post("/api/hook/session-start?project=orders&client=claude", hook)
post("/api/hook/session-start?project=orders&client=claude", hook, JSON)
post("/api/hook/session-start?project=orders&client=claude", hook, {**WRITE, "Authorization": "Bearer wrong"})
post("/api/hook/session-start?project=orders&client=claude", hook, {**WRITE, **AGENT})
post("/api/hook/prompt?project=orders&client=codex&relevant=1",
     {"session_id": "s-1", "prompt": "Zmień płatność kartą w koszyku"})
post("/api/hook/stop?project=orders&client=claude", {"session_id": "s-1"}, {**WRITE, **AGENT})
post("/api/hook/stop", {"session_id": "s-1"})
get("/api/hook/status?project=orders")

# --- export, import, delete ------------------------------------------------------------------------------------------
document = get("/api/project/export?project=orders")
post("/api/project/import?as=copy&name=Kopia&dry_run=1", {"raw": "{ref-body:%d}" % document})
post("/api/project/import?as=copy&name=Kopia", {"raw": "{ref-body:%d}" % document})
post("/api/project/import?as=copy", {"raw": "{ref-body:%d}" % document})
post("/api/project/import", {"format": "other"})
post("/api/project/export/repository", {"project_id": "copy"})
post("/api/project/export/repository", {"project_id": "nothing"})
copy = get("/api/state?project=copy")
revision = ref(copy, "project.revision")
post("/api/project/delete", {"project_id": "copy", "expected_revision": revision, "confirmed_name": "Zła"})
post("/api/project/delete", {"project_id": "copy", "expected_revision": revision, "confirmed_name": "Kopia"})
post("/api/project/delete", {"project_id": "copy", "expected_revision": revision, "confirmed_name": "Kopia"})
post("/api/project/delete", {"project_id": "copy"})
get("/api/state?project=copy")
get("/api/inbox")

print(json.dumps(requests, ensure_ascii=False, indent=1))
