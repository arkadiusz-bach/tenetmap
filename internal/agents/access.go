package agents

// Read-only status of the agent providers the panel can use.
//
// Nothing here signs in or stores secrets. It only reports whether a provider's CLI is installed in the server
// image, whether that CLI already holds a subscription login (asked from the CLI itself, never read from its
// credential files), and whether a fallback API key is set in the environment. Secret values never reach this
// code: only their presence and where they came from.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

type provider struct {
	id, name, vendor, panel, command, plan, apiEnv, tokenEnv string
}

var providers = []provider{
	{"claude", "Claude", "Anthropic", "Claude", "claude", i18n.N_("Claude Pro or Max"), "ANTHROPIC_API_KEY",
		"CLAUDE_CODE_OAUTH_TOKEN"},
	{"openai", "ChatGPT / Codex", "OpenAI", "Codex", "codex", i18n.N_("ChatGPT Plus, Pro or Business"),
		"OPENAI_API_KEY", ""},
}

var (
	cacheLock sync.Mutex
	versions  = map[string]any{}
	modelsOf  = map[string][]any{}
)

// ClaudeModels are the aliases Claude Code accepts for the newest model of each family.
var ClaudeModels = [][2]string{{"fable", "Fable"}, {"opus", "Opus"}, {"sonnet", "Sonnet"}, {"haiku", "Haiku"}}

