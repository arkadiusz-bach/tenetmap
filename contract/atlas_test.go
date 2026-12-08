package contract

import (
	"os"
	"strings"
	"testing"
)

// needAtlas skips the test on another server without the Atlas tools; the server built from this repository has them.
func needAtlas(t *testing.T, c *mcp) {
	t.Helper()
	for _, tool := range list(c.send("tools/list", map[string]any{})["tools"]) {
		if obj(tool)["name"] == "wiki" {
			return
		}
	}
	if os.Getenv("TENETMAP_CONTRACT_SERVER") != "" || os.Getenv("TENETMAP_CONTRACT_URL") != "" {
		t.Skip("this server has no Atlas tools")
	}
	t.Fatal("the server built from this repository lists no wiki tool: Atlas is off")
}

// Knowledge agents keep: a wiki page is saved, read and found; a handoff left with a result is handed to whoever
// reads the task next.
func TestAgentsKeepAndHandOverKnowledge(t *testing.T) {
	a := connectMCP(t, token(t, "agent"), modern)
	needAtlas(t, a)

	saved := a.must("wiki", map[string]any{"project_id": "orders", "action": "save", "slug": "contract-retries",
		"title": "Contract retries", "content": "A declined payment is retried with a zephyrine backoff.",
		"base_version": 0})
	if saved["slug"] != "contract-retries" || saved["version"] != float64(1) {
		t.Fatalf("wiki save: %v", saved)
	}
	page := a.must("wiki", map[string]any{"project_id": "orders", "action": "get", "slug": "contract-retries"})
	if page["title"] != "Contract retries" || !strings.Contains(page["body"].(string), "zephyrine backoff") ||
		page["revisionCount"] != float64(1) {
		t.Fatalf("wiki get: %v", page)
	}
	found := a.must("wiki", map[string]any{"project_id": "orders", "action": "search", "query": "zephyrine"})
	if hits := list(found["hits"]); len(hits) != 1 || obj(hits[0])["entityId"] != "contract-retries" {
		t.Fatalf("wiki search: %v", found)
	}

	created := a.must("create_task", map[string]any{"project_id": "orders", "task_id": "contract-kb1",
		"label": "Contract handoff", "anchors": []any{"payment"}})
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("create_task: %v", created)
	}
	a.must("claim_task", map[string]any{"project_id": "orders", "task_id": id})
	// Other tests change the rules; the result names the revision this agent has read.
	rules := mustOK(t, get(t, "/api/rules?project=orders"))
	handoff := "Next: check that a refund stops the retries."
	result := a.must("record_result", map[string]any{"project_id": "orders", "task_id": id,
		"result": "Retries back off.", "request_id": "contract-kb1-r1", "rules_revision": rules["revision"],
		"code": map[string]any{"commits": []any{"abc1234 Back off"}, "summary": "Tests pass."}, "handoff": handoff})
	memoryID, _ := result["handoff_memory_id"].(string)
	if memoryID == "" {
		t.Fatalf("record_result with a handoff: %v", result)
	}

	task := a.must("get_task", map[string]any{"project_id": "orders", "task_id": id})
	note := find(obj(task["knowledge"])["notes"], memoryID)
	if note == nil || note["category"] != "handoff" || note["content"] != handoff || note["taskId"] != id {
		t.Fatalf("get_task does not hand over the handoff %s: %v", memoryID, task["knowledge"])
	}
}
