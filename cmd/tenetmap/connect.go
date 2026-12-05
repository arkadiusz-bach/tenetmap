package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pydiff"
	"github.com/arkadiusz-bach/tenetmap/internal/toml"
)

type clientInfo struct{ key, label, program string }

var clients = []clientInfo{
	{"claude", "Claude", "Claude Code"},
	{"codex", "Codex", "Codex"},
}

func clientByKey(key string) (clientInfo, bool) {
	for _, c := range clients {
		if c.key == key {
			return c, true
		}
	}
	return clientInfo{}, false
}

const (
	hookPath   = "/api/hook/" // in every hook command this tool writes
	serverName = "tenetmap"   // the MCP server's name in client configs
	configName = "tenetmap"   // ~/.config/tenetmap/headers/ holds the token files
	tomlMark   = "# Tenetmap: the MCP server of the project map (tenetmap connect)"
	// The hook prints this when the map does not answer. It goes inside single quotes in a shell command.
	unavailable = "The Tenetmap project map ({server}) is unavailable, so the binding rules of the project were not loaded. " +
		"Before changing code, ask the human to start Tenetmap or to confirm that you may work without the map."
	hooksDescription = "Tenetmap: the binding rules of the project from the map at session start and their " +
		"changes before each prompt."
)

// helperCommand reads the token file. Claude Code runs the helper in a shell, Codex may run it as a plain
// command: `sh -c` works in both, and $HOME expands on each person's machine, so the repository files are
// the same for everyone.
func helperCommand(project, client string) string {
	return "sh -c 'cat \"${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/" + project + "--" + client + ".json\"'"
}

func hookCommand(s *Server, project, client, event string) string {
	url := fmt.Sprintf("%s/api/hook/%s?project=%s&client=%s", s.url, event, quote(project), client)
	// The agent's token goes along when its header file exists on this machine, so the reply says what waits
	// for this agent. Without it the hook still works, as for anyone who cloned the repository.
	token := `h="${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/` + project + "--" + client + `.header"; ` +
		`set --; [ -r "$h" ] && set -- -H "@$h"; `
	maxTime := 8
	if event == "session-start" {
		maxTime = 10
	}
	curl := fmt.Sprintf("%scurl -fsS --noproxy '*' --max-time %d -H 'Content-Type: application/json' -H 'Origin: %s' "+
		"\"$@\" --data-binary @- '%s' 2>/dev/null", token, maxTime, s.origin, url)
	if event == "session-start" {
		return curl + " || echo '" + strings.ReplaceAll(unavailable, "{server}", s.url) + "'; exit 0"
	}
	return curl + "; exit 0" // between prompts stay quiet; a hook must never block the user's prompt
}

func hookGroups(s *Server, project, client string) *ojson.Object {
	hook := func(event string, timeout int) *ojson.Object {
		return ojson.NewObject().Set("type", "command").Set("command", hookCommand(s, project, client, event)).
			Set("timeout", timeout)
	}
	start := hook("session-start", 15)
	prompt := hook("prompt", 10)
	// When the agent is about to stop and something came for it during its turn, it goes on with that.
	stop := hook("stop", 10)
	if client == "codex" {
		// Codex passes about 2500 tokens of hook context by default; the rules index needs more.
		start.Set("statusMessage", "Loading the binding rules of the project from Tenetmap").Set("additionalContextLimit", 12000)
		prompt.Set("additionalContextLimit", 12000)
	}
	group := func(h *ojson.Object) *ojson.Object { return ojson.NewObject().Set("hooks", []any{h}) }
	return ojson.NewObject().Set("SessionStart", group(start)).Set("UserPromptSubmit", group(prompt)).Set("Stop", group(stop))
}

func ours(hook any) bool {
	o, ok := hook.(*ojson.Object)
	if !ok {
		return false
	}
	command := o.Value("command")
	if command == nil {
		command = ""
	}
	return strings.Contains(pyStr(command), hookPath)
}

// withHooks is the config with our hooks in place of earlier ones; other hooks stay as they were.
func withHooks(config *ojson.Object, groups *ojson.Object, path string) (*ojson.Object, error) {
	config = ojson.Clone(config).(*ojson.Object)
	if _, ok := config.Get("hooks"); !ok {
		config.Set("hooks", ojson.NewObject())
	}
	hooks, ok := config.Value("hooks").(*ojson.Object)
	if !ok {
		return nil, fail(tr("The hooks field in {path} has an unexpected format, so it stays as it is.", P{"path": path}))
	}
	for _, event := range groups.Keys() {
		kept := []any{}
		existing, _ := hooks.Value(event).([]any)
		for _, item := range existing {
			o, isObject := item.(*ojson.Object)
			var inner []any
			isList := false
			if isObject {
				inner, isList = o.Value("hooks").([]any)
			}
			if isList {
				rest := []any{}
				for _, h := range inner {
					if !ours(h) {
						rest = append(rest, h)
					}
				}
				if len(rest) > 0 {
					c := ojson.Clone(o).(*ojson.Object)
					c.Set("hooks", rest)
					kept = append(kept, c)
				} else if len(inner) == 0 {
					kept = append(kept, item)
				}
			} else {
				kept = append(kept, item)
			}
		}
		hooks.Set(event, append(kept, groups.Value(event)))
	}
	return config, nil
}

