// Package paritytest runs one script of calls with a Go package on its own new database and requires the expected
// results and errors, step by step. The expected answers (testdata/expected.txt next to the script) are what the
// Python server, which the Go code replaced, answered to the same script; PARITY_UPDATE=1 replaces them with the
// answers of the Go code, for a change of behaviour on purpose (review the diff).
//
// A script is a JSON list of steps {"fn", "args", "lang"}. An argument {"$ref": [step, key or index...]} takes a
// value from the result of an earlier step, so a step can use an ID the server made up. A result is
// {"ok": value} or {"error": kind, "message": text}.
package paritytest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Call runs one step in Go.
type Call func(ctx context.Context, fn string, args jsonval.Dict) (any, error)

func resolve(v any, results []jsonval.Dict) any {
	switch x := v.(type) {
	case jsonval.Dict:
		if x.Len() == 1 {
			if path, ok := x.Value("$ref").([]any); ok {
				step, _ := jsonval.Int(path[0])
				var item any = results[step].Value("ok")
				for _, key := range path[1:] {
					switch k := key.(type) {
					case string:
						d, _ := item.(jsonval.Dict)
						if d == nil {
							return nil
						}
						item = d.Value(k)
					default:
						i, _ := jsonval.Int(k)
						list, _ := item.([]any)
						if i < 0 {
							i += int64(len(list))
						}
						if i < 0 || i >= int64(len(list)) {
							return nil
						}
						item = list[i]
					}
				}
				return item
			}
		}
		out := ojson.NewObject()
		for _, k := range x.Keys() {
			out.Set(k, resolve(x.Value(k), results))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = resolve(y, results)
		}
		return out
	}
	return v
}

func kindName(err error) string {
	var e *apperr.Error
	if !errors.As(err, &e) {
		return "go:" + err.Error()
	}
	return map[apperr.Kind]string{apperr.Invalid: "invalid", apperr.NotFound: "not_found", apperr.Conflict: "conflict",
		apperr.Forbidden: "forbidden"}[e.Kind]
}

