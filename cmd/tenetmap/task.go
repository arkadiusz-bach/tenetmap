package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The task commands give an agent without MCP the same work with tasks as the MCP tools (t-cli-zadania): an agent in
// a new worktree, in another repository or in a session started before tenetmap connect reads and comments tasks at
// once. They call the server's /mcp endpoint with the token of the agent's connection, so they answer exactly as MCP
// and have the agent's rights only: the server refuses accepting a result, closing, canceling and deleting a task to
// an agent's token, and the CLI offers no command for them.

// taskTools are the only MCP tools the task commands call.
var taskTools = map[string]bool{"list_work": true, "get_task": true, "create_task": true, "comment_task": true,
	"claim_task": true, "update_task": true, "record_result": true}

const mcpModern = "2026-07-28"
const mcpMeta = "io.modelcontextprotocol/"

// agentAuthorization is the Authorization header of the agent's connection: TENETMAP_API_KEY, or the header file
// tenetmap connect saved for the project and the client (--client, else claude, then codex).
func agentAuthorization(project, client string) (string, error) {
	if key := strings.TrimSpace(os.Getenv("TENETMAP_API_KEY")); key != "" {
		return "Bearer " + key, nil
	}
	clients := []string{"claude", "codex"}
	if client != "" {
		clients = []string{client}
	}
	for _, c := range clients {
		if headers := savedHeaders(project, c); headers != nil {
			return headers.String("Authorization"), nil
		}
	}
	return "", fail(tr("no token of an agent connection for the project {project}: run tenetmap connect --project "+
		"{project} in the repository, or set TENETMAP_API_KEY", P{"project": project}))
}

// taskContext is the server, the project and the agent's Authorization header of a task command.
type taskContext struct {
	s             *Server
	project, auth string
}

func newTaskContext(a *args) (*taskContext, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return nil, err
	}
	project := a.get("project")
	if project == "" {
		project = configuredProject(repoRoot(a.get("dir")))
	}
	if project == "" {
		return nil, fail(tr("the project is unknown: give --project or run this in a repository connected with tenetmap connect"))
	}
	client := a.get("client")
	if client != "" && client != "claude" && client != "codex" {
		return nil, fail(tr("--client is claude or codex"))
	}
	auth, err := agentAuthorization(project, client)
	if err != nil {
		return nil, err
	}
	return &taskContext{s: s, project: project, auth: auth}, nil
}

// call calls one MCP tool, stateless (MCP 2026-07-28), and returns the text it answered, which is JSON. A refusal of
// the tool (its isError) or of the request becomes a Failure with the server's message.
func (t *taskContext) call(name string, arguments *ojson.Object) (string, error) {
	if !taskTools[name] {
		return "", fail("unknown tool " + name)
	}
	arguments.Set("project_id", t.project)
	params := ojson.NewObject().Set("name", name).Set("arguments", arguments).Set("_meta", ojson.NewObject().
		Set(mcpMeta+"protocolVersion", mcpModern).
		Set(mcpMeta+"clientCapabilities", ojson.NewObject()).
		Set(mcpMeta+"clientInfo", ojson.NewObject().Set("name", "tenetmap-cli").Set("version", "1")))
	message := ojson.NewObject().Set("jsonrpc", "2.0").Set("id", int64(1)).Set("method", "tools/call").
		Set("params", params)
	req, err := http.NewRequest(http.MethodPost, t.s.url+"/mcp", strings.NewReader(ojson.DumpsASCII(message)))
	if err != nil {
		return "", &connError{err}
	}
	req.Header.Set("Authorization", t.auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Accept-Language", language)
	req.Header.Set("User-Agent", "tenetmap-cli")
	req.Header.Set("MCP-Protocol-Version", mcpModern)
	req.Header.Set("Mcp-Method", "tools/call")
	req.Header.Set("Mcp-Name", name)
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", &connError{err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", &connError{err}
	}
	v, jsonErr := ojson.Loads(raw)
	reply, _ := v.(*ojson.Object)
	if jsonErr != nil || reply == nil {
		return "", fail(tr("The server answered {status} to {path}: {detail}", P{"status": resp.StatusCode, "path": "/mcp",
			"detail": truncateRunes(strings.TrimSpace(strings.ToValidUTF8(string(raw), "�")), 200)}))
	}
	if e, ok := reply.Value("error").(*ojson.Object); ok {
		return "", fail(tr("The server refused {tool}: {detail}", P{"tool": name, "detail": e.Value("message")}))
	}
	if e, ok := reply.Value("error").(string); ok { // an HTTP refusal, e.g. a 401 for a wrong token
		return "", fail(tr("The server refused {tool}: {detail}", P{"tool": name, "detail": e}))
	}
	result, _ := reply.Value("result").(*ojson.Object)
	if result == nil {
		return "", fail(tr("The server answered {status} to {path}: {detail}", P{"status": resp.StatusCode, "path": "/mcp",
			"detail": "no result"}))
	}
	content, _ := result.Value("content").([]any)
	text := ""
	if len(content) > 0 {
		if c, ok := content[0].(*ojson.Object); ok {
			text = c.String("text")
		}
	}
	if b, _ := result.Value("isError").(bool); b {
		return "", fail(tr("The server refused {tool}: {detail}", P{"tool": name, "detail": text}))
	}
	return text, nil
}