func withMCPServer(config *ojson.Object, s *Server, project string) (*ojson.Object, error) {
	config = ojson.Clone(config).(*ojson.Object)
	if _, ok := config.Get("mcpServers"); !ok {
		config.Set("mcpServers", ojson.NewObject())
	}
	servers, ok := config.Value("mcpServers").(*ojson.Object)
	if !ok {
		return nil, fail(tr("The mcpServers field in .mcp.json has an unexpected format, so it stays as it is."))
	}
	servers.Set(serverName, ojson.NewObject().Set("type", "http").Set("url", s.url+"/mcp").
		Set("headersHelper", helperCommand(project, "claude")))
	return config, nil
}

var (
	tomlHeader = regexp.MustCompile(`^\s*\[`)
	tomlOurs   = regexp.MustCompile(`^\s*\[\s*mcp_servers\.(?:` + serverName + `|"` + serverName + `")(?:\.[^\]]*)?\s*\]`)
)

// withCodexServer puts our [mcp_servers.tenetmap] table in .codex/config.toml, in place of an earlier one.
func withCodexServer(text string, s *Server, project string) (string, error) {
	var kept []string
	skipping := false
	for _, line := range pySplitLines(text) {
		if tomlHeader.MatchString(line) {
			skipping = tomlOurs.MatchString(line)
		}
		if !skipping && strings.TrimSpace(line) != tomlMark {
			kept = append(kept, line)
		}
	}
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	block := []string{
		tomlMark,
		"[mcp_servers." + serverName + "]",
		"url = " + ojson.Quote(s.url+"/mcp"),
		"http_headers_helper = " + ojson.Quote(helperCommand(project, "codex")),
	}
	lines := kept
	if len(kept) > 0 {
		lines = append(lines, "")
	}
	result := strings.Join(append(lines, block...), "\n") + "\n"
	if _, err := toml.Parse(result); err != nil {
		return "", fail(tr(".codex/config.toml would not be valid TOML after the change ({error}), so it stays as it is.",
			P{"error": err}))
	}
	return result, nil
}

// pySplitLines is str.splitlines() without the line ends.
func pySplitLines(s string) []string {
	lines := pydiff.SplitLinesKeepEnds(s)
	for i, line := range lines {
		if strings.HasSuffix(line, "\r\n") {
			lines[i] = line[:len(line)-2]
		} else if r, size := utf8.DecodeLastRuneInString(line); strings.ContainsRune(lineBreaks, r) {
			lines[i] = line[:len(line)-size]
		}
	}
	return lines
}

const lineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

func dumps(config *ojson.Object) string { return ojson.Dumps(config, 2) + "\n" }

type plannedFile struct {
	path    string
	old     string
	existed bool
	new     string
}

// plannedFiles lists the files that change.
func plannedFiles(root string, s *Server, project string, chosen []string) ([]plannedFile, error) {
	var files []plannedFile
	plan := func(path, text string) error {
		old, existed, err := readText(path)
		if err != nil {
			return err
		}
		if !existed || old != text {
			files = append(files, plannedFile{path, old, existed, text})
		}
		return nil
	}
	has := func(c string) bool {
		for _, x := range chosen {
			if x == c {
				return true
			}
		}
		return false
	}
	if has("claude") {
		settings := filepath.Join(root, ".claude", "settings.json")
		current, err := readJSON(settings)
		if err != nil {
			return nil, err
		}
		config, err := withHooks(current, hookGroups(s, project, "claude"), settings)
		if err != nil {
			return nil, err
		}
		if err := plan(settings, dumps(config)); err != nil {
			return nil, err
		}
		mcp := filepath.Join(root, ".mcp.json")
		current, err = readJSON(mcp)
		if err != nil {
			return nil, err
		}
		config, err = withMCPServer(current, s, project)
		if err != nil {
			return nil, err
		}
		if err := plan(mcp, dumps(config)); err != nil {
			return nil, err
		}
	}
	if has("codex") {
		hooks := filepath.Join(root, ".codex", "hooks.json")
		current, err := readJSON(hooks)
		if err != nil {
			return nil, err
		}
		if d := current.Value("description"); !truthy(d) {
			current.Set("description", hooksDescription)
		}
		config, err := withHooks(current, hookGroups(s, project, "codex"), hooks)
		if err != nil {
			return nil, err
		}
		if err := plan(hooks, dumps(config)); err != nil {
			return nil, err
		}
		path := filepath.Join(root, ".codex", "config.toml")
		text, _, err := readText(path)
		if err != nil {
			return nil, err
		}
		result, err := withCodexServer(text, s, project)
		if err != nil {
			return nil, err
		}
		if err := plan(path, result); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// truthy is Python's bool() of a JSON value.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case []any:
		return len(t) > 0
	case *ojson.Object:
		return t.Len() > 0
	case interface{ String() string }:
		n := t.String()
		return strings.Trim(n, "0.-+eE") != "" && !isZero(n)
	}
	return true
}

