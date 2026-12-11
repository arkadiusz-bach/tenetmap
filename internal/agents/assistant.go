package agents

// The panel assistant: Claude or Codex run with the app's own MCP tools, so they can read the whole project, create
// tasks, ask questions and propose drafts. Changes of the project still go through propose_change and wait for the
// owner's approval.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// AssistantLimit is how long one run of the assistant may take.
var AssistantLimit = 10 * time.Minute

// ConversationID is the ID of a panel conversation or of a task window. Like Python's $, it allows a final newline.
var ConversationID = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,64}\n?\z`)

const assistantPrompt = `You are the assistant in the Tenetmap app (the project with its System, assumptions and tasks).
You talk with the owner of the project in the agent panel. You have the tools of the MCP server "tenetmap":
reading the project, the System, assumptions (get_rules, check_change), tasks, questions and drafts.
- Prepare changes of the project only through propose_change, with task_id of the open task the change
  belongs to (create one first if there is none). It makes a draft that the owner reviews and
  approves in that task's window. Never say that the project has already changed.
- You can create tasks with create_task, always anchored to elements of the project (anchors).
- Before a change, run check_change so that it does not break the binding assumptions.
- Do not claim tasks (claim_task) or report results unless the owner explicitly asks for it.
- Answer briefly, in the language of the owner's message. At the end, list the drafts and tasks
  you created, with their IDs.
