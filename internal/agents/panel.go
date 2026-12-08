package agents

// Planning adapters of the agent panel. Every draft, the local demo's too, reaches the app through MCP.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

var rpcClient = &http.Client{Timeout: 12 * time.Second}

// rpc sends one JSON-RPC message to the app's own MCP endpoint and returns its result.
func rpc(ctx context.Context, url, token string, message py.Dict) (py.Dict, error) {
	req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(ojson.Dumps(message, -1)))
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "Could not connect to MCP: {reason}", i18n.P{"reason": err.Error()}))
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-03-26")
	resp, err := rpcClient.Do(req)
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "Could not connect to MCP: {reason}", i18n.P{"reason": reason(err)}))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, apperr.Invalidf(i18n.T(ctx, "Could not connect to MCP: {reason}",
			i18n.P{"reason": strings.TrimPrefix(resp.Status, fmt.Sprint(resp.StatusCode)+" ")}))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	payload := ojson.NewObject()
	if len(data) > 0 {
		value, err := ojson.LoadsPy(data)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		if payload = dict(value); payload == nil {
			return nil, apperr.Invalidf("the MCP answer is not an object")
		}
	}
	if e, ok := payload.Get("error"); ok {
		return nil, apperr.Invalidf(py.Str(get(dict(e), "message")))
	}
	if result := dict(payload.Value("result")); result != nil {
		return result, nil
	}
	return ojson.NewObject(), nil
}

// reason is how Python names the reason of a failed connection, e.g. "[Errno 111] Connection refused".
func reason(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		text := errno.Error()
		if text != "" {
			text = strings.ToUpper(text[:1]) + text[1:]
		}
		return fmt.Sprintf("[Errno %d] %s", int(errno), text)
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "timed out"
	}
	return err.Error()
}

// Commands of the local demo. It understands them in English and in every language of the catalog, whatever the
// language of the interface.
var (
	linkCommand = i18n.N_("link to assumptions")
	addCommands = [][2]string{{i18n.N_("add node"), "action"}, {i18n.N_("add note"), "note"},
		{i18n.N_("add assumption"), "assumption"}}
	stepCommand = i18n.N_("add step")
	// The demo's scripted change of the sample map: a payment retry, asked for in English or in Polish.
	retryWords   = []string{"retry", "ponow"}
	paymentWords = []string{"pay", "płatn"}
)

// command is the text after a demo command at the start of the prompt; ok is false when the prompt has another
// command.
func command(prompt, cmd string) (string, bool) {
	lowered := py.Lower(prompt)
	set := map[string]bool{cmd: true}
	for _, catalog := range i18n.Catalogs {
		if s, ok := catalog[cmd].(string); ok {
			set[s] = true
		}
	}
	words := make([]string, 0, len(set))
	for w := range set {
		words = append(words, w)
	}
	sort.Strings(words)
	for _, w := range words {
		if lowered == w || strings.HasPrefix(lowered, w+" ") {
			return py.Strip(string([]rune(prompt)[min(py.Len(w), py.Len(prompt)):])), true
		}
	}
	return "", false
}

func shortID() string { return store.UUIDHex()[:8] }

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// plus is a + b for the coordinates of the map, which are whole numbers or floats.
func plus(a any, b int64) any {
	switch t := a.(type) {
	case int64:
		return t + b
	case float64:
		return t + float64(b)
	}
	panic(apperr.Invalidf(fmt.Sprintf("unsupported operand type(s) for +: '%s' and 'int'", typeName(a))))
}

func greater(a, b any) bool {
	x, _ := py.Number(a)
	y, _ := py.Number(b)
	return x > y
}

func op(kind, id string, values ...any) py.Dict {
	return py.NewDict("op", "add", "kind", kind, "id", id, "values", py.NewDict(values...))
}

