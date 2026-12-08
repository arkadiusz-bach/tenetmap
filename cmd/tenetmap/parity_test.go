package main

// The scenario test runs this program against a fake server and requires the output, exit code, requests and files
// in testdata/expected.json: what scripts/tenetmap.py, the Python command line this program replaced, did.
// PARITY_UPDATE=1 replaces them with this program's outcomes, for a change on purpose (review the diff).

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
)

var goBinary string

// systemPath is the PATH of the program under test: the system's programs without the agent CLIs.
var systemPath string

func TestMain(m *testing.M) {
	syscall.Umask(0o022) // the records hold the modes of the files the program writes, and those follow the umask
	dir, err := os.MkdirTemp("", "tenetmap-go-")
	if err != nil {
		panic(err)
	}
	systemPath = filepath.Join(dir, "path")
	if err := os.Mkdir(systemPath, 0o777); err != nil {
		panic(err)
	}
	paritytest.SystemPath(systemPath)
	goBinary = filepath.Join(dir, "tenetmap")
	build := exec.Command("go", "build", "-o", goBinary, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// fake is a Tenetmap server with a fixed state that a scenario sets up.
type fake struct {
	mu       sync.Mutex
	projects map[string]int // project id -> revision
	members  []map[string]any
	tokens   map[string]string // token -> member id
	sessions []map[string]any
	export   string // the body of /api/project/export
	files    map[string]string
	importOK map[string]any
	next     int
	log      []string
}

func newFake() *fake {
	return &fake{
		projects: map[string]int{"orders": 7},
		members: []map[string]any{
			{"id": "h-arek", "kind": "human", "name": "Arek"},
		},
		tokens: map[string]string{},
	}
}

func (f *fake) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	entry := r.Method + " " + r.URL.RequestURI()
	if o := r.Header.Get("Origin"); o != "" {
		entry += " origin=" + o
	}
	if a := r.Header.Get("Authorization"); a != "" {
		entry += " auth=" + a
	}
	if len(body) > 0 {
		entry += " body=" + string(body)
	}
	f.log = append(f.log, entry)
	project := r.URL.Query().Get("project")
	switch r.URL.Path {
	case "/healthz":
		f.reply(w, 200, map[string]any{"status": "ok"})
	case "/api/rules":
		rev, ok := f.projects[project]
		if !ok {
			f.reply(w, 404, map[string]any{"error": "No such project."})
			return
		}
		f.reply(w, 200, map[string]any{"project_id": project, "revision": rev, "count": 3, "rules": []any{}})
	case "/api/state":
		f.reply(w, 200, map[string]any{"members": f.members, "me": "Arek", "project": map[string]any{"id": project}})
	case "/api/connection":
		id, ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		for _, m := range f.members {
			if ok && m["id"] == id && m["revoked"] == nil {
				f.reply(w, 200, map[string]any{"id": m["id"], "name": m["name"], "project_id": m["project_id"],
					"last_seen": m["last_seen"]})
				return
			}
		}
		f.reply(w, 401, map[string]any{"error": "The token does not belong to an active agent connection."})
	case "/api/hook/status":
		if _, ok := f.projects[project]; !ok {
			f.reply(w, 404, map[string]any{"error": "No such project."})
			return
		}
		sessions := f.sessions
		if sessions == nil {
			sessions = []map[string]any{}
		}
		f.reply(w, 200, map[string]any{"project_id": project, "sessions": sessions})
	case "/api/members":
		var data map[string]any
		_ = json.Unmarshal(body, &data)
		f.next++
		token := fmt.Sprintf("tok-%d", f.next)
		var member map[string]any
		if data["action"] == "add" {
			member = map[string]any{"id": fmt.Sprintf("a-%d", f.next), "kind": "agent", "name": data["name"],
				"project_id": data["project_id"]}
			f.members = append(f.members, member)
		} else {
			for _, m := range f.members {
				if m["id"] == data["id"] {
					member = m
				}
			}
		}
		f.tokens[token] = member["id"].(string)
		f.reply(w, 200, map[string]any{"member": member, "token": token})
	case "/api/project/export":
		if f.export == "" {
			f.reply(w, 404, map[string]any{"error": "No such project."})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, f.export)
	case "/api/project/export/files":
		if f.files == nil {
			f.reply(w, 404, map[string]any{"error": "No such project."})
			return
		}
		f.reply(w, 200, map[string]any{"files": f.files})
	case "/api/project/import":
		if f.importOK == nil {
			f.reply(w, 400, map[string]any{"error": "The file is not a Tenetmap export."})
			return
		}
		f.reply(w, 200, f.importOK)
	default:
		f.reply(w, 404, map[string]any{"error": "Not found."})
	}
}

// scenario is one command run by both implementations.
type scenario struct {
	name   string
	args   []string                               // {server} is replaced with the fake's address
	env    []string                               // extra environment
	setup  func(t *testing.T, f *fake, dirs dirs) // files and state before the run
	stdin  string
	down   bool     // run against an address where nothing listens
	before []string // a command run first with the same program, e.g. an earlier connect
	// detail marks where stderr carries a parser's own error text, which may differ between the two
	// implementations: stderr must agree up to the marker and after the last ")".
	detail string
}

type dirs struct{ work, repo, config string }

type outcome struct {
	stdout, stderr string
	code           int
	requests       []string
	files          []string
}

func repoRootDir(t *testing.T) string {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func snapshot(t *testing.T, root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if d.Name() == ".git" && d.IsDir() { // its contents depend on the version of git, and tenetmap never writes there
			return filepath.SkipDir
		}
		info, _ := d.Info()
		if d.IsDir() {
			out = append(out, fmt.Sprintf("%s/ %o", rel, info.Mode().Perm()))
			return nil
		}
		data, _ := os.ReadFile(path)
		out = append(out, fmt.Sprintf("%s %o\n%s", rel, info.Mode().Perm(), data))
		return nil
	})
	sort.Strings(out)
	return out
}

