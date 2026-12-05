"""Write steps.json for the parity test of the pull requests: python3 gen_steps.py > steps.json.

Steps "fakectl.control" steer the stand-in for GitHub (fake_server.py); "fakectl.requests" lists what the app asked
it, so both versions must send the same requests.
"""
import json

steps, names = [], {}
P = "orders"
TOKEN, FINE = "token_anna_0123456789", "token_fine_0123456789"


def step(fn, _ref=None, lang="en", **args):
    if _ref:
        names[_ref] = len(steps)
    steps.append({"fn": fn, "args": args, "lang": lang})


def ref(name, *path):
    return {"$ref": [names[name], *path]}


def fake(op, _ref=None, **args):
    step("fakectl.control", _ref, op=op, **args)


def look(lang="en"):
    """A look at GitHub with everything people and agents see afterwards, and the requests it made."""
    step("fakectl.control", "before", op="count")
    step("github_pulls.sync_project", project_id=P, force=True)
    step("fakectl.control", op="requests", start=ref("before"))
    step("fakectl.summary", project_id=P, lang=lang)
    step("github_pulls.view", project_id=P, lang=lang)
    step("fakectl.copy", project_id=P)


step("team.set_owner", name="Anna")
for name in ("Claude", "Codex"):
    step("team.add_member", kind="agent", name=name)
step("fakectl.summary", project_id=P)
step("github_pulls.view", project_id=P)
step("github_pulls.view", project_id="missing")
step("github_pulls.sync_project", project_id=P, force=True)

fake("token", token=TOKEN, login="anna")
fake("token", token=FINE, login="anna", kind="fine", scopes=[], repos=["anna/vault"])
fake("repo", repo="anna/shop")
fake("open_pull", "p1", repo="anna/shop", title="t-retry Retry a declined payment", branch="anna/t-retry",
     body="Retries up to three times.\n\n> Task: t-auth, T-COPY\nZadania:   nothing")
fake("push", "p1sha", repo="anna/shop", number=1, message="Limit the retries\n\nto three attempts")
fake("check", repo="anna/shop", sha=ref("p1sha"), name="tests")
fake("check", repo="anna/shop", sha=ref("p1sha"), name="lint", status="in_progress")
fake("check", repo="anna/shop", sha=ref("p1sha"), name="Build", conclusion="skipped")
fake("status", repo="anna/shop", sha=ref("p1sha"), context="deploy/preview", state="success")
fake("review", repo="anna/shop", number=1, login="bartek", state="APPROVED")
fake("review", repo="anna/shop", number=1, login="eve", state="CHANGES_REQUESTED", association="NONE")
fake("review", repo="anna/shop", number=1, login="bot", state="CHANGES_REQUESTED", bot=True)
fake("request_review", repo="anna/shop", number=1, logins=["ola"])
fake("open_pull", repo="anna/shop", title="Cart with a discount", branch="anna/cart", draft=True)
fake("open_pull", repo="anna/shop", title="t-retry Free money", branch="mallory/free", author="mallory",
     association="NONE")
fake("open_pull", repo="anna/shop", title="Refusal text (t-copy)", branch="anna/refusal")
fake("merge", repo="anna/shop", number=4)
fake("open_pull", repo="anna/shop", title="Renovate", branch="renovate/x", author="renovate", bot=True,
     association="CONTRIBUTOR")

step("project_settings.save", project_id=P, data={"repos": [{"repo": "anna/shop"}]})
look()
look()
step("fakectl.task_pulls", project_id=P, task_id="t-retry")
step("fakectl.task_pulls", project_id=P, task_id="t-copy")
step("fakectl.task_pulls", project_id=P, task_id="t-auth")

# The token
step("github_pulls.set_token", project_id=P, token="short")
step("github_pulls.set_token", project_id=P, token="short", lang="pl")
step("github_pulls.set_token", project_id=P, token="token_unknown_000000000")
step("github_pulls.set_token", project_id="missing", token=TOKEN)
step("github_pulls.set_token", project_id="bad id", token=TOKEN)
step("github_pulls.set_token", project_id=P, token="  " + TOKEN + " ")
step("fakectl.copy", project_id=P)
look()
look()

# Pinned pull requests, a result that names one and a commit of a result
step("team.link_pull", project_id=P, task_id="t-copy", actor="Claude", pull_request="anna/shop#2")
step("team.link_pull", project_id=P, task_id="t-copy", actor="Claude", pull_request="https://github.com/other/repo/pull/5")
step("team.link_pull", project_id=P, task_id="t-copy", actor="Claude", pull_request="anna/shop#99")
step("github_pulls.look", project_id=P)
step("fakectl.summary", project_id=P)
look()
fake("head", "p2sha", repo="anna/shop", number=2)
step("store.record_result", project_id=P, task_id="t-auth", actor="Codex", result="Done", request_id="r1",
     code={"commits": [ref("p2sha"), "nothing"], "pull_request": "https://github.com/anna/shop/pull/5"})
look()

# A new commit, checks that change, and a review that goes stale
fake("push", "p1new", repo="anna/shop", number=1, message="Count the attempts")
fake("check", repo="anna/shop", sha=ref("p1new"), name="tests", conclusion="failure")
fake("check", repo="anna/shop", sha=ref("p1new"), name="e2e", status="queued")
fake("review", repo="anna/shop", number=1, login="ola", state="COMMENTED")
look()
fake("check", repo="anna/shop", sha=ref("p1new"), name="e2e", conclusion="timed_out")
fake("edit", repo="anna/shop", number=3, title="Plain title")
look(lang="pl")
fake("close", repo="anna/shop", number=2)
look()

# A private repository read with a fine-grained token: no check runs, GitHub Actions instead
fake("repo", repo="anna/vault", private=True)
fake("open_pull", repo="anna/vault", title="t-retry Rotate the keys", branch="anna/keys")
fake("head", "vsha", repo="anna/vault", number=1)
fake("check", repo="anna/vault", sha=ref("vsha"), name="tests")
step("project_settings.save", project_id=P, data={"repos": [{"repo": "anna/shop"}, {"repo": "Anna/Vault"},
                                                            {"repo": "anna/nothing"}]})
look()
step("github_pulls.set_token", project_id=P, token=FINE)
look()
look()
step("github_pulls.refresh", project_id=P)
look()

# Refusals: a server error, a limit, a moved repository
fake("set", field="broken", value=1)
look()
look()
fake("set", field="retry_after", value=120)
look()
step("github_pulls.look", project_id=P)
step("fakectl.summary", project_id=P, lang="pl")
step("github_pulls.set_token", project_id=P, token=TOKEN)
fake("rename", repo="anna/shop", new="anna/store")
look()
fake("rename", repo="anna/store", new="anna/elsewhere", elsewhere=True)
look()

# Settings: unknown action, disconnect, fewer repositories, a project without any
step("github_pulls.configure", project_id=P, data={"action": "nope"})
step("github_pulls.configure", project_id=P, data={"action": "refresh"})
step("github_pulls.configure", project_id=P, data={"action": "token", "token": ""})
look()
step("project_settings.save", project_id=P, data={"repos": [{"repo": "anna/vault"}]})
look()
step("project_settings.save", project_id=P, data={"repos": []})
look()
step("github_pulls.forget", project_id=P)
step("fakectl.copy", project_id=P)
step("fakectl.summary", project_id=P)

print(json.dumps(steps, ensure_ascii=False, indent=1))