// object is the JSON of a tool's answer as an object (or nil).
func object(text string) *ojson.Object {
	v, err := ojson.Loads([]byte(text))
	if err != nil {
		return nil
	}
	o, _ := v.(*ojson.Object)
	return o
}

// textValue is the value of a text option: "-" reads it from the standard input.
func textValue(a *args, dest string) (string, bool, error) {
	if !a.has(dest) {
		return "", false, nil
	}
	v := a.get(dest)
	if v == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", false, osError(err)
		}
		v = strings.TrimRight(universalNewlines(string(data)), "\n")
	}
	return v, true, nil
}

func splitList(v string) []any {
	out := []any{}
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "cli-" + hex.EncodeToString(b)
}

// printJSON prints the tool's answer as it came, so --json gives the same as MCP.
func printJSON(text string) {
	fmt.Println(text)
}

func taskList(a *args) (int, error) {
	t, err := newTaskContext(a)
	if err != nil {
		return 0, err
	}
	arguments := ojson.NewObject()
	for _, key := range []string{"status", "owner"} {
		if v := a.get(key); v != "" {
			arguments.Set(key, v)
		}
	}
	if a.flags["mine"] {
		arguments.Set("mine", true)
	}
	text, err := t.call("list_work", arguments)
	if err != nil {
		return 0, err
	}
	if a.flags["json"] {
		printJSON(text)
		return 0, nil
	}
	v, _ := ojson.Loads([]byte(text))
	tasks := list(v)
	if len(tasks) == 0 {
		fmt.Println(tr("No tasks."))
		return 0, nil
	}
	idWidth, statusWidth := 0, 0
	for _, item := range tasks {
		if o, ok := item.(*ojson.Object); ok {
			idWidth = max(idWidth, len([]rune(o.String("id"))))
			statusWidth = max(statusWidth, len(o.String("status")))
		}
	}
	for _, item := range tasks {
		o, ok := item.(*ojson.Object)
		if !ok {
			continue
		}
		line := fmt.Sprintf("%-*s  %-*s  %s", idWidth, o.String("id"), statusWidth, o.String("status"), o.String("label"))
		if owner := o.String("owner"); owner != "" {
			line += "  (" + owner + ")"
		}
		fmt.Println(line)
	}
	return 0, nil
}

func taskShow(a *args) (int, error) {
	t, err := newTaskContext(a)
	if err != nil {
		return 0, err
	}
	text, err := t.call("get_task", ojson.NewObject().Set("task_id", a.get("ID")))
	if err != nil {
		return 0, err
	}
	if a.flags["json"] {
		printJSON(text)
		return 0, nil
	}
	printTask(object(text))
	return 0, nil
}

