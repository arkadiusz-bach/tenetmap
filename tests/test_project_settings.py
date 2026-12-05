"""Project settings: the GitHub repositories of a project, over the same HTTP interface as the local browser."""

import project_settings
from tests.test_local_ui import LoopbackHTTPTest


class ProjectSettingsHTTPTest(LoopbackHTTPTest):
    def test_owner_lists_several_repositories_in_order(self):
        project = self.request("/api/state")[2]["project"]
        origin = {"Origin": self.origin}
        status, _, view = self.request("/api/project/settings?project=" + project["id"])
        self.assertEqual(status, 200, view)
        self.assertEqual(view["repos"], [])

        body = {"project_id": project["id"], "repos": [
            {"repo": "https://github.com/acme/orders-api.git", "purpose": "  The   service  ", "branch": "main"},
            {"repo": "acme/orders-web"},
        ]}
        self.assertEqual(self.request("/api/project/settings", body, {})[0], 403)
        status, _, saved = self.request("/api/project/settings", body, origin)
        self.assertEqual(status, 200, saved)
        self.assertEqual(saved["repos"], [
            {"repo": "acme/orders-api", "purpose": "The service", "branch": "main"},
            {"repo": "acme/orders-web", "purpose": "", "branch": ""},
        ])
        reordered = {**body, "repos": list(reversed(saved["repos"]))}
        self.request("/api/project/settings", reordered, origin)
        self.assertEqual([r["repo"] for r in project_settings.repos(project["id"])], ["acme/orders-web", "acme/orders-api"])
        self.assertEqual(self.request("/api/project/settings?project=missing")[0], 404)

    def test_wrong_entries_are_refused_and_nothing_changes(self):
        pid = self.request("/api/state")[2]["project"]["id"]
        origin = {"Origin": self.origin}
        self.request("/api/project/settings", {"project_id": pid, "repos": [{"repo": "acme/one"}]}, origin)
        for repos in (
            [{"repo": "not a repo"}],
            [{"repo": "acme/two"}, {"repo": "ACME/two"}],
            [{"repo": "acme/two", "branch": "bad..branch"}],
            [{"repo": "acme/two", "purpose": "x" * 201}],
            [{"repo": f"acme/r{i}"} for i in range(21)],
            "acme/two",
        ):
            with self.subTest(repos=repos):
                status, _, answer = self.request("/api/project/settings", {"project_id": pid, "repos": repos}, origin)
                self.assertEqual(status, 400, answer)
        self.assertEqual(project_settings.repos(pid), [{"repo": "acme/one", "purpose": "", "branch": ""}])

    def test_settings_go_with_a_deleted_project(self):
        project = self.request("/api/state")[2]["project"]
        origin = {"Origin": self.origin}
        self.request("/api/project/settings", {"project_id": project["id"], "repos": [{"repo": "acme/one"}]}, origin)
        body = {"project_id": project["id"], "expected_revision": project["revision"], "confirmed_name": project["name"]}
        self.assertEqual(self.request("/api/project/delete", body, origin)[0], 200)
        self.assertEqual(project_settings.repos(project["id"]), [])
