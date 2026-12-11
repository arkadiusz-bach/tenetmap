package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func newAuthTestServer(t *testing.T, multitenant bool) *Server {
	t.Helper()
	store.Close()
	dir := t.TempDir()
	t.Setenv("MAP_STATE_DIR", dir)
	t.Setenv("MAP_DB", filepath.Join(dir, "map.sqlite3"))
	t.Setenv("TENETMAP_GITHUB", "off")
	s := New(".", 8765)
	cfg := auth.Config{
		Modes:             []auth.Mode{auth.ModeDatabase},
		MultiTenant:       multitenant,
		Issuer:            "http://127.0.0.1:8765",
		AccessTTL:         15 * time.Minute,
		RefreshTTL:        24 * time.Hour,
		InvitationTTL:     24 * time.Hour,
		DefaultTenantName: "Default Workspace",
	}
	s.AuthConfig = &cfg
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Auth.Close()
		store.Close()
	})
	return s
}

func authCall(s *Server, method, path, bearer string, body any) (int, map[string]any, http.Header) {
	var rBody []byte
	if body != nil {
		rBody, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, bytes.NewReader(rBody))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Origin", "http://127.0.0.1:8765")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Header()
}

func TestServerAuthEndToEndMultiTenantRBACAndMCP(t *testing.T) {
	s := newAuthTestServer(t, true)

	// 1. Unauthenticated /api/state returns 401
	code, _, _ := authCall(s, http.MethodGet, "/api/state", "", nil)
	if code != 401 {
		t.Fatalf("expected 401 unauthenticated, got %d", code)
	}

	// 2. Public config, setup status, OAuth2 metadata & JWKS are accessible
	code, setupStatus, _ := authCall(s, http.MethodGet, "/api/auth/setup/status", "", nil)
	if code != 200 || setupStatus["needs_setup"] != true || setupStatus["has_super_admin"] != false {
		t.Fatalf("unexpected /api/auth/setup/status: %d %#v", code, setupStatus)
	}
	code, cfgBody, _ := authCall(s, http.MethodGet, "/api/auth/config", "", nil)
	if code != 200 || cfgBody["enabled"] != true || cfgBody["multitenant"] != true || cfgBody["needs_setup"] != true {
		t.Fatalf("unexpected /api/auth/config: %d %#v", code, cfgBody)
	}
	code, jwksBody, _ := authCall(s, http.MethodGet, "/.well-known/jwks.json", "", nil)
	if code != 200 || jwksBody["keys"] == nil {
		t.Fatalf("expected 200 JWKS, got %d %#v", code, jwksBody)
	}
	code, metaBody, _ := authCall(s, http.MethodGet, "/.well-known/oauth-authorization-server", "", nil)
	if code != 200 || metaBody["token_endpoint"] == nil {
		t.Fatalf("expected 200 OAuth metadata, got %d %#v", code, metaBody)
	}

	// 3. Initial super_admin setup returns access + refresh tokens AND sets both HttpOnly cookies
	code, setupBody, hdrs := authCall(s, http.MethodPost, "/api/auth/setup", "", map[string]any{
		"email":          "super@corp.io",
		"name":           "Super Admin",
		"password":       "superpassword1",
		"workspace_name": "Corp Default",
	})
	if code != 200 {
		t.Fatalf("setup failed: %d %#v", code, setupBody)
	}
	if len(hdrs.Values("Set-Cookie")) != 2 {
		t.Fatalf("expected 2 Set-Cookie headers (access + refresh), got %v", hdrs.Values("Set-Cookie"))
	}
	code, setupStatusAfter, _ := authCall(s, http.MethodGet, "/api/auth/setup/status", "", nil)
	if code != 200 || setupStatusAfter["needs_setup"] != false || setupStatusAfter["has_super_admin"] != true {
		t.Fatalf("unexpected /api/auth/setup/status after setup: %d %#v", code, setupStatusAfter)
	}
	// Repeating /api/auth/setup must fail with 409 Conflict
	code, _, _ = authCall(s, http.MethodPost, "/api/auth/setup", "", map[string]any{
		"email":    "second@corp.io",
		"name":     "Second",
		"password": "superpassword1",
	})
	if code != 409 {
		t.Fatalf("expected 409 on repeated setup, got %d", code)
	}
	saToken := setupBody["access_token"].(string)

	// 4. Create tenant "beta" and switch into it, then create a project in "beta"
	code, tenBody, _ := authCall(s, http.MethodPost, "/api/auth/tenants", saToken, map[string]any{
		"name": "Beta LLC",
		"slug": "beta",
	})
	if code != 201 {
		t.Fatalf("create tenant failed: %d %#v", code, tenBody)
	}
	betaID := tenBody["tenant"].(map[string]any)["id"].(string)

	code, swBody, _ := authCall(s, http.MethodPost, "/api/auth/switch-tenant", saToken, map[string]any{
		"tenant_id": betaID,
	})
	if code != 200 {
		t.Fatalf("switch tenant failed: %d %#v", code, swBody)
	}
	saBetaToken := swBody["access_token"].(string)

	// Create project "beta-app" while in Beta tenant
	code, propBody, _ := authCall(s, http.MethodPost, "/api/propose", saBetaToken, map[string]any{
		"project_id":    "beta-app",
		"base_revision": 0,
		"project_name":  "Beta App",
		"reason":        "init",
		"operations": []any{
			map[string]any{"op": "add", "kind": "node", "id": "system", "values": map[string]any{"label": "System", "type": "group", "x": 0, "y": 0}},
		},
	})
	if code != 200 {
		t.Fatalf("propose new project failed: %d %#v", code, propBody)
	}
	code, _, _ = authCall(s, http.MethodPost, "/api/decision", saBetaToken, map[string]any{
		"id":      propBody["id"],
		"version": propBody["version"],
		"action":  "approve",
	})
	if code != 200 {
		t.Fatalf("approve new project failed: %d", code)
	}

	// Verify /api/state in Beta sees ONLY beta-app (not default tenant's "orders"!)
	code, stateBeta, _ := authCall(s, http.MethodGet, "/api/state", saBetaToken, nil)
	if code != 200 {
		t.Fatalf("state failed: %d", code)
	}
	projs := stateBeta["projects"].([]any)
	if len(projs) != 1 || projs[0].(map[string]any)["id"] != "beta-app" {
		t.Fatalf("expected only beta-app in beta tenant, got %#v", projs)
	}

	// 5. Create a Read-only user in Beta and verify GET succeeds while POST write returns 403
	code, _, _ = authCall(s, http.MethodPost, "/api/auth/users", saBetaToken, map[string]any{
		"email":    "reader@beta.io",
		"name":     "Beta Reader",
		"password": "readpassword1",
		"role":     "read",
	})
	if code != 201 {
		t.Fatalf("create reader failed: %d", code)
	}
	code, tokBody, _ := authCall(s, http.MethodPost, "/oauth/token", "", map[string]any{
		"grant_type": "password",
		"username":   "reader@beta.io",
		"password":   "readpassword1",
		"tenant":     "beta",
	})
	if code != 200 {
		t.Fatalf("oauth password grant failed: %d %#v", code, tokBody)
	}
	readerToken := tokBody["access_token"].(string)

	code, _, _ = authCall(s, http.MethodGet, "/api/state?project=beta-app", readerToken, nil)
	if code != 200 {
		t.Fatalf("reader GET state should succeed, got %d", code)
	}
	code, _, _ = authCall(s, http.MethodPost, "/api/task", readerToken, map[string]any{
		"project_id": "beta-app",
		"action":     "create",
		"label":      "Should fail",
	})
	if code != 403 {
		t.Fatalf("reader POST task must return 403, got %d", code)
	}

	// 6. Agent self-registration + MCP read-only enforcement
	code, regTokBody, _ := authCall(s, http.MethodPost, "/api/auth/agent-registrations", saBetaToken, map[string]any{
		"project_id":   "beta-app",
		"name":         "Beta CI Reg",
		"role":         "read",
		"auto_approve": true,
	})
	if code != 201 {
		t.Fatalf("create agent reg token failed: %d %#v", code, regTokBody)
	}
	regTok := regTokBody["token"].(string)

	code, agentRegBody, _ := authCall(s, http.MethodPost, "/api/auth/agents/register", "", map[string]any{
		"registration_token": regTok,
		"name":               "Claude · Beta",
		"agent_type":         "claude",
	})
	if code != 201 {
		t.Fatalf("agent self-register failed: %d %#v", code, agentRegBody)
	}
	agentKey := agentRegBody["api_key"].(string)

	// /api/connection recognizes Agent API key
	code, connBody, _ := authCall(s, http.MethodGet, "/api/connection", agentKey, nil)
	if code != 200 || connBody["name"] != "Claude · Beta" || connBody["role"] != "read" {
		t.Fatalf("unexpected /api/connection for API key: %d %#v", code, connBody)
	}

	// MCP read tool succeeds on beta-app
	mcpRead := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "get_rules",
			"arguments": map[string]any{"project_id": "beta-app"},
		},
	}
	code, _, _ = authCall(s, http.MethodPost, "/mcp", agentKey, mcpRead)
	if code != 200 {
		t.Fatalf("read-only agent MCP get_rules should succeed, got %d", code)
	}

	// MCP write tool fails with 403 for read-only agent!
	mcpWrite := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "create_task",
			"arguments": map[string]any{"project_id": "beta-app", "label": "Denied"},
		},
	}
	code, _, _ = authCall(s, http.MethodPost, "/mcp", agentKey, mcpWrite)
	if code != 403 {
		t.Fatalf("read-only agent MCP create_task must return 403, got %d", code)
	}

	// MCP access to another tenant's project ("orders") fails with 403!
	mcpCrossTenant := map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "get_rules",
			"arguments": map[string]any{"project_id": "orders"},
		},
	}
	code, _, _ = authCall(s, http.MethodPost, "/mcp", agentKey, mcpCrossTenant)
	if code != 403 {
		t.Fatalf("cross-tenant MCP access must return 403, got %d", code)
	}

	// 7. Audit log HTTP query & CSV export
	code, auditBody, _ := authCall(s, http.MethodGet, "/api/auth/audit?limit=50", saBetaToken, nil)
	if code != 200 {
		t.Fatalf("audit query failed: %d %#v", code, auditBody)
	}
	events := auditBody["events"].([]any)
	if len(events) < 3 {
		t.Fatalf("expected at least 3 audit events, got %d", len(events))
	}

	// Reader cannot query full workspace audit, only /api/auth/audit/me
	code, _, _ = authCall(s, http.MethodGet, "/api/auth/audit", readerToken, nil)
	if code != 403 {
		t.Fatalf("reader must get 403 on workspace audit, got %d", code)
	}
	code, myAudit, _ := authCall(s, http.MethodGet, "/api/auth/audit/me", readerToken, nil)
	if code != 200 || len(myAudit["events"].([]any)) == 0 {
		t.Fatalf("reader should see own login history in /api/auth/audit/me: %d %#v", code, myAudit)
	}

	// CSV export
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/auth/audit/export?format=csv", nil)
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Authorization", "Bearer "+saBetaToken)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "agent.registered") {
		t.Fatalf("expected CSV export with agent.registered, got %d %s", rec.Code, rec.Body.String())
	}
}

