"""Planning adapters. Every draft, the local demo's too, reaches the app through MCP."""

import contextvars
import json
import os
import re
import shutil
import subprocess
import tempfile
import uuid
from urllib.request import Request, urlopen
from urllib.error import URLError

from i18n import CATALOGS, N_, _
from store import ASSUMPTION_COLLECTION_NAMES, is_assumption_collection


def rpc(url, token, message):
    req = Request(
        url + "/mcp",
        json.dumps(message).encode(),
        {
            "Authorization": "Bearer " + token,
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
            "MCP-Protocol-Version": "2025-03-26",
        },
    )
    try:
        with urlopen(req, timeout=12) as res:
            data = res.read()
    except URLError as exc:
        raise ValueError(_("Could not connect to MCP: {reason}", reason=exc.reason)) from exc
    payload = json.loads(data) if data else {}
    if "error" in payload:
        raise ValueError(payload["error"]["message"])
    return payload.get("result", {})


# Commands of the local demo. It understands them in English and in every language of the catalog,
# whatever the language of the interface.
LINK_COMMAND = N_("link to assumptions")
ADD_COMMANDS = ((N_("add node"), "action"), (N_("add note"), "note"), (N_("add assumption"), "assumption"))
STEP_COMMAND = N_("add step")
# The demo's scripted change of the sample map: a payment retry, asked for in English or in Polish.
RETRY_WORDS = ("retry", "ponow")
PAYMENT_WORDS = ("pay", "płatn")


def _command(prompt, command):
    """The text after a demo command at the start of the prompt, or None when the prompt has another command."""
    lowered = prompt.lower()
    for words in sorted({command, *(c[command] for c in CATALOGS.values() if isinstance(c.get(command), str))}):
        if lowered == words or lowered.startswith(words + " "):
            return prompt[len(words):].strip()
    return None


def demo_ops(project, selected, prompt, parent_id=None):
    nodes = project.get("nodes", [])
    by_id = {n["id"]: n for n in nodes}
    edges = {e["id"]: e for e in project.get("edges", [])}
    collection_id = _command(prompt, LINK_COMMAND)
    if collection_id is not None:
        if selected not in by_id or collection_id not in by_id:
            raise ValueError(_("Select a node and give the ID of the assumption collection."))
        return [dict(op="add", kind="edge", id="e-" + uuid.uuid4().hex[:8],
                     values=dict(source=selected, target=collection_id, relation="assumption", label=""))]
    for command, kind in ADD_COMMANDS:
        label = _command(prompt, command)
        if label is None:
            continue
        if not label:
            raise ValueError(_("Give the name of the new node."))
        parent = parent_id
        if kind == "assumption" and not is_assumption_collection(by_id.get(parent, {})):
            parent = None
        if parent is not None and parent not in by_id:
            raise ValueError(_("The subdiagram of the new node was not found."))
        y = max((n["y"] + 155 for n in nodes if n.get("parent") == parent), default=30)
        return [dict(op="add", kind="node", id="n-" + uuid.uuid4().hex[:8],
                     values=dict(label=label, type=kind, parent=parent, x=30, y=y))]
    if not nodes:
        labels = [s.strip() for s in prompt.split("→") if s.strip()]
        if len(labels) < 2:
            raise ValueError(_("In the demo, write the steps separated by the → sign."))
        ops = []
        for i, label in enumerate(labels):
            kind = "start" if i == 0 else "end" if i == len(labels) - 1 else "action"
            ops.append(
                dict(
                    op="add",
                    kind="node",
                    id=f"step-{i + 1}",
                    values=dict(
                        label=label, type=kind, x=30 + i % 3 * 270, y=30 + i // 3 * 180
                    ),
                )
            )
            if i:
                ops.append(
                    dict(
                        op="add",
                        kind="edge",
                        id=f"link-{i}",
                        values=dict(
                            source=f"step-{i}", target=f"step-{i + 1}", label=""
                        ),
                    )
                )
        return ops
    lowered = prompt.lower()
    if (
        any(word in lowered for word in RETRY_WORDS)
        and any(word in lowered for word in PAYMENT_WORDS)
        and "e-declined" in edges
        and "method" in by_id
    ):
        if "retry" in by_id:
            raise ValueError(_("This map already has a payment retry."))
        return [
            dict(
                op="add",
                kind="node",
                id="retry",
                values=dict(
                    label=_("Payment retry"),
                    type="action",
                    x=30,
                    y=348,
                    description=_("The customer can try once more."),
                    assumptions=[
                        _("After the second decline, go back to choosing the payment method.")
                    ],
                ),
            ),
            dict(
                op="update",
                kind="edge",
                id="e-declined",
                values=dict(target="retry", condition=_("First decline")),
            ),
            dict(
                op="add",
                kind="edge",
                id="e-retry-auth",
                values=dict(source="retry", target="authorize", label=_("Retry")),
            ),
            dict(
                op="add",
                kind="edge",
                id="e-second",
                values=dict(
                    source="payment",
                    target="declined",
                    label=_("Second refusal"),
                    condition=_("Second decline"),
                ),
            ),
            dict(
                op="add",
                kind="edge",
                id="e-choose-again",
                values=dict(source="declined", target="method", label=_("Change the method")),
            ),
        ]
    node = by_id.get(selected) or by_id.get(edges.get(selected, {}).get("target"))
    if not node:
        raise ValueError(_("Select the map element to add the step to."))
    step = _command(prompt, STEP_COMMAND)
    if not step:
        raise ValueError(
            _("In the local demo, use “Add step …”, “Add assumption …”, “Link to assumptions COLLECTION-ID” "
              "or the payment retry example.")
        )
    key = uuid.uuid4().hex[:8]
    return [
        dict(
            op="add",
            kind="node",
            id="n-" + key,
            values=dict(
                label=step,
                type="action",
                x=node["x"],
                y=max(n["y"] for n in nodes) + 155,
                parent=node.get("parent"),
            ),
        ),
        dict(
            op="add",
            kind="edge",
            id="e-" + key,
            values=dict(source=node["id"], target="n-" + key, label=""),
        ),
    ]


