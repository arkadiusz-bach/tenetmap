package contract

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestHealthAndLocalOnly(t *testing.T) {
	r := get(t, "/healthz")
	if r.status != 200 || r.json(t)["status"] != "ok" {
		t.Fatalf("healthz: %d %s", r.status, r.raw)
	}
	// Requests addressed to another host are refused (DNS rebinding).
	if r := do(t, "GET", "/healthz", nil, map[string]string{"Host": "evil.example"}); r.status != 403 {
		t.Errorf("foreign Host: HTTP %d", r.status)
	}
}

func TestLocalInterfaceWritesNeedItsOriginAndNoToken(t *testing.T) {
	body := map[string]any{"action": "comment", "project_id": "orders", "task_id": "t-retry", "comment": "x"}
	cases := map[string]map[string]string{
		"no origin":      {},
		"foreign origin": {"Origin": "http://evil.example"},
		"agent token":    {"Origin": baseURL, "Authorization": "Bearer " + token(t, "agent")},
	}
	for name, headers := range cases {
		r := do(t, "POST", "/api/task", body, headers)
		if r.status != 403 {
			t.Errorf("%s: HTTP %d, want 403: %s", name, r.status, r.raw)
		}
	}
	// Owner-only reads refuse an agent token too.
	r := do(t, "GET", "/api/agents", nil, map[string]string{"Authorization": "Bearer " + token(t, "agent")})
	if r.status != 403 {
		t.Errorf("/api/agents with a token: HTTP %d", r.status)
	}
}

func TestStateOfTheSeededProject(t *testing.T) {
	s := state(t, "orders")
	project := obj(s["project"])
	if project["id"] != "orders" || project["name"] == "" {
		t.Fatalf("project: %v", sortedKeys(project))
	}
	for _, key := range []string{"nodes", "edges", "tasks", "history"} {
		if _, ok := project[key].([]any); !ok {
			t.Errorf("project.%s is not a list", key)
		}
	}
	if find(project["nodes"], "payment") == nil || find(project["tasks"], "t-retry") == nil {
		t.Errorf("seed lacks node payment or task t-retry")
	}
	if s["reviewer"] != true || s["me"] == nil {
		t.Errorf("reviewer/me: %v %v", s["reviewer"], s["me"])
	}
	if find(s["projects"], "orders") == nil {
		t.Errorf("projects: %v", s["projects"])
	}
	members := list(s["members"])
	agents := 0
	for _, m := range members {
		if obj(m)["kind"] == "agent" {
			agents++
		}
		if _, leaked := obj(m)["token"]; leaked {
			t.Errorf("member list leaks a token")
		}
	}
	if agents < 2 {
		t.Errorf("expected the built-in agent connections, got %d", agents)
	}
	providers := list(s["providers"])
	if len(providers) == 0 || providers[0] != "Local demo" {
		t.Errorf("providers: %v", providers)
	}
}

func TestRulesAndUnknownProject(t *testing.T) {
	rules := mustOK(t, get(t, "/api/rules?project=orders"))
	for _, key := range []string{"project_id", "name", "revision", "count", "rules"} {
		if _, ok := rules[key]; !ok {
			t.Errorf("rules lack %s", key)
		}
	}
	r := get(t, "/api/rules?project=no-such-project")
	if r.status < 400 || r.errorText(t) == "" {
		t.Errorf("unknown project: HTTP %d %s", r.status, r.raw)
	}
	// Errors come in the language the client asks for.
	pl := do(t, "GET", "/api/rules?project=no-such-project", nil, map[string]string{"Accept-Language": "pl"})
	if pl.errorText(t) == r.errorText(t) {
		t.Errorf("no Polish error: %s", pl.raw)
	}
}