// An agent's API key with API write access still never closes a task with a result: only a person does (T-15).
func TestAnAgentKeyNeverClosesATaskWithAResult(t *testing.T) {
	s := newAuthTestServer(t, false)
	code, setup, _ := authCall(s, http.MethodPost, "/api/auth/setup", "", map[string]any{
		"email": "owner@corp.io", "name": "Owner", "password": "ownerpassword1",
	})
	if code != 200 {
		t.Fatalf("setup: %d %#v", code, setup)
	}
	owner := setup["access_token"].(string)
	code, created, _ := authCall(s, http.MethodPost, "/api/auth/api-keys", owner, map[string]any{
		"project_id": "orders", "name": "Claude · orders", "agent_type": "claude", "role": "write",
	})
	if code != 201 {
		t.Fatalf("api key: %d %#v", code, created)
	}
	agent := created["api_key"].(string)
	body := map[string]any{"project_id": "orders", "action": "close", "task_id": "t-retry", "result": "Done."}
	code, refused, _ := authCall(s, http.MethodPost, "/api/task", agent, body)
	if code != 403 || refused["error"] != "Only a person closes a task with a result." {
		t.Fatalf("an agent's key closed a task: %d %#v", code, refused)
	}
	code, closed, _ := authCall(s, http.MethodPost, "/api/task", owner, body)
	if code != 200 || closed["status"] != "done" || closed["result"] != "Done." || closed["accepted_by"] != "Owner" {
		t.Fatalf("the owner's close: %d %#v", code, closed)
	}
}

