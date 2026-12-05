"""MCP 2026-07-28 (stateless) next to the 2025 protocol with initialize, over real loopback HTTP."""

import base64
import contextlib
import io
import json
import os
from pathlib import Path
import tempfile
import threading
import unittest
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from unittest.mock import patch

import mcp_transport
import server
from scripts import mcp_client
from scripts.mcp_client import Client

MODERN = "2026-07-28"
META = "io.modelcontextprotocol/"
# What Claude Code 2.1.334 sends first to an MCP server, captured on 4.12.2026.
CLAUDE_PROBE = {
    "jsonrpc": "2.0", "id": "server-discover-probe-1", "method": "server/discover",
    "params": {"_meta": {
        META + "protocolVersion": MODERN,
        META + "clientInfo": {"name": "claude-code", "title": "Claude Code", "version": "2.1.334"},
        META + "clientCapabilities": {"roots": {"listChanged": True}, "elicitation": {"form": {}, "url": {}},
                                      "extensions": {"io.modelcontextprotocol/tasks": {}}},
    }},
}


def stamped(method, params=None, request_id=1):
    meta = {META + "protocolVersion": MODERN, META + "clientCapabilities": {}}
    return {"jsonrpc": "2.0", "id": request_id, "method": method, "params": {**(params or {}), "_meta": meta}}


