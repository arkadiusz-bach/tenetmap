package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcpclient"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/server"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// capture runs the command line and returns its exit code, standard output and standard error.
func capture(t *testing.T, argv ...string) (int, string, string) {
	t.Helper()
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW
	outC, errC := make(chan string), make(chan string)
	go func() { b, _ := io.ReadAll(outR); outC <- string(b) }()
	go func() { b, _ := io.ReadAll(errR); errC <- string(b) }()
	code := run(argv)
	outW.Close()
	errW.Close()
	os.Stdout, os.Stderr = stdout, stderr
	return code, <-outC, <-errC
}

// saveToken saves the header file tenetmap connect writes for a connection.
func saveToken(t *testing.T, project, client, token string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "tenetmap", "headers")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]string{"Authorization": "Bearer " + token})
	if err := os.WriteFile(filepath.Join(dir, project+"--"+client+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func taskEnv(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TENETMAP_API_KEY", "")
	t.Setenv("LANGUAGE", "en")
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }

type mcpRequest struct {
	header http.Header
	tool   string
	args   map[string]any
}

// fakeMCP is a stand-in server: it records each tools/call and answers with answer(tool), or refuses it as the
// server refuses a tool (isError) when the answer starts with "!".
func fakeMCP(t *testing.T, answer func(tool string) string) (*httptest.Server, *[]mcpRequest) {
	var calls []mcpRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Method != http.MethodPost {
			t.Errorf("asked %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
				Meta      map[string]any `json:"_meta"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Method != "tools/call" || body.Params.Meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" {
			t.Errorf("not a stateless tools/call: %#v", body)
		}
		calls = append(calls, mcpRequest{r.Header.Clone(), body.Params.Name, body.Params.Arguments})
		text := answer(body.Params.Name)
		result := map[string]any{"content": []any{map[string]any{"type": "text", "text": strings.TrimPrefix(text, "!")}}}
		if strings.HasPrefix(text, "!") {
			result["isError"] = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestTaskCommandsCallTheMCPToolsWithTheTokenOfTheConnection(t *testing.T) {
	taskEnv(t)
	saveToken(t, "shop", "codex", "codex-token")
	list := `[{"id": "t-a", "label": "Retry a card", "status": "in_progress", "owner": "Codex"}, ` +
		`{"id": "t-long-id", "label": "Copy an order", "status": "todo", "owner": null}]`
	srv, calls := fakeMCP(t, func(tool string) string {
		switch tool {
		case "list_work":
			return list
		case "get_task":
			return `{"task": {"id": "t-a", "label": "Retry a card", "status": "in_progress", "owner": "Codex", ` +
				`"description": "**Goal**\n\nRetry."}, "anchors": [{"id": "cart", "label": "Cart"}], "history": [` +
				`{"event": "task_comment", "actor": "Owner", "time": "2026-12-10T10:00:00+00:00", "comment": "Go.", ` +
				`"kind": "comment", "comment_id": "c-1"}]}`
		}
		return `{"id": "t-a", "label": "Retry a card", "status": "in_progress"}`
	})

	code, out, errText := capture(t, "task", "list", "--project", "shop", "--server", srv.URL, "--status", "todo")
	if code != 0 || out != "t-a        in_progress  Retry a card  (Codex)\nt-long-id  todo         Copy an order\n" {
		t.Fatalf("list: %d %q %q", code, out, errText)
	}
	c := (*calls)[0]
	if c.tool != "list_work" || c.args["project_id"] != "shop" || c.args["status"] != "todo" ||
		c.header.Get("Authorization") != "Bearer codex-token" || c.header.Get("Mcp-Name") != "list_work" ||
		c.header.Get("Mcp-Method") != "tools/call" || c.header.Get("Origin") != "" {
		t.Fatalf("list asked %#v %v", c.args, c.header)
	}
	// --json is the answer of the tool as it came.
	if code, out, _ := capture(t, "task", "list", "--project", "shop", "--server", srv.URL, "--json"); code != 0 ||
		out != list+"\n" {
		t.Fatalf("list --json: %d %q", code, out)
	}

	code, out, _ = capture(t, "task", "show", "t-a", "--project", "shop", "--server", srv.URL)
	for _, part := range []string{"t-a · Retry a card\n", "status: in_progress · assignee: Codex\n", "pinned to: cart (Cart)\n",
		"**Goal**\n\nRetry.\n", "Comments:\n- ", "· Owner · c-1\n  Go.\n"} {
		if code != 0 || !strings.Contains(out, part) {
			t.Fatalf("show: %d, missing %q in %q", code, part, out)
		}
	}

	*calls = nil
	code, out, _ = capture(t, "task", "comment", "t-a", "Tests pass.", "--kind", "decision", "--project", "shop",
		"--server", srv.URL)
	if code != 0 || out != "The comment is saved in t-a.\n" || len(*calls) != 1 || (*calls)[0].tool != "comment_task" ||
		(*calls)[0].args["comment"] != "Tests pass." || (*calls)[0].args["kind"] != "decision" ||
		(*calls)[0].args["task_id"] != "t-a" {
		t.Fatalf("comment: %d %q %#v", code, out, *calls)
	}

	*calls = nil
	code, out, _ = capture(t, "task", "create", "--label", "Retry a card", "--anchors", "cart, unit:f-pay",
		"--description", "**Goal**", "--project", "shop", "--server", srv.URL)
	args := (*calls)[0].args
	if code != 0 || out != "t-a  in_progress  Retry a card\n" || (*calls)[0].tool != "create_task" ||
		args["label"] != "Retry a card" || args["description"] != "**Goal**" ||
		jsonText(args["anchors"]) != `["cart","unit:f-pay"]` || !strings.HasPrefix(jsonval.Str(args["request_id"]), "cli-") {
		t.Fatalf("create: %d %q %#v", code, out, args)
	}

	// update claims, changes the status and the note, and submits a result, in this order.
	*calls = nil
	code, _, errText = capture(t, "task", "update", "t-a", "--claim", "--repo", "acme/shop", "--branch", "t-a",
		"--note", "Half done", "--result", "Done.", "--commits", "abc1234 Retry; def5678 Test", "--project", "shop",
		"--server", srv.URL)
	var tools []string
	for _, c := range *calls {
		tools = append(tools, c.tool)
	}
	if code != 0 || strings.Join(tools, ",") != "claim_task,update_task,record_result" ||
		(*calls)[0].args["branch"] != "t-a" || (*calls)[1].args["note"] != "Half done" || (*calls)[1].args["branch"] != nil ||
		jsonText((*calls)[2].args["code"]) != `{"commits":["abc1234 Retry","def5678 Test"]}` {
		t.Fatalf("update: %d %q %v %#v", code, errText, tools, *calls)
	}
}

func TestTaskCommandsReportARefusalOfTheServer(t *testing.T) {
	taskEnv(t)
	saveToken(t, "shop", "claude", "claude-token")
	srv, _ := fakeMCP(t, func(string) string {
		return "!A person finishes a task by accepting its result. Submit the result with record_result."
	})
	code, out, errText := capture(t, "task", "update", "t-a", "--status", "done", "--project", "shop", "--server", srv.URL)
	if code != 2 || out != "" || errText != "tenetmap task update: The server refused update_task: A person finishes a task "+
		"by accepting its result. Submit the result with record_result.\n" {
		t.Fatalf("refusal: %d %q %q", code, out, errText)
	}
}

func TestTaskCommandsNeedTheTokenOfAConnection(t *testing.T) {
	taskEnv(t)
	srv, calls := fakeMCP(t, func(string) string { return "[]" })
	code, _, errText := capture(t, "task", "list", "--project", "shop", "--server", srv.URL)
	if code != 2 || !strings.Contains(errText, "no token of an agent connection for the project shop") || len(*calls) != 0 {
		t.Fatalf("without a token: %d %q", code, errText)
	}
	t.Setenv("TENETMAP_API_KEY", "tm_ak_key")
	if code, _, _ := capture(t, "task", "list", "--project", "shop", "--server", srv.URL); code != 0 ||
		(*calls)[0].header.Get("Authorization") != "Bearer tm_ak_key" {
		t.Fatalf("with TENETMAP_API_KEY: %d %v", code, (*calls)[0].header)
	}
}

// localServer is a real Tenetmap server without logging in, with the sample project orders, and the token of its
// built-in agent connection Claude MCP.
func localServer(t *testing.T) (string, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	state := t.TempDir()
	t.Setenv("MAP_STATE_DIR", state)
	t.Setenv("MAP_DB", "")
	t.Setenv("TENETMAP_GITHUB", "off")
	s := server.New(t.TempDir(), port)
	t.Cleanup(store.Close)
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: listener, Config: &http.Server{Handler: s}}
	srv.Start()
	t.Cleanup(srv.Close)
	token, err := os.ReadFile(filepath.Join(state, "agent-b.token"))
	if err != nil {
		t.Fatal(err)
	}
	return "http://127.0.0.1:" + strconv.Itoa(port), strings.TrimSpace(string(token))
}

// An agent without MCP works with tasks from the command line against the real server: it reads them as MCP gives
// them, creates and comments one, and gets refusals for what is a person's (t-cli-zadania).
func TestAnAgentWorksWithTasksFromTheCommandLineWithoutOwnersRights(t *testing.T) {
	taskEnv(t)
	url, token := localServer(t)
	saveToken(t, "orders", "claude", token)
	cli := func(argv ...string) (int, string, string) {
		return capture(t, append(argv, "--project", "orders", "--server", url)...)
	}
	viaMCP := func(tool string, arguments jsonval.Dict) any {
		t.Helper()
		client := mcpclient.New(url, token, mcpclient.Modern)
		out, err := client.Call(tool, arguments)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	same := func(what, out string, want any) {
		t.Helper()
		got, err := ojson.LoadsPy([]byte(out))
		if err != nil || !jsonval.Equal(got, want) {
			t.Fatalf("%s differs from MCP:\n%s\n%s", what, out, ojson.DumpsCompact(want))
		}
	}

	code, out, errText := cli("task", "list", "--json")
	if code != 0 {
		t.Fatalf("list: %d %q", code, errText)
	}
	same("list", out, viaMCP("list_work", jsonval.NewDict("project_id", "orders")))
	code, out, _ = cli("task", "show", "t-retry", "--json")
	same("show", out, viaMCP("get_task", jsonval.NewDict("project_id", "orders", "task_id", "t-retry")))
	if code, out, _ = cli("task", "show", "t-retry"); code != 0 || !strings.HasPrefix(out, "t-retry · ") {
		t.Fatalf("show: %d %q", code, out)
	}

	code, out, errText = cli("task", "create", "--label", "Log declined cards", "--anchors", "cart",
		"--description", "**Goal**\n\nLog them.", "--json")
	created := object(out)
	if code != 0 || created == nil || created.String("label") != "Log declined cards" || created.String("created_by") != "Claude MCP" {
		t.Fatalf("create: %d %q %q", code, out, errText)
	}
	id := created.String("id")
	if code, _, errText = cli("task", "comment", id, "Started on the log."); code != 0 {
		t.Fatalf("comment: %d %q", code, errText)
	}
	if code, _, errText = cli("task", "update", id, "--claim", "--note", "Reading the cart"); code != 0 {
		t.Fatalf("claim: %d %q", code, errText)
	}
	shown := object(func() string { _, o, _ := cli("task", "show", id, "--json"); return o }())
	task := shown.Object("task")
	var comments []string
	for _, event := range shown.List("history") {
		if e := event.(*ojson.Object); e.String("event") == "task_comment" {
			comments = append(comments, e.String("actor")+": "+e.String("comment"))
		}
	}
	if task.String("status") != "in_progress" || task.String("owner") != "Claude MCP" || task.String("note") != "Reading the cart" ||
		strings.Join(comments, "|") != "Claude MCP: Started on the log." {
		t.Fatalf("the task after the agent's work: %s", ojson.DumpsCompact(shown))
	}

	// Accepting, closing and canceling: the CLI has no command for them and the server refuses the statuses.
	for _, status := range []string{"done", "canceled", "review"} {
		code, _, errText := cli("task", "update", id, "--status", status)
		if code != 2 || !strings.Contains(errText, "The server refused update_task") {
			t.Fatalf("status %s: %d %q", status, code, errText)
		}
	}
	// The same token on the owner's routes of the app: accepting a result, closing, canceling and deleting a task.
	for _, body := range []map[string]any{
		{"action": "review", "decision": "accept"},
		{"action": "close", "result": "Done."},
		{"action": "move", "status": "canceled"},
		{"action": "move", "status": "done"},
		{"action": "delete"},
	} {
		body["project_id"], body["task_id"] = "orders", id
		data, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, url+"/api/task", strings.NewReader(string(data)))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Origin", url)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%v with the agent's token: %d", body, resp.StatusCode)
		}
	}
	if task := object(func() string { _, o, _ := cli("task", "show", id, "--json"); return o }()).Object("task"); task.String("status") != "in_progress" {
		t.Fatalf("the task after the refusals: %s", ojson.DumpsCompact(task))
	}
}