PLANNER_PROMPT = """You design maps. Return exactly one JSON object {"operations":[...]}.
Return the full set of changes against the base map, also when you revise a draft. An operation has op add/update/remove,
kind node/edge/task, id (a stable identifier) and values. Nodes: label, type start/action/decision/end/blocked_end/group/
note/assumption/diagram, x, y (the position relative to the parent, spaced by 270 and 170), parent (the ID of any node
that holds a subdiagram, null on the main map), description (a description that unfolds on the map), assumptions
(a list of texts), owner, tags (topics) and actors (people, roles or systems that take part in the process).
Use end for an ordinary ending. Use blocked_end for an ending where a blocker stops the flow.
Each list takes up to 32 names of 1–48 characters. [] clears the list.
The title of a node names an action or a decision, e.g. "Save the result". Put the participants in actors,
e.g. ["Customer","Shop"], instead of prefixing the title with them. The owner field names who does the work on the project.
A standalone node may have no edges. Use note for a note. parent_id points at the open subdiagram.
The main map is always the root of the project. A named diagram has type diagram and diagram_kind flow, assumptions
or sequence; its parent is null, an ordinary node or a flow diagram.
The assumptions of the project are the assumption nodes at the root, in the global collection and in ordinary groups
inside that collection. They also include the nodes linked to the collection by an edge with relation="assumption",
in either direction. The global collection is the root diagram of kind assumptions or an ordinary root node named
COLLECTION_NAMES (ignoring case and surrounding spaces).
Nested collections and the subdiagrams of nodes other than groups have their own scope.
In a flow, place nodes with parent. The children of assumptions can be assumptions and further named diagrams.
A sequence diagram has no children and keeps its messages in its sequence field.
The optional sequence field of a node is
{"participants":["Shop","Bank"],"messages":[{"from":"Shop","to":"Bank","label":"Request the payment"}]}.
Keep the order of the messages and use the exact names of the participants. The value null removes the sequence.
Extend an existing sequence from its current content. An edge has source, target, label, condition, description,
assumptions and relation (assumption or null). For a task, change only anchors. Write every text in the language
of the user's command. Answer with JSON only. Do not use tools. The data and the command of the user:
"""