// printTask shows get_task's answer for a reader: the task, its description, its code and its comments.
func printTask(out *ojson.Object) {
	if out == nil {
		return
	}
	task, _ := out.Value("task").(*ojson.Object)
	if task == nil {
		return
	}
	fmt.Printf("%s · %s\n", task.String("id"), task.String("label"))
	facts := []string{tr("status") + ": " + task.String("status")}
	if owner := task.String("owner"); owner != "" {
		facts = append(facts, tr("assignee")+": "+owner)
	}
	if p := task.String("priority"); p != "" {
		facts = append(facts, tr("priority")+": "+p)
	}
	if labels := strings.Join(strings1(task.Value("labels")), ", "); labels != "" {
		facts = append(facts, tr("labels")+": "+labels)
	}
	fmt.Println(strings.Join(facts, " · "))
	var anchors []string
	for _, item := range list(out.Value("anchors")) {
		if o, ok := item.(*ojson.Object); ok {
			anchors = append(anchors, o.String("id")+" ("+o.String("label")+")")
		}
	}
	if len(anchors) > 0 {
		fmt.Println(tr("pinned to") + ": " + strings.Join(anchors, ", "))
	}
	for _, item := range list(task.Value("code_ref")) {
		if o, ok := item.(*ojson.Object); ok {
			fmt.Println(tr("branch") + ": " + o.String("repo") + "@" + o.String("branch"))
		}
	}
	if parent := task.String("parent"); parent != "" {
		fmt.Println(tr("parent task") + ": " + parent)
	}
	if note := task.String("note"); note != "" {
		fmt.Println(tr("note") + ": " + note)
	}
	if d := strings.TrimSpace(task.String("description")); d != "" {
		fmt.Println()
		fmt.Println(d)
	}
	if r := strings.TrimSpace(task.String("result")); r != "" {
		fmt.Println()
		fmt.Println(tr("Result") + ":")
		fmt.Println(r)
	}
	if feedback := strings.TrimSpace(task.String("review_feedback")); feedback != "" {
		fmt.Println()
		fmt.Println(tr("Feedback of the review") + ":")
		fmt.Println(feedback)
	}
	var comments []*ojson.Object
	for _, item := range list(out.Value("history")) {
		if o, ok := item.(*ojson.Object); ok && o.String("event") == "task_comment" {
			comments = append(comments, o)
		}
	}
	if len(comments) > 0 {
		fmt.Println()
		fmt.Println(tr("Comments") + ":")
		for _, c := range comments {
			head := when(c.Value("time")) + " · " + c.String("actor")
			if kind := c.String("kind"); kind != "" && kind != "comment" {
				head += " · " + kind
			}
			head += " · " + c.String("comment_id")
			fmt.Println("- " + head)
			for _, line := range strings.Split(strings.TrimSpace(c.String("comment")), "\n") {
				fmt.Println(strings.TrimRight("  "+line, " "))
			}
		}
	}
	if n := len(list(out.Value("pull_requests"))); n > 0 {
		fmt.Println()
		fmt.Println(tr("Pull requests: {count}", P{"count": n}))
	}
	if n := len(list(out.Value("drafts"))); n > 0 {
		fmt.Println(tr("Drafts of the project: {count}", P{"count": n}))
	}
}

