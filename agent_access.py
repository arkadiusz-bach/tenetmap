"""Read-only status of the agent providers the panel can use.

Nothing here signs in or stores secrets. It only reports whether a provider's CLI is
installed in the server image, whether that CLI already holds a subscription login
(asked from the CLI itself, never read from its credential files), and whether a
fallback API key is set in the environment. Secret values never reach this module:
only their presence and where they came from.
"""

import json
import os
import re
import shutil
import socket
import subprocess
import threading
import time

from i18n import N_, _

PROVIDERS = (
    dict(
        id="claude",
        name="Claude",
        vendor="Anthropic",
        panel="Claude",
        command="claude",
        plan=N_("Claude Pro or Max"),
        api_env="ANTHROPIC_API_KEY",
        token_env="CLAUDE_CODE_OAUTH_TOKEN",
    ),
    dict(
        id="openai",
        name="ChatGPT / Codex",
        vendor="OpenAI",
        panel="Codex",
        command="codex",
        plan=N_("ChatGPT Plus, Pro or Business"),
        api_env="OPENAI_API_KEY",
        token_env=None,
    ),
)

_versions = {}
_models = {}

# Claude Code accepts these aliases for the newest model of each family.
CLAUDE_MODELS = [dict(id="fable", name="Fable"), dict(id="opus", name="Opus"),
                 dict(id="sonnet", name="Sonnet"), dict(id="haiku", name="Haiku")]
MODEL_ID = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")


def _codex_models(binary):
    """The models Codex lists in its own picker, best first."""
    if binary in _models:
        return _models[binary]
    try:
        r = subprocess.run([binary, "debug", "models"], capture_output=True, text=True, timeout=20)
        items = json.loads(r.stdout).get("models", []) if r.returncode == 0 else []
    except (OSError, subprocess.TimeoutExpired, ValueError, AttributeError):
        items = []
    listed = sorted((m for m in items if isinstance(m, dict) and m.get("visibility") == "list"
                     and MODEL_ID.match(str(m.get("slug", "")))), key=lambda m: m.get("priority", 999))
    models = [dict(id=m["slug"], name=m.get("display_name") or m["slug"]) for m in listed]
    if models:
        _models[binary] = models
    return models


def models(spec_id, binary):
    if not binary:
        return []
    return list(CLAUDE_MODELS) if spec_id == "claude" else _codex_models(binary)


def _version(binary):
    if binary in _versions:
        return _versions[binary]
    try:
        r = subprocess.run([binary, "--version"], capture_output=True, text=True, timeout=5)
        out = (r.stdout or r.stderr).strip().splitlines()
        version = out[0][:80] if r.returncode == 0 and out else None
    except (OSError, subprocess.TimeoutExpired):
        version = None
    _versions[binary] = version
    return version


def _ask(cmd):
    """Run a provider CLI's own status command; None when it cannot be asked."""
    try:
        return subprocess.run(cmd, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=10,
                              env={**os.environ, "NO_COLOR": "1"})
    except (OSError, subprocess.TimeoutExpired):
        return None


# Login detection asks each CLI (`claude auth status`, `codex login status`) and never opens
# the files where the CLIs keep their tokens: the app stays out of the credentials entirely.

def _claude_login(binary):
    """Return (subscription, api key source) as Claude Code reports them."""
    if os.environ.get("CLAUDE_CODE_OAUTH_TOKEN"):
        return dict(source="CLAUDE_CODE_OAUTH_TOKEN", plan=None), None
    if not binary:
        return None, None
    r = _ask([binary, "auth", "status", "--json"])
    try:
        data = json.loads(r.stdout) if r else None
    except ValueError:
        data = None
    if not isinstance(data, dict) or not data.get("loggedIn"):
        return None, None
    if data.get("authMethod") == "claude.ai":
        plan = data.get("subscriptionType")
        return dict(source="claude auth status", plan=plan if isinstance(plan, str) else None), None
    return None, "claude auth status"


def _codex_login(binary):
    """Return (subscription, api key source) as `codex login status` reports them."""
    if not binary:
        return None, None
    r = _ask([binary, "login", "status"])
    if not r or r.returncode != 0:
        return None, None
    said = (r.stdout or "") + (r.stderr or "")
    if "ChatGPT" in said:
        return dict(source="codex login status", plan=None), None
    if "API key" in said:
        return None, "codex login status"
    return None, None


def _in_container():
    return os.path.exists("/.dockerenv")


def claude_commands():
    """Commands the owner runs in a terminal to sign Claude Code in or out on this server."""
    prefix = f"docker exec -it {socket.gethostname()} " if _in_container() else ""
    return dict(login=prefix + "claude auth login", logout=prefix + "claude auth logout")