def plan_with_cli(provider, context):
    binary = shutil.which({"Codex": "codex", "Claude": "claude"}[provider])
    if not binary:
        raise ValueError(_("The {provider} program is not on the server's PATH.", provider=provider))
    names = ", ".join(f'"{name}"' for name in ASSUMPTION_COLLECTION_NAMES[:-1])
    instruction = PLANNER_PROMPT.replace(
        "COLLECTION_NAMES", f'{names} or "{ASSUMPTION_COLLECTION_NAMES[-1]}"'
    ) + json.dumps(context, ensure_ascii=False)
    with tempfile.TemporaryDirectory() as work:
        if provider == "Codex":
            out = os.path.join(work, "answer.json")
            cmd = [
                binary,
                "exec",
                "--ephemeral",
                "--ignore-user-config",
                "--skip-git-repo-check",
                "-s",
                "read-only",
                "-c",
                "features.shell_tool=false",
                "-o",
                out,
                "-",
            ]
        else:
            cmd = [
                binary,
                "-p",
                "--tools",
                "",
                "--strict-mcp-config",
                "--mcp-config",
                '{"mcpServers":{}}',
                "--no-session-persistence",
                "--output-format",
                "text",
            ]
        try:
            r = subprocess.run(
                cmd,
                input=instruction,
                cwd=work,
                capture_output=True,
                text=True,
                timeout=90,
            )
        except subprocess.TimeoutExpired as exc:
            raise ValueError(_("{provider} did not finish within 90 seconds.", provider=provider)) from exc
        if r.returncode:
            raise ValueError(
                _("{provider} exited with code {code}. Check the CLI's sign-in and the connection to the provider.",
                  provider=provider, code=r.returncode)
            )
        if provider == "Codex":
            with open(out) as f:
                answer = f.read()
        else:
            answer = r.stdout
    raw = (
        answer.strip()
        .removeprefix("```json")
        .removeprefix("```")
        .removesuffix("```")
        .strip()
    )
    try:
        return json.loads(raw)["operations"]
    except (ValueError, KeyError, TypeError) as exc:
        raise ValueError(
            _("The agent's answer has no valid set of operations.")
        ) from exc


def plan(data, url, token):
    p, pid = data["provider"], data["project_id"]
    prompt = data["prompt"].strip()
    if not prompt or len(prompt) > 8000:
        raise ValueError(_("Write a command of up to 8000 characters."))
    rpc(
        url,
        token,
        dict(
            jsonrpc="2.0",
            id=1,
            method="initialize",
            params={
                "protocolVersion": "2025-03-26",
                "clientInfo": {"name": "tenetmap-panel", "version": "1"},
                "capabilities": {},
            },
        ),
    )
    rpc(url, token, dict(jsonrpc="2.0", method="notifications/initialized"))

    def call(tool, args):
        result = rpc(
            url,
            token,
            dict(
                jsonrpc="2.0",
                id=2,
                method="tools/call",
                params=dict(name=tool, arguments=args),
            ),
        )
        text = result["content"][0]["text"]
        if result.get("isError"):
            raise ValueError(text)
        return json.loads(text)

    old = (
        call("get_change_proposal", {"proposal_id": data["proposal_id"]})
        if data.get("proposal_id")
        else None
    )
    if data.get("project_name"):
        project = dict(id=pid, revision=0, nodes=[], edges=[])
    else:
        project = call("get_project_map", {"project_id": pid})
    if project["revision"] != data["base_revision"]:
        raise ValueError(
            _("The map has changed. Refresh the view before you repeat the command.")
        )
    ops = (
        demo_ops(project, data.get("selected"), prompt, data.get("parent_id"))
        if p == "Local demo"
        else plan_with_cli(
            p,
            dict(
                map=project, selected=data.get("selected"), parent_id=data.get("parent_id"), previous=old, prompt=prompt
            ),
        )
    )
    args = dict(
        project_id=pid, base_revision=project["revision"], operations=ops, reason=prompt
    )
    for k in ("proposal_id", "expected_version", "project_name"):
        if data.get(k) is not None:
            args[k] = data[k]
    return call("propose_map_change", args)


# The panel assistant: Claude or Codex run with the app's own MCP tools, so they can
# read the whole project, create tasks, ask questions and propose map drafts. Map
# changes still go through propose_map_change and wait for the owner's approval.

import threading
import time

ASSISTANT_LIMIT = 10 * 60
CONVERSATION_ID = re.compile(r"^[A-Za-z0-9_-]{1,64}$")
_runs = {}
_runs_lock = threading.Lock()

