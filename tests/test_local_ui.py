"""Integration tests for the browser and agent entry points on loopback HTTP."""
import json
import os
import tempfile
import threading
import unittest
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from pathlib import Path
from unittest.mock import patch

import server
from scripts.mcp_client import Client


class LoopbackHTTPTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        state = Path(temp.name)
        env = patch.dict(os.environ, {"MAP_DB": str(state / "map.sqlite3"), "no_proxy": "127.0.0.1"})
        env.start()
        self.addCleanup(env.stop)
        settings = patch.object(server, "STATE", state)
        settings.start()
        self.addCleanup(settings.stop)
        server.init()

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.addCleanup(self.httpd.server_close)
        self.origin = f"http://127.0.0.1:{self.httpd.server_port}"
        self.httpd.origin = self.origin
        thread = threading.Thread(target=self.httpd.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)

    def request(self, path, body=None, headers=None):
        headers = dict(headers or {})
        payload = None
        if body is not None:
            headers["Content-Type"] = "application/json"
            payload = json.dumps(body).encode()
        # A fresh connection without a cookie jar models a new browser session.
        conn = HTTPConnection("127.0.0.1", self.httpd.server_port, timeout=5)
        try:
            conn.request("GET" if body is None else "POST", path, body=payload, headers=headers)
            res = conn.getresponse()
            return res.status, res.headers, json.load(res)
        finally:
            conn.close()


class LocalInterfaceTest(LoopbackHTTPTest):
    def change(self, revision):
        return {
            "project_id": "orders",
            "base_revision": revision,
            "reason": "Complete the description of the cart check.",
            "operations": [
                {"op": "update", "kind": "node", "id": "cart", "values": {"description": "Check the items."}}
            ],
        }

    def test_browser_can_propose_and_approve_without_cookie(self):
        status, headers, state = self.request("/api/state")
        self.assertEqual(status, 200)
        self.assertTrue(state["reviewer"])
        self.assertNotIn("Set-Cookie", headers)
        rev = state["project"]["revision"]
        same_origin = {"Origin": self.origin}
        status, _, draft = self.request("/api/propose", self.change(rev), same_origin)
        self.assertEqual(status, 200, draft)
        self.assertEqual(draft["status"], "pending")
        decision = {"id": draft["id"], "version": draft["version"], "action": "approve"}

        for headers in (
            {},
            {"Origin": "http://example.invalid"},
            {"Origin": f"http://localhost:{self.httpd.server_port}"},
            {"Origin": self.origin, "Authorization": "Bearer " + server.secret("agent-b")},
        ):
            with self.subTest(origin=headers.get("Origin"), bearer="Authorization" in headers):
                status, _, _ = self.request("/api/decision", decision, headers)
                self.assertEqual(status, 403)

        self.assertEqual(self.request("/api/state")[2]["project"]["revision"], rev)
        status, headers, accepted = self.request("/api/decision", decision, same_origin)
        self.assertEqual(status, 200, accepted)
        self.assertEqual(accepted["status"], "approved")
        self.assertNotIn("Set-Cookie", headers)
        project = self.request("/api/state")[2]["project"]
        self.assertEqual(project["revision"], rev + 1)
        self.assertEqual(next(node for node in project["nodes"] if node["id"] == "cart")["description"], "Check the items.")

    def test_second_agent_requires_bearer_and_can_submit_for_review(self):
        call = {"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {}}
        status, headers, _ = self.request("/mcp", call, {"Origin": self.origin})
        self.assertEqual(status, 401)
        self.assertEqual(headers["WWW-Authenticate"], "Bearer")
        client = Client(self.origin + "/mcp", server.secret("agent-b"))
        client.initialize()
        project = client.call("get_project_map", {"project_id": "orders"})
        draft = client.call("propose_map_change", self.change(project["revision"]))
        self.assertEqual((draft["author"], draft["status"]), ("Claude MCP", "pending"))
        status, _, state = self.request("/api/state")
        self.assertEqual(status, 200)
        self.assertEqual(state["project"]["revision"], project["revision"])
        self.assertIn(draft["id"], [entry["id"] for entry in state["proposals"]])