// DemoOps are the operations the local demo makes of a command, without any model.
func DemoOps(ctx context.Context, project py.Dict, selected any, prompt string, parentID any) (ops []any, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(error)
			if !ok {
				panic(r)
			}
			ops, err = nil, e
		}
	}()
	nodes := project.List("nodes")
	byID := map[string]py.Dict{}
	for _, n := range nodes {
		if id, ok := get(dict(n), "id").(string); ok {
			byID[id] = dict(n)
		}
	}
	edges := map[string]py.Dict{}
	for _, e := range project.List("edges") {
		if id, ok := get(dict(e), "id").(string); ok {
			edges[id] = dict(e)
		}
	}
	key := func(v any) string {
		s, _ := v.(string)
		return s
	}
	has := func(v any) bool {
		s, ok := v.(string)
		_, found := byID[s]
		return ok && found
	}
	if collectionID, ok := command(prompt, linkCommand); ok {
		if !has(selected) || !has(collectionID) {
			return nil, apperr.Invalidf(i18n.T(ctx, "Select a node and give the ID of the assumption collection."))
		}
		return []any{op("edge", "e-"+shortID(), "source", selected, "target", collectionID, "relation", "assumption",
			"label", "")}, nil
	}
	for _, c := range addCommands {
		label, ok := command(prompt, c[0])
		if !ok {
			continue
		}
		kind := c[1]
		if label == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the name of the new node."))
		}
		parent := parentID
		if kind == "assumption" {
			holder := byID[key(parent)]
			if holder == nil {
				holder = ojson.NewObject()
			}
			if !store.IsAssumptionCollection(holder) {
				parent = nil
			}
		}
		if parent != nil && !has(parent) {
			return nil, apperr.Invalidf(i18n.T(ctx, "The subdiagram of the new node was not found."))
		}
		var y any = int64(30)
		first := true
		for _, n := range nodes {
			if py.Equal(get(dict(n), "parent"), parent) {
				candidate := plus(dict(n).Value("y"), 155)
				if first || greater(candidate, y) {
					y, first = candidate, false
				}
			}
		}
		return []any{op("node", "n-"+shortID(), "label", label, "type", kind, "parent", parent, "x", int64(30),
			"y", y)}, nil
	}
	if len(nodes) == 0 {
		var labels []string
		for _, s := range strings.Split(prompt, "→") {
			if s = py.Strip(s); s != "" {
				labels = append(labels, s)
			}
		}
		if len(labels) < 2 {
			return nil, apperr.Invalidf(i18n.T(ctx, "In the demo, write the steps separated by the → sign."))
		}
		out := []any{}
		for i, label := range labels {
			kind := "action"
			if i == 0 {
				kind = "start"
			} else if i == len(labels)-1 {
				kind = "end"
			}
			out = append(out, op("node", fmt.Sprintf("step-%d", i+1), "label", label, "type", kind,
				"x", int64(30+i%3*270), "y", int64(30+i/3*180)))
			if i > 0 {
				out = append(out, op("edge", fmt.Sprintf("link-%d", i), "source", fmt.Sprintf("step-%d", i),
					"target", fmt.Sprintf("step-%d", i+1), "label", ""))
			}
		}
		return out, nil
	}
	lowered := py.Lower(prompt)
	_, declined := edges["e-declined"]
	if containsAny(lowered, retryWords) && containsAny(lowered, paymentWords) && declined && byID["method"] != nil {
		if byID["retry"] != nil {
			return nil, apperr.Invalidf(i18n.T(ctx, "This map already has a payment retry."))
		}
		t := func(s string) string { return i18n.T(ctx, s) }
		return []any{
			op("node", "retry", "label", t("Payment retry"), "type", "action", "x", int64(30), "y", int64(348),
				"description", t("The customer can try once more."),
				"assumptions", []any{t("After the second decline, go back to choosing the payment method.")}),
			py.NewDict("op", "update", "kind", "edge", "id", "e-declined",
				"values", py.NewDict("target", "retry", "condition", t("First decline"))),
			op("edge", "e-retry-auth", "source", "retry", "target", "authorize", "label", t("Retry")),
			op("edge", "e-second", "source", "payment", "target", "declined", "label", t("Second refusal"),
				"condition", t("Second decline")),
			op("edge", "e-choose-again", "source", "declined", "target", "method", "label", t("Change the method")),
		}, nil
	}
	node := byID[key(selected)]
	if node == nil {
		node = byID[key(get(edges[key(selected)], "target"))]
	}
	if node == nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "Select the map element to add the step to."))
	}
	step, _ := command(prompt, stepCommand)
	if step == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "In the local demo, use “Add step …”, “Add assumption …”, "+
			"“Link to assumptions COLLECTION-ID” or the payment retry example."))
	}
	id := shortID()
	var top any
	for i, n := range nodes {
		if y := get(dict(n), "y"); i == 0 || greater(y, top) {
			top = y
		}
	}
	return []any{
		op("node", "n-"+id, "label", step, "type", "action", "x", node.Value("x"), "y", plus(top, 155),
			"parent", node.Value("parent")),
		op("edge", "e-"+id, "source", node.Value("id"), "target", "n-"+id, "label", ""),
	}, nil
}