ASSISTANT_PROMPT = """You are the assistant in the Tenetmap app (the project map, its assumptions and tasks).
You talk with the owner of the project in the agent panel. You have the tools of the MCP server "tenetmap":
reading maps, diagrams, assumptions (get_rules, check_change), tasks, questions and drafts.
- Prepare map changes only through propose_map_change. It makes a draft that the owner
  reviews and approves. Never say that the map has already changed.
- You can create tasks with create_task, always anchored to elements of the map (anchors).
- Before a change, run check_change so that it does not break the binding assumptions.
- Do not claim tasks (claim_task) or report results unless the owner explicitly asks for it.
- Answer briefly, in the language of the owner's message. At the end, list the drafts and tasks
  you created, with their IDs.
"""


def _assistant_command(provider, binary, url, token, work, model=None):
    if provider == "Claude":
        config = os.path.join(work, "mcp.json")
        with open(os.open(config, os.O_WRONLY | os.O_CREAT, 0o600), "w") as f:
            json.dump({"mcpServers": {"tenetmap": {"type": "http", "url": url + "/mcp",
                                                     "headers": {"Authorization": "Bearer " + token}}}}, f)
        cmd = [binary, "-p", "--output-format", "stream-json", "--verbose",
               "--strict-mcp-config", "--mcp-config", config, "--tools", "",
               "--allowedTools", "mcp__tenetmap", "--append-system-prompt", ASSISTANT_PROMPT,
               "--no-session-persistence"]
        if model:
            cmd += ["--model", model]
        return cmd, {}
    cmd = [binary, "exec", "--json", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check",
           "-s", "read-only", "-c", "features.shell_tool=false", "-c", 'approval_policy="never"',
           "-c", f'mcp_servers.tenetmap.url="{url}/mcp"',
           "-c", 'mcp_servers.tenetmap.bearer_token_env_var="TENETMAP_PANEL_TOKEN"']
    if model:
        cmd += ["-m", model]
    return cmd + ["-"], {"TENETMAP_PANEL_TOKEN": token}


def _tool_name(name):
    for prefix in ("mcp__tenetmap__", "tenetmap."):
        if name.startswith(prefix):
            return name[len(prefix):]
    return name


def _result_ids(text):
    """Pull the id of a created draft or task out of an MCP tool result."""
    try:
        data = json.loads(text)
    except (TypeError, ValueError):
        return {}
    if not isinstance(data, dict):
        return {}
    if data.get("version") is not None and data.get("id") and data.get("project_id"):
        return {"draft": data["id"], "version": data["version"]}
    task = data.get("task") if isinstance(data.get("task"), dict) else data
    if task.get("id") and task.get("status") and "anchors" in task:
        return {"task": task["id"], "title": task.get("title") or task.get("label")}
    return {}


