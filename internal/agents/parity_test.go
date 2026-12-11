package agents

// The parity test runs one script with this package and compares the answers with testdata/expected.txt, which
// agent_access.py, agent_usage.py and agent_panel.py recorded. The run has a folder with stand-ins for the claude and
// codex programs (the test binary itself, see fakecli_test.go) and a local MCP endpoint for the planner (see paritytest).

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcp"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

var (
	testDirs []string
	server   *httptest.Server
)

func folder() string { return os.Getenv("FAKE_CLI_DIR") }

func install(names []any) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for _, name := range []string{"claude", "codex"} {
		path := filepath.Join(folder(), "bin", name)
		wanted := false
		for _, n := range names {
			wanted = wanted || n == name
		}
		if wanted {
			script := fmt.Sprintf("#!/bin/sh\nTENETMAP_FAKECLI=%s exec \"%s\" \"$@\"\n", name, self)
			if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
				return err
			}
		} else {
			os.Remove(path)
		}
	}
	return nil
}

func calls(name string) (any, error) {
	path := filepath.Join(folder(), name+".calls.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return []any{}, nil
	}
	os.Remove(path)
	found, err := ojson.LoadsPy(data)
	if err != nil {
		return nil, err
	}
	here, _ := os.Getwd() // the package folder, where a program starts without its own folder
	for _, c := range found.([]any) {
		call := c.(jsonval.Dict)
		if cwd := jsonval.Str(call.Value("cwd")); strings.HasPrefix(cwd, os.TempDir()) || cwd == here {
			args := []any{}
			for _, a := range call.List("args") {
				args = append(args, strings.ReplaceAll(a.(string), cwd, "WORK"))
			}
			call.Set("args", args)
			call.Set("cwd", "WORK")
		}
	}
	return found, nil
}

func serve() string {
	if server == nil {
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := i18n.With(context.Background(), "en")
			auth := r.Header.Get("Authorization")
			var member jsonval.Dict
			if strings.HasPrefix(auth, "Bearer ") {
				member, _ = team.Authenticate(ctx, auth[7:])
			}
			if member == nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			body, _ := io.ReadAll(r.Body)
			msg, _ := ojson.LoadsPy(body)
			scope, _ := member.Value("project_id").(string)
			code, answer, err := mcp.HandleHTTP(ctx, msg, r.Header, jsonval.Str(member.Value("name")), "http://test", scope)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			if answer != nil {
				io.WriteString(w, ojson.Dumps(answer, -1))
			}
		}))
	}
	return server.URL
}