func isZero(n string) bool {
	var f float64
	_, err := fmt.Sscan(n, &f)
	return err == nil && f == 0
}

// savedHeaders are the headers saved for the connection, or nil.
func savedHeaders(project, client string) *ojson.Object {
	data, err := os.ReadFile(headersFile(project, client))
	if err != nil {
		return nil
	}
	v, err := ojson.Loads(data)
	if err != nil {
		return nil
	}
	o, ok := v.(*ojson.Object)
	if ok && strings.HasPrefix(pyStr(orEmpty(o.Value("Authorization"))), "Bearer ") {
		return o
	}
	return nil
}

func orEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

type step struct {
	client, action, name, id, environment string
}

// casefold is close to Python's str.casefold for the names of connections.
func casefold(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "ß", "ss")
}

// connectionPlan says what to do on the server for each client: keep the saved token, create a connection
// or reissue a token.
func connectionPlan(s *Server, project string, chosen []string, root string, members []any) ([]step, error) {
	var steps []step
	agentsNamed := func(name string) []*ojson.Object {
		var same []*ojson.Object
		for _, m := range members {
			o, ok := m.(*ojson.Object)
			if ok && o.Value("kind") == "agent" && casefold(o.String("name")) == casefold(name) {
				same = append(same, o)
			}
		}
		return same
	}
	for _, client := range chosen {
		info, _ := clientByKey(client)
		name := info.label + " · " + filepath.Base(root)
		same := agentsNamed(name)
		if len(same) > 0 {
			if p := same[0].Value("project_id"); p != nil && p != project {
				name = name + " · " + project
				same = agentsNamed(name)
			}
		}
		headers := savedHeaders(project, client)
		var current *ojson.Object
		if headers != nil {
			var err error
			if current, err = s.connection(headers); err != nil {
				return nil, err
			}
		}
		switch {
		case current != nil && (current.Value("project_id") == nil || current.Value("project_id") == project):
			steps = append(steps, step{client: client, action: "keep", name: current.String("name")})
		case len(same) > 0 && truthy(same[0].Value("revoked")):
			return nil, fail(tr("The connection “{name}” is switched off in the Members view. Switch it on there or "+
				"give it another name, then run the command again.", P{"name": same[0].Value("name")}))
		case len(same) > 0:
			steps = append(steps, step{client: client, action: "token", name: same[0].String("name"), id: pyStr(same[0].Value("id"))})
		default:
			steps = append(steps, step{client: client, action: "add", name: name,
				environment: tr("{program} in {root}", P{"program": info.program, "root": root})})
		}
	}
	return steps, nil
}

func relative(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}

func showPlan(steps []step, files []plannedFile, project, root string) {
	fmt.Println(tr("Connecting {root} to the project {project}.", P{"root": root, "project": project}) + "\n")
	for _, st := range steps {
		switch st.action {
		case "add":
			fmt.Println("  + " + tr("new agent connection “{name}” with its own token, only for the project {project}",
				P{"name": st.name, "project": project}))
		case "token":
			fmt.Println("  ~ " + tr("new token for the connection “{name}” (the previous token stops working)", P{"name": st.name}))
		default:
			fmt.Println("  = " + tr("the connection “{name}” already has a working token", P{"name": st.name}))
		}
	}
	for _, st := range steps {
		if st.action != "keep" {
			fmt.Println("    " + tr("the token goes to {file} (readable only by you), not to the repository",
				P{"file": headersFile(project, st.client)}))
			break
		}
	}
	for _, f := range files {
		rel := relative(root, f.path)
		heading := tr("Creating {file}:", P{"file": rel})
		if f.existed {
			heading = tr("Changing {file}:", P{"file": rel})
		}
		fmt.Println("\n" + heading)
		fmt.Print(pydiff.UnifiedDiff(pydiff.SplitLinesKeepEnds(f.old), pydiff.SplitLinesKeepEnds(f.new), "a/"+rel, "b/"+rel))
	}
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func agree(question string) (bool, error) {
	if !stdinIsTerminal() {
		return false, fail(tr("No terminal to confirm in. Run with --yes to save the changes without asking."))
	}
	fmt.Printf("\n%s %s ", question, tr("[y/N]"))
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "t", "tak", "y", "yes":
		return true, nil
	}
	return false, nil
}