// Canceling and deleting a task are a person's decisions too: an agent's key with API write access gets a refusal,
// and the owner still does both (t-cli-zadania).
func TestAnAgentKeyNeverCancelsOrDeletesATask(t *testing.T) {
	s := newAuthTestServer(t, false)
	code, setup, _ := authCall(s, http.MethodPost, "/api/auth/setup", "", map[string]any{
		"email": "owner@corp.io", "name": "Owner", "password": "ownerpassword1",
	})
	if code != 200 {
		t.Fatalf("setup: %d %#v", code, setup)
	}
	owner := setup["access_token"].(string)
	code, created, _ := authCall(s, http.MethodPost, "/api/auth/api-keys", owner, map[string]any{
		"project_id": "orders", "name": "Claude · orders", "agent_type": "claude", "role": "write",
	})
	if code != 201 {
		t.Fatalf("api key: %d %#v", code, created)
	}
	agent := created["api_key"].(string)
	cancel := map[string]any{"project_id": "orders", "action": "move", "task_id": "t-retry", "status": "canceled",
		"feedback": "Not needed."}
	code, refused, _ := authCall(s, http.MethodPost, "/api/task", agent, cancel)
	if code != 403 || refused["error"] != "Only a person cancels a task." {
		t.Fatalf("an agent's key canceled a task: %d %#v", code, refused)
	}
	remove := map[string]any{"project_id": "orders", "action": "delete", "task_id": "t-retry"}
	code, refused, _ = authCall(s, http.MethodPost, "/api/task", agent, remove)
	if code != 403 || refused["error"] != "Only a person deletes a task." {
		t.Fatalf("an agent's key deleted a task: %d %#v", code, refused)
	}
	code, canceled, _ := authCall(s, http.MethodPost, "/api/task", owner, cancel)
	if code != 200 || canceled["status"] != "canceled" {
		t.Fatalf("the owner cancels: %d %#v", code, canceled)
	}
	code, deleted, _ := authCall(s, http.MethodPost, "/api/task", owner, remove)
	if code != 200 {
		t.Fatalf("the owner deletes: %d %#v", code, deleted)
	}
}