func waitRun(ctx context.Context, id any) (any, error) {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		view, err := RunView(ctx, id, nil)
		if err != nil {
			return nil, err
		}
		if view.Value("state") != "running" {
			history, err := History(ctx, int64(500), nil)
			if err != nil {
				return nil, err
			}
			for _, r := range history.List("runs") {
				if jsonval.Equal(r.(jsonval.Dict).Value("id"), id) {
					return RunView(ctx, id, nil)
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("TimeoutError %v", id)
}

func list(rows []jsonval.Dict, err error) (any, error) {
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out, err
}

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	str := func(k string) string { s, _ := arg(k).(string); return s }
	switch fn {
	case "agentctl.install":
		names, _ := arg("names").([]any)
		return nil, install(names)
	case "agentctl.rules":
		return nil, os.WriteFile(filepath.Join(folder(), str("name")+".json"), []byte(ojson.Dumps(arg("rules"), -1)), 0o666)
	case "agentctl.calls":
		return calls(str("name"))
	case "agentctl.setenv":
		if arg("value") == nil {
			return nil, os.Unsetenv(str("name"))
		}
		return nil, os.Setenv(str("name"), str("value"))
	case "agentctl.old_table":
		if _, err := store.Projects(ctx); err != nil {
			return nil, err
		}
		return nil, store.Quiet(ctx, true, func(tx *store.Tx) error {
			if _, err := tx.Exec(`CREATE TABLE assistant_runs(id TEXT PRIMARY KEY, project_id TEXT, provider TEXT,
        model TEXT, message TEXT, started_at INTEGER, finished_at INTEGER, state TEXT, error TEXT, steps TEXT,
        drafts TEXT, tasks TEXT, input_tokens INTEGER, output_tokens INTEGER, cached_tokens INTEGER, cost_usd REAL)`); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO assistant_runs(id, project_id, provider, started_at, finished_at, state, steps) ` +
				`VALUES('before', 'orders', 'Claude', 50, 60, 'done', '[{"tool": "get_rules", "ok": true}]')`)
			return err
		})
	case "agentctl.parse":
		pending := ojson.NewObject()
		parse := ParseCodex
		if arg("provider") == "Claude" {
			parse = ParseClaude
		}
		out := []any{}
		for _, line := range arg("lines").([]any) {
			events, err := parse(ctx, line.(string), pending)
			if err != nil {
				out = append(out, "broken")
			} else {
				out = append(out, events)
			}
		}
		return jsonval.NewDict("events", out, "pending", pending), nil
	case "agentctl.command":
		work, err := os.MkdirTemp("", "command-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(work)
		provider := str("provider")
		cmd, env, err := AssistantCommand(provider, "/bin/"+strings.ToLower(provider), "http://127.0.0.1:1", "TOKEN", work,
			arg("model"))
		if err != nil {
			return nil, err
		}
		list := []any{}
		for _, c := range cmd {
			list = append(list, strings.ReplaceAll(c, work, "WORK"))
		}
		environment := ojson.NewObject()
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			environment.Set(k, v)
		}
		var text, mode any
		if data, err := os.ReadFile(filepath.Join(work, "mcp.json")); err == nil {
			text = string(data)
			info, _ := os.Stat(filepath.Join(work, "mcp.json"))
			mode = fmt.Sprintf("0o%o", info.Mode().Perm())
		}
		return jsonval.NewDict("cmd", list, "env", environment, "config", text, "mode", mode), nil
	case "agentctl.history":
		data, err := History(ctx, nil, nil)
		if err != nil {
			return nil, err
		}
		rows := data.List("runs")
		key := func(v any) string {
			r := v.(jsonval.Dict)
			return jsonval.Str(r.Value("state")) + "\x00" + jsonval.Str(r.Value("provider")) + "\x00" + jsonval.Str(r.Value("model"))
		}
		sort.SliceStable(rows, func(i, j int) bool { return key(rows[i]) < key(rows[j]) })
		return data, nil
	case "agentctl.serve":
		return serve(), nil
	case "agentctl.wait_run":
		return waitRun(ctx, arg("id"))
	case "agentctl.wait_login":
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if state := LoginState(ctx); state.Value("state") != "pending" {
				return state, nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil, fmt.Errorf("TimeoutError login")
	case "agent_access.status":
		return Status(ctx), nil
	case "agent_access.login_state":
		return LoginState(ctx), nil
	case "agent_access.start_login":
		return StartLogin(ctx, arg("provider"))
	case "agent_access.cancel_login":
		return CancelLogin(ctx), nil
	case "agent_access.logout":
		return Logout(ctx, arg("provider"))
	case "agent_usage.record":
		events, _ := arg("events").([]any)
		return nil, Record(ctx, arg("run").(jsonval.Dict), events)
	case "agent_usage.history":
		return History(ctx, arg("limit"), arg("now"))
	case "agent_usage.conversation":
		limit := int64(40)
		if n, ok := jsonval.Int(arg("limit")); ok {
			limit = n
		}
		return list(Conversation(ctx, arg("conversation_id"), limit))
	case "agent_panel.demo_ops":
		return DemoOps(ctx, arg("project").(jsonval.Dict), arg("selected"), str("prompt"), arg("parent_id"))
	case "agent_panel._result_ids":
		return ResultIDs(arg("text")), nil
	case "agent_panel._assistant_input":
		return AssistantInput(arg("data").(jsonval.Dict), arg("project").(jsonval.Dict)), nil
	case "agent_panel.plan":
		return Plan(ctx, arg("data").(jsonval.Dict), str("url"), str("token"))
	case "agent_panel.start_assistant":
		return StartAssistant(ctx, arg("data").(jsonval.Dict), str("url"), str("token"))
	case "agent_panel.run_view":
		return RunView(ctx, arg("run_id"), arg("after"))
	case "agent_panel.cancel_assistant":
		return CancelAssistant(ctx, arg("run_id"))
	case "agent_panel.conversation_view":
		return ConversationView(ctx, arg("conversation_id"))
	case "store.map_data":
		return store.MapData(ctx, str("project_id"))
	case "store.projects":
		return list(store.Projects(ctx))
	case "team.register_builtin":
		return nil, team.RegisterBuiltin(ctx, str("key"), str("name"), str("token"), jsonval.Truthy(arg("internal")))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

var volatile = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`"duration_s": \d+`), `"duration_s": D`},
	{regexp.MustCompile(`\b\d{10}\b`), "NOW"},
	{regexp.MustCompile(`127\.0\.0\.1:\d{4,5}`), "127.0.0.1:PORT"},
	{regexp.MustCompile(`\b[0-9a-f]{12}\b`), "RUN"},
	{regexp.MustCompile(`\b([ne])-[0-9a-f]{8}\b`), "$1-ID"},
	{regexp.MustCompile(`"error": "KeyError"`), `"error": "invalid"`}, // the server answers a KeyError with 400 too
}

func TestAgentsParity(t *testing.T) {
	defer store.Close()
	runs, login = map[string]*assistantRun{}, nil // a run of -count=2 starts without the state of the one before
	paritytest.RunWith(t, "testdata/steps.json", call, paritytest.Options{
		Setup: func(t *testing.T) []string {
			dir := t.TempDir()
			os.Mkdir(filepath.Join(dir, "bin"), 0o777)
			testDirs = append(testDirs, dir)
			return []string{"FAKE_CLI_DIR=" + dir, "PATH=" + filepath.Join(dir, "bin") + ":" + paritytest.SystemPath(t.TempDir()),
				"ANTHROPIC_API_KEY=", "OPENAI_API_KEY=", "CLAUDE_CODE_OAUTH_TOKEN="}
		},
		Normalize: func(s string) string {
			s = paritytest.Container(s)
			for _, d := range testDirs {
				s = strings.ReplaceAll(s, d, "TMP")
			}
			for _, v := range volatile {
				s = v.re.ReplaceAllString(s, v.with)
			}
			return s
		},
	})
}
