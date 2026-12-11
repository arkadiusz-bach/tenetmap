// Package mcpclient is a small, independent MCP client of the Tenetmap server, for trying the server by hand
// (cmd/mcp-client) and for the end-to-end check (tests/e2e). It speaks MCP 2026-07-28, stateless, and 2025-11-25,
// which starts with initialize.
package mcpclient

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

const (
	Legacy = "2025-11-25" // starts with initialize
	Modern = "2026-07-28" // stateless: version, capabilities and method travel with every request
	meta   = "io.modelcontextprotocol/"
)

func clientInfo() jsonval.Dict {
	return jsonval.NewDict("name", "tenetmap-demo-client", "version", "0.1.0")
}

var plainHeader = regexp.MustCompile(`^[A-Za-z0-9_.:/-]+$`)

// headerValue is a plain header value, or the =?base64?...?= form MCP 2026-07-28 uses for anything else.
func headerValue(text string) string {
	if plainHeader.MatchString(text) {
		return text
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(text)) + "?="
}

// Client talks to one server with one agent token.
type Client struct {
	url, token, protocol string
	sequence             int64
	version, session     string
	http                 *http.Client
}

// New is a client of the server at url (with or without /mcp at the end).
func New(url, token, protocol string) *Client {
	url = strings.TrimRight(url, "/")
	if !strings.HasSuffix(url, "/mcp") {
		url += "/mcp"
	}
	return &Client{url: url, token: token, protocol: protocol, http: &http.Client{Timeout: 15 * time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Send sends one JSON-RPC request (or a notification) and returns its result.
func (c *Client) Send(method string, params jsonval.Dict, notify bool) (jsonval.Dict, error) {
	if params == nil {
		params = ojson.NewObject()
	}
	headers := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		"Authorization": "Bearer " + c.token}
	if c.protocol == Modern {
		m, _ := params.Value("_meta").(jsonval.Dict)
		withMeta := ojson.NewObject()
		if m != nil {
			for _, k := range m.Keys() {
				withMeta.Set(k, m.Value(k))
			}
		}
		withMeta.Set(meta+"protocolVersion", Modern).Set(meta+"clientCapabilities", ojson.NewObject()).
			Set(meta+"clientInfo", clientInfo())
		copied := ojson.NewObject()
		for _, k := range params.Keys() {
			copied.Set(k, params.Value(k))
		}
		params = copied.Set("_meta", withMeta)
		headers["MCP-Protocol-Version"] = Modern
		headers["Mcp-Method"] = method
		if method == "tools/call" {
			headers["Mcp-Name"] = headerValue(jsonval.Str(params.Value("name")))
		}
	} else if c.version != "" {
		headers["MCP-Protocol-Version"] = c.version
	}
	if c.session != "" {
		headers["Mcp-Session-Id"] = c.session
	}
	message := jsonval.NewDict("jsonrpc", "2.0", "method", method, "params", params)
	if !notify {
		c.sequence++
		message.Set("id", c.sequence)
	}
	req, err := http.NewRequest(http.MethodPost, c.url, bytes.NewReader([]byte(ojson.DumpsCompact(message))))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, strings.ToValidUTF8(string(detail), "�"))
	}
	if method == "initialize" {
		c.session = resp.Header.Get("Mcp-Session-Id")
	}
	if notify {
		if resp.StatusCode != http.StatusAccepted {
			return nil, fmt.Errorf("%s: expected HTTP 202, received %d", method, resp.StatusCode)
		}
		return nil, nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	value, err := ojson.LoadsPy(body)
	if err != nil {
		return nil, err
	}
	reply, _ := value.(jsonval.Dict)
	if reply == nil || !jsonval.Equal(reply.Value("id"), c.sequence) || reply.Value("jsonrpc") != "2.0" {
		return nil, errors.New("invalid MCP response id or JSON-RPC version")
	}
	if e, ok := reply.Value("error").(jsonval.Dict); ok {
		return nil, errors.New(jsonval.Str(e.Value("message")))
	}
	result, _ := reply.Value("result").(jsonval.Dict)
	return result, nil
}

// Connect starts the conversation: server/discover for MCP 2026-07-28, initialize for the older version.
func (c *Client) Connect() error {
	if c.protocol == Modern {
		info, err := c.Send("server/discover", nil, false)
		if err != nil {
			return err
		}
		versions, _ := info.Value("supportedVersions").([]any)
		if !slices.Contains(versions, any(Modern)) {
			return fmt.Errorf("the server does not support MCP %s: %v", Modern, versions)
		}
		c.version = Modern
		return nil
	}
	info, err := c.Send("initialize", jsonval.NewDict("protocolVersion", Legacy, "capabilities", ojson.NewObject(),
		"clientInfo", clientInfo()), false)
	if err != nil {
		return err
	}
	version := jsonval.Str(info.Value("protocolVersion"))
	if !slices.Contains([]string{"2025-11-25", "2025-06-18", "2025-03-26"}, version) {
		return fmt.Errorf("unsupported protocol version %s", version)
	}
	c.version = version
	_, err = c.Send("notifications/initialized", nil, true)
	return err
}

// Call calls a tool and returns the JSON it answered.
func (c *Client) Call(name string, arguments jsonval.Dict) (any, error) {
	if arguments == nil {
		arguments = ojson.NewObject()
	}
	result, err := c.Send("tools/call", jsonval.NewDict("name", name, "arguments", arguments), false)
	if err != nil {
		return nil, err
	}
	content, _ := result.Value("content").([]any)
	if len(content) == 0 {
		return nil, fmt.Errorf("%s: no content", name)
	}
	text := jsonval.Str(content[0].(jsonval.Dict).Value("text"))
	if jsonval.Truthy(result.Value("isError")) {
		return nil, fmt.Errorf("%s: %s", name, text)
	}
	return ojson.LoadsPy([]byte(text))
}

// Tools lists the tools of the server.
func (c *Client) Tools() ([]any, error) {
	result, err := c.Send("tools/list", nil, false)
	if err != nil {
		return nil, err
	}
	tools, _ := result.Value("tools").([]any)
	return tools, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func addNode(id, label, kind string, x int64) jsonval.Dict {
	return jsonval.NewDict("op", "add", "kind", "node", "id", id,
		"values", jsonval.NewDict("label", label, "type", kind, "x", x, "y", int64(120)))
}

func addEdge(id, source, target, label string) jsonval.Dict {
	return jsonval.NewDict("op", "add", "kind", "edge", "id", id,
		"values", jsonval.NewDict("source", source, "target", target, "label", label))
}

func dict(v any) jsonval.Dict {
	d, _ := v.(jsonval.Dict)
	if d == nil {
		return ojson.NewObject()
	}
	return d
}

// Condition is what Demo adds to the condition of the arrow e-declined of the map orders.
const Condition = " The operator gave the reason for the refusal."

// Demo creates and revises a draft of a new diagram and, in a task of its own, proposes a change to the payment of
// the map orders. It returns the lines it would print.
func (c *Client) Demo() ([]string, error) {
	suffix := randomHex(4)
	projectID := "requests-" + suffix
	tools, err := c.Tools()
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("Connected over MCP. Tools available: %d.", len(tools))}
	operations := []any{addNode("start", "New request", "start", 60), addNode("finish", "Closed", "end", 660),
		addEdge("handle", "start", "finish", "Finish handling")}
	firstValue, err := c.Call("propose_map_change", jsonval.NewDict("project_id", projectID,
		"project_name", "Request handling · "+suffix, "base_revision", int64(0),
		"reason", "Create a diagram of request handling.", "operations", operations))
	if err != nil {
		return nil, err
	}
	first := dict(firstValue)
	revised := []any{operations[0], addNode("handling", "Review", "action", 360), operations[1],
		addEdge("handle", "start", "handling", "Accept"), addEdge("close", "handling", "finish", "Finish handling")}
	secondValue, err := c.Call("propose_map_change", jsonval.NewDict("project_id", projectID,
		"project_name", first.Value("project_name"), "base_revision", int64(0),
		"reason", "Show the review as a step before closing.", "proposal_id", first.Value("id"),
		"expected_version", first.Value("version"), "operations", revised))
	if err != nil {
		return nil, err
	}
	second := dict(secondValue)
	lines = append(lines, fmt.Sprintf("New diagram, draft v%s → v%s: %s", jsonval.Str(first.Value("version")),
		jsonval.Str(second.Value("version")), jsonval.Str(second.Value("review_url"))))

	acceptedValue, err := c.Call("get_project_map", jsonval.NewDict("project_id", "orders"))
	if err != nil {
		return nil, err
	}
	accepted := dict(acceptedValue)
	context, err := c.Call("get_element_context", jsonval.NewDict("project_id", "orders", "element_id", "e-declined"))
	if err != nil {
		return nil, err
	}
	var edge jsonval.Dict
	for _, e := range accepted.List("edges") {
		if dict(e).Value("id") == "e-declined" {
			edge = dict(e)
		}
	}
	if edge == nil {
		return nil, errors.New("the map orders has no arrow e-declined")
	}
	condition := ""
	if v, ok := edge.Get("condition"); ok && v != nil {
		condition = jsonval.Str(v)
	}
	// A draft of an existing map belongs to an open task, so the change of the arrow gets its own.
	taskID := "demo-declined-" + suffix
	if _, err := c.Call("create_task", jsonval.NewDict("project_id", "orders", "task_id", taskID,
		"label", "Make the condition for a declined payment precise", "anchors", []any{edge.Value("id")},
		"description", "Name what the operator gives when a payment is declined.",
		"criteria", "The condition of the arrow names the reason for the refusal.")); err != nil {
		return nil, err
	}
	changeValue, err := c.Call("propose_map_change", jsonval.NewDict("project_id", "orders", "task_id", taskID,
		"base_revision", accepted.Value("revision"), "reason", "Make the condition for a declined payment precise.",
		"operations", []any{jsonval.NewDict("op", "update", "kind", "edge", "id", edge.Value("id"),
			"values", jsonval.NewDict("condition", condition+Condition))}))
	if err != nil {
		return nil, err
	}
	readbackValue, err := c.Call("get_change_proposal", jsonval.NewDict("proposal_id", dict(changeValue).Value("id")))
	if err != nil {
		return nil, err
	}
	readback := dict(readbackValue)
	if !jsonval.Truthy(context) || readback.Value("status") != "pending" {
		return nil, errors.New("unexpected result of the MCP check")
	}
	lines = append(lines, fmt.Sprintf("Change to the map %s: %s", jsonval.Str(accepted.Value("name")),
		jsonval.Str(readback.Value("review_url"))))
	return lines, nil
}

// DemoWork claims a task and records its result twice with one request ID, which the server keeps once.
func (c *Client) DemoWork(projectID, taskID string) (jsonval.Dict, error) {
	tools, err := c.Tools()
	if err != nil {
		return nil, err
	}
	listValue, err := c.Call("list_work", jsonval.NewDict("project_id", projectID))
	if err != nil {
		return nil, err
	}
	list, _ := listValue.([]any)
	var target jsonval.Dict
	for _, task := range list {
		if dict(task).Value("id") == taskID {
			target = dict(task)
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no task %s", taskID)
	}
	contexts := 0
	for _, anchor := range target.List("anchors") {
		if _, err := c.Call("get_element_context", jsonval.NewDict("project_id", projectID, "element_id", anchor)); err != nil {
			return nil, err
		}
		contexts++
	}
	claimed, err := c.Call("claim_task", jsonval.NewDict("project_id", projectID, "task_id", taskID))
	if err != nil {
		return nil, err
	}
	payload := jsonval.NewDict("project_id", projectID, "task_id", taskID,
		"result", "The test client read the context of the task and checked its anchors.", "request_id", randomHex(16))
	result, err := c.Call("record_result", payload)
	if err != nil {
		return nil, err
	}
	if _, err := c.Call("record_result", payload); err != nil {
		return nil, err
	}
	return jsonval.NewDict("tools", int64(len(tools)), "context_count", int64(contexts),
		"owner", dict(claimed).Value("owner"), "result", result), nil
}

// LargeMapOperations are a three-level map with 1000 nodes and 899 arrows: 10 areas of 9 processes of 10 steps. Node
// positions are relative to their group; the IDs stay the same between runs.
func LargeMapOperations() []any {
	ops := []any{}
	node := func(key, label, kind string, x, y int64, parent any) {
		ops = append(ops, jsonval.NewDict("op", "add", "kind", "node", "id", key,
			"values", jsonval.NewDict("label", label, "type", kind, "x", x, "y", y, "parent", parent)))
	}
	previous := ""
	for area := int64(0); area < 10; area++ {
		areaID := fmt.Sprintf("area-%02d", area+1)
		node(areaID, fmt.Sprintf("Area %02d", area+1), "group", area%5*4200, area/5*1900, nil)
		for flow := int64(0); flow < 9; flow++ {
			flowID := fmt.Sprintf("%s-flow-%02d", areaID, flow+1)
			node(flowID, fmt.Sprintf("Process %02d.%02d", area+1, flow+1), "group", 32+flow%3*1370, 60+flow/3*570, areaID)
			for step := int64(0); step < 10; step++ {
				number := area*90 + flow*10 + step + 1
				itemID := fmt.Sprintf("step-%03d", number)
				column := step
				if step >= 5 {
					column = 9 - step
				}
				kind := "action"
				if number == 1 {
					kind = "start"
				} else if number == 900 {
					kind = "end"
				}
				node(itemID, fmt.Sprintf("Step %03d", number), kind, 26+column*250, 50+step/5*145, flowID)
				if previous != "" {
					ops = append(ops, jsonval.NewDict("op", "add", "kind", "edge", "id", fmt.Sprintf("next-%03d", number),
						"values", jsonval.NewDict("source", previous, "target", itemID, "label", "")))
				}
				previous = itemID
			}
		}
	}
	return ops
}

// LargeMap sends a draft of the large test map as a new project and returns the lines it would print.
func (c *Client) LargeMap() ([]string, error) {
	suffix := randomHex(4)
	value, err := c.Call("propose_map_change", jsonval.NewDict("project_id", "large-map-"+suffix,
		"project_name", "Map of 1000 nodes · "+suffix, "base_revision", int64(0),
		"reason", "Test collapsing, search and deep links on a map of 1000 nodes.", "operations", LargeMapOperations()))
	if err != nil {
		return nil, err
	}
	proposal := dict(value)
	return []string{fmt.Sprintf("Draft of the test map · %s · version %s", jsonval.Str(proposal.Value("project_id")),
		jsonval.Str(proposal.Value("version"))), jsonval.Str(proposal.Value("review_url"))}, nil
}
