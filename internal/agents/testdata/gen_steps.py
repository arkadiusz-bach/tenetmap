"""Write steps.json, the script of the agents parity test: python3 gen_steps.py > steps.json."""
import json

steps = []


def step(fn, lang="en", **args):
    steps.append({"fn": fn, "args": args, "lang": lang})
    return len(steps) - 1


def ref(*path):
    return {"$ref": list(path)}


TOKEN = "panel-token-for-the-parity-test-0123456789a"
ESC = "\x1b"

# --- access: nothing installed, then fake programs -------------------------------------------------------------------
step("agentctl.install", names=[])
step("agent_access.status")
step("agentctl.install", names=["claude", "codex"])
step("agentctl.rules", name="claude", rules=[
    {"match": ["--version"], "lines": [[0, "2.1.0 (Claude Code)\nsecond line\n"]]},
    {"match": ["auth", "status"], "lines": [[0, json.dumps(
        {"loggedIn": True, "authMethod": "claude.ai", "subscriptionType": "max", "email": "x@example.com"})]]},
])
step("agentctl.rules", name="codex", rules=[
    {"match": ["--version"], "stderr": "codex-cli 0.50.0\n"},
    {"match": ["login", "status"], "stderr": "Logged in using ChatGPT\n"},
    {"match": ["debug", "models"], "lines": [[0, json.dumps({"models": [
        {"slug": "gpt-5.5-codex", "display_name": "GPT-5.5 Codex", "visibility": "list", "priority": 2},
        {"slug": "gpt-5.5", "display_name": "", "visibility": "list", "priority": 1},
        {"slug": "hidden", "visibility": "hide", "priority": 0},
        {"slug": "bad slug!", "visibility": "list"},
        {"slug": "no-priority", "visibility": "list"},
        "text",
    ]})]]},
])
step("agent_access.status")
step("agent_access.status", lang="pl")
step("agentctl.calls", name="claude")
step("agentctl.calls", name="codex")
# Claude signed in with an API key, Codex with one too, versions and models from the cache.
step("agentctl.rules", name="claude", rules=[
    {"match": ["auth", "status"], "lines": [[0, json.dumps({"loggedIn": True, "authMethod": "api_key"})]]}])
step("agentctl.rules", name="codex", rules=[{"match": ["login", "status"], "lines": [[0, "Logged in using an API key"]]}])
step("agent_access.status")
step("agentctl.rules", name="claude", rules=[{"match": ["auth", "status"], "lines": [[0, "not json"]]}])
step("agentctl.rules", name="codex", rules=[{"match": ["login", "status"], "code": 1}])
step("agent_access.status")
step("agentctl.rules", name="claude", rules=[{"match": ["auth", "status"], "lines": [[0, '{"loggedIn": false}']]}])
step("agentctl.setenv", name="OPENAI_API_KEY", value="sk-secret")
step("agent_access.status")
step("agentctl.setenv", name="CLAUDE_CODE_OAUTH_TOKEN", value="oauth-secret")
step("agent_access.status")
step("agentctl.setenv", name="CLAUDE_CODE_OAUTH_TOKEN", value="")
step("agentctl.setenv", name="OPENAI_API_KEY", value="")
step("agentctl.calls", name="claude")
step("agentctl.calls", name="codex")

# --- the Codex sign-in -----------------------------------------------------------------------------------------------
step("agent_access.login_state")
step("agent_access.start_login", provider="claude")
step("agent_access.start_login", provider="claude", lang="pl")
step("agent_access.logout", provider="claude")
step("agentctl.rules", name="codex", rules=[{"match": ["login", "--device-auth"], "lines": [
    [0, "Welcome to Codex\n"],
    [0, f"Open {ESC}[94mhttps://auth.openai.com/codex/device{ESC}[0m in your browser\n"],
    [0, "First code ABCD-1234 is not taken before the link\n"],
    [0.1, f"Enter this one-time code: {ESC}[1mWXYZ-98765{ESC}[0m\n"],
    [0, "Another code QQQQ-1111 is ignored\n"]], "sleep": 0.5}])
