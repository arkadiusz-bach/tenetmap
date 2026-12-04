#!/usr/bin/env python3
"""Independent command-line MCP client for the local prototype (standard library)."""

import argparse
import base64
import json
import os
from pathlib import Path
import re
import sys
from urllib.error import HTTPError, URLError
from urllib.request import build_opener, HTTPRedirectHandler, Request
from uuid import uuid4


LEGACY = "2025-11-25"  # starts with initialize
MODERN = "2026-07-28"  # stateless: version, capabilities and method travel with every request
META = "io.modelcontextprotocol/"
CLIENT_INFO = {"name": "tenetmap-demo-client", "version": "0.1.0"}


def header_value(text):
    """A plain header value, or the =?base64?...?= form MCP 2026-07-28 uses for anything else."""
    if re.fullmatch(r"[A-Za-z0-9_.:/-]+", text):
        return text
    return "=?base64?" + base64.b64encode(text.encode()).decode() + "?="


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Client:
    def __init__(self, url, token, protocol=LEGACY):
        self.url = url.rstrip("/")
        if not self.url.endswith("/mcp"):
            self.url += "/mcp"
        self.token = token
        self.protocol = protocol
        self.opener = build_opener(NoRedirect)
        self.sequence = 0
        self.version = None
        self.session = None
        self.server = None

    def send(self, method, params, *, notify=False):
        headers = {
            "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
            "Authorization": f"Bearer {self.token}",
        }
        if self.protocol == MODERN:
            params = {**params, "_meta": {**params.get("_meta", {}), META + "protocolVersion": MODERN,
                                          META + "clientCapabilities": {}, META + "clientInfo": CLIENT_INFO}}
            headers.update({"MCP-Protocol-Version": MODERN, "Mcp-Method": method})
            if method == "tools/call":
                headers["Mcp-Name"] = header_value(params["name"])
        elif self.version:
            headers["MCP-Protocol-Version"] = self.version
        if self.session:
            headers["Mcp-Session-Id"] = self.session
        message = {"jsonrpc": "2.0", "method": method, "params": params}
        if not notify:
            self.sequence += 1
            message["id"] = self.sequence
        request = Request(self.url, data=json.dumps(message).encode(), headers=headers)
        try:
            with self.opener.open(request, timeout=15) as response:
                if method == "initialize":
                    self.session = response.headers.get("Mcp-Session-Id")
                if notify:
                    if response.status != 202:
                        raise ValueError(f"{method}: expected HTTP 202, received {response.status}")
                    return None
                reply = json.load(response)
        except HTTPError as error:
            detail = error.read(2048).decode(errors="replace")
            raise ValueError(f"HTTP {error.code} {detail}") from error
        if reply.get("id") != self.sequence or reply.get("jsonrpc") != "2.0":
            raise ValueError("Invalid MCP response id or JSON-RPC version")
        if "error" in reply:
            raise ValueError(reply["error"]["message"])
        return reply["result"]

    def initialize(self):
        info = self.send("initialize", {
            "protocolVersion": "2025-11-25", "capabilities": {},
            "clientInfo": {"name": "tenetmap-demo-client", "version": "0.1.0"},
        })
        if info["protocolVersion"] not in ("2025-11-25", "2025-06-18", "2025-03-26"):
            raise ValueError(f"Unsupported protocol version {info['protocolVersion']}")
        self.version = info["protocolVersion"]
        self.send("notifications/initialized", {}, notify=True)

    def discover(self):
        """MCP 2026-07-28: no handshake, server/discover only tells what the server supports."""
        info = self.send("server/discover", {})
        if MODERN not in info.get("supportedVersions", []):
            raise ValueError(f"The server does not support MCP {MODERN}: {info.get('supportedVersions')}")
        self.version, self.server = MODERN, info

    def connect(self):
        return self.discover() if self.protocol == MODERN else self.initialize()

    def call(self, name, arguments):
        result = self.send("tools/call", {"name": name, "arguments": arguments})
        content = result["content"][0]["text"]
        if result.get("isError"):
            raise ValueError(f"{name}: {content}")
        return json.loads(content)


def add_node(node_id, label, node_type, x):
    return {"op": "add", "kind": "node", "id": node_id,
            "values": {"label": label, "type": node_type, "x": x, "y": 120}}


def add_edge(edge_id, source, target, label):
    return {"op": "add", "kind": "edge", "id": edge_id,
            "values": {"source": source, "target": target, "label": label}}