def status():
    providers = []
    for spec in PROVIDERS:
        binary = shutil.which(spec["command"])
        if spec["id"] == "claude":
            login, stored_key = _claude_login(binary)
        else:
            login, stored_key = _codex_login(binary)
        key_source = spec["api_env"] if os.environ.get(spec["api_env"]) else stored_key
        plan = spec["plan"]
        providers.append(
            dict(
                id=spec["id"],
                name=spec["name"],
                vendor=spec["vendor"],
                panel=spec["panel"],
                plan=_(plan),
                cli=dict(
                    command=spec["command"],
                    installed=bool(binary),
                    version=_version(binary) if binary else None,
                ),
                subscription=dict(signed_in=bool(login), source=login and login["source"],
                                  plan=login and login["plan"]),
                api_key=dict(set=bool(key_source), env=spec["api_env"], source=key_source),
                models=models(spec["id"], binary),
                commands=claude_commands() if spec["id"] == "claude" else None,
            )
        )
    return dict(
        image="agents" if any(p["cli"]["installed"] for p in providers) else "standalone",
        providers=providers,
        checked_at=int(time.time()),
    )


# Codex sign-in through the app: `codex login --device-auth` prints a link and a one-time
# code, the owner confirms them in their own browser, and Codex stores its own login.
# The app never sees the tokens; it only relays the link and the code.

ANSI = re.compile(r"\x1b\[[0-9;]*m")
URL = re.compile(r"https://\S+")
CODE = re.compile(r"\b[A-Z0-9]{4}-[A-Z0-9]{4,8}\b")
LOGIN_LIMIT = 15 * 60

_lock = threading.Lock()
_login = None


def _public(session):
    if not session:
        return dict(state="idle")
    keys = ("provider", "state", "url", "code", "started_at", "expires_at")
    message = session.get("message")  # kept in English, shown in the language of each request
    return {**{k: session.get(k) for k in keys}, "message": _(message) if message else None}


def _watch(session, proc):
    for raw in proc.stdout:
        line = ANSI.sub("", raw).strip()
        with _lock:
            if not session.get("url") and URL.search(line):
                session["url"] = URL.search(line).group(0)
            elif session.get("url") and not session.get("code") and CODE.search(line):
                session["code"] = CODE.search(line).group(0)
    try:
        code = proc.wait(timeout=LOGIN_LIMIT)
    except subprocess.TimeoutExpired:
        proc.kill()
        code = proc.wait()
    proc.stdout.close()
    with _lock:
        if session["state"] != "pending":
            return
        if code == 0:
            session.update(state="done", message=N_("Signed in with the ChatGPT subscription."))
        else:
            session.update(state="failed", message=N_("The sign-in failed or the code expired. Try again."))


def login_state():
    with _lock:
        return _public(_login)


def start_login(provider):
    global _login
    if provider != "openai":
        raise ValueError(_("Only Codex can be signed in from the app. Sign Claude in with Claude Code."))
    binary = shutil.which("codex")
    if not binary:
        raise ValueError(_("The server has no codex program. Run the agents image."))
    with _lock:
        if _login and _login["state"] == "pending":
            return _public(_login)
    proc = subprocess.Popen(
        [binary, "login", "--device-auth"],
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        env={**os.environ, "NO_COLOR": "1"},
    )
    now = int(time.time())
    session = dict(provider=provider, state="pending", url=None, code=None, message=None,
                   started_at=now, expires_at=now + LOGIN_LIMIT, proc=proc)
    with _lock:
        _login = session
    threading.Thread(target=_watch, args=(session, proc), daemon=True).start()
    deadline = time.time() + 10
    while time.time() < deadline:
        with _lock:
            if session["code"] or session["state"] != "pending":
                return _public(session)
        time.sleep(0.1)
    cancel_login()
    raise ValueError(_("Codex gave no sign-in code. Check the server's connection to the internet."))


def cancel_login():
    with _lock:
        session = _login
        if not session or session["state"] != "pending":
            return _public(session)
        session.update(state="cancelled", message=N_("The sign-in was cancelled."))
    session["proc"].kill()
    return _public(session)


def logout(provider):
    if provider != "openai":
        raise ValueError(_("Sign Claude out in Claude Code with the /logout command."))
    binary = shutil.which("codex")
    if not binary:
        raise ValueError(_("The server has no codex program."))
    try:
        r = subprocess.run([binary, "logout"], capture_output=True, text=True, timeout=15)
    except subprocess.TimeoutExpired as exc:
        raise ValueError(_("Codex did not answer the sign-out.")) from exc
    if r.returncode:
        raise ValueError(_("Codex did not sign the account out."))
    return status()