func TestConnectionCheckDoesNotMarkUse(t *testing.T) {
	tok := token(t, "agent-b")
	r := do(t, "GET", "/api/connection", nil, map[string]string{"Authorization": "Bearer " + tok})
	first := mustOK(t, r)
	if first["name"] == nil || first["id"] == nil {
		t.Fatalf("connection: %v", first)
	}
	again := mustOK(t, do(t, "GET", "/api/connection", nil, map[string]string{"Authorization": "Bearer " + tok}))
	if fmt.Sprint(first["last_seen"]) != fmt.Sprint(again["last_seen"]) {
		t.Errorf("checking the token marked the connection as used")
	}
	if r := do(t, "GET", "/api/connection", nil, map[string]string{"Authorization": "Bearer nope"}); r.status != 401 {
		t.Errorf("unknown token: HTTP %d", r.status)
	}
}

// An agent drafts a change, the owner approves it, the map's revision moves on and the hooks tell a running
// session that the rules changed.
func TestDraftApprovalAndRuleHooks(t *testing.T) {
	c := connectMCP(t, token(t, "agent"), modern)
	session := map[string]any{"session_id": "contract-s1", "hook_event_name": "SessionStart"}
	hook := func(event string, body map[string]any) reply {
		return do(t, "POST", "/api/hook/"+event+"?project=orders&client=claude", body, map[string]string{"Origin": baseURL})
	}
	start := hook("session-start", session)
	if start.status != 200 {
		t.Fatalf("session-start: %d %s", start.status, start.raw)
	}
	before := mustOK(t, get(t, "/api/rules?project=orders"))
	revision := int(before["revision"].(float64))

	change := map[string]any{
		"project_id": "orders", "base_revision": revision, "reason": "Contract: a binding rule about retries.",
		"operations": []any{map[string]any{"op": "add", "kind": "node", "id": "contract-rule",
			"values": map[string]any{"label": "Retries are idempotent", "type": "assumption", "x": 900, "y": 40,
				"description": "A retried payment never charges twice."}}},
	}
	// A draft of an existing project belongs to an open task: without task_id it is refused.
	if text := c.mustFail("propose_map_change", change); !strings.Contains(text, "task_id") {
		t.Errorf("a draft without task_id was not refused for it: %q", text)
	}
	c.must("create_task", map[string]any{"project_id": "orders", "task_id": "contract-rules",
		"label": "Contract: retries", "anchors": []any{"payment"}, "description": "Goal.", "criteria": "Accepted when done."})
	change["task_id"] = "contract-rules"
	draft := c.must("propose_map_change", change)
	id, _ := draft["id"].(string)
	if id == "" || draft["version"] == nil {
		t.Fatalf("draft: %v", draft)
	}
	// The agent cannot approve its own draft: approving is the local interface's job.
	r := do(t, "POST", "/api/decision", map[string]any{"id": id, "version": draft["version"], "action": "approve"},
		map[string]string{"Origin": baseURL, "Authorization": "Bearer " + token(t, "agent")})
	if r.status != 403 {
		t.Errorf("agent approval: HTTP %d", r.status)
	}
	// A change of binding rules needs an explicit confirmation.
	if r := ui(t, "/api/decision", map[string]any{"id": id, "version": draft["version"], "action": "approve"}); r.status == 200 {
		t.Errorf("a change of rules was approved without confirm_rules")
	}
	decided := ui(t, "/api/decision", map[string]any{"id": id, "version": draft["version"], "action": "approve",
		"confirm_rules": true})
	if decided.status != 200 {
		t.Fatalf("approve: %d %s", decided.status, decided.raw)
	}
	after := mustOK(t, get(t, "/api/rules?project=orders"))
	if int(after["revision"].(float64)) <= revision {
		t.Errorf("revision did not move: %v -> %v", revision, after["revision"])
	}
	if !strings.Contains(mustJSON(after["rules"]), "contract-rule") {
		t.Errorf("the new rule is not among the rules: %v", after["rules"])
	}
	prompt := hook("prompt", map[string]any{"session_id": "contract-s1", "prompt": "Change how payments retry",
		"hook_event_name": "UserPromptSubmit"})
	if prompt.status != 200 || !strings.Contains(string(prompt.raw), "Retries are idempotent") {
		t.Errorf("prompt hook does not bring the changed rule: %d %s", prompt.status, prompt.raw)
	}
	status := mustOK(t, get(t, "/api/hook/status?project=orders"))
	if !strings.Contains(mustJSON(status["sessions"]), "contract-s1") {
		t.Errorf("hook status lacks the session: %v", status)
	}
	// A draft based on an old revision of a changed part is still accepted as a draft, not applied.
	stale := c.must("list_change_proposals", map[string]any{"project_id": "orders"})
	if !strings.Contains(mustJSON(stale), id) {
		t.Errorf("list_change_proposals lacks the approved draft")
	}
}

