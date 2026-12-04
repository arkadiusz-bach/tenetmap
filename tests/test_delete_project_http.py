"""Delete a project through the same HTTP interface as the local browser."""

import server
from tests.test_local_ui import LoopbackHTTPTest


class DeleteProjectHTTPTest(LoopbackHTTPTest):
    def test_local_owner_can_confirm_and_remove_last_project(self):
        state = self.request("/api/state")[2]
        project = state["project"]
        path = "/api/project/delete"
        origin = {"Origin": self.origin}
        body = {"project_id": project["id"], "expected_revision": project["revision"], "confirmed_name": project["name"]}

        for headers in ({}, {"Origin": "http://example.invalid"}, {**origin, "Authorization": "Bearer " + server.secret("agent")}):
            with self.subTest(headers=list(headers)):
                self.assertEqual(self.request(path, body, headers)[0], 403)
        self.assertEqual(self.request(path, {**body, "confirmed_name": "Another project"}, origin)[0], 400)
        self.assertEqual(self.request(path, {k: v for k, v in body.items() if k != "confirmed_name"}, origin)[0], 400)
        self.assertEqual(self.request(path, {**body, "expected_revision": project["revision"] + 1}, origin)[0], 409)
        self.assertEqual(self.request("/api/state")[2]["project"]["id"], project["id"])

        status, _, result = self.request(path, body, origin)
        self.assertEqual(status, 200, result)
        self.assertEqual(result["deleted_id"], project["id"])
        status, _, refreshed = self.request("/api/state?project=orders&since=" + str(state["generation"]))
        self.assertEqual(status, 200)
        self.assertIsNone(refreshed["project"])
        self.assertEqual(refreshed["projects"], [])
        self.assertGreater(refreshed["generation"], state["generation"])
        self.assertEqual(self.request(path, body, origin)[0], 404)