func runOne(t *testing.T, sc scenario, base string, program []string) outcome {
	f := newFake()
	srv := httptest.NewServer(f)
	defer srv.Close()
	url := srv.URL
	if sc.down {
		url = "http://127.0.0.1:1"
	}
	d := dirs{work: base, repo: filepath.Join(base, "shop"), config: filepath.Join(base, "config")}
	if err := os.RemoveAll(base); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(d.repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if sc.setup != nil {
		sc.setup(t, f, d)
	}
	// Files that the setup wrote with {server} get the fake's address.
	_ = filepath.WalkDir(d.work, func(path string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if data, err := os.ReadFile(path); err == nil && bytes.Contains(data, []byte("{server}")) {
				info, _ := e.Info()
				_ = os.WriteFile(path, bytes.ReplaceAll(data, []byte("{server}"), []byte(url)), info.Mode().Perm())
			}
		}
		return nil
	})
	if sc.before != nil {
		first := sc
		first.args, first.before, first.setup = sc.before, nil, nil
		execute(t, first, d, url, program, f)
	}
	f.log = nil
	stdout, stderr, code := execute(t, sc, d, url, program, f)
	f.mu.Lock()
	requests := append([]string{}, f.log...)
	f.mu.Unlock()
	clean := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, url, "{server}"), d.work, "{work}")
	}
	for i := range requests {
		requests[i] = clean(requests[i])
	}
	files := snapshot(t, d.work)
	for i := range files {
		files[i] = clean(files[i])
	}
	return outcome{clean(stdout), clean(stderr), code, requests, files}
}