// The work on a task: create, claim (only one agent wins), log, result, owner's acceptance.
func TestTaskLifecycle(t *testing.T) {
	a := connectMCP(t, token(t, "agent"), modern)
	b := connectMCP(t, token(t, "agent-b"), legacy)
	if text := a.mustFail("create_task", map[string]any{"project_id": "orders", "task_id": "contract-t0", "label": "No anchor",
		"anchors": []any{}}); text == "" {
		t.Errorf("a task without anchors needs a reason")
	}
	task := a.must("create_task", map[string]any{"project_id": "orders", "task_id": "contract-t1",
		"label": "Contract task", "anchors": []any{"payment"}, "description": "Goal.", "criteria": "Accepted when done.",
		"checklist": []any{"one", "two"}, "priority": "high"})
	if task["status"] != "todo" || task["id"] != "contract-t1" {
		t.Fatalf("create_task: %v", task)
	}
	claimed := a.must("claim_task", map[string]any{"project_id": "orders", "task_id": "contract-t1"})
	if claimed["status"] != "in_progress" || claimed["owner"] == nil {
		t.Fatalf("claim_task: %v", claimed)
	}
	if text := b.mustFail("claim_task", map[string]any{"project_id": "orders", "task_id": "contract-t1"}); text == "" {
		t.Errorf("second claim gave no reason")
	}
	a.must("claim_task", map[string]any{"project_id": "orders", "task_id": "contract-t1"}) // repeat is fine
	a.must("comment_task", map[string]any{"project_id": "orders", "task_id": "contract-t1", "comment": "Did a step.",
		"kind": "progress", "minutes": 5})
	blocked := a.must("update_task", map[string]any{"project_id": "orders", "task_id": "contract-t1", "status": "blocked",
		"note": "Waiting."})
	if blocked["status"] != "blocked" {
		t.Errorf("update_task blocked: %v", blocked["status"])
	}
	a.must("update_task", map[string]any{"project_id": "orders", "task_id": "contract-t1", "status": "in_progress"})
	got := a.must("get_task", map[string]any{"project_id": "orders", "task_id": "contract-t1"})
	if !strings.Contains(mustJSON(got), "Did a step.") {
		t.Errorf("get_task lacks the log entry")
	}
	// A rule that changed after the claim stops the result until the agent has read it.
	rules := mustOK(t, get(t, "/api/rules?project=orders"))
	draft := a.must("propose_map_change", map[string]any{"project_id": "orders", "base_revision": rules["revision"],
		"task_id": "contract-t1", "reason": "Contract: a rule during work.", "operations": []any{map[string]any{"op": "add", "kind": "node",
			"id": "contract-rule-2", "values": map[string]any{"label": "Refunds need a reason", "type": "assumption",
				"x": 900, "y": 160}}}})
	mustOK(t, ui(t, "/api/decision", map[string]any{"id": draft["id"], "version": draft["version"], "action": "approve",
		"confirm_rules": true}))
	submit := map[string]any{"project_id": "orders", "task_id": "contract-t1", "result": "Done the contract task.",
		"request_id": "contract-r1", "code": map[string]any{"commits": []any{"abc1234 Do it"}, "summary": "Tests pass."}}
	if text := a.mustFail("record_result", submit); !strings.Contains(text, "Refunds need a reason") &&
		!strings.Contains(text, "contract-rule-2") {
		t.Errorf("record_result does not name the changed rule: %s", text)
	}
	now := mustOK(t, get(t, "/api/rules?project=orders"))
	submit["rules_revision"] = now["revision"]
	a.must("record_result", submit)
	a.must("record_result", submit) // the same request_id is a safe retry
	in := find(obj(state(t, "orders")["project"])["tasks"], "contract-t1")
	if in["status"] != "review" {
		t.Fatalf("after record_result: %v", in["status"])
	}
	// Only the owner accepts; a request for changes needs feedback.
	if r := ui(t, "/api/task", map[string]any{"action": "review", "project_id": "orders", "task_id": "contract-t1",
		"decision": "request_changes"}); r.status == 200 {
		t.Errorf("request_changes without feedback was accepted")
	}
	mustOK(t, ui(t, "/api/task", map[string]any{"action": "review", "project_id": "orders", "task_id": "contract-t1",
		"decision": "accept"}))
	done := find(obj(state(t, "orders")["project"])["tasks"], "contract-t1")
	if done["status"] != "done" {
		t.Errorf("after accept: %v", done["status"])
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	doc := mustOK(t, get(t, "/api/project/export?project=orders"))
	project := obj(doc["project"])
	if project["id"] != "orders" {
		t.Fatalf("export: %v", sortedKeys(doc))
	}
	if strings.Contains(mustJSON(doc), token(t, "agent")) {
		t.Fatalf("the export holds a token")
	}
	dry := mustOK(t, ui(t, "/api/project/import?as=contract-copy&dry_run=1", doc))
	if dry["project_id"] != "contract-copy" {
		t.Errorf("dry run: %v", dry)
	}
	if r := get(t, "/api/rules?project=contract-copy"); r.status == 200 {
		t.Errorf("a dry run created the project")
	}
	info := mustOK(t, ui(t, "/api/project/import?as=contract-copy", doc))
	for _, key := range []string{"project_id", "name", "revision", "nodes", "edges", "tasks", "drafts", "pending", "history",
		"results", "new_draft_ids"} {
		if _, ok := info[key]; !ok {
			t.Errorf("import info lacks %s", key)
		}
	}
	copy := obj(state(t, "contract-copy")["project"])
	if len(list(copy["nodes"])) != len(list(project["nodes"])) || len(list(copy["edges"])) != len(list(project["edges"])) {
		t.Errorf("the copy differs: %d/%d nodes", len(list(copy["nodes"])), len(list(project["nodes"])))
	}
	if r := ui(t, "/api/project/import?as=contract-copy", doc); r.status == 200 {
		t.Errorf("importing over an existing project was accepted")
	}
	files := mustOK(t, get(t, "/api/project/export/files?project=orders"))
	names := obj(files["files"])
	if _, ok := names["project.json"]; !ok {
		t.Errorf("export files lack project.json: %v", sortedKeys(names))
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(names["project.json"].(string)), &back); err != nil || obj(back["project"])["id"] != "orders" {
		t.Errorf("project.json is not the export: %v", err)
	}
}

func TestCheckChange(t *testing.T) {
	r := get(t, "/api/check?project=orders&text=retry+payment")
	data := mustOK(t, r)
	if r.header.Get("X-Tenetmap-Revision") == "" || data["rules"] == nil {
		t.Errorf("check: headers %v body %v", r.header, sortedKeys(data))
	}
	md := get(t, "/api/check?project=orders&text=retry+payment&format=md")
	if md.status != 200 || !strings.HasPrefix(md.header.Get("Content-Type"), "text/markdown") {
		t.Errorf("check as Markdown: %d %s", md.status, md.header.Get("Content-Type"))
	}
}