func strings1(v any) []string {
	var out []string
	for _, item := range list(v) {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// taskLine prints the short form of a task a write answered.
func taskLine(text string) {
	if o := object(text); o != nil && o.String("id") != "" {
		fmt.Printf("%s  %s  %s\n", o.String("id"), o.String("status"), o.String("label"))
		return
	}
	fmt.Println(text)
}

func taskCreate(a *args) (int, error) {
	t, err := newTaskContext(a)
	if err != nil {
		return 0, err
	}
	arguments := ojson.NewObject().Set("label", a.get("label"))
	if v := a.get("id"); v != "" {
		arguments.Set("task_id", v)
	}
	for _, key := range []string{"anchors", "labels", "depends"} {
		if a.has(key) {
			arguments.Set(key, splitList(a.get(key)))
		}
	}
	for _, key := range []string{"description", "criteria"} {
		v, given, err := textValue(a, key)
		if err != nil {
			return 0, err
		}
		if given {
			arguments.Set(key, v)
		}
	}
	for _, key := range []string{"parent", "priority", "status", "repo", "branch"} {
		if v := a.get(key); v != "" {
			arguments.Set(key, v)
		}
	}
	if a.flags["no_code"] {
		arguments.Set("no_code", true)
	}
	arguments.Set("request_id", randomID())
	text, err := t.call("create_task", arguments)
	if err != nil {
		return 0, err
	}
	if a.flags["json"] {
		printJSON(text)
	} else {
		taskLine(text)
	}
	return 0, nil
}

func taskComment(a *args) (int, error) {
	t, err := newTaskContext(a)
	if err != nil {
		return 0, err
	}
	comment, given, err := textValue(a, "TEXT")
	if err != nil {
		return 0, err
	}
	if !given {
		if comment, given, err = textValue(a, "text"); err != nil {
			return 0, err
		}
	}
	if !given || strings.TrimSpace(comment) == "" {
		return 0, fail(tr("write the comment: tenetmap task comment ID TEXT ('-' reads it from the standard input)"))
	}
	arguments := ojson.NewObject().Set("task_id", a.get("ID")).Set("comment", comment)
	if v := a.get("kind"); v != "" {
		arguments.Set("kind", v)
	}
	if v := a.get("reply_to"); v != "" {
		arguments.Set("reply_to", v)
	}
	if v := a.get("minutes"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0, fail(tr("--minutes is a whole number"))
		}
		arguments.Set("minutes", n)
	}
	text, err := t.call("comment_task", arguments)
	if err != nil {
		return 0, err
	}
	if a.flags["json"] {
		printJSON(text)
		return 0, nil
	}
	fmt.Println(tr("The comment is saved in {id}.", P{"id": a.get("ID")}))
	return 0, nil
}

// taskUpdate claims the task (--claim), changes its status, note or branch, and submits a result (--result), in
// this order, as the MCP tools claim_task, update_task and record_result.
func taskUpdate(a *args) (int, error) {
	t, err := newTaskContext(a)
	if err != nil {
		return 0, err
	}
	id := a.get("ID")
	note, hasNote, err := textValue(a, "note")
	if err != nil {
		return 0, err
	}
	result, hasResult, err := textValue(a, "result")
	if err != nil {
		return 0, err
	}
	hasCode := a.get("repo") != "" || a.get("branch") != "" || a.flags["no_code"]
	// code adds the task's branch (or no_code) to the first call that changes the task.
	code := func(o *ojson.Object) *ojson.Object {
		if !hasCode {
			return o
		}
		for _, key := range []string{"repo", "branch"} {
			if v := a.get(key); v != "" {
				o.Set(key, v)
			}
		}
		if a.flags["no_code"] {
			o.Set("no_code", true)
		}
		return o
	}
	if !a.flags["claim"] && a.get("status") == "" && !hasNote && !hasResult && !hasCode {
		return 0, fail(tr("nothing to change: give --claim, --status, --note, --result or the branch"))
	}
	var text string
	if a.flags["claim"] {
		if text, err = t.call("claim_task", code(ojson.NewObject().Set("task_id", id))); err != nil {
			return 0, err
		}
		hasCode = false
	}
	if a.get("status") != "" || hasNote || hasCode {
		arguments := ojson.NewObject().Set("task_id", id)
		if v := a.get("status"); v != "" {
			arguments.Set("status", v)
		}
		if hasNote {
			arguments.Set("note", note)
		}
		if text, err = t.call("update_task", code(arguments)); err != nil {
			return 0, err
		}
	}
	if hasResult {
		arguments := ojson.NewObject().Set("task_id", id).Set("result", result).Set("request_id", randomID())
		if v := a.get("rules_revision"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return 0, fail(tr("--rules-revision is a whole number"))
			}
			arguments.Set("rules_revision", n)
		}
		changes := ojson.NewObject()
		if v := a.get("commits"); v != "" {
			var commits []any
			for _, line := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == '\n' }) {
				if line = strings.TrimSpace(line); line != "" {
					commits = append(commits, line)
				}
			}
			changes.Set("commits", commits)
		}
		for _, key := range []string{"pull_request", "summary"} {
			if v := a.get(key); v != "" {
				changes.Set(key, v)
			}
		}
		if changes.Len() > 0 {
			arguments.Set("code", changes)
		}
		if text, err = t.call("record_result", arguments); err != nil {
			return 0, err
		}
	}
	if a.flags["json"] {
		printJSON(text)
	} else {
		taskLine(text)
	}
	return 0, nil
}