s = step("agent_access.start_login", provider="openai")
step("agent_access.start_login", provider="openai")  # the pending sign-in again
step("agentctl.wait_login")
step("agent_access.login_state", lang="pl")
step("agentctl.rules", name="codex", rules=[{"match": ["login", "--device-auth"], "lines": [
    [0, "https://auth.openai.com/codex/device\n"], [0, "AAAA-BBBB\n"]], "sleep": 0.2, "code": 1}])
step("agent_access.start_login", provider="openai")
step("agentctl.wait_login")
step("agentctl.rules", name="codex", rules=[{"match": ["login", "--device-auth"], "lines": [
    [0, "https://auth.openai.com/codex/device\n"], [0, "CCCC-DDDD\n"]], "sleep": 30}])
step("agent_access.start_login", provider="openai")
step("agent_access.cancel_login", lang="pl")
step("agent_access.cancel_login")
step("agent_access.login_state")
step("agentctl.calls", name="codex")
step("agentctl.rules", name="codex", rules=[{"match": ["logout"], "code": 0},
                                            {"match": ["login", "status"], "code": 1}])
step("agent_access.logout", provider="openai")
step("agentctl.rules", name="codex", rules=[{"match": ["logout"], "code": 3}])
step("agent_access.logout", provider="openai", lang="pl")
step("agentctl.install", names=["claude"])
step("agent_access.logout", provider="openai")
step("agent_access.start_login", provider="openai")
step("agentctl.install", names=["claude", "codex"])

# --- usage -----------------------------------------------------------------------------------------------------------
EVENTS = [
    {"kind": "tool", "tool": "check_change"},
    {"kind": "tool_result", "tool": "check_change", "ok": True},
    {"kind": "tool", "tool": "create_task"},
    {"kind": "tool", "tool": "create_task"},
    {"kind": "tool_result", "tool": "create_task", "ok": True, "task": "t-1", "title": "Limit"},
    {"kind": "tool_result", "tool": "create_task", "ok": 0},
    {"kind": "tool", "tool": "propose_map_change", "input": {"big": "x" * 50}},
    {"kind": "tool_result", "tool": "propose_map_change", "ok": False, "error": "conflict"},
    {"kind": "tool_result", "tool": "propose_map_change", "ok": True, "draft": "p-1", "version": 2},
    {"kind": "text", "text": "Zrobione ✓"},
    {"kind": "done", "ok": True, "text": "Done",
     "usage": {"input_tokens": 60, "cache_creation_input_tokens": 40, "output_tokens": 20,
               "cache_read_input_tokens": 5000, "cost_usd": 0.25}},
]


def run(run_id, provider="Claude", started=1000, state="done", model="opus", **extra):
    return {**dict(id=run_id, project_id="orders", provider=provider, model=model, message="Dodaj zadanie ✓",
                   started_at=started, state=state), **extra}


NOW = 10 * 86400
step("agentctl.old_table")
step("agent_usage.history", now=NOW)
step("agent_usage.record", run=run("r1", started=NOW - 3600, conversation_id="conv-1"), events=EVENTS)
step("agent_usage.record", run=run("old", started=NOW - 8 * 86400), events=EVENTS)
step("agent_usage.record", run=run("week", provider="Codex", started=NOW - 3 * 86400, model=None),
     events=[{"kind": "done", "ok": True, "usage": {"input_tokens": 7, "cached_input_tokens": 3}},
             {"kind": "done", "ok": True, "usage": {"input_tokens": "5", "output_tokens": 2.9, "cost_usd": "0.5"}},
             {"kind": "done", "ok": True, "usage": "not a dict"}])
step("agent_usage.record", run=run("today", started=NOW - 60, state="failed", conversation_id="conv-1"),
     events=[{"kind": "done", "ok": False, "text": "limit reached " + "x" * 600}])
step("agent_usage.record", run=run("today", started=NOW - 30, state="cancelled", conversation_id="conv-1",
                                   message="m" * 9000), events=[])