`

type assistantRun struct {
	id, provider, projectID, state, message string
	model, conversationID                   any
	events                                  []any
	startedAt                               int64
	proc                                    *exec.Cmd
}

var (
	runsLock sync.Mutex
	runs     = map[string]*assistantRun{}
)

// AssistantCommand is the command line and the extra environment of one run. The token reaches Claude in a config
// file readable only by the server's user, and Codex in an environment variable.
func AssistantCommand(provider, binary, url, token, work string, model any) ([]string, []string, error) {
	if provider == "Claude" {
		config := filepath.Join(work, "mcp.json")
		text := ojson.Dumps(jsonval.NewDict("mcpServers", jsonval.NewDict("tenetmap", jsonval.NewDict("type", "http", "url", url+"/mcp",
			"headers", jsonval.NewDict("Authorization", "Bearer "+token)))), -1)
		f, err := os.OpenFile(config, os.O_WRONLY|os.O_CREATE, 0o600)
		if err != nil {
			return nil, nil, err
		}
		_, err = f.WriteString(text)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, nil, err
		}
		cmd := []string{binary, "-p", "--output-format", "stream-json", "--verbose",
			"--strict-mcp-config", "--mcp-config", config, "--tools", "",
			"--allowedTools", "mcp__tenetmap", "--append-system-prompt", assistantPrompt,
			"--no-session-persistence"}
		if jsonval.Truthy(model) {
			cmd = append(cmd, "--model", jsonval.Str(model))
		}
		return cmd, nil, nil
	}
	cmd := []string{binary, "exec", "--json", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check",
		"-s", "read-only", "-c", "features.shell_tool=false", "-c", `approval_policy="never"`,
		"-c", `mcp_servers.tenetmap.url="` + url + `/mcp"`,
		"-c", `mcp_servers.tenetmap.bearer_token_env_var="TENETMAP_PANEL_TOKEN"`}
	if jsonval.Truthy(model) {
		cmd = append(cmd, "-m", jsonval.Str(model))
	}
	return append(cmd, "-"), []string{"TENETMAP_PANEL_TOKEN=" + token}, nil
}

// broken is a line of output the parser cannot read, the way Python fails on it with AttributeError or TypeError.
type broken struct{ what string }

func (b broken) Error() string { return b.what }

func must(v any) jsonval.Dict {
	d, ok := v.(jsonval.Dict)
	if !ok {
		panic(broken{"'" + typeName(v) + "' object has no attribute 'get'"})
	}
	return d
}

func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

func mustString(v any) string {
	s, ok := v.(string)
	if !ok {
		panic(broken{"'" + typeName(v) + "' object is not a string"})
	}
	return s
}

// iterate is Python's for loop over a value: a list, the keys of a dict or the characters of a string.
func iterate(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case jsonval.Dict:
		return jsonval.Strings(t.Keys())
	case string:
		out := []any{}
		for _, r := range t {
			out = append(out, string(r))
		}
		return out
	}
	panic(broken{"'" + typeName(v) + "' object is not iterable"})
}

func toolName(name string) string {
	for _, prefix := range []string{"mcp__tenetmap__", "tenetmap."} {
		if strings.HasPrefix(name, prefix) {
			return name[len(prefix):]
		}
	}
	return name
}

// ResultIDs are the ID of a draft or task an MCP tool result created.
func ResultIDs(text any) jsonval.Dict {
	out := ojson.NewObject()
	s, ok := text.(string)
	if !ok {
		return out
	}
	value, err := ojson.LoadsPy([]byte(s))
	data := dict(value)
	if err != nil || data == nil {
		return out
	}
	if data.Value("version") != nil && jsonval.Truthy(data.Value("id")) && jsonval.Truthy(data.Value("project_id")) {
		return jsonval.NewDict("draft", data.Value("id"), "version", data.Value("version"))
	}
	task := data
	if t := dict(data.Value("task")); t != nil {
		task = t
	}
	if _, anchors := task.Get("anchors"); jsonval.Truthy(task.Value("id")) && jsonval.Truthy(task.Value("status")) && anchors {
		return jsonval.NewDict("task", task.Value("id"), "title", or(task.Value("title"), task.Value("label")))
	}
	return out
}

func textOf(content any) string {
	switch t := content.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, part := range t {
			if d := dict(part); d != nil {
				b.WriteString(mustString(getOr(d, "text", "")))
			}
		}
		return b.String()
	}
	return ""
}

func merge(event jsonval.Dict, extra jsonval.Dict) {
	for _, k := range extra.Keys() {
		event.Set(k, extra.Value(k))
	}
}

func recoverBroken(events *[]any, err *error) {
	if r := recover(); r != nil {
		b, ok := r.(broken)
		if !ok {
			panic(r)
		}
		*events, *err = nil, b
	}
}

// ParseClaude turns one stream-json line of Claude Code into panel events. pending keeps the names of the tools
// whose results have not come yet.
func ParseClaude(ctx context.Context, line string, pending jsonval.Dict) (events []any, err error) {
	defer recoverBroken(&events, &err)
	value, err := ojson.LoadsPy([]byte(line))
	if err != nil {
		return nil, err
	}
	msg := must(value)
	events = []any{}
	switch msg.Value("type") {
	case "assistant":
		for _, p := range iterate(getOr(must(getOr(msg, "message", ojson.NewObject())), "content", []any{})) {
			part := must(p)
			switch part.Value("type") {
			case "text":
				if text := mustString(getOr(part, "text", "")); jsonval.Strip(text) != "" {
					events = append(events, jsonval.NewDict("kind", "text", "text", part.Value("text")))
				}
			case "tool_use":
				name := toolName(mustString(getOr(part, "name", "")))
				pending.Set(jsonval.Str(part.Value("id")), name)
				events = append(events, jsonval.NewDict("kind", "tool", "tool", name, "input", or(part.Value("input"), ojson.NewObject())))
			}
		}
	case "user":
		for _, p := range iterate(getOr(must(getOr(msg, "message", ojson.NewObject())), "content", []any{})) {
			part := dict(p)
			if part == nil || part.Value("type") != "tool_result" {
				continue
			}
			text := textOf(part.Value("content"))
			id := jsonval.Str(part.Value("tool_use_id"))
			tool := getOr(pending, id, "")
			pending.Delete(id)
			event := jsonval.NewDict("kind", "tool_result", "tool", tool, "ok", !jsonval.Truthy(part.Value("is_error")))
			if event.Value("ok") == true {
				merge(event, ResultIDs(text))
			} else {
				event.Set("error", jsonval.Slice(text, 0, 300))
			}
			events = append(events, event)
		}
	case "result":
		done := jsonval.NewDict("kind", "done", "ok", !jsonval.Truthy(msg.Value("is_error")), "text", or(msg.Value("result"), ""))
		usage := ojson.NewObject()
		reported := must(or(msg.Value("usage"), ojson.NewObject()))
		for _, k := range reported.Keys() {
			switch k {
			case "input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens":
				usage.Set(k, reported.Value(k))
			}
		}
		if v := msg.Value("total_cost_usd"); v != nil {
			usage.Set("cost_usd", v)
		}
		if usage.Len() > 0 {
			done.Set("usage", usage)
		}
		events = append(events, done)
	}
	return events, nil
}

// ParseCodex turns one `codex exec --json` line into panel events.
func ParseCodex(ctx context.Context, line string, pending jsonval.Dict) (events []any, err error) {
	defer recoverBroken(&events, &err)
	value, err := ojson.LoadsPy([]byte(line))
	if err != nil {
		return nil, err
	}
	msg := must(value)
	events = []any{}
	kind := getOr(msg, "type", "")
	item := must(or(msg.Value("item"), ojson.NewObject()))
	switch {
	case item.Value("type") == "mcp_tool_call":
		tool := toolName(mustString(getOr(item, "tool", "")))
		if kind == "item.started" {
			events = append(events, jsonval.NewDict("kind", "tool", "tool", tool, "input", or(item.Value("arguments"), ojson.NewObject())))
		} else if kind == "item.completed" {
			result := or(item.Value("result"), ojson.NewObject())
			text := ""
			if d := dict(result); d != nil {
				text = textOf(d.Value("content"))
			}
			ok := item.Value("status") != "failed" && !jsonval.Truthy(item.Value("error"))
			event := jsonval.NewDict("kind", "tool_result", "tool", tool, "ok", ok)
			if ok {
				merge(event, ResultIDs(text))
			} else {
				event.Set("error", jsonval.Slice(jsonval.Str(or(item.Value("error"), text)), 0, 300))
			}
			events = append(events, event)
		}
	case item.Value("type") == "agent_message" && kind == "item.completed":
		text := getOr(item, "text", "")
		pending.Set("last", text)
		events = append(events, jsonval.NewDict("kind", "text", "text", text))
	case kind == "turn.completed":
		done := jsonval.NewDict("kind", "done", "ok", true, "text", "")
		if usage := dict(msg.Value("usage")); usage != nil {
			done.Set("usage", usage)
		}
		events = append(events, done)
	case kind == "error":
		// Codex reports retries as errors too; only turn.failed ends the turn.
		pending.Set("error", jsonval.Str(or(msg.Value("message"), "")))
	case kind == "turn.failed":
		var text any
		if e := dict(or(msg.Value("error"), ojson.NewObject())); e != nil {
			text = e.Value("message")
		}
		events = append(events, jsonval.NewDict("kind", "done", "ok", false,
			"text", jsonval.Str(or(or(text, pending.Value("error")), i18n.T(ctx, "Codex stopped working.")))))
	}
	return events, nil
}

// AssistantInput is what the assistant reads: the context in the app, the last turns of the conversation and the
// owner's new message.
func AssistantInput(data, project jsonval.Dict) string {
	var lines []string
	conversation, _ := or(data.Value("conversation"), []any{}).([]any)
	if len(conversation) > 12 {
		conversation = conversation[len(conversation)-12:]
	}
	for _, t := range conversation {
		turn := dict(t)
		if turn == nil || !jsonval.Truthy(turn.Value("text")) {
			continue
		}
		who := "Assistant"
		if turn.Value("role") == "user" {
			who = "User"
		}
		lines = append(lines, who+": "+jsonval.Slice(jsonval.Str(turn.Value("text")), 0, 4000))
	}
	context := jsonval.NewDict("project_id", project.Value("id"), "project_name", project.Value("name"),
		"revision", project.Value("revision"), "selected_element", data.Value("selected"),
		"open_level", data.Value("parent_id"))
	if task, ok := data.Value("task").(string); ok && ConversationID.MatchString(task) {
		context.Set("open_task", task) // the owner is looking at this task's window
	}
	parts := []string{"Context in the app: " + ojson.Dumps(context, -1)}
	if len(lines) > 0 {
		parts = append(parts, "The conversation so far:\n"+strings.Join(lines, "\n"))
	}
	parts = append(parts, "The user's new message:\n"+jsonval.Strip(jsonval.Str(data.Value("message"))))
	return strings.Join(parts, "\n\n")
}

func finish(run *assistantRun, state string, text *string) {
	runsLock.Lock()
	defer runsLock.Unlock()
	if run.state != "running" {
		return
	}
	run.state = state
	if text != nil {
		run.events = append(run.events, jsonval.NewDict("kind", "done", "ok", state == "done", "text", *text))
	}
}

type parser func(ctx context.Context, line string, pending jsonval.Dict) ([]any, error)

func drive(ctx context.Context, run *assistantRun, cmd []string, env []string, prompt, work string, parse parser) {
	defer os.RemoveAll(work)
	proc := exec.Command(cmd[0], cmd[1:]...)
	proc.Dir = work
	proc.Env = append(os.Environ(), env...)
	stdin, err1 := proc.StdinPipe()
	stdout, err2 := proc.StdoutPipe()
	stderr, err3 := proc.StderrPipe()
	if err := errors.Join(err1, err2, err3); err != nil {
		text := i18n.T(ctx, "Could not start the program: {error}", i18n.P{"error": err.Error()})
		finish(run, "failed", &text)
		return
	}
	if err := proc.Start(); err != nil {
		text := i18n.T(ctx, "Could not start the program: {error}", i18n.P{"error": err.Error()})
		finish(run, "failed", &text)
		return
	}
	runsLock.Lock()
	run.proc = proc
	cancelled := run.state != "running"
	runsLock.Unlock()
	if cancelled { // cancelled before the program even started
		proc.Process.Kill()
	}
	var errText strings.Builder
	errDone := make(chan struct{})
	go func() {
		io.Copy(&errText, stderr)
		close(errDone)
	}()
	timer := time.AfterFunc(AssistantLimit, func() { proc.Process.Kill() })
	io.WriteString(stdin, prompt) // fails when the program was stopped before it read the prompt
	stdin.Close()
	pending := ojson.NewObject()
	reader := bufio.NewReader(stdout)
	for {
		line, readErr := reader.ReadString('\n')
		if jsonval.Strip(line) != "" {
			if events, err := parse(ctx, line, pending); err == nil {
				runsLock.Lock()
				for _, e := range events {
					if run.state != "running" {
						break
					}
					event := e.(jsonval.Dict)
					if event.Value("kind") == "done" {
						if !jsonval.Truthy(event.Value("text")) && jsonval.Truthy(pending.Value("last")) {
							event.Set("text", pending.Value("last"))
						}
						if jsonval.Truthy(event.Value("ok")) {
							run.state = "done"
						} else {
							run.state = "failed"
						}
					}
					run.events = append(run.events, event)
				}
				runsLock.Unlock()
			}
		}
		if readErr != nil {
			break
		}
	}
	<-errDone
	waitErr := proc.Wait()
	timer.Stop()
	if waitErr != nil {
		code := -1
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) && exit.ExitCode() >= 0 {
			code = exit.ExitCode()
		} else if errors.As(waitErr, &exit) {
			code = -signalOf(exit)
		}
		lines := splitLines(jsonval.Strip(errText.String()))
		detail := ""
		if len(lines) > 0 {
			detail = jsonval.Slice(lines[len(lines)-1], 0, 200)
		}
		text := jsonval.Strip(i18n.T(ctx, "{provider} exited with code {code}.", i18n.P{"provider": run.provider, "code": code}) +
			" " + detail)
		finish(run, "failed", &text)
	} else {
		empty := ""
		finish(run, "done", &empty)
	}
	runsLock.Lock()
	record := jsonval.NewDict("id", run.id, "project_id", run.projectID, "provider", run.provider, "model", run.model,
		"message", run.message, "started_at", run.startedAt, "state", run.state, "conversation_id", run.conversationID)
	events := append([]any(nil), run.events...)
	runsLock.Unlock()
	// History is a convenience; a failed write must not break the panel.
	if err := Record(ctx, record, events); err != nil {
		fmt.Fprintln(os.Stderr, "assistant history:", err)
	}
}

func signedIn(ctx context.Context, provider string) bool {
	for _, item := range Status(ctx).List("providers") {
		d := dict(item)
		if d.Value("panel") == provider {
			return jsonval.Truthy(dict(d.Value("subscription")).Value("signed_in")) || jsonval.Truthy(dict(d.Value("api_key")).Value("set"))
		}
	}
	return false
}

// StartAssistant starts a run of the assistant in the background and returns its first view.
func StartAssistant(ctx context.Context, data jsonval.Dict, url, token string) (jsonval.Dict, error) {
	provider, _ := data.Value("provider").(string)
	if provider != "Claude" && provider != "Codex" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The assistant works with Claude or Codex. The local demo only prepares drafts."))
	}
	message := jsonval.Strip(jsonval.Str(or(data.Value("message"), "")))
	if message == "" || jsonval.Len(message) > 8000 {
		return nil, apperr.Invalidf(i18n.T(ctx, "Write a message of up to 8000 characters."))
	}
	binary := which(programs[provider])
	if binary == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The server has no {provider} program. See the Agent access page.",
			i18n.P{"provider": provider}))
	}
	if !signedIn(ctx, provider) {
		return nil, apperr.Invalidf(i18n.T(ctx, "{provider} is neither signed in nor has an API key. Sign it in on the "+
			"Agent access page.", i18n.P{"provider": provider}))
	}
	projects, err := store.Projects(ctx)
	if err != nil {
		return nil, err
	}
	var project jsonval.Dict
	for _, p := range projects {
		if jsonval.Equal(p.Value("id"), data.Value("project_id")) {
			project = p
			break
		}
	}
	if project == nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "The project was not found."))
	}
	conversationID := or(data.Value("conversation_id"), nil)
	if conversationID != nil && !ConversationID.MatchString(jsonval.Str(conversationID)) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invalid conversation ID."))
	}
	model := or(data.Value("model"), nil)
	if model != nil && !ModelID.MatchString(jsonval.Str(model)) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invalid model name."))
	}
	work, err := os.MkdirTemp("", "tenetmap-assistant-")
	if err != nil {
		return nil, err
	}
	cmd, env, err := AssistantCommand(provider, binary, url, token, work, model)
	if err != nil {
		os.RemoveAll(work)
		return nil, err
	}
	run := &assistantRun{id: store.UUIDHex()[:12], provider: provider, projectID: jsonval.Str(project.Value("id")),
		state: "running", model: model, conversationID: conversationID, message: message, events: []any{},
		startedAt: time.Now().Unix()}
	runsLock.Lock()
	hourAgo := time.Now().Unix() - 3600
	for id, old := range runs {
		if old.state != "running" && old.startedAt < hourAgo {
			delete(runs, id)
		}
	}
	runs[run.id] = run
	runsLock.Unlock()
	parse := ParseCodex
	if provider == "Claude" {
		parse = ParseClaude
	}
	// The run keeps the language of this request for its messages.
	go drive(i18n.With(context.Background(), i18n.Language(ctx)), run, cmd, env, AssistantInput(data, project), work, parse)
	return RunView(ctx, run.id, int64(0))
}

// RunView is the state of a run with its events from after on (Python slicing: a negative after counts from the
// end).
func RunView(ctx context.Context, runID any, after any) (jsonval.Dict, error) {
	runsLock.Lock()
	defer runsLock.Unlock()
	id, _ := runID.(string)
	run := runs[id]
	if run == nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "This conversation with the agent was not found."))
	}
	if after == nil {
		after = int64(0)
	}
	from, err := pyInt(after)
	if err != nil {
		return nil, err
	}
	n := int64(len(run.events))
	if from < 0 {
		from = max(0, from+n)
	}
	from = min(from, n)
	events := append([]any{}, run.events[from:]...)
	return jsonval.NewDict("id", run.id, "provider", run.provider, "state", run.state, "events", events, "total", n,
		"started_at", run.startedAt), nil
}

// CancelAssistant stops a run.
func CancelAssistant(ctx context.Context, runID any) (jsonval.Dict, error) {
	runsLock.Lock()
	id, _ := runID.(string)
	run := runs[id]
	if run == nil {
		runsLock.Unlock()
		return nil, apperr.Invalidf(i18n.T(ctx, "This conversation with the agent was not found."))
	}
	var proc *exec.Cmd
	if run.state == "running" {
		run.state = "cancelled"
		run.events = append(run.events, jsonval.NewDict("kind", "done", "ok", false, "text", i18n.T(ctx, "Stopped at your request.")))
		proc = run.proc
	}
	runsLock.Unlock()
	if proc != nil && proc.Process != nil {
		proc.Process.Kill()
	}
	return RunView(ctx, id, int64(0))
}

// ConversationView is the whole panel conversation: stored runs plus the ones still running in memory.
func ConversationView(ctx context.Context, conversationID any) (jsonval.Dict, error) {
	id := jsonval.Str(or(conversationID, ""))
	if !ConversationID.MatchString(id) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invalid conversation ID."))
	}
	stored, err := Conversation(ctx, conversationID, 40)
	if err != nil {
		return nil, err
	}
	var list []jsonval.Dict
	seen := map[string]bool{}
	for _, r := range stored {
		key := jsonval.Str(r.Value("id"))
		if !seen[key] {
			seen[key] = true
			list = append(list, r)
		}
	}
	runsLock.Lock()
	var live []*assistantRun
	for _, run := range runs {
		if jsonval.Equal(run.conversationID, conversationID) && !seen[run.id] {
			live = append(live, run)
		}
	}
	sort.Slice(live, func(i, j int) bool { return live[i].id < live[j].id })
	for _, run := range live {
		list = append(list, jsonval.NewDict("id", run.id, "provider", run.provider, "model", run.model,
			"message", run.message, "state", run.state, "started_at", run.startedAt,
			"events", append([]any{}, run.events...)))
	}
	runsLock.Unlock()
	sort.SliceStable(list, func(i, j int) bool { return greater(list[j].Value("started_at"), list[i].Value("started_at")) })
	out := make([]any, len(list))
	for i, r := range list {
		out[i] = r
	}
	return jsonval.NewDict("id", conversationID, "runs", out), nil
}

// signalOf is the number of the signal that stopped a program; Python reports it as a negative exit code.
func signalOf(exit *exec.ExitError) int {
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return int(status.Signal())
	}
	return 1
}