class MCPCase(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        env = patch.dict(os.environ, {"MAP_DB": str(root / "map.sqlite3"), "no_proxy": "127.0.0.1"})
        env.start()
        self.addCleanup(env.stop)
        settings = patch.object(server, "STATE", root)
        settings.start()
        self.addCleanup(settings.stop)
        server.init()

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(self.httpd.server_close)
        self.url = f"http://127.0.0.1:{self.httpd.server_port}"
        self.httpd.origin = self.url
        thread = threading.Thread(target=self.httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)
        self.token = server.secret("agent")

    def raw(self, body=None, headers=None, method="POST", path="/mcp", token=True):
        """(status, headers, parsed body or None) of one request."""
        sent = {"Authorization": "Bearer " + self.token} if token else {}
        if body is not None:
            sent["Content-Type"] = "application/json"
        sent.update(headers or {})
        conn = HTTPConnection("127.0.0.1", self.httpd.server_port, timeout=10)
        try:
            conn.request(method, path, body=None if body is None else json.dumps(body).encode(), headers=sent)
            response = conn.getresponse()
            data = response.read()
            return response.status, response.headers, json.loads(data) if data else None
        finally:
            conn.close()

    def modern(self, message, **headers):
        """A 2026-07-28 request with the standard headers taken from the body, overridable per test."""
        sent = {"MCP-Protocol-Version": MODERN, "Mcp-Method": message["method"]}
        if message["method"] == "tools/call":
            sent["Mcp-Name"] = message["params"]["name"]
        sent.update({key.replace("_", "-"): value for key, value in headers.items()})
        return self.raw(message, {key: value for key, value in sent.items() if value is not None})

    def client(self, protocol):
        client = Client(self.url + "/mcp", self.token, protocol)
        client.connect()
        return client


class ScenarioTest(MCPCase):
    """The acceptance scenario from docs/roadmap.md: both protocol versions pass the same client run."""

    def scenario(self, protocol):
        client = self.client(protocol)
        with contextlib.redirect_stdout(io.StringIO()) as out:
            mcp_client.demo(client)
        self.assertIn("Connected over MCP", out.getvalue())
        work = mcp_client.demo_work(client, "orders", "t-retry")
        self.assertEqual((work["owner"], work["result"]["status"]), ("Codex MCP", "review"))
        self.assertGreater(work["context_count"], 0)
        return client

    def test_2025_client_with_initialize(self):
        client = self.scenario(mcp_client.LEGACY)
        self.assertEqual(client.version, "2025-11-25")

    def test_2026_client_without_initialize(self):
        client = self.scenario(MODERN)
        self.assertEqual(client.server["supportedVersions"], ["2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"])


class ModernProtocolTest(MCPCase):
    def test_claude_code_probe_gets_the_server_description(self):
        status, headers, body = self.modern(CLAUDE_PROBE)
        self.assertEqual(status, 200, body)
        result = body["result"]
        self.assertEqual(body["id"], "server-discover-probe-1")
        self.assertIn(MODERN, result["supportedVersions"])
        self.assertIn("2025-11-25", result["supportedVersions"])
        self.assertEqual(result["capabilities"], {"tools": {}, "prompts": {}})
        self.assertIn("source of truth", result["instructions"])
        self.assertEqual((result["resultType"], result["ttlMs"], result["cacheScope"]), ("complete", 60_000, "private"))
        self.assertEqual(result["_meta"][META + "serverInfo"]["name"], "tenetmap")
        self.assertNotIn("Mcp-Session-Id", headers)

    def test_tools_work_without_initialize(self):
        status, _, body = self.modern(stamped("tools/list"))
        self.assertEqual(status, 200, body)
        self.assertIn("get_rules", [tool["name"] for tool in body["result"]["tools"]])
        self.assertEqual((body["result"]["resultType"], body["result"]["cacheScope"]), ("complete", "private"))
        status, _, body = self.modern(stamped("tools/call", {"name": "list_projects", "arguments": {}}, 2))
        self.assertEqual(status, 200, body)
        self.assertEqual(body["result"]["resultType"], "complete")
        self.assertIn("orders", body["result"]["content"][0]["text"])
        encoded = "=?base64?" + base64.b64encode(b"list_projects").decode() + "?="
        status, _, body = self.modern(stamped("tools/call", {"name": "list_projects", "arguments": {}}, 3),
                                      Mcp_Name=encoded)
        self.assertEqual(status, 200, body)

    def test_headers_must_match_the_body(self):
        call = stamped("tools/call", {"name": "list_projects", "arguments": {}})
        cases = [
            (dict(Mcp_Method=None), "Mcp-Method header is missing"),
            (dict(Mcp_Method="tools/list"), "Mcp-Method header value 'tools/list'"),
            (dict(Mcp_Name=None), "Mcp-Name header is missing"),
            (dict(Mcp_Name="get_rules"), "Mcp-Name header value 'get_rules'"),
            (dict(Mcp_Name="=?base64?@@@?="), "Mcp-Name header"),
            (dict(MCP_Protocol_Version=None), "MCP-Protocol-Version header is missing"),
            (dict(MCP_Protocol_Version="2025-11-25"), "MCP-Protocol-Version header value '2025-11-25'"),
        ]
        for headers, message in cases:
            with self.subTest(headers=headers):
                status, _, body = self.modern(call, **headers)
                self.assertEqual((status, body["error"]["code"]), (400, -32020), body)
                self.assertIn(message, body["error"]["message"])

    def test_malformed_meta_and_unknown_versions(self):
        bare = {"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {}}
        status, _, body = self.modern(bare)
        self.assertEqual((status, body["error"]["code"]), (400, -32602))
        no_capabilities = stamped("tools/list")
        del no_capabilities["params"]["_meta"][META + "clientCapabilities"]
        status, _, body = self.modern(no_capabilities)
        self.assertEqual((status, body["error"]["code"]), (400, -32602))
        self.assertIn("clientCapabilities", body["error"]["message"])

        status, _, body = self.raw(stamped("tools/list"), {"MCP-Protocol-Version": "1900-01-01",
                                                           "Mcp-Method": "tools/list"})
        self.assertEqual((status, body["error"]["code"]), (400, -32022))
        self.assertEqual(body["error"]["data"]["requested"], "1900-01-01")
        self.assertEqual(body["error"]["data"]["supported"][:2], [MODERN, "2025-11-25"])
        future = stamped("tools/list")
        future["params"]["_meta"][META + "protocolVersion"] = "2027-01-01"
        status, _, body = self.raw(future, {"Mcp-Method": "tools/list"})
        self.assertEqual((status, body["error"]["code"], body["error"]["data"]["requested"]), (400, -32022, "2027-01-01"))

    def test_unknown_methods_tools_and_notifications(self):
        status, _, body = self.modern(stamped("resources/list"))
        self.assertEqual((status, body["error"]["code"]), (404, -32601))
        status, _, body = self.modern(stamped("tools/call", {"name": "nope", "arguments": {}}))
        self.assertEqual((status, body["error"]["code"]), (400, -32602))
        notice = stamped("notifications/cancelled", {"requestId": 1})
        del notice["id"]
        status, _, body = self.modern(notice)
        self.assertEqual((status, body), (202, None))

    def test_token_is_still_required(self):
        status, headers, _ = self.raw(CLAUDE_PROBE, {"MCP-Protocol-Version": MODERN, "Mcp-Method": "server/discover"},
                                      token=False)
        self.assertEqual((status, headers["WWW-Authenticate"]), (401, "Bearer"))


class TransportTest(MCPCase):
    def test_2025_initialize_keeps_working_and_mints_no_session(self):
        status, headers, body = self.raw({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
            "protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}}})
        self.assertEqual((status, body["result"]["protocolVersion"]), (200, "2025-11-25"))
        self.assertNotIn("Mcp-Session-Id", headers)
        # A 2026 client that sends initialize anyway is answered by the 2025 rules.
        status, _, body = self.raw({"jsonrpc": "2.0", "id": 2, "method": "initialize",
                                    "params": {"protocolVersion": MODERN}}, {"MCP-Protocol-Version": MODERN})
        self.assertEqual((status, body["result"]["protocolVersion"]), (200, "2025-11-25"))
        status, _, body = self.raw({"jsonrpc": "2.0", "id": 3, "method": "tools/list"},
                                   {"MCP-Protocol-Version": "2025-06-18"})
        self.assertEqual(status, 200)
        self.assertNotIn("resultType", body["result"])

    def test_get_and_delete_on_the_endpoint_answer_405(self):
        self.assertEqual(self.raw(method="GET")[0], 405)
        self.assertEqual(self.raw(method="DELETE")[0], 405)

    def test_oauth_discovery_names_the_agent_token(self):
        for method, path in (("GET", "/.well-known/oauth-protected-resource/mcp"),
                             ("GET", "/.well-known/oauth-authorization-server"), ("POST", "/register")):
            with self.subTest(path=path):
                status, _, body = self.raw({} if method == "POST" else None, method=method, path=path, token=False)
                self.assertEqual(status, 404)
                self.assertIn("tenetmap connect", body["error"])

    def test_batches_are_rejected_in_both_eras(self):
        status, _, body = self.raw([stamped("tools/list")], {"MCP-Protocol-Version": MODERN, "Mcp-Method": "tools/list"})
        self.assertEqual((status, body["error"]["code"]), (400, -32600))

    def test_handle_http_reads_headers_case_insensitively(self):
        headers = {"mcp-protocol-version": MODERN, "mcp-method": "tools/list"}
        status, body = mcp_transport.handle_http(stamped("tools/list"), headers, "Codex MCP", self.url)
        self.assertEqual(status, 200, body)


if __name__ == "__main__":
    unittest.main()
