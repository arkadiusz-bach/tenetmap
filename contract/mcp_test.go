package contract

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"
)

const (
	legacy = "2025-11-25" // starts with initialize
	modern = "2026-07-28" // stateless: version, capabilities and method travel with every request
	meta   = "io.modelcontextprotocol/"
)

type mcp struct {
	t        *testing.T
	token    string
	protocol string
	seq      int
	version  string
	session  string
}

func connectMCP(t *testing.T, token, protocol string) *mcp {
	t.Helper()
	c := &mcp{t: t, token: token, protocol: protocol}
	if protocol == modern {
		info := c.send("server/discover", map[string]any{})
		versions, _ := info["supportedVersions"].([]any)
		found := false
		for _, v := range versions {
			found = found || v == modern
		}
		if !found {
			t.Fatalf("server/discover does not list %s: %v", modern, info)
		}
		c.version = modern
		return c
	}
	info := c.send("initialize", map[string]any{"protocolVersion": legacy, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "contract", "version": "1"}})
	c.version, _ = info["protocolVersion"].(string)
	if c.version != legacy {
		t.Fatalf("initialize: protocol %v", info["protocolVersion"])
	}
	if status, _ := c.raw("notifications/initialized", map[string]any{}, true); status != 202 {
		t.Fatalf("notifications/initialized: HTTP %d", status)
	}
	return c
}

// raw sends one JSON-RPC message and returns the HTTP status and the decoded reply.
func (c *mcp) raw(method string, params map[string]any, notify bool) (int, map[string]any) {
	c.t.Helper()
	headers := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		"Authorization": "Bearer " + c.token}
	if c.protocol == modern {
		p := map[string]any{}
		for k, v := range params {
			p[k] = v
		}
		p["_meta"] = map[string]any{meta + "protocolVersion": modern, meta + "clientCapabilities": map[string]any{},
			meta + "clientInfo": map[string]any{"name": "contract", "version": "1"}}
		params = p
		headers["MCP-Protocol-Version"] = modern
		headers["Mcp-Method"] = method
		if method == "tools/call" {
			headers["Mcp-Name"] = params["name"].(string)
		}
	} else if c.version != "" {
		headers["MCP-Protocol-Version"] = c.version
	}
	if c.session != "" {
		headers["Mcp-Session-Id"] = c.session
	}
	message := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if !notify {
		c.seq++
		message["id"] = c.seq
	}
	data, _ := json.Marshal(message)
	req, _ := http.NewRequest("POST", baseURL+"/mcp", bytes.NewReader(data))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if method == "initialize" {
		c.session = resp.Header.Get("Mcp-Session-Id")
	}
	var out map[string]any
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &out); err != nil {
			c.t.Fatalf("%s: HTTP %d, not JSON: %s", method, resp.StatusCode, body)
		}
	}
	return resp.StatusCode, out
}

func (c *mcp) send(method string, params map[string]any) map[string]any {
	c.t.Helper()
	status, reply := c.raw(method, params, false)
	if status != 200 {
		c.t.Fatalf("%s: HTTP %d %v", method, status, reply)
	}
	if reply["jsonrpc"] != "2.0" || reply["id"] != float64(c.seq) {
		c.t.Fatalf("%s: bad JSON-RPC envelope %v", method, reply)
	}
	if e, ok := reply["error"]; ok {
		c.t.Fatalf("%s: error %v", method, e)
	}
	return obj(reply["result"])
}

// call calls a tool and returns its JSON result, or the error text with ok false.
func (c *mcp) call(name string, args map[string]any) (map[string]any, string, bool) {
	c.t.Helper()
	result := c.send("tools/call", map[string]any{"name": name, "arguments": args})
	content := list(result["content"])
	if len(content) == 0 {
		c.t.Fatalf("%s: no content: %v", name, result)
	}
	text, _ := obj(content[0])["text"].(string)
	if result["isError"] == true {
		return nil, text, false
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		// Some tools answer with a list or text; wrap it.
		var any_ any
		if json.Unmarshal([]byte(text), &any_) == nil {
			return map[string]any{"value": any_}, text, true
		}
		return map[string]any{"text": text}, text, true
	}
	return v, text, true
}