step("agent_usage.record", run=run("bad", started=NOW), events=[{"usage": {"input_tokens": "many"}}])
step("agent_usage.record", run={"id": "x"}, events=[])
step("agent_usage.history", now=NOW)
step("agent_usage.history", limit=1, now=NOW)
step("agent_usage.history", limit="2", now=NOW)
step("agent_usage.history", limit=0, now=NOW)
step("agent_usage.history", limit="many", now=NOW)
step("agent_usage.conversation", conversation_id="conv-1")
step("agent_usage.conversation", conversation_id="conv-1", limit=1)
step("agent_usage.conversation", conversation_id="nothing")

# --- the planner's local demo ----------------------------------------------------------------------------------------
EMPTY = {"id": "p", "revision": 0, "nodes": [], "edges": []}
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="Start → Pay → Ship")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt=" A →  → B → C → D → E ")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="Only one", lang="pl")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="add node")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="Add node First idea")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="DODAJ WĘZEŁ Pierwszy", lang="pl")
step("agent_panel.demo_ops", project=EMPTY, selected=None, prompt="dodaj notatkę Notatka")
SMALL = {"id": "p", "revision": 3, "nodes": [
    {"id": "a", "label": "A", "type": "start", "x": 30, "y": 30, "parent": None},
    {"id": "b", "label": "B", "type": "action", "x": 300, "y": 200.5},
    {"id": "g", "label": "Group", "type": "group", "x": 600, "y": 30},
    {"id": "c", "label": "Child", "type": "action", "x": 30, "y": 70, "parent": "g"},
    {"id": "coll", "label": " Assumptions ", "type": "group", "x": 900, "y": 30},
], "edges": [{"id": "ab", "source": "a", "target": "b"}]}
step("agent_panel.demo_ops", project=SMALL, selected=None, prompt="add node Top")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="add node Inside", parent_id="g")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="add node Lost", parent_id="zz")
step("agent_panel.demo_ops", project=SMALL, selected=None, prompt="add assumption Rule", parent_id="coll")
step("agent_panel.demo_ops", project=SMALL, selected=None, prompt="add assumption Rule", parent_id="g")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="link to assumptions coll")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="połącz z założeniami nothing", lang="pl")
step("agent_panel.demo_ops", project=SMALL, selected=None, prompt="link to assumptions coll")
step("agent_panel.demo_ops", project=SMALL, selected="ab", prompt="add step Next one")
step("agent_panel.demo_ops", project=SMALL, selected="c", prompt="Dodaj krok Dalej", lang="pl")
step("agent_panel.demo_ops", project=SMALL, selected="zz", prompt="add step X")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="something else", lang="pl")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="add step")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="add stepper")
step("agent_panel.demo_ops", project=SMALL, selected="a", prompt="add payment retry")
demo = step("store.map_data", project_id="orders")
step("agent_panel.demo_ops", project=ref(demo), selected=None, prompt="Add a payment retry", lang="pl")
step("agent_panel.demo_ops", project=ref(demo), selected=None, prompt="Dodaj ponowienie płatności", lang="pl")