func execute(t *testing.T, sc scenario, d dirs, url string, program []string, f *fake) (string, string, int) {
	argv := append([]string{}, program...)
	for _, a := range sc.args {
		a = strings.ReplaceAll(a, "{server}", url)
		a = strings.ReplaceAll(a, "{repo}", d.repo)
		a = strings.ReplaceAll(a, "{work}", d.work)
		argv = append(argv, a)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = d.work
	cmd.Env = []string{"PATH=" + systemPath, "HOME=" + d.work, "XDG_CONFIG_HOME=" + d.config,
		"TZ=Europe/Warsaw", "LANG=C.UTF-8", "PYTHONIOENCODING=utf-8", "TENETMAP_URL=" + url}
	for _, e := range sc.env {
		cmd.Env = append(cmd.Env, strings.ReplaceAll(e, "{server}", url))
	}
	cmd.Stdin = strings.NewReader(sc.stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), code
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitInit(t *testing.T, dir string) {
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
}

// agent adds an agent connection with a saved token to the fake and the config directory.
func agent(f *fake, d dirs, id, name, project, client, token string, extra map[string]any) {
	m := map[string]any{"id": id, "kind": "agent", "name": name, "project_id": project}
	for k, v := range extra {
		m[k] = v
	}
	f.members = append(f.members, m)
	if token != "" {
		f.tokens[token] = id
		if client != "" {
			path := filepath.Join(d.config, "tenetmap", "headers", project+"--"+client+".json")
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			_ = os.WriteFile(path, []byte(`{"Authorization": "Bearer `+token+`"}`+"\n"), 0o600)
		}
	}
}

const exportDoc = `{"format": "tenetmap-project", "version": 1, "project": {"id": "orders", "name": "Zamówienia \u2028 <b>&",
"revision": 7, "nodes": [{"id": "n1", "x": 1.5, "y": -2e-05, "label": "Płatność\u0001"}], "edges": [], "tasks": [{"id": "t"}],
"history": [1, 2], "empty": {}, "list": []}, "drafts": [{"id": "d1", "status": "pending"}, {"id": "d2", "status": "accepted"}],
"results": [{"z": 1, "a": 2}]}`

func scenarios() []scenario {
	connected := func(t *testing.T, f *fake, d dirs) {
		agent(f, d, "a-1", "Claude · shop", "orders", "claude", "tok-c", map[string]any{"last_seen": "2026-12-05T14:13:19.591+00:00"})
		agent(f, d, "a-2", "Codex · shop", "orders", "codex", "tok-x", nil)
		f.sessions = []map[string]any{
			{"client": "claude", "session_id": "s1", "revision": 6, "started_at": "2026-12-05T10:00:00+00:00",
				"seen_at": "2026-12-05T11:30:00+00:00"},
			{"client": "codex", "session_id": "s2", "revision": 7, "started_at": "2026-12-05T09:00:00+00:00",
				"seen_at": "2026-12-05T09:00:00+00:00"},
		}
	}
	existingFiles := func(t *testing.T, f *fake, d dirs) {
		write(t, filepath.Join(d.repo, ".claude", "settings.json"), `{
  "permissions": {"allow": ["Bash(ls)"]},
  "hooks": {
    "SessionStart": [
      {"matcher": "x", "hooks": [{"type": "command", "command": "echo mine"},
                                  {"type": "command", "command": "curl http://old/api/hook/session-start?project=orders"}]},
      {"hooks": [{"type": "command", "command": "curl http://old/api/hook/session-start?project=orders"}]},
      {"hooks": []},
      "odd"
    ],
    "PreToolUse": [{"hooks": [{"type": "command", "command": "lint"}]}]
  },
  "z": 1.0, "n": 1e5, "s": "zażółć\u2028\t"
}
`)
		write(t, filepath.Join(d.repo, ".mcp.json"), `{"mcpServers": {"other": {"type": "stdio", "command": "x"}, "tenetmap": {"url": "old"}}}`)
		write(t, filepath.Join(d.repo, ".codex", "config.toml"), "model = \"o3\"\r\n\r\n# Tenetmap: the MCP server of the project map (tenetmap connect)\r\n[mcp_servers.tenetmap]\r\nurl = \"old\"\r\n\r\n[mcp_servers.tenetmap.env]\r\nA = 1\r\n\r\n[profiles.x]\r\nmodel = 'gpt' # comment\r\narr = [1, 2,\r\n  3]\r\n\r\n\r\n")
		write(t, filepath.Join(d.repo, ".codex", "hooks.json"), `{"description": "", "hooks": {"Stop": [{"hooks": [{"command": "x /api/hook/stop"}]}]}}`)
	}
	return []scenario{
		{name: "connect fresh repository", args: []string{"connect", "--project", "orders", "--server", "{server}", "--dir", "{repo}", "--yes"}},
		{name: "connect in a git repository from a subdirectory", args: []string{"connect", "--project=orders", "--dir", "{repo}/sub", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				gitInit(t, d.repo)
				_ = os.MkdirAll(filepath.Join(d.repo, "sub"), 0o755)
			}},
		{name: "connect only claude, dry run", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--clients", " claude ,", "--dry-run"}},
		{name: "connect keeps other settings", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"}, setup: existingFiles},
		{name: "connect in Polish", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"}, setup: existingFiles,
			env: []string{"LANG=pl_PL.UTF-8"}},
		{name: "connect asks without a terminal", args: []string{"connect", "--project", "orders", "--dir", "{repo}"}},
		{name: "connect again keeps tokens", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				connected(t, f, d)
			}},
		{name: "connect when already connected", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes", "--clients", "claude"},
			before: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes", "--clients", "claude"}},
		{name: "connect reissues a lost token", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-9", "claude · SHOP", "orders", "", "", nil)
			}},
		{name: "connect names a connection of another project", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-9", "Claude · shop", "billing", "", "", nil)
			}},
		{name: "connect refuses a switched off connection", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-9", "Codex · shop", "orders", "", "", map[string]any{"revoked": "2026-12-01"})
			}},
		{name: "connect unknown client", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--clients", "vim,claude"}},
		{name: "connect empty clients", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--clients", " , "}},
		{name: "connect unknown project", args: []string{"connect", "--project", "nope", "--dir", "{repo}", "--yes"}},
		{name: "connect server down", args: []string{"connect", "--project", "orders", "--dir", "{repo}"}, down: true},
		{name: "connect invalid address", args: []string{"connect", "--project", "orders", "--server", "http://a b"}},
		{name: "connect broken settings", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) { write(t, filepath.Join(d.repo, ".mcp.json"), "[1]") }},
		{name: "connect odd hooks field", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				write(t, filepath.Join(d.repo, ".claude", "settings.json"), `{"hooks": [1]}`)
			}},
		{name: "doctor connected", args: []string{"doctor", "--dir", "{repo}"}, setup: func(t *testing.T, f *fake, d dirs) {
			connected(t, f, d)
			writeConnected(t, d, "orders")
		}},
		{name: "doctor connected in Polish", args: []string{"doctor", "--dir", "{repo}"}, env: []string{"LC_ALL=pl_PL.UTF-8"},
			setup: func(t *testing.T, f *fake, d dirs) {
				connected(t, f, d)
				writeConnected(t, d, "orders")
			}},
		{name: "doctor without sessions or calls", args: []string{"doctor", "--dir", "{repo}", "--project", "orders"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-1", "Claude · shop", "orders", "claude", "tok-c", nil)
				writeConnected(t, d, "orders")
			}},
		{name: "doctor with hooks of another server", args: []string{"doctor", "--dir", "{repo}", "--project", "orders"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-1", "Claude · shop", "billing", "claude", "tok-c", nil)
				writeConnected(t, d, "orders")
				write(t, filepath.Join(d.repo, ".claude", "settings.json"),
					`{"hooks": {"SessionStart": [{"hooks": [{"command": "curl http://elsewhere/api/hook/session-start?project=orders"}]}]}}`)
				write(t, filepath.Join(d.repo, ".codex", "config.toml"), "[mcp_servers.tenetmap]\nurl = \"{server}/mcp\"\nhttp_headers_helper = \"x\"\n")
			}},
		{name: "doctor with a revoked token", args: []string{"doctor", "--dir", "{repo}", "--project", "orders"},
			setup: func(t *testing.T, f *fake, d dirs) {
				agent(f, d, "a-1", "Claude · shop", "orders", "claude", "tok-c", map[string]any{"revoked": "x"})
				writeConnected(t, d, "orders")
			}},
		{name: "doctor not connected", args: []string{"doctor", "--dir", "{repo}", "--project", "orders"}},
		{name: "doctor without project", args: []string{"doctor", "--dir", "{repo}"}},
		{name: "doctor unknown project", args: []string{"doctor", "--dir", "{repo}", "--project", "nope"}},
		{name: "doctor server down", args: []string{"doctor", "--dir", "{repo}"}, down: true},
		{name: "export to a file", args: []string{"export", "--project", "orders"},
			setup: func(t *testing.T, f *fake, d dirs) { f.export = exportDoc }},
		{name: "export to stdout", args: []string{"export", "--project", "orders", "-o", "-"},
			setup: func(t *testing.T, f *fake, d dirs) { f.export = exportDoc }},
		{name: "export refuses to overwrite", args: []string{"export", "--project", "orders", "--output", "./out//x.json"},
			setup: func(t *testing.T, f *fake, d dirs) {
				f.export = exportDoc
				write(t, filepath.Join(d.work, "out", "x.json"), "{}")
			}},
		{name: "export overwrites with force", args: []string{"export", "--proj", "orders", "-oout.json", "--force"},
			setup: func(t *testing.T, f *fake, d dirs) {
				f.export = exportDoc
				write(t, filepath.Join(d.work, "out.json"), "{}")
			}},
		{name: "export unknown project", args: []string{"export", "--project", "orders"}},
		{name: "export markdown", args: []string{"export", "--project", "orders", "--md", "docs/export"},
			setup: func(t *testing.T, f *fake, d dirs) {
				f.files = map[string]string{"project.json": "{}\n", "README.md": "# Orders\n", "areas/a.md": "A\n", "same.md": "same\n"}
				write(t, filepath.Join(d.work, "docs", "export", "project.json"), "old")
				write(t, filepath.Join(d.work, "docs", "export", "same.md"), "same\n")
				write(t, filepath.Join(d.work, "docs", "export", "gone.md"), "x")
				write(t, filepath.Join(d.work, "docs", "export", "areas", "gone.md"), "x")
				write(t, filepath.Join(d.work, "docs", "export", "a", "b", "deep.md"), "kept")
			}},
		{name: "export markdown into other files", args: []string{"export", "--project", "orders", "--md", "docs"},
			setup: func(t *testing.T, f *fake, d dirs) {
				f.files = map[string]string{"project.json": "{}\n"}
				write(t, filepath.Join(d.work, "docs", "x.txt"), "x")
			}},
		{name: "export markdown with a bad name", args: []string{"export", "--project", "orders", "--md", "out"},
			setup: func(t *testing.T, f *fake, d dirs) { f.files = map[string]string{"../evil.md": "x"} }},
		{name: "import a file", args: []string{"import", "p.json", "--as", "orders copy", "--name", "Kopia & co"},
			setup: func(t *testing.T, f *fake, d dirs) {
				write(t, filepath.Join(d.work, "p.json"), exportDoc)
				f.importOK = importInfo(true)
			}},
		{name: "import dry run", args: []string{"import", "--dry-run", "p.json"},
			setup: func(t *testing.T, f *fake, d dirs) {
				write(t, filepath.Join(d.work, "p.json"), exportDoc)
				f.importOK = importInfo(false)
			}},
		{name: "import a directory", args: []string{"import", "exp"},
			setup: func(t *testing.T, f *fake, d dirs) {
				write(t, filepath.Join(d.work, "exp", "project.json"), exportDoc)
				f.importOK = importInfo(false)
			}},
		{name: "import a zip", args: []string{"import", "e.ZIP"},
			setup: func(t *testing.T, f *fake, d dirs) {
				writeZip(t, filepath.Join(d.work, "e.ZIP"), map[string]string{"x/y/project.json": "{\"deep\": 1}", "a/project.json": exportDoc})
				f.importOK = importInfo(false)
			}},
		{name: "import a zip without project", args: []string{"import", "e.zip"},
			setup: func(t *testing.T, f *fake, d dirs) {
				writeZip(t, filepath.Join(d.work, "e.zip"), map[string]string{"a.txt": "x"})
			}},
		{name: "import a missing file", args: []string{"import", "missing.json"}},
		{name: "import refused", args: []string{"import", "p.json"},
			setup: func(t *testing.T, f *fake, d dirs) { write(t, filepath.Join(d.work, "p.json"), "{}") }},
		{name: "missing required option", args: []string{"export"}},
		{name: "missing command", args: []string{}},
		{name: "option without value", args: []string{"export", "--project"}},
		{name: "unrecognized argument", args: []string{"doctor", "--nope"}},
		{name: "invalid command", args: []string{"bogus"}},
		{name: "ambiguous option", args: []string{"connect", "--d", "x"}},
		{name: "import invalid JSON", args: []string{"import", "p.json"},
			setup:  func(t *testing.T, f *fake, d dirs) { write(t, filepath.Join(d.work, "p.json"), "{\"a\": }") },
			detail: "Cannot read the file p.json: "},
		{name: "connect with invalid TOML", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup: func(t *testing.T, f *fake, d dirs) {
				write(t, filepath.Join(d.repo, ".codex", "config.toml"), "a = = 1\n")
			},
			detail: "valid TOML after the change ("},
		{name: "connect with invalid JSON", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			setup:  func(t *testing.T, f *fake, d dirs) { write(t, filepath.Join(d.repo, ".mcp.json"), "{,}") },
			detail: "is not valid JSON ("},
		{name: "connect twice in Polish shows nothing to do", args: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"},
			env: []string{"LANGUAGE=pl"}, before: []string{"connect", "--project", "orders", "--dir", "{repo}", "--yes"}},
	}
}

func importInfo(copy bool) map[string]any {
	ids := []any{}
	if copy {
		ids = []any{"d9"}
	}
	return map[string]any{"project_id": "orders copy", "name": "Kopia & co", "revision": 7, "nodes": 1, "edges": 0, "tasks": 1,
		"drafts": 2, "pending": 1, "history": 2, "results": 1, "new_draft_ids": ids}
}

func writeConnected(t *testing.T, d dirs, project string) {
	// The files a connect writes, with the address replaced at run time through TENETMAP_URL.
	settings := fmt.Sprintf(`{"hooks": {"SessionStart": [{"hooks": [{"command": "curl '%s/api/hook/session-start?project=%s&client=claude'"}]}],
"UserPromptSubmit": [{"hooks": [{"command": "curl '%s/api/hook/prompt?project=%s&client=claude'"}]}]}}`, "{server}", project, "{server}", project)
	write(t, filepath.Join(d.repo, ".claude", "settings.json"), settings)
	write(t, filepath.Join(d.repo, ".mcp.json"), fmt.Sprintf(`{"mcpServers": {"tenetmap": {"url": "{server}/mcp", "headersHelper": %q}}}`,
		helperCommand(project, "claude")))
	write(t, filepath.Join(d.repo, ".codex", "hooks.json"), strings.ReplaceAll(settings, "claude", "codex"))
	write(t, filepath.Join(d.repo, ".codex", "config.toml"), fmt.Sprintf("[mcp_servers.tenetmap]\nurl = \"{server}/mcp\"\nhttp_headers_helper = %q\n",
		helperCommand(project, "codex")))
}

func writeZip(t *testing.T, path string, files map[string]string) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		// Stored, not deflated: the bytes of the file, which the record hashes, must not depend on Go's compressor.
		w, _ := z.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
		_, _ = io.WriteString(w, files[n])
	}
	_ = z.Close()
	write(t, path, buf.String())
}