func connect(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	if !s.alive() {
		return 0, fail(tr("Tenetmap does not answer at {server}. Start it (docker compose up -d) or give its "+
			"address in --server.", P{"server": s.url}))
	}
	root := repoRoot(a.get("dir"))
	var chosen, unknown []string
	for _, c := range strings.Split(a.get("clients"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			chosen = append(chosen, c)
			if _, ok := clientByKey(c); !ok {
				unknown = append(unknown, c)
			}
		}
	}
	if len(unknown) > 0 || len(chosen) == 0 {
		list := strings.Join(unknown, ", ")
		if list == "" {
			list = tr("(empty)")
		}
		return 0, fail(tr("Unknown client: {clients}. Available: {available}.", P{"clients": list, "available": "claude, codex"}))
	}
	project := a.get("project")
	rules, err := projectRules(s, project)
	if err != nil {
		return 0, err
	}
	state, err := s.get("/api/state?project=" + quote(project))
	if err != nil {
		return 0, err
	}
	members := state.List("members")
	steps, err := connectionPlan(s, project, chosen, root, members)
	if err != nil {
		return 0, err
	}
	files, err := plannedFiles(root, s, project, chosen)
	if err != nil {
		return 0, err
	}
	allKeep := true
	for _, st := range steps {
		if st.action != "keep" {
			allKeep = false
		}
	}
	if len(files) == 0 && allKeep {
		fmt.Println(tr("{root} is already connected to the project {project}. Check it with: tenetmap doctor",
			P{"root": root, "project": project}))
		return 0, nil
	}
	showPlan(steps, files, project, root)
	if a.flags["dry_run"] {
		fmt.Println("\n" + tr("--dry-run: nothing was saved."))
		return 0, nil
	}
	if !a.flags["yes"] {
		ok, err := agree(tr("Save these changes?"))
		if err != nil {
			return 0, err
		}
		if !ok {
			fmt.Println(tr("Nothing was saved."))
			return 1, nil
		}
	}
	// The person at the map looks after the new connections; until they give their name, nobody does.
	var owner any
	for _, m := range members {
		if o, ok := m.(*ojson.Object); ok && o.Value("kind") == "human" && o.Value("name") == state.Value("me") {
			owner = o.Value("name")
			break
		}
	}
	for _, st := range steps {
		if st.action == "keep" {
			token := ""
			if h := savedHeaders(project, st.client); h != nil {
				token = pyStr(orEmpty(h.Value("Authorization")))
			}
			if token != "" && !exists(headerLineFile(project, st.client)) {
				if err := writePrivate(headerLineFile(project, st.client), "Authorization: "+token+"\n"); err != nil {
					return 0, err
				}
			}
			continue
		}
		var reply *ojson.Object
		if st.action == "add" {
			reply, err = s.post("/api/members", ojson.NewObject().Set("action", "add").Set("kind", "agent").
				Set("name", st.name).Set("guardian", owner).Set("environment", st.environment).Set("project_id", project),
				10*time.Second)
		} else {
			reply, err = s.post("/api/members", ojson.NewObject().Set("action", "token").Set("id", st.id), 10*time.Second)
		}
		if err != nil {
			return 0, err
		}
		token := pyStr(reply.Value("token"))
		headers := ojson.NewObject().Set("Authorization", "Bearer "+token)
		if err := writePrivate(headersFile(project, st.client), ojson.DumpsASCII(headers)+"\n"); err != nil {
			return 0, err
		}
		if err := writePrivate(headerLineFile(project, st.client), "Authorization: Bearer "+token+"\n"); err != nil {
			return 0, err
		}
	}
	for _, f := range files {
		if err := writeFile(f.path, f.new); err != nil {
			return 0, err
		}
	}
	fmt.Println("\n" + tr("Done. The project {project} is at revision {revision}. Next:",
		P{"project": project, "revision": rules.Value("revision")}))
	for _, c := range chosen {
		if c == "claude" {
			fmt.Println("  - " + tr("Claude Code: run `claude` in the repository and approve the MCP server “tenetmap” from "+
				".mcp.json."))
			break
		}
	}
	for _, c := range chosen {
		if c == "codex" {
			fmt.Println("  - " + tr("Codex: mark the repository as trusted and approve the new hooks in /hooks. Otherwise Codex "+
				"skips .codex/hooks.json and .codex/config.toml."))
			break
		}
	}
	fmt.Println("  - " + tr("Check the connection after the first agent session: tenetmap doctor"))
	fmt.Println(tr("The repository files hold no tokens, so you can commit them to git."))
	return 0, nil
}