# --- parsers ---------------------------------------------------------------------------------------------------------
task_text = json.dumps({"task": {"id": "t-9", "status": "todo", "anchors": [], "label": "Fix it"}})
claude_lines = [
    json.dumps({"type": "system", "subtype": "init"}),
    json.dumps({"type": "assistant", "message": {"content": [
        {"type": "text", "text": "Checking ✓"}, {"type": "text", "text": "  "},
        {"type": "tool_use", "id": "u1", "name": "mcp__tenetmap__create_task", "input": {"label": "Fix"}},
        {"type": "tool_use", "id": "u2", "name": "tenetmap.get_rules"},
        {"type": "tool_use", "id": "u3", "name": "Other"}]}}),
    json.dumps({"type": "user", "message": {"content": [
        "plain",
        {"type": "tool_result", "tool_use_id": "u1", "content": [{"type": "text", "text": task_text}, "x"]},
        {"type": "tool_result", "tool_use_id": "u2", "is_error": True, "content": "boom " * 100},
        {"type": "tool_result", "tool_use_id": "u9", "content": json.dumps(
            {"id": "p-1", "project_id": "orders", "version": 3})}]}}),
    json.dumps({"type": "assistant", "message": {"content": "text"}}),
    json.dumps({"type": "assistant", "message": "text"}),
    "not json",
    json.dumps(["list"]),
    json.dumps({"type": "result", "is_error": False, "result": "All done", "total_cost_usd": 0.12,
                "usage": {"input_tokens": 10, "output_tokens": 5, "server_tool_use": {"x": 1},
                          "cache_read_input_tokens": 100}}),
    json.dumps({"type": "result", "is_error": True}),
]
step("agentctl.parse", provider="Claude", lines=claude_lines)
codex_lines = [
    json.dumps({"type": "thread.started"}),
    json.dumps({"type": "item.started", "item": {"type": "mcp_tool_call", "tool": "tenetmap.create_task",
                                                  "arguments": {"label": "Fix"}}}),
    json.dumps({"type": "item.completed", "item": {"type": "mcp_tool_call", "tool": "create_task",
                                                    "status": "completed", "result": {"content": [
                                                        {"type": "text", "text": task_text}]}}}),
    json.dumps({"type": "item.completed", "item": {"type": "mcp_tool_call", "tool": "check_change",
                                                    "status": "failed", "error": {"message": "nope"}}}),
    json.dumps({"type": "item.completed", "item": {"type": "mcp_tool_call", "tool": "x", "status": "failed",
                                                    "result": {"content": [{"text": "why " * 100}]}}}),
    json.dumps({"type": "item.completed", "item": {"type": "agent_message", "text": "Answer ✓"}}),
    json.dumps({"type": "error", "message": "Reconnecting 1/5"}),
    json.dumps({"type": "turn.completed", "usage": {"input_tokens": 9, "cached_input_tokens": 1}}),
    json.dumps({"type": "turn.completed", "usage": [1]}),
    json.dumps({"type": "turn.failed", "error": {"message": "Quota exceeded"}}),
    json.dumps({"type": "turn.failed", "error": "text"}),
    json.dumps({"type": "turn.failed"}),
    json.dumps({"type": "item.completed", "item": "text"}),
]
step("agentctl.parse", provider="Codex", lines=codex_lines)
step("agentctl.parse", provider="Codex", lines=[json.dumps({"type": "turn.failed"})])
step("agentctl.parse", provider="Codex", lines=[json.dumps({"type": "turn.failed"})], lang="pl")
for text in ["", "null", "[1]", json.dumps({"id": "p", "project_id": "x", "version": 0}),
             json.dumps({"id": "p", "project_id": "x", "version": None}),
             json.dumps({"id": "t", "status": "done", "anchors": None, "title": "T"}),
             json.dumps({"id": "t", "status": "done"}), json.dumps({"task": "x", "id": "t", "status": "s", "anchors": 1})]:
    step("agent_panel._result_ids", text=text)

# --- the assistant's input and command -------------------------------------------------------------------------------
PROJECT = {"id": "orders", "name": "Zamówienia", "revision": 4}
step("agent_panel._assistant_input", data={"message": "  Co dalej?  "}, project=PROJECT)
step("agent_panel._assistant_input", data={
    "message": "Next", "selected": "cart", "parent_id": "g", "task": "t-1",
    "conversation": [{"role": "user", "text": "t%d" % i} for i in range(14)] + [
        "x", {"role": "assistant", "text": ""}, {"role": "assistant", "text": "y" * 5000}, {"text": 5}]},
    project=PROJECT)
step("agent_panel._assistant_input", data={"message": "M", "task": "bad id!", "conversation": "abc"}, project=PROJECT)
step("agentctl.command", provider="Claude")
step("agentctl.command", provider="Claude", model="opus")
step("agentctl.command", provider="Codex", model="gpt-5.5")