// Volatile are the values that differ between two runs: times, random IDs and tokens.
var Volatile = []struct {
	Re   *regexp.Regexp
	With string
}{
	{regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}\+00:00`), "TIME"},
	{regexp.MustCompile(`\b[0-9a-f]{32}\b`), "UUID"},
	{regexp.MustCompile(`\bc-[0-9a-f]{12}\b`), "c-ID"},
	{regexp.MustCompile(`\bi-[0-9a-f]{10}\b`), "i-ID"},
	{regexp.MustCompile(`\btp-[0-9a-f]{10}\b`), "tp-ID"},
	{regexp.MustCompile(`\bq-[0-9a-f]{8}\b`), "q-ID"},
	{regexp.MustCompile(`"[A-Za-z0-9_-]{43}"`), `"TOKEN"`},
}

// Container writes the container in the docker exec commands of the agent logins as CONTAINER: they name the host
// name of the machine the test runs on, a different container ID on every run.
func Container(text string) string {
	host, _ := os.Hostname()
	return strings.ReplaceAll(text, "docker exec -it "+host+" ", "docker exec -it CONTAINER ")
}

func normalize(text string) string {
	for _, v := range Volatile {
		text = v.Re.ReplaceAllString(text, v.With)
	}
	return text
}

// Run runs the steps file with call and compares the results with the expected ones.
func Run(t *testing.T, stepsFile string, call Call) {
	t.Helper()
	RunWith(t, stepsFile, call, Options{})
}

// Options adapt a run to a module with outside state.
type Options struct {
	// Setup runs before the steps and returns the environment variables (KEY=VALUE) for them, e.g. the address of a
	// new stand-in for a service.
	Setup func(t *testing.T) []string
	// Normalize replaces further values that differ between two runs.
	Normalize func(string) string
}

// RunWith is Run with options.
func RunWith(t *testing.T, stepsFile string, call Call, opts Options) {
	t.Helper()
	if opts.Normalize == nil {
		opts.Normalize = func(s string) string { return s }
	}
	golden := filepath.Join(filepath.Dir(stepsFile), "expected.txt")
	stepsText, err := os.ReadFile(stepsFile)
	if err != nil {
		t.Fatal(err)
	}
	update := os.Getenv("PARITY_UPDATE") != ""
	var wants []string
	if !update {
		wants = ReadGolden(t, golden)
	}
	dir := t.TempDir()
	if opts.Setup != nil {
		for _, kv := range opts.Setup(t) {
			k, v, _ := strings.Cut(kv, "=")
			t.Setenv(k, v)
		}
	}
	t.Setenv("MAP_DB", filepath.Join(dir, "go.sqlite3"))
	stepsValue, err := ojson.LoadsPy(stepsText)
	if err != nil {
		t.Fatal(err)
	}
	var results []jsonval.Dict
	for i, raw := range stepsValue.([]any) {
		step := raw.(jsonval.Dict)
		lang, _ := step.Value("lang").(string)
		if lang == "" {
			lang = "en"
		}
		ctx := i18n.With(context.Background(), lang)
		args, _ := resolve(step.Value("args"), results).(jsonval.Dict)
		if args == nil {
			args = ojson.NewObject()
		}
		fn, _ := step.Value("fn").(string)
		var value any
		err = nil
		if fn == "sleep" { // steps that compare times need them to differ
			seconds, _ := jsonval.Number(args.Value("seconds"))
			time.Sleep(time.Duration(seconds * float64(time.Second)))
		} else {
			value, err = call(ctx, fn, args)
		}
		var result jsonval.Dict
		if err != nil {
			result = jsonval.NewDict("error", kindName(err), "message", err.Error())
		} else {
			if d, ok := value.(jsonval.Dict); ok && d == nil {
				value = nil
			}
			result = jsonval.NewDict("ok", value)
		}
		results = append(results, result)
		got := opts.Normalize(normalize(ojson.Dumps(result, 1)))
		if update {
			wants = append(wants, got)
		}
		want := ""
		if i < len(wants) {
			want = wants[i]
		}
		if want != got {
			if dump := os.Getenv("PARITY_DUMP"); dump != "" { // a directory for the two answers of a step that differs
				os.WriteFile(filepath.Join(dump, fmt.Sprintf("%d.want.json", i)), []byte(want), 0o666)
				os.WriteFile(filepath.Join(dump, fmt.Sprintf("%d.go.json", i)), []byte(got), 0o666)
			}
			t.Errorf("step %d %s %s:\n%s", i, fn, ojson.DumpsCompact(step.Value("args")), lineDiff(want, got))
		}
	}
	if update {
		WriteGolden(t, golden, wants)
	}
}

var goldenStep = regexp.MustCompile(`(?m)^### step \d+\n`)

// WriteGolden saves the expected answers, one per step, in a file the test compares with from then on.
func WriteGolden(t *testing.T, path string, wants []string) {
	t.Helper()
	var b strings.Builder
	for i, w := range wants {
		fmt.Fprintf(&b, "### step %d\n%s\n", i, w)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ReadGolden reads the expected answers WriteGolden saved.
func ReadGolden(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parts := goldenStep.Split(string(data), -1)
	wants := make([]string, 0, len(parts))
	for _, p := range parts[1:] {
		wants = append(wants, strings.TrimSuffix(p, "\n"))
	}
	return wants
}

// lineDiff shows the first lines where two texts differ.
func lineDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y string
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			from := max(0, i-3)
			return fmt.Sprintf("want (line %d):\n%s\ngot:\n%s", i+1, strings.Join(a[from:min(len(a), i+4)], "\n"),
				strings.Join(b[from:min(len(b), i+4)], "\n"))
		}
	}
	return ""
}

// LineDiff shows the first lines where two texts differ, for tests that compare their own records.
func LineDiff(want, got string) string { return lineDiff(want, got) }

// SystemPath fills dir with links to the programs of /usr/bin and /bin apart from the agent CLIs and returns dir,
// for use as PATH. The answers then do not depend on whether claude or codex is installed on the machine that runs
// the tests.
func SystemPath(dir string) string {
	for _, from := range []string{"/usr/bin", "/bin"} {
		entries, _ := os.ReadDir(from)
		for _, e := range entries {
			if name := e.Name(); name != "claude" && name != "codex" {
				os.Symlink(filepath.Join(from, name), filepath.Join(dir, name)) // /bin repeats the names of /usr/bin
			}
		}
	}
	return dir
}