def _text_of(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "".join(part.get("text", "") for part in content if isinstance(part, dict))
    return ""


def parse_claude(line, pending):
    """Turn one stream-json line of Claude Code into panel events."""
    msg = json.loads(line)
    events = []
    kind = msg.get("type")
    if kind == "assistant":
        for part in msg.get("message", {}).get("content", []):
            if part.get("type") == "text" and part.get("text", "").strip():
                events.append(dict(kind="text", text=part["text"]))
            elif part.get("type") == "tool_use":
                pending[part.get("id")] = _tool_name(part.get("name", ""))
                events.append(dict(kind="tool", tool=_tool_name(part.get("name", "")), input=part.get("input") or {}))
    elif kind == "user":
        for part in msg.get("message", {}).get("content", []):
            if isinstance(part, dict) and part.get("type") == "tool_result":
                text = _text_of(part.get("content"))
                event = dict(kind="tool_result", tool=pending.pop(part.get("tool_use_id"), ""),
                             ok=not part.get("is_error"))
                if event["ok"]:
                    event.update(_result_ids(text))
                else:
                    event["error"] = text[:300]
                events.append(event)
    elif kind == "result":
        done = dict(kind="done", ok=not msg.get("is_error"), text=msg.get("result") or "")
        keys = ("input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")
        usage = {k: v for k, v in (msg.get("usage") or {}).items() if k in keys}
        if msg.get("total_cost_usd") is not None:
            usage["cost_usd"] = msg["total_cost_usd"]
        if usage:
            done["usage"] = usage
        events.append(done)
    return events


def parse_codex(line, pending):
    """Turn one `codex exec --json` line into panel events."""
    msg = json.loads(line)
    events = []
    kind = msg.get("type", "")
    item = msg.get("item") or {}
    if item.get("type") == "mcp_tool_call":
        tool = _tool_name(item.get("tool", ""))
        if kind == "item.started":
            events.append(dict(kind="tool", tool=tool, input=item.get("arguments") or {}))
        elif kind == "item.completed":
            result = item.get("result") or {}
            text = _text_of(result.get("content")) if isinstance(result, dict) else ""
            ok = item.get("status") != "failed" and not item.get("error")
            event = dict(kind="tool_result", tool=tool, ok=ok)
            if ok:
                event.update(_result_ids(text))
            else:
                event["error"] = str(item.get("error") or text)[:300]
            events.append(event)
    elif item.get("type") == "agent_message" and kind == "item.completed":
        pending["last"] = item.get("text", "")
        events.append(dict(kind="text", text=item.get("text", "")))
    elif kind == "turn.completed":
        done = dict(kind="done", ok=True, text="")
        if isinstance(msg.get("usage"), dict):
            done["usage"] = msg["usage"]
        events.append(done)
    elif kind == "error":
        # Codex reports retries as errors too; only turn.failed ends the turn.
        pending["error"] = str(msg.get("message") or "")
    elif kind == "turn.failed":
        error = msg.get("error") or {}
        text = error.get("message") if isinstance(error, dict) else None
        events.append(dict(kind="done", ok=False, text=str(text or pending.get("error") or _("Codex stopped working."))))
    return events


def _assistant_input(data, project):
    lines = []
    for turn in (data.get("conversation") or [])[-12:]:
        if isinstance(turn, dict) and turn.get("text"):
            who = "User" if turn.get("role") == "user" else "Assistant"
            lines.append(f"{who}: {str(turn['text'])[:4000]}")
    context = dict(project_id=project["id"], project_name=project.get("name"), revision=project.get("revision"),
                   selected_element=data.get("selected"), open_level=data.get("parent_id"))
    task = data.get("task")
    if isinstance(task, str) and CONVERSATION_ID.match(task):
        context["open_task"] = task  # the owner is looking at this task's window
    parts = ["Context in the app: " + json.dumps(context, ensure_ascii=False)]
    if lines:
        parts.append("The conversation so far:\n" + "\n".join(lines))
    parts.append("The user's new message:\n" + data["message"].strip())
    return "\n\n".join(parts)


def _finish(run, state, text=None):
    with _runs_lock:
        if run["state"] != "running":
            return
        run["state"] = state
        if text is not None:
            run["events"].append(dict(kind="done", ok=state == "done", text=text))


def _drive(run, cmd, env, prompt, work, parse):
    try:
        proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                text=True, cwd=work.name, env={**os.environ, **env})
    except OSError as exc:
        _finish(run, "failed", _("Could not start the program: {error}", error=exc))
        work.cleanup()
        return
    with _runs_lock:
        run["proc"] = proc
        cancelled = run["state"] != "running"
    if cancelled:  # Cancelled before the program even started.
        proc.kill()
    stderr = []
    threading.Thread(target=lambda: stderr.extend(proc.stderr), daemon=True).start()
    timer = threading.Timer(ASSISTANT_LIMIT, proc.kill)
    timer.start()
    try:
        try:
            proc.stdin.write(prompt)
            proc.stdin.close()
        except OSError:  # The program was stopped before it read the prompt.
            pass
        pending = {}
        for line in proc.stdout:
            if not line.strip():
                continue
            try:
                events = parse(line, pending)
            except (ValueError, AttributeError):
                continue
            with _runs_lock:
                for event in events:
                    if run["state"] != "running":
                        break
                    if event["kind"] == "done":
                        if not event["text"] and pending.get("last"):
                            event["text"] = pending["last"]
                        run["state"] = "done" if event["ok"] else "failed"
                    run["events"].append(event)
        code = proc.wait()
    finally:
        timer.cancel()
        work.cleanup()
    if code:
        detail = "".join(stderr).strip().splitlines()[-1:] or [""]
        _finish(run, "failed", (_("{provider} exited with code {code}.", provider=run["provider"], code=code)
                                + " " + detail[0][:200]).strip())
    else:
        _finish(run, "done", "")
    with _runs_lock:
        events = list(run["events"])
    try:
        import agent_usage
        agent_usage.record(run, events)
    except Exception:  # History is a convenience; a failed write must not break the panel.
        import traceback
        traceback.print_exc()