# --- planning through the app's MCP ----------------------------------------------------------------------------------
step("store.projects")
step("team.register_builtin", key="panel-demo", name="Local demo", token=TOKEN, internal=True)
url = step("agentctl.serve")
plan = {"provider": "Local demo", "project_id": "orders", "base_revision": 1, "selected": "cart"}
step("agent_panel.plan", data={**plan, "prompt": "  "}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={**plan, "prompt": "x" * 8001}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={**plan, "prompt": "add step Check stock"}, url=ref(url), token="wrong")
step("agent_panel.plan", data={**plan, "prompt": "add step Check stock"}, url="http://127.0.0.1:1", token=TOKEN)
step("agent_panel.plan", data={**plan, "base_revision": 7, "prompt": "add step Check stock"}, url=ref(url), token=TOKEN)
first = step("agent_panel.plan", data={**plan, "prompt": "add step Check stock"}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={**plan, "prompt": "Add a payment retry", "proposal_id": ref(first, "id"),
                               "expected_version": ref(first, "version")}, url=ref(url), token=TOKEN, lang="pl")
step("agent_panel.plan", data={**plan, "prompt": "add step"}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={**plan, "project_id": "new", "project_name": "Nowy", "base_revision": 0,
                               "prompt": "Start → Koniec"}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={"provider": "Local demo", "project_id": "orders"}, url=ref(url), token=TOKEN)
step("agent_panel.plan", data={**plan, "provider": "Nobody", "prompt": "add step X"}, url=ref(url), token=TOKEN)
answer = json.dumps({"operations": [{"op": "add", "kind": "node", "id": "cli-node",
                                     "values": {"label": "From the CLI", "type": "action", "x": 30, "y": 900}}]})
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "lines": [[0, "```json\n" + answer + "\n```\n"]]}])
step("agentctl.rules", name="codex", rules=[{"match": ["exec"], "write_o": answer}])
step("agent_panel.plan", data={**plan, "provider": "Claude", "prompt": "Dodaj węzeł z CLI"}, url=ref(url), token=TOKEN)
c = step("agentctl.calls", name="claude")
step("agent_panel.plan", data={**plan, "provider": "Codex", "prompt": "Add a node"}, url=ref(url), token=TOKEN)
step("agentctl.calls", name="codex")
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "lines": [[0, "Sorry, no JSON"]]}])
step("agent_panel.plan", data={**plan, "provider": "Claude", "prompt": "Again"}, url=ref(url), token=TOKEN)
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "lines": [[0, '{"ops": []}']]}])
step("agent_panel.plan", data={**plan, "provider": "Claude", "prompt": "Again"}, url=ref(url), token=TOKEN)
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "code": 4}])
step("agent_panel.plan", data={**plan, "provider": "Claude", "prompt": "Again"}, url=ref(url), token=TOKEN, lang="pl")
step("agentctl.install", names=["codex"])
step("agent_panel.plan", data={**plan, "provider": "Claude", "prompt": "Again"}, url=ref(url), token=TOKEN)
step("agentctl.install", names=["claude", "codex"])
step("agentctl.calls", name="claude")