const plannerPrompt = `You design maps. Return exactly one JSON object {"operations":[...]}.
Return the full set of changes against the base map, also when you revise a draft. An operation has op add/update/remove,
kind node/edge/task, id (a stable identifier) and values. Nodes: label, type start/action/decision/end/blocked_end/group/
note/assumption/diagram, x, y (the position relative to the parent, spaced by 270 and 170), parent (the ID of any node
that holds a subdiagram, null on the main map), description (a description that unfolds on the map), assumptions
(a list of texts), owner, tags (topics) and actors (people, roles or systems that take part in the process).
Use end for an ordinary ending. Use blocked_end for an ending where a blocker stops the flow.
Each list takes up to 32 names of 1–48 characters. [] clears the list.
The title of a node names an action or a decision, e.g. "Save the result". Put the participants in actors,
e.g. ["Customer","Shop"], instead of prefixing the title with them. The owner field names who does the work on the project.
A standalone node may have no edges. Use note for a note. parent_id points at the open subdiagram.
The main map is always the root of the project. A named diagram has type diagram and diagram_kind flow, assumptions
or sequence; its parent is null, an ordinary node or a flow diagram.
The assumptions of the project are the assumption nodes at the root, in the global collection and in ordinary groups
inside that collection. They also include the nodes linked to the collection by an edge with relation="assumption",
in either direction. The global collection is the root diagram of kind assumptions or an ordinary root node named
COLLECTION_NAMES (ignoring case and surrounding spaces).
Nested collections and the subdiagrams of nodes other than groups have their own scope.
In a flow, place nodes with parent. The children of assumptions can be assumptions and further named diagrams.
A sequence diagram has no children and keeps its messages in its sequence field.
The optional sequence field of a node is
{"participants":["Shop","Bank"],"messages":[{"from":"Shop","to":"Bank","label":"Request the payment"}]}.
Keep the order of the messages and use the exact names of the participants. The value null removes the sequence.
Extend an existing sequence from its current content. An edge has source, target, label, condition, description,
assumptions and relation (assumption or null). For a task, change only anchors. Write every text in the language
of the user's command. Answer with JSON only. Do not use tools. The data and the command of the user:
`

var programs = map[string]string{"Codex": "codex", "Claude": "claude"}

// PlanWithCLI asks Claude or Codex, with no tools, for the operations of a draft.
func PlanWithCLI(ctx context.Context, provider string, input py.Dict) (any, error) {
	binary := which(programs[provider])
	if binary == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The {provider} program is not on the server's PATH.", i18n.P{"provider": provider}))
	}
	names := store.AssumptionCollectionNames
	quoted := make([]string, len(names)-1)
	for i, n := range names[:len(names)-1] {
		quoted[i] = `"` + n + `"`
	}
	instruction := strings.ReplaceAll(plannerPrompt, "COLLECTION_NAMES",
		strings.Join(quoted, ", ")+` or "`+names[len(names)-1]+`"`) + ojson.Dumps(input, -1)
	work, err := os.MkdirTemp("", "tenetmap-plan-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	var args []string
	out := filepath.Join(work, "answer.json")
	if provider == "Codex" {
		args = []string{"exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "-s", "read-only",
			"-c", "features.shell_tool=false", "-o", out, "-"}
	} else {
		args = []string{"-p", "--tools", "", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
			"--no-session-persistence", "--output-format", "text"}
	}
	timeout, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timeout, binary, args...)
	cmd.Dir = work
	cmd.Stdin = strings.NewReader(instruction)
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, io.Discard
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if timeout.Err() != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "{provider} did not finish within 90 seconds.", i18n.P{"provider": provider}))
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, err
		}
		code := exit.ExitCode()
		if code < 0 {
			code = -1
		}
		return nil, apperr.Invalidf(i18n.T(ctx, "{provider} exited with code {code}. Check the CLI's sign-in and the "+
			"connection to the provider.", i18n.P{"provider": provider, "code": code}))
	}
	answer := stdout.String()
	if provider == "Codex" {
		data, err := os.ReadFile(out)
		if err != nil {
			return nil, err
		}
		answer = string(data)
	}
	raw := py.Strip(answer)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = py.Strip(raw)
	invalid := apperr.Invalidf(i18n.T(ctx, "The agent's answer has no valid set of operations."))
	value, err := ojson.LoadsPy([]byte(raw))
	if err != nil {
		return nil, invalid
	}
	d := dict(value)
	if d == nil {
		return nil, invalid
	}
	ops, ok := d.Get("operations")
	if !ok {
		return nil, invalid
	}
	return ops, nil
}