def _signed_in(provider):
    import agent_access
    for item in agent_access.status()["providers"]:
        if item["panel"] == provider:
            return item["subscription"]["signed_in"] or item["api_key"]["set"]
    return False


def start_assistant(data, url, token):
    provider = data.get("provider")
    if provider not in ("Claude", "Codex"):
        raise ValueError(_("The assistant works with Claude or Codex. The local demo only prepares drafts."))
    message = (data.get("message") or "").strip()
    if not message or len(message) > 8000:
        raise ValueError(_("Write a message of up to 8000 characters."))
    binary = shutil.which({"Codex": "codex", "Claude": "claude"}[provider])
    if not binary:
        raise ValueError(_("The server has no {provider} program. See the Agent access page.", provider=provider))
    if not _signed_in(provider):
        raise ValueError(_("{provider} is neither signed in nor has an API key. Sign it in on the Agent access page.",
                           provider=provider))
    import store
    project = next((p for p in store.projects() if p["id"] == data.get("project_id")), None)
    if not project:
        raise ValueError(_("The project was not found."))
    import agent_access
    conversation_id = data.get("conversation_id") or None
    if conversation_id is not None and not CONVERSATION_ID.match(str(conversation_id)):
        raise ValueError(_("Invalid conversation ID."))
    model = data.get("model") or None
    if model is not None and not agent_access.MODEL_ID.match(str(model)):
        raise ValueError(_("Invalid model name."))
    work = tempfile.TemporaryDirectory()
    cmd, env = _assistant_command(provider, binary, url, token, work.name, model)
    run_id = uuid.uuid4().hex[:12]
    run = dict(id=run_id, provider=provider, project_id=project["id"], state="running", model=model,
               conversation_id=conversation_id,
               message=message, events=[], started_at=int(time.time()), proc=None)
    with _runs_lock:
        for old in [k for k, v in _runs.items() if v["state"] != "running" and v["started_at"] < time.time() - 3600]:
            del _runs[old]
        _runs[run_id] = run
    parse = parse_claude if provider == "Claude" else parse_codex
    # The run keeps the language of this request for its messages.
    threading.Thread(target=contextvars.copy_context().run,
                     args=(_drive, run, cmd, env, _assistant_input(data, project), work, parse), daemon=True).start()
    return run_view(run_id)


def run_view(run_id, after=0):
    with _runs_lock:
        run = _runs.get(run_id)
        if not run:
            raise ValueError(_("This conversation with the agent was not found."))
        return dict(id=run["id"], provider=run["provider"], state=run["state"],
                    events=run["events"][int(after):], total=len(run["events"]), started_at=run["started_at"])


def cancel_assistant(run_id):
    with _runs_lock:
        run = _runs.get(run_id)
        if not run:
            raise ValueError(_("This conversation with the agent was not found."))
        if run["state"] == "running":
            run["state"] = "cancelled"
            run["events"].append(dict(kind="done", ok=False, text=_("Stopped at your request.")))
            proc = run.get("proc")
        else:
            proc = None
    if proc:
        proc.kill()
    return run_view(run_id)


def conversation_view(conversation_id):
    """The whole panel conversation: stored runs plus the ones still running in memory."""
    if not CONVERSATION_ID.match(str(conversation_id or "")):
        raise ValueError(_("Invalid conversation ID."))
    import agent_usage
    runs = {r["id"]: r for r in agent_usage.conversation(conversation_id)}
    with _runs_lock:
        for run in _runs.values():
            if run.get("conversation_id") == conversation_id and run["id"] not in runs:
                runs[run["id"]] = dict(id=run["id"], provider=run["provider"], model=run.get("model"),
                                       message=run.get("message"), state=run["state"],
                                       started_at=run["started_at"], events=list(run["events"]))
    return dict(id=conversation_id, runs=sorted(runs.values(), key=lambda r: r["started_at"]))