# --- the assistant ---------------------------------------------------------------------------------------------------
chat = {"provider": "Claude", "project_id": "orders", "message": "Utwórz zadanie", "conversation_id": "conv-7"}
step("agent_panel.start_assistant", data={**chat, "provider": "Local demo"}, url=ref(url), token=TOKEN)
step("agent_panel.start_assistant", data={**chat, "message": " "}, url=ref(url), token=TOKEN, lang="pl")
step("agentctl.install", names=["codex"])
step("agent_panel.start_assistant", data=chat, url=ref(url), token=TOKEN)
step("agentctl.install", names=["claude", "codex"])
step("agentctl.rules", name="claude", rules=[{"match": ["auth", "status"], "lines": [[0, '{"loggedIn": false}']]}])
step("agent_panel.start_assistant", data=chat, url=ref(url), token=TOKEN)
step("agentctl.setenv", name="ANTHROPIC_API_KEY", value="sk-ant")
step("agent_panel.start_assistant", data={**chat, "project_id": "nothing"}, url=ref(url), token=TOKEN)
step("agent_panel.start_assistant", data={**chat, "conversation_id": "bad id"}, url=ref(url), token=TOKEN)
step("agent_panel.start_assistant", data={**chat, "model": "-x"}, url=ref(url), token=TOKEN)
stream = [
    json.dumps({"type": "system", "subtype": "init"}) + "\n",
    json.dumps({"type": "assistant", "message": {"content": [
        {"type": "tool_use", "id": "u1", "name": "mcp__tenetmap__create_task", "input": {"label": "Fix"}}]}}) + "\n",
    "\n",
    "broken line\n",
    json.dumps({"type": "user", "message": {"content": [
        {"type": "tool_result", "tool_use_id": "u1", "content": [{"type": "text", "text": task_text}]}]}}) + "\n",
    json.dumps({"type": "assistant", "message": {"content": [{"type": "text", "text": "Gotowe ✓"}]}}) + "\n",
    json.dumps({"type": "result", "is_error": False, "result": "Gotowe: t-9", "total_cost_usd": 0.5,
                "usage": {"input_tokens": 10, "output_tokens": 5}}) + "\n",
    json.dumps({"type": "assistant", "message": {"content": [{"type": "text", "text": "after the end"}]}}) + "\n",
]
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "lines": [[0.01, line] for line in stream]}])
r1 = step("agent_panel.start_assistant", data={**chat, "model": "sonnet", "selected": "cart"}, url=ref(url), token=TOKEN)
step("agentctl.wait_run", id=ref(r1, "id"))
step("agent_panel.run_view", run_id=ref(r1, "id"), after=2)
step("agent_panel.run_view", run_id=ref(r1, "id"), after="-1")
step("agent_panel.run_view", run_id=ref(r1, "id"), after=99)
step("agent_panel.run_view", run_id=ref(r1, "id"), after="x")
step("agent_panel.run_view", run_id="nothing", lang="pl")
step("agentctl.calls", name="claude")
# Codex fails: its last error is the message, the exit code and the last line of its errors follow.
step("agentctl.rules", name="codex", rules=[
    {"match": ["login", "status"], "lines": [[0, "Logged in using ChatGPT"]]},
    {"match": ["exec"], "lines": [[0, json.dumps({"type": "error", "message": "Reconnecting"}) + "\n"],
                                  [0, json.dumps({"type": "item.completed", "item": {
                                      "type": "agent_message", "text": "Partial"}}) + "\n"]],
     "stderr": "warning\nfatal: quota\n", "code": 3}])
r2 = step("agent_panel.start_assistant", data={**chat, "provider": "Codex", "message": "Plan"}, url=ref(url),
          token=TOKEN, lang="pl")
step("agentctl.wait_run", id=ref(r2, "id"))
step("agentctl.calls", name="codex")
step("agentctl.rules", name="codex", rules=[
    {"match": ["login", "status"], "lines": [[0, "Logged in using ChatGPT"]]},
    {"match": ["exec"], "lines": [[0, json.dumps({"type": "item.completed", "item": {
        "type": "agent_message", "text": "Last words"}}) + "\n"], [0, json.dumps({"type": "turn.completed"}) + "\n"]]}])
r3 = step("agent_panel.start_assistant", data={**chat, "provider": "Codex", "message": "Plan", "conversation_id": None},
          url=ref(url), token=TOKEN)
step("agentctl.wait_run", id=ref(r3, "id"))
step("agentctl.rules", name="claude", rules=[{"match": ["-p"], "lines": [[0, json.dumps(
    {"type": "assistant", "message": {"content": [{"type": "text", "text": "Working"}]}}) + "\n"]], "sleep": 30}])
r4 = step("agent_panel.start_assistant", data=chat, url=ref(url), token=TOKEN)
step("sleep", seconds=0.5)
step("agent_panel.cancel_assistant", run_id=ref(r4, "id"), lang="pl")
step("agent_panel.cancel_assistant", run_id=ref(r4, "id"))
step("agentctl.wait_run", id=ref(r4, "id"))
step("agent_panel.cancel_assistant", run_id="nothing")
step("agent_panel.conversation_view", conversation_id="conv-7")
step("agent_panel.conversation_view", conversation_id="bad id")
step("agent_panel.conversation_view", conversation_id=None)
step("agentctl.history")
step("agentctl.setenv", name="ANTHROPIC_API_KEY", value="")

print(json.dumps(steps, ensure_ascii=False, indent=1))