// cookieCall is authCall from a signed-in browser: the session cookies instead of a Bearer token.
func cookieCall(s *Server, method, path string, cookies []string, body any) (int, map[string]any) {
	rBody, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, bytes.NewReader(rBody))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Origin", "http://127.0.0.1:8765")
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.Header.Add("Cookie", strings.SplitN(c, ";", 2)[0])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// With logging in on, an agent's API key with the role write and API write access writes drafts, but the decisions
// on drafts and results stay a person's (TEN-89): a person signed in with the role write still makes them.
func TestAnAgentKeyNeverDecidesOnADraftOrAResult(t *testing.T) {
	s := newAuthTestServer(t, false)
	code, setup, _ := authCall(s, http.MethodPost, "/api/auth/setup", "", map[string]any{
		"email": "owner@corp.io", "name": "Owner", "password": "ownerpassword1",
	})
	if code != 200 {
		t.Fatalf("setup: %d %#v", code, setup)
	}
	owner := setup["access_token"].(string)
	code, created, _ := authCall(s, http.MethodPost, "/api/auth/api-keys", owner, map[string]any{
		"project_id": "orders", "name": "Claude · orders", "agent_type": "claude", "role": "write",
	})
	if code != 201 {
		t.Fatalf("api key: %d %#v", code, created)
	}
	agent := created["api_key"].(string)
	code, _, _ = authCall(s, http.MethodPost, "/api/auth/users", owner, map[string]any{
		"email": "writer@corp.io", "name": "Writer", "password": "writerpassword1", "role": "write",
	})
	if code != 201 {
		t.Fatalf("writer: %d", code)
	}
	code, _, hdrs := authCall(s, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "writer@corp.io", "password": "writerpassword1",
	})
	writer := hdrs.Values("Set-Cookie")
	if code != 200 || len(writer) == 0 {
		t.Fatalf("the writer signs in: %d %v", code, writer)
	}
	refused := func(what string, code int, answer map[string]any, message string) {
		t.Helper()
		if code != 403 || answer["error"] != message {
			t.Fatalf("%s with an agent's key: %d %#v", what, code, answer)
		}
	}

	// A draft of the map: the agent writes it, but approves, rejects and asks for changes on it never.
	data, err := store.MapData(context.Background(), "orders")
	if err != nil {
		t.Fatal(err)
	}
	code, draft, _ := authCall(s, http.MethodPost, "/api/propose", agent, map[string]any{
		"project_id": "orders", "task_id": "t-retry", "base_revision": data.Value("revision"), "reason": "Rename the first step",
		"operations": []any{map[string]any{"op": "update", "kind": "node", "id": "order",
			"values": map[string]any{"label": "A new order"}}},
	})
	if code != 200 {
		t.Fatalf("the agent writes a draft: %d %#v", code, draft)
	}
	for _, action := range []string{"approve", "request_changes", "reject"} {
		code, answer, _ := authCall(s, http.MethodPost, "/api/decision", agent, map[string]any{
			"id": draft["id"], "version": draft["version"], "action": action, "feedback": "Fine.", "confirm_rules": true,
		})
		refused("/api/decision "+action, code, answer, "Only a person decides on a draft.")
	}
	if prop, err := store.Proposal(context.Background(), draft["id"], nil, false); err != nil ||
		prop.Value("status") != "pending" {
		t.Fatalf("the draft after the agent's decisions: %v %v", prop, err)
	}
	code, answer := cookieCall(s, http.MethodPost, "/api/decision", writer, map[string]any{
		"id": draft["id"], "version": draft["version"], "action": "approve",
	})
	if code != 200 || answer["status"] != "approved" {
		t.Fatalf("the writer approves the draft: %d %#v", code, answer)
	}

	// A result in To review: neither the action review nor a move on the board decides it for an agent.
	for _, decision := range []string{"accept", "request_changes"} {
		code, answer, _ := authCall(s, http.MethodPost, "/api/task", agent, map[string]any{
			"project_id": "orders", "action": "review", "task_id": "t-copy", "decision": decision, "feedback": "Fix it.",
		})
		refused("review "+decision, code, answer, "Only a person accepts a result or asks for changes.")
	}
	for _, status := range []string{"done", "in_progress"} {
		code, answer, _ := authCall(s, http.MethodPost, "/api/task", agent, map[string]any{
			"project_id": "orders", "action": "move", "task_id": "t-copy", "status": status, "feedback": "Fix it.",
		})
		refused("a move to "+status, code, answer, "Only a person accepts a result or asks for changes.")
	}
	code, answer, _ = authCall(s, http.MethodPost, "/api/task", agent, map[string]any{
		"project_id": "orders", "action": "accept_change", "task_id": "t-copy", "proposal_id": "p-1",
	})
	refused("accept_change", code, answer, "Only a person decides on a proposed change of a task.")
	// The agent's own board moves that decide nothing still work.
	code, answer, _ = authCall(s, http.MethodPost, "/api/task", agent, map[string]any{
		"project_id": "orders", "action": "move", "task_id": "t-retry", "status": "backlog",
	})
	if code != 200 || answer["status"] != "backlog" {
		t.Fatalf("the agent moves a task in todo: %d %#v", code, answer)
	}
	code, answer = cookieCall(s, http.MethodPost, "/api/task", writer, map[string]any{
		"project_id": "orders", "action": "review", "task_id": "t-copy", "decision": "accept",
	})
	if code != 200 || answer["status"] != "done" || answer["accepted_by"] != "Writer" {
		t.Fatalf("the writer accepts the result: %d %#v", code, answer)
	}

	// The System: a draft from an agent's key, but no approval at once, neither by PUT nor by moving into the System.
	code, answer, _ = authCall(s, http.MethodPut, "/api/projects/orders/units", agent, map[string]any{
		"units": map[string]any{}, "approve": true,
	})
	refused("PUT units with approve", code, answer, "Only a person approves a draft.")
	code, answer, _ = authCall(s, http.MethodPost, "/api/projects/orders/units/migrate", agent, map[string]any{
		"approve": true,
	})
	refused("units/migrate with approve", code, answer, "Only a person approves a draft.")

	// A key without API write access writes nothing through the routes of the System view either.
	code, created, _ = authCall(s, http.MethodPost, "/api/auth/api-keys", owner, map[string]any{
		"project_id": "orders", "name": "Codex · orders", "agent_type": "codex", "role": "write",
		"scopes": []any{"mcp"},
	})
	if code != 201 {
		t.Fatalf("an MCP-only key: %d %#v", code, created)
	}
	code, answer, _ = authCall(s, http.MethodPut, "/api/projects/orders/units", created["api_key"].(string),
		map[string]any{"units": map[string]any{}})
	refused("PUT units with an MCP-only key", code, answer, "This API key does not include API write access.")
}