func (c *mcp) must(name string, args map[string]any) map[string]any {
	c.t.Helper()
	v, text, ok := c.call(name, args)
	if !ok {
		c.t.Fatalf("%s failed: %s", name, text)
	}
	return v
}

func (c *mcp) mustFail(name string, args map[string]any) string {
	c.t.Helper()
	_, text, ok := c.call(name, args)
	if ok {
		c.t.Fatalf("%s should fail, got %s", name, text)
	}
	return text
}

// The tools agents rely on. A new tool may appear; none of these may disappear.
var requiredTools = []string{
	"list_projects", "list_project_diagrams", "get_project", "get_project_level", "get_rules", "check_change",
	"get_element_context", "list_work", "get_task", "create_task", "claim_task", "update_task", "comment_task",
	"list_mentions", "ack_mention", "check_item", "record_result", "link_pull_request", "propose_task_change",
	"get_inbox", "list_reviews", "get_review_brief", "submit_review", "ask_owner", "get_question",
	"list_questions", "propose_change", "get_change_proposal", "list_change_proposals",
}

// The former names of tools (assumption z-mcp): agents with older instructions still call them, so tools/call
// takes them, while tools/list shows only the current names.
var formerTools = map[string]string{"get_project_map": "get_project", "get_submap": "get_project_level",
	"propose_map_change": "propose_change"}

func TestMCPBothProtocolsListTheTools(t *testing.T) {
	for _, protocol := range []string{legacy, modern} {
		t.Run(protocol, func(t *testing.T) {
			c := connectMCP(t, token(t, "agent"), protocol)
			tools := list(c.send("tools/list", map[string]any{})["tools"])
			names := map[string]map[string]any{}
			for _, x := range tools {
				names[obj(x)["name"].(string)] = obj(x)
			}
			for _, want := range requiredTools {
				tool, ok := names[want]
				if !ok {
					t.Errorf("tool %s is missing", want)
					continue
				}
				schema := obj(tool["inputSchema"])
				if schema["type"] != "object" || tool["description"] == "" {
					t.Errorf("tool %s has no object schema or description", want)
				}
			}
			for former, current := range formerTools {
				if _, listed := names[former]; listed {
					t.Errorf("tools/list shows the former name %s of %s", former, current)
				}
			}
			args := map[string]any{"project_id": "orders"}
			for _, pair := range [][2]string{{"get_project_map", "get_project"}, {"get_submap", "get_project_level"}} {
				if a, b := mustJSON(c.must(pair[0], args)), mustJSON(c.must(pair[1], args)); a != b {
					t.Errorf("%s and %s answer differently:\n%s\n%s", pair[0], pair[1], a, b)
				}
			}
			projects := c.must("list_projects", map[string]any{})
			if !strings.Contains(mustJSON(projects), `"orders"`) {
				t.Errorf("list_projects without orders: %v", projects)
			}
		})
	}
}

func TestMCPRefusesMissingAndUnknownTokens(t *testing.T) {
	for _, tok := range []string{"", "not-a-token"} {
		headers := map[string]string{"Accept": "application/json, text/event-stream", "MCP-Protocol-Version": modern,
			"Mcp-Method": "tools/list"}
		if tok != "" {
			headers["Authorization"] = "Bearer " + tok
		}
		r := do(t, "POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": map[string]any{}}, headers)
		if r.status != 401 {
			t.Errorf("token %q: HTTP %d, want 401: %s", tok, r.status, r.raw)
		}
	}
}

func TestMCPUnknownToolAndMethod(t *testing.T) {
	c := connectMCP(t, token(t, "agent"), modern)
	status, reply := c.raw("no/such/method", map[string]any{}, false)
	if status == 200 && reply["error"] == nil {
		t.Errorf("unknown method answered without an error: %v", reply)
	}
	status, reply = c.raw("tools/call", map[string]any{"name": "no_such_tool", "arguments": map[string]any{}}, false)
	if e := obj(reply["error"]); e["code"] != float64(-32602) {
		t.Errorf("unknown tool: HTTP %d %v, want JSON-RPC error -32602", status, reply)
	}
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func sortedKeys(m map[string]any) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