// ModelID is a model name the panel passes on to a CLI. Like Python's $, it allows a final newline.
var ModelID = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9._-]{0,63}\n?\z`)

// which is shutil.which: the program's path on PATH, or "".
// Which is shutil.which: the path of a program on PATH, or "".
func Which(name string) string { return which(name) }

func which(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}

type result struct {
	stdout, stderr string
	code           int
}

// run runs a command with a time limit; ok is false when it could not start or did not finish in time.
func run(timeout time.Duration, env []string, stdin io.Reader, name string, args ...string) (result, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return result{}, false
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return result{}, false
		}
		code = exit.ExitCode()
		if code < 0 { // killed by a signal: Python reports the negative signal number
			code = -1
		}
	}
	return result{out.String(), errOut.String(), code}, true
}

// codexModels are the models Codex lists in its own picker, best first.
func codexModels(binary string) []any {
	cacheLock.Lock()
	cached, ok := modelsOf[binary]
	cacheLock.Unlock()
	if ok {
		return cached
	}
	var items []any
	if r, ok := run(20*time.Second, nil, nil, binary, "debug", "models"); ok && r.code == 0 {
		if data, err := ojson.LoadsPy([]byte(r.stdout)); err == nil {
			if d := dict(data); d != nil {
				items, _ = d.Value("models").([]any)
			}
		}
	}
	type entry struct {
		item     jsonval.Dict
		priority float64
	}
	var listed []entry
	for _, raw := range items {
		m := dict(raw)
		if m == nil || m.Value("visibility") != "list" {
			continue
		}
		slug := ""
		if v, ok := m.Get("slug"); ok {
			slug = jsonval.Str(v)
		}
		if !ModelID.MatchString(slug) {
			continue
		}
		priority := 999.0
		if v, ok := m.Get("priority"); ok {
			priority, _ = jsonval.Number(v)
		}
		listed = append(listed, entry{m, priority})
	}
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].priority < listed[j].priority })
	models := []any{}
	for _, e := range listed {
		models = append(models, jsonval.NewDict("id", e.item.Value("slug"), "name", or(e.item.Value("display_name"), e.item.Value("slug"))))
	}
	if len(models) > 0 {
		cacheLock.Lock()
		modelsOf[binary] = models
		cacheLock.Unlock()
	}
	return models
}

// Models are the models a provider's CLI offers, or none without the CLI.
func Models(specID, binary string) []any {
	if binary == "" {
		return []any{}
	}
	if specID == "claude" {
		out := []any{}
		for _, m := range ClaudeModels {
			out = append(out, jsonval.NewDict("id", m[0], "name", m[1]))
		}
		return out
	}
	return codexModels(binary)
}

func version(binary string) any {
	cacheLock.Lock()
	v, ok := versions[binary]
	cacheLock.Unlock()
	if ok {
		return v
	}
	var found any
	if r, ok := run(5*time.Second, nil, nil, binary, "--version"); ok {
		text := r.stdout
		if text == "" {
			text = r.stderr
		}
		lines := splitLines(jsonval.Strip(text))
		if r.code == 0 && len(lines) > 0 {
			found = jsonval.Slice(lines[0], 0, 80)
		}
	}
	cacheLock.Lock()
	versions[binary] = found
	cacheLock.Unlock()
	return found
}

// splitLines is Python's str.splitlines().
func splitLines(s string) []string {
	var lines []string
	start := 0
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, string(r[start:i]))
			if r[i] == '\r' && i+1 < len(r) && r[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(r) {
		lines = append(lines, string(r[start:]))
	}
	return lines
}

// ask runs a provider CLI's own status command; ok is false when it cannot be asked.
func ask(binary string, args ...string) (result, bool) {
	return run(10*time.Second, []string{"NO_COLOR=1"}, nil, binary, args...)
}

// Login detection asks each CLI (`claude auth status`, `codex login status`) and never opens the files where the
// CLIs keep their tokens: the app stays out of the credentials entirely.

// claudeLogin is the subscription and the API key source as Claude Code reports them.
func claudeLogin(binary string) (jsonval.Dict, any) {
	if os.Getenv("CLAUDE_CODE_OAUTH_TOKEN") != "" {
		return jsonval.NewDict("source", "CLAUDE_CODE_OAUTH_TOKEN", "plan", nil), nil
	}
	if binary == "" {
		return nil, nil
	}
	r, ok := ask(binary, "auth", "status", "--json")
	if !ok {
		return nil, nil
	}
	parsed, err := ojson.LoadsPy([]byte(r.stdout))
	data := dict(parsed)
	if err != nil || data == nil || !jsonval.Truthy(data.Value("loggedIn")) {
		return nil, nil
	}
	if data.Value("authMethod") == "claude.ai" {
		plan, _ := data.Value("subscriptionType").(string)
		var p any
		if _, isString := data.Value("subscriptionType").(string); isString {
			p = plan
		}
		return jsonval.NewDict("source", "claude auth status", "plan", p), nil
	}
	return nil, "claude auth status"
}

// codexLogin is the subscription and the API key source as `codex login status` reports them.
func codexLogin(binary string) (jsonval.Dict, any) {
	if binary == "" {
		return nil, nil
	}
	r, ok := ask(binary, "login", "status")
	if !ok || r.code != 0 {
		return nil, nil
	}
	said := r.stdout + r.stderr
	if strings.Contains(said, "ChatGPT") {
		return jsonval.NewDict("source", "codex login status", "plan", nil), nil
	}
	if strings.Contains(said, "API key") {
		return nil, "codex login status"
	}
	return nil, nil
}

// ClaudeCommands are the commands the owner runs in a terminal to sign Claude Code in or out on this server. The
// server runs only in a container (assumption z-docker), whose host name is the container's ID, so the commands go
// through docker exec.
func ClaudeCommands() jsonval.Dict {
	host, _ := os.Hostname()
	prefix := "docker exec -it " + host + " "
	return jsonval.NewDict("login", prefix+"claude auth login", "logout", prefix+"claude auth logout")
}

// Status is the state of each provider for the Agent access page.
func Status(ctx context.Context) jsonval.Dict {
	list := []any{}
	anyInstalled := false
	for _, spec := range providers {
		binary := which(spec.command)
		var login jsonval.Dict
		var storedKey any
		if spec.id == "claude" {
			login, storedKey = claudeLogin(binary)
		} else {
			login, storedKey = codexLogin(binary)
		}
		keySource := storedKey
		if os.Getenv(spec.apiEnv) != "" {
			keySource = spec.apiEnv
		}
		var ver any
		if binary != "" {
			ver = version(binary)
			anyInstalled = true
		}
		var source, plan, commands any
		if login != nil {
			source, plan = login.Value("source"), login.Value("plan")
		}
		if spec.id == "claude" {
			commands = ClaudeCommands()
		}
		list = append(list, jsonval.NewDict(
			"id", spec.id, "name", spec.name, "vendor", spec.vendor, "panel", spec.panel,
			"plan", i18n.T(ctx, spec.plan),
			"cli", jsonval.NewDict("command", spec.command, "installed", binary != "", "version", ver),
			"subscription", jsonval.NewDict("signed_in", login != nil, "source", source, "plan", plan),
			"api_key", jsonval.NewDict("set", jsonval.Truthy(keySource), "env", spec.apiEnv, "source", keySource),
			"models", Models(spec.id, binary),
			"commands", commands,
		))
	}
	image := "standalone"
	if anyInstalled {
		image = "agents"
	}
	return jsonval.NewDict("image", image, "providers", list, "checked_at", time.Now().Unix())
}

// Codex sign-in through the app: `codex login --device-auth` prints a link and a one-time code, the owner confirms
// them in their own browser, and Codex stores its own login. The app never sees the tokens; it only relays the link
// and the code.

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	link = regexp.MustCompile(`https://\S+`)
	code = regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4,8}\b`)
)

// LoginLimit is how long a sign-in may wait for the owner.
var LoginLimit = 15 * time.Minute

type loginSession struct {
	provider, state      string
	url, code            any
	message              string // kept in English, shown in the language of each request
	startedAt, expiresAt int64
	proc                 *exec.Cmd
}

var (
	loginLock sync.Mutex
	login     *loginSession
)

func public(ctx context.Context, s *loginSession) jsonval.Dict {
	if s == nil {
		return jsonval.NewDict("state", "idle")
	}
	var message any
	if s.message != "" {
		message = i18n.T(ctx, s.message)
	}
	return jsonval.NewDict("provider", s.provider, "state", s.state, "url", s.url, "code", s.code,
		"started_at", s.startedAt, "expires_at", s.expiresAt, "message", message)
}

func watch(s *loginSession, proc *exec.Cmd, stdout io.ReadCloser) {
	reader := bufio.NewReader(stdout)
	for {
		raw, err := reader.ReadString('\n')
		if raw != "" {
			line := jsonval.Strip(ansi.ReplaceAllString(raw, ""))
			loginLock.Lock()
			if s.url == nil && link.MatchString(line) {
				s.url = link.FindString(line)
			} else if s.url != nil && s.code == nil && code.MatchString(line) {
				s.code = code.FindString(line)
			}
			loginLock.Unlock()
		}
		if err != nil {
			break
		}
	}
	done := make(chan error, 1)
	go func() { done <- proc.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-time.After(LoginLimit):
		proc.Process.Kill()
		err = <-done
	}
	loginLock.Lock()
	defer loginLock.Unlock()
	if s.state != "pending" {
		return
	}
	if err == nil {
		s.state, s.message = "done", i18n.N_("Signed in with the ChatGPT subscription.")
	} else {
		s.state, s.message = "failed", i18n.N_("The sign-in failed or the code expired. Try again.")
	}
}

// LoginState is the state of the latest sign-in from the app.
func LoginState(ctx context.Context) jsonval.Dict {
	loginLock.Lock()
	defer loginLock.Unlock()
	return public(ctx, login)
}

// StartLogin starts `codex login --device-auth` and waits up to ten seconds for its link and code.
func StartLogin(ctx context.Context, provider any) (jsonval.Dict, error) {
	if provider != "openai" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Only Codex can be signed in from the app. Sign Claude in with Claude Code."))
	}
	binary := which("codex")
	if binary == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The server has no codex program. Run the agents image."))
	}
	loginLock.Lock()
	if login != nil && login.state == "pending" {
		defer loginLock.Unlock()
		return public(ctx, login), nil
	}
	loginLock.Unlock()
	proc := exec.Command(binary, "login", "--device-auth")
	proc.Env = append(os.Environ(), "NO_COLOR=1")
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	proc.Stdout, proc.Stderr = writer, writer
	if err := proc.Start(); err != nil {
		reader.Close()
		writer.Close()
		return nil, apperr.Invalidf(err.Error())
	}
	writer.Close()
	now := time.Now().Unix()
	s := &loginSession{provider: "openai", state: "pending", startedAt: now,
		expiresAt: now + int64(LoginLimit/time.Second), proc: proc}
	loginLock.Lock()
	login = s
	loginLock.Unlock()
	go func() {
		watch(s, proc, reader)
		reader.Close()
	}()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		loginLock.Lock()
		if s.code != nil || s.state != "pending" {
			defer loginLock.Unlock()
			return public(ctx, s), nil
		}
		loginLock.Unlock()
		time.Sleep(100 * time.Millisecond)
	}
	CancelLogin(ctx)
	return nil, apperr.Invalidf(i18n.T(ctx, "Codex gave no sign-in code. Check the server's connection to the internet."))
}

// CancelLogin stops a pending sign-in.
func CancelLogin(ctx context.Context) jsonval.Dict {
	loginLock.Lock()
	s := login
	if s == nil || s.state != "pending" {
		defer loginLock.Unlock()
		return public(ctx, s)
	}
	s.state, s.message = "cancelled", i18n.N_("The sign-in was cancelled.")
	loginLock.Unlock()
	s.proc.Process.Kill()
	loginLock.Lock()
	defer loginLock.Unlock()
	return public(ctx, s)
}

// Logout signs Codex out; Claude is signed out in Claude Code.
func Logout(ctx context.Context, provider any) (jsonval.Dict, error) {
	if provider != "openai" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Sign Claude out in Claude Code with the /logout command."))
	}
	binary := which("codex")
	if binary == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The server has no codex program."))
	}
	r, ok := run(15*time.Second, nil, nil, binary, "logout")
	if !ok {
		return nil, apperr.Invalidf(i18n.T(ctx, "Codex did not answer the sign-out."))
	}
	if r.code != 0 {
		return nil, apperr.Invalidf(i18n.T(ctx, "Codex did not sign the account out."))
	}
	return Status(ctx), nil
}