def demo(client):
    suffix = uuid4().hex[:8]
    project_id = f"requests-{suffix}"
    tools = client.send("tools/list", {})["tools"]
    print(f"Connected over MCP. Tools available: {len(tools)}.")
    operations = [
        add_node("start", "New request", "start", 60),
        add_node("finish", "Closed", "end", 660),
        add_edge("handle", "start", "finish", "Finish handling"),
    ]
    first = client.call("propose_map_change", {
        "project_id": project_id, "project_name": f"Request handling · {suffix}", "base_revision": 0,
        "reason": "Create a diagram of request handling.", "operations": operations,
    })
    revised = [
        operations[0], add_node("handling", "Review", "action", 360), operations[1],
        add_edge("handle", "start", "handling", "Accept"),
        add_edge("close", "handling", "finish", "Finish handling"),
    ]
    second = client.call("propose_map_change", {
        "project_id": project_id, "project_name": first["project_name"], "base_revision": 0,
        "reason": "Show the review as a step before closing.",
        "proposal_id": first["id"], "expected_version": first["version"], "operations": revised,
    })
    print(f"New diagram, draft v{first['version']} → v{second['version']}: {second['review_url']}")

    accepted = client.call("get_project_map", {"project_id": "orders"})
    context = client.call("get_element_context", {"project_id": "orders", "element_id": "e-declined"})
    edge = next(e for e in accepted["edges"] if e["id"] == "e-declined")
    change = client.call("propose_map_change", {
        "project_id": "orders", "base_revision": accepted["revision"],
        "reason": "Make the condition for a declined payment precise.",
        "operations": [{"op": "update", "kind": "edge", "id": edge["id"], "values": {
            "condition": edge.get("condition", "") + " The operator gave the reason for the refusal.",
        }}],
    })
    readback = client.call("get_change_proposal", {"proposal_id": change["id"]})
    if not context or readback["status"] != "pending":
        raise ValueError("Unexpected result of the MCP check")
    print(f"Change to the map {accepted['name']}: {readback['review_url']}")
    return None


def demo_work(client, project_id, task_id):
    tools = client.send("tools/list", {})["tools"]
    arguments = {"project_id": project_id, "task_id": task_id}
    task_list = client.call("list_work", {"project_id": project_id})
    target = next((task for task in task_list if task["id"] == task_id), None)
    if not target:
        raise ValueError(f"No task {task_id}")
    context = [client.call("get_element_context", {"project_id": project_id, "element_id": anchor})
               for anchor in target.get("anchors", [])]
    claimed = client.call("claim_task", arguments)
    key = uuid4().hex
    payload = {**arguments, "result": "The test client read the context of the task and checked its anchors.",
               "request_id": key}
    result = client.call("record_result", payload)
    client.call("record_result", payload)
    return {"tools": len(tools), "context_count": len(context), "owner": claimed["owner"], "result": result}


def main():
    parser = argparse.ArgumentParser(description="Test client of the MCP server of Tenetmap")
    parser.add_argument("--url", default=os.environ.get("MAP_URL", "http://127.0.0.1:8765/mcp"))
    default_dir = Path(__file__).resolve().parents[1] / ".local"
    default_token = Path(os.environ.get("MAP_STATE_DIR", default_dir)) / "agent.token"
    parser.add_argument("--token-file", type=Path, help=f"token file (default: {default_token})")
    parser.add_argument("--protocol", choices=[MODERN, LEGACY], default=MODERN,
                        help=f"MCP version: {MODERN} without initialize or {LEGACY} with initialize "
                             "(default: %(default)s)")
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("list", help="print the names and schemas of the tools")
    call = commands.add_parser("call", help="call a tool with JSON arguments (or '-' to read them from stdin)")
    call.add_argument("name")
    call.add_argument("arguments", nargs="?", default="{}")
    commands.add_parser("demo", help="create and revise a draft of a new diagram and propose a payment change")
    work = commands.add_parser("demo-work", help="claim a task and record its result over MCP")
    work.add_argument("--project", default="orders")
    work.add_argument("--task", default="t-retry")
    args = parser.parse_args()
    token = None if args.token_file else os.environ.get("MAP_AGENT_TOKEN")
    token = token or (args.token_file or default_token).read_text().strip()
    if not token:
        raise ValueError("The agent token is empty")
    client = Client(args.url, token, args.protocol)
    client.connect()
    if args.command == "demo":
        return demo(client)
    if args.command == "demo-work":
        result = demo_work(client, args.project, args.task)
    elif args.command == "list":
        result = client.send("tools/list", {})
    else:
        raw = sys.stdin.read() if args.arguments == "-" else args.arguments
        result = client.call(args.name, json.loads(raw))
    print(json.dumps(result, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, URLError, ValueError, KeyError) as error:
        sys.exit(f"MCP client error: {error}")