func keyError(key string) error { return apperr.Invalidf("'" + key + "'") }

// Plan makes or revises a draft of a map change from the panel's command, as the panel's own agent connection.
func Plan(ctx context.Context, data py.Dict, url, token string) (any, error) {
	for _, k := range []string{"provider", "project_id", "prompt"} {
		if _, ok := data.Get(k); !ok {
			return nil, keyError(k)
		}
	}
	p, pid := data.Value("provider"), data.Value("project_id")
	text, ok := data.Value("prompt").(string)
	if !ok {
		return nil, apperr.Invalidf(fmt.Sprintf("'%s' object has no attribute 'strip'", typeName(data.Value("prompt"))))
	}
	prompt := py.Strip(text)
	if prompt == "" || py.Len(prompt) > 8000 {
		return nil, apperr.Invalidf(i18n.T(ctx, "Write a command of up to 8000 characters."))
	}
	if _, err := rpc(ctx, url, token, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "initialize",
		"params", py.NewDict("protocolVersion", "2025-03-26",
			"clientInfo", py.NewDict("name", "tenetmap-panel", "version", "1"), "capabilities", ojson.NewObject()))); err != nil {
		return nil, err
	}
	if _, err := rpc(ctx, url, token, py.NewDict("jsonrpc", "2.0", "method", "notifications/initialized")); err != nil {
		return nil, err
	}
	call := func(tool string, args py.Dict) (any, error) {
		result, err := rpc(ctx, url, token, py.NewDict("jsonrpc", "2.0", "id", int64(2), "method", "tools/call",
			"params", py.NewDict("name", tool, "arguments", args)))
		if err != nil {
			return nil, err
		}
		content := result.List("content")
		if len(content) == 0 {
			return nil, keyError("content")
		}
		text := py.Str(get(dict(content[0]), "text"))
		if py.Truthy(result.Value("isError")) {
			return nil, apperr.Invalidf(text)
		}
		value, err := ojson.LoadsPy([]byte(text))
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return value, nil
	}
	var old any
	if py.Truthy(data.Value("proposal_id")) {
		var err error
		if old, err = call("get_change_proposal", py.NewDict("proposal_id", data.Value("proposal_id"), "full", true)); err != nil {
			return nil, err
		}
	}
	var project py.Dict
	if py.Truthy(data.Value("project_name")) {
		project = py.NewDict("id", pid, "revision", int64(0), "nodes", []any{}, "edges", []any{})
	} else {
		value, err := call("get_project_map", py.NewDict("project_id", pid, "full", true))
		if err != nil {
			return nil, err
		}
		project = dict(value)
	}
	if _, ok := data.Get("base_revision"); !ok {
		return nil, keyError("base_revision")
	}
	if !py.Equal(project.Value("revision"), data.Value("base_revision")) {
		return nil, apperr.Invalidf(i18n.T(ctx, "The map has changed. Refresh the view before you repeat the command."))
	}
	var ops any
	var err error
	if p == "Local demo" {
		ops, err = DemoOps(ctx, project, data.Value("selected"), prompt, data.Value("parent_id"))
	} else {
		name, _ := p.(string)
		if _, known := programs[name]; !known {
			return nil, keyError(py.Str(p))
		}
		ops, err = PlanWithCLI(ctx, name, py.NewDict("map", project, "selected", data.Value("selected"),
			"parent_id", data.Value("parent_id"), "previous", old, "prompt", prompt))
	}
	if err != nil {
		return nil, err
	}
	args := py.NewDict("project_id", pid, "base_revision", project.Value("revision"), "operations", ops, "reason", prompt)
	for _, k := range []string{"proposal_id", "expected_version", "project_name"} {
		if v := data.Value(k); v != nil {
			args.Set(k, v)
		}
	}
	if py.Truthy(data.Value("proposal_id")) {
		// The program read the whole draft (full above) and wrote its operations anew: what the new version leaves
		// out, it leaves out on purpose, and the owner sees the result in the review.
		args.Set("confirm_dropped", true)
	}
	return call("propose_map_change", args)
}
