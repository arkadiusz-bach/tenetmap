"""Write steps.json for the parity test of the session hooks: python3 gen_steps.py > steps.json."""
import json

steps, names = [], {}
P = "orders"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


def sleep():
    steps.append({"fn": "sleep", "args": {"seconds": 0.01}, "lang": "en"})


def node(key, label, **values):
    return {"op": "add", "kind": "node", "id": key, "values": {"label": label, **values}}


step("agent_hooks.session_start", project_id=P, payload={"session_id": "s1"}, client="claude")
step("agent_hooks.session_start", project_id=P, payload={"session_id": "s1"}, client="Bad Client!")
step("agent_hooks.session_start", project_id="missing", payload={}, client=None)
step("agent_hooks.sessions", project_id=P)
step("agent_hooks.sessions", project_id="missing")
step("store.map_data", "m", project_id=P)
ops = [
    node("rules", "Założenia", type="group", x=900, y=0),
    node("a-pay", "Płatność kartą wymaga autoryzacji banku", type="assumption", parent="rules", x=0, y=0,
         description="Każda płatność kartą przechodzi autoryzację w banku. Odmowa kończy zamówienie.",
         assumptions=["Bank odpowiada w 30 sekund"]),
    node("a-ship", "Shipping waits for the payment", type="assumption", parent="rules", x=260, y=0,
         description="Fulfillment starts after the payment is accepted by the bank."),
]
step("store.propose", "p1", project_id=P, base_revision=ref("m", "revision"), operations=ops, author="Codex",
     reason="Rules")
step("store.decide", id=ref("p1", "id"), version=1, action="approve", reviewer="Anna")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "Hello"}, client="claude")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "Hello"}, client="claude")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1",
     "prompt": "Zmień autoryzację płatności kartą w banku i odpowiedź banku"}, client="claude")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1",
     "prompt": "Zmień autoryzację płatności kartą w banku"}, client="claude", relevant=0)
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1",
     "prompt": "Shipping waits for payment from the bank"}, client="claude", relevant="1")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "x"}, client="claude", relevant="31")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "x"}, client="claude", relevant="x")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "x"}, client="claude", relevant="")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "late", "prompt": "Shipping and bank payment"},
     client="codex", lang="pl")
step("agent_hooks.prompt", project_id=P, payload="not a dict", client="codex")
step("agent_hooks.prompt", project_id=P, payload={"prompt": "Shipping and bank payment"}, client="codex")
step("team.set_owner", name="Anna")
step("team.add_member", "codex", kind="agent", name="Codex")
step("team.add_member", "claude", kind="agent", name="Claude", project_id=P)
step("team.authenticate", "codex-member", token=ref("codex", 1))
step("team.authenticate", "claude-member", token=ref("claude", 1))
sleep()
step("team.add_comment", project_id=P, task_id="t-retry", actor="Anna", comment="@Codex please check the retry " + "x" * 200)
step("team.add_task", project_id=P, actor="Anna", label="For Codex", anchors=["cart"], owner="Codex")
sleep()
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "Hi"}, client="claude")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "Hi"}, client="claude")
step("agent_hooks.session_start", project_id=P, payload={"session_id": "s2"}, client="codex",
     member=ref("codex-member"))
step("agent_hooks.session_start", project_id=P, payload={"session_id": "s3"}, client="claude",
     member={"id": "x", "name": "Claude", "project_id": "other"})
step("agent_hooks.stop", project_id=P, payload={"session_id": "s2"}, client="codex", member=ref("codex-member"))
sleep()
step("team.add_comment", project_id=P, task_id="t-retry", actor="Anna", comment="@Codex another one")
sleep()
step("agent_hooks.stop", project_id=P, payload={"session_id": "s2", "stop_hook_active": True}, client="codex",
     member=ref("codex-member"))
step("agent_hooks.stop", project_id=P, payload={"session_id": "s2"}, client="codex", member=ref("codex-member"))
step("agent_hooks.stop", project_id=P, payload={"session_id": "s2"}, client="codex", member=ref("codex-member"))
step("agent_hooks.stop", project_id=P, payload={"session_id": "s9"}, client="codex", member=ref("codex-member"))
step("agent_hooks.stop", project_id=P, payload={"session_id": "s2"}, client="codex")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s2", "prompt": "next"}, client="codex",
     member=ref("codex-member"))
step("agent_hooks.mentions_markdown", project_id=P)
step("agent_hooks.mentions_markdown", project_id=P, lang="pl")
for i in range(6):
    step("team.add_comment", project_id=P, task_id="t-retry", actor="Anna", comment=f"@Claude ping {i}")
step("agent_hooks.mentions_markdown", project_id=P)
step("agent_hooks.mentions_markdown", project_id=P, since="9999")
big = [node(f"a-{i}", f"Rule number {i} about the bank payment and the card authorization in the shop and in the warehouse of the company", type="assumption",
            parent="rules", x=i, y=400, description="Long description of the rule. " * 20) for i in range(150)]
step("store.map_data", "m2", project_id=P)
step("store.propose", "p2", project_id=P, base_revision=ref("m2", "revision"), operations=big, author="Codex",
     reason="Many rules")
step("store.decide", id=ref("p2", "id"), version=1, action="approve", reviewer="Anna")
step("agent_hooks.prompt", project_id=P, payload={"session_id": "s1", "prompt": "bank card authorization payment"},
     client="claude")
step("agent_hooks.session_start", project_id=P, payload={"session_id": "s4"}, client="claude")
step("agent_hooks.session_start", project_id=P, payload={"session_id": "s4"}, client="claude", base_url="http://h:9/")
step("agent_hooks.sessions", project_id=P, limit=3)
print(json.dumps(steps, ensure_ascii=False, indent=1))
