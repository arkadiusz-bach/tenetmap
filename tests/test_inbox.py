"""The list of what waits for the owner across projects."""

import inbox
import server
import team
from tests.test_local_ui import LoopbackHTTPTest


class InboxHTTPTest(LoopbackHTTPTest):
    def test_drafts_results_task_changes_and_questions_wait_for_the_owner(self):
        state = self.request("/api/state")[2]
        pid = state["project"]["id"]
        status, _, answer = self.request("/api/inbox")
        self.assertEqual(status, 200, answer)
        before = answer["counts"].get(pid, 0)
        kinds = {item["kind"] for item in answer["items"]}
        self.assertLessEqual(kinds, {"draft", "result", "task_change", "question"})
        self.assertEqual(answer["total"], sum(answer["counts"].values()))

        node = state["project"]["nodes"][0]["id"]
        team.ask_owner(pid, "Codex", "Which bank do we use?", "req-1", element_id=node)
        after = inbox.waiting(team.owner_name())
        self.assertEqual(after["counts"][pid], before + 1)
        question = next(item for item in after["items"] if item["kind"] == "question" and item["label"] == "Which bank do we use?")
        self.assertEqual((question["project_id"], question["element_id"], question["actor"]), (pid, node, "Codex"))

        agent = {"Authorization": "Bearer " + server.secret("agent")}
        self.assertEqual(self.request("/api/inbox", headers=agent)[0], 403)