// expectedFile holds the expected outcome of each scenario.
const expectedFile = "testdata/expected.json"

type recorded struct {
	Code     int      `json:"code"`
	Stdout   string   `json:"stdout"`
	Stderr   string   `json:"stderr"`
	Requests []string `json:"requests"`
	Files    []string `json:"files"`
}

func record(sc scenario, o outcome) recorded {
	stderr := o.stderr
	if sc.detail != "" {
		stderr = withoutDetail(stderr, sc.detail)
	}
	files := make([]string, len(o.files))
	for i, f := range o.files {
		if utf8.ValidString(f) {
			files[i] = f
		} else { // a zip the scenario wrote: JSON keeps text only, so the file is kept as its hash
			name, _, _ := strings.Cut(f, "\n")
			files[i] = fmt.Sprintf("%s\nsha256 %x", name, sha256.Sum256([]byte(f)))
		}
	}
	return recorded{o.code, o.stdout, choices(stderr), o.requests, files}
}

func TestScenarios(t *testing.T) {
	base := t.TempDir()
	want := map[string]recorded{}
	update := os.Getenv("PARITY_UPDATE") != "" // the outcomes of this program become the expected ones
	if !update {
		data, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
	}
	for _, sc := range scenarios() {
		t.Run(sc.name, func(t *testing.T) {
			work := filepath.Join(base, "w")
			gov := record(sc, runOne(t, sc, work, []string{goBinary}))
			if update {
				want[sc.name] = gov
			}
			py, ok := want[sc.name]
			if !ok {
				t.Fatalf("no expected outcome for %q in %s", sc.name, expectedFile)
			}
			compare(t, "exit code", fmt.Sprint(py.Code), fmt.Sprint(gov.Code))
			compare(t, "stdout", py.Stdout, gov.Stdout)
			compare(t, "stderr", py.Stderr, gov.Stderr)
			compare(t, "requests", strings.Join(py.Requests, "\n"), strings.Join(gov.Requests, "\n"))
			compare(t, "files", strings.Join(py.Files, "\n---\n"), strings.Join(gov.Files, "\n---\n"))
		})
	}
	if update {
		data, err := json.MarshalIndent(want, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(expectedFile, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// choices drops the quotes around the names in argparse's "(choose from ...)", which Python 3.12.8 stopped writing.
func choices(text string) string {
	return choicesList.ReplaceAllStringFunc(text, func(s string) string { return strings.ReplaceAll(s, "'", "") })
}

var choicesList = regexp.MustCompile(`\(choose from [^)]*\)`)

func withoutDetail(text, marker string) string {
	i := strings.Index(text, marker)
	if i < 0 {
		return text
	}
	rest := text[i+len(marker):]
	if j := strings.LastIndex(rest, ")"); j >= 0 && strings.Contains(marker, "(") {
		return text[:i+len(marker)] + "…" + rest[j:]
	}
	return text[:i+len(marker)] + "…\n"
}

func compare(t *testing.T, what, want, got string) {
	t.Helper()
	if want == got {
		return
	}
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			t.Errorf("%s differ at line %d:\n want: %q\n  got: %q\n--- want:\n%s\n--- got:\n%s", what, i+1, w, g, want, got)
			return
		}
	}
}
