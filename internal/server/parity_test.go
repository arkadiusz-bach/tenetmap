package server

// The parity test sends one script of HTTP requests (testdata/requests.json) to this server and requires the status,
// headers and body in testdata/expected.txt for every request: what server.py, the Python server this one replaced,
// answered, apart from the routes added since. PARITY_UPDATE=1 replaces them with this server's answers, for a
// change on purpose (review the diff). A step with "catalog": true records only that the body is a catalog of texts.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

var shown = []string{"Content-Type", "Content-Disposition", "Allow", "WWW-Authenticate", "X-Tenetmap-Revision",
	"X-Tenetmap-Count", "Cache-Control", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options",
	"Content-Security-Policy"}

type side struct {
	port  int
	state string
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

var client = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func healthy(port int) bool {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port)); err == nil {
			resp.Body.Close()
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

var template = regexp.MustCompile(`\{(host|port|token:[a-z-]+|ref:\d+:[^}]*|ref-body:\d+|pad:\d+)\}`)

type result struct {
	value any    // the JSON answer, for {ref:...}
	body  string // the raw answer, for {ref-body:...}
}

func fill(t *testing.T, s side, text string, results []result) string {
	return template.ReplaceAllStringFunc(text, func(m string) string {
		inner := m[1 : len(m)-1]
		switch {
		case inner == "host":
			return fmt.Sprintf("127.0.0.1:%d", s.port)
		case inner == "port":
			return fmt.Sprint(s.port)
		case strings.HasPrefix(inner, "token:"):
			data, err := os.ReadFile(filepath.Join(s.state, inner[len("token:"):]+".token"))
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimSpace(string(data))
		case strings.HasPrefix(inner, "pad:"):
			var n int
			fmt.Sscan(inner[len("pad:"):], &n)
			return strings.Repeat(" ", n)
		case strings.HasPrefix(inner, "ref-body:"):
			var n int
			fmt.Sscan(inner[len("ref-body:"):], &n)
			return results[n].body
		}
		return jsonval.Str(lookup(results, inner))
	})
}

var typedRef = regexp.MustCompile(`"\{ref:\d+:[^}"]*\}"`)

// lookup is the value "ref:N:key.key" names in the answers so far.
func lookup(results []result, ref string) any {
	parts := strings.SplitN(ref, ":", 3)
	var n int
	fmt.Sscan(parts[1], &n)
	value := results[n].value
	for _, key := range strings.Split(parts[2], ".") {
		if list, ok := value.([]any); ok {
			var i int
			fmt.Sscan(key, &i)
			if i < 0 {
				i += len(list)
			}
			if i < 0 || i >= len(list) {
				return "MISSING"
			}
			value = list[i]
			continue
		}
		d, _ := value.(jsonval.Dict)
		if d == nil {
			return "MISSING"
		}
		value = d.Value(key)
	}
	return value
}

// isCatalog tells a catalog of interface texts: an object with at least one key whose every value is a text or
// the plural forms of one (one, few, many…, each a text). A step marked "catalog" records only that, so a new text
// in locales/pl.json does not change the recorded answer.
func isCatalog(value any) bool {
	d, ok := value.(jsonval.Dict)
	if !ok || d.Len() == 0 {
		return false
	}
	for _, k := range d.Keys() {
		switch text := d.Value(k).(type) {
		case string:
		case jsonval.Dict:
			if text.Len() == 0 {
				return false
			}
			for _, form := range text.Keys() {
				_, isText := text.Value(form).(string)
				if !isText || !pluralForms[form] {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

var pluralForms = map[string]bool{"zero": true, "one": true, "two": true, "few": true, "many": true, "other": true}

// run sends the script to one server and returns a normalized record of every answer.
func run(t *testing.T, s side, script []any) []string {
	var records []string
	var results []result
	for _, raw := range script {
		step := raw.(jsonval.Dict)
		var body io.Reader
		if b := step.Value("body"); b != nil {
			text := ""
			if d, ok := b.(jsonval.Dict); ok && d.Len() == 1 && d.Value("raw") != nil {
				text = d.Value("raw").(string)
			} else {
				text = ojson.Dumps(b, -1)
			}
			text = typedRef.ReplaceAllStringFunc(text, func(m string) string {
				return ojson.Dumps(lookup(results, m[2:len(m)-2]), -1)
			})
			body = strings.NewReader(fill(t, s, text, results))
		}
		req, err := http.NewRequest(step.Value("method").(string),
			fmt.Sprintf("http://127.0.0.1:%d", s.port)+fill(t, s, step.Value("path").(string), results), body)
		if err != nil {
			t.Fatal(err)
		}
		headers := step.Value("headers").(jsonval.Dict)
		for _, k := range headers.Keys() {
			v := fill(t, s, headers.Value(k).(string), results)
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		record := ojson.NewObject()
		record.Set("status", int64(resp.StatusCode))
		h := ojson.NewObject()
		for _, name := range shown {
			if v := resp.Header.Get(name); v != "" {
				h.Set(name, v)
			}
		}
		record.Set("headers", h)
		var value any
		switch {
		case step.Value("binary") == true:
			record.Set("body", fmt.Sprintf("binary, %v", len(data) > 0))
		case strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") && len(data) > 0:
			if value, err = ojson.LoadsPy(data); err != nil {
				t.Fatalf("%s: %v", data, err)
			}
			if step.Value("catalog") == true && isCatalog(value) {
				record.Set("body", "a catalog of texts")
			} else {
				record.Set("body", value)
			}
		default:
			record.Set("body", string(data))
		}
		results = append(results, result{value, string(data)})
		text := ojson.Dumps(record, 1)
		text = strings.ReplaceAll(text, fmt.Sprint(s.port), "PORT")
		text = strings.ReplaceAll(text, s.state, "STATE")
		text = paritytest.Container(text)
		for _, v := range paritytest.Volatile {
			text = v.Re.ReplaceAllString(text, v.With)
		}
		text = token36.ReplaceAllString(text, `"TOKEN36"`)
		text = now.ReplaceAllString(text, "NOW")
		text = shortID.ReplaceAllString(text, "$1-ID")
		records = append(records, text)
	}
	return records
}

var (
	token36 = regexp.MustCompile(`"[A-Za-z0-9_-]{36}"`)
	now     = regexp.MustCompile(`\b\d{10}\b`)             // checked_at and the like
	shortID = regexp.MustCompile(`\b([ne])-[0-9a-f]{8}\b`) // nodes and edges of the local demo
)

func TestServerParity(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	scriptText, err := os.ReadFile("testdata/requests.json")
	if err != nil {
		t.Fatal(err)
	}
	scriptValue, err := ojson.LoadsPy(scriptText)
	if err != nil {
		t.Fatal(err)
	}
	script := scriptValue.([]any)
	repos := t.TempDir()
	env := []string{"TENETMAP_GITHUB=off", "PATH=" + paritytest.SystemPath(t.TempDir()), "TENETMAP_REPOS=" + repos,
		"ANTHROPIC_API_KEY=", "OPENAI_API_KEY=", "CLAUDE_CODE_OAUTH_TOKEN="}

	var expected []string
	if os.Getenv("PARITY_UPDATE") == "" {
		expected = paritytest.ReadGolden(t, "testdata/expected.txt")
	}

	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	goSide := side{freePort(t), t.TempDir()}
	t.Setenv("MAP_STATE_DIR", goSide.state)
	t.Setenv("MAP_DB", "")
	s := New(root, goSide.port)
	defer store.Close()
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", goSide.port))
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: s}
	go httpServer.Serve(listener)
	defer httpServer.Close()
	got := run(t, goSide, script)

	if os.Getenv("PARITY_UPDATE") != "" {
		paritytest.WriteGolden(t, "testdata/expected.txt", got)
		expected = got
	}
	if len(expected) != len(got) {
		t.Errorf("%d expected answers for %d requests", len(expected), len(got))
	}
	if os.Getenv("SERVER_PARITY_SHOW") != "" {
		for i, record := range expected {
			first := strings.SplitN(record, "\n", 3)
			t.Logf("%d %s %s %s", i, script[i].(jsonval.Dict).Value("path"), strings.TrimSpace(first[1]),
				strings.Join(strings.Fields(record[strings.Index(record, `"body"`):]), " "))
		}
	}
	failures := 0
	for i := range min(len(expected), len(got)) {
		if expected[i] != got[i] {
			step := script[i].(jsonval.Dict)
			if dump := os.Getenv("PARITY_DUMP"); dump != "" {
				os.WriteFile(filepath.Join(dump, fmt.Sprintf("%d.want.json", i)), []byte(expected[i]), 0o666)
				os.WriteFile(filepath.Join(dump, fmt.Sprintf("%d.go.json", i)), []byte(got[i]), 0o666)
			}
			t.Errorf("request %d %s %s:\n%s", i, step.Value("method"), step.Value("path"),
				paritytest.LineDiff(expected[i], got[i]))
			if failures++; failures >= 8 {
				break
			}
		}
	}
}
