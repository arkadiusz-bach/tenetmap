package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const good = "// @logic fn A start=a\nfunc A() {\n\t// @logic end ok \"done\"\n\treturn\n}\n"
const bad = "// @logic fn B start=b\nfunc B() {\n\t// @logic act \"x\" setp=1\n\treturn\n}\n"

// check of listed files reads only those; --json gives the agents' report.
func TestCheckFilesJSON(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.go", good)
	write(t, dir, "b.go", bad)
	var out, errs bytes.Buffer
	if code := run([]string{"check", "--root", dir, "a.go"}, &out, &errs); code != 0 {
		t.Fatalf("%d %s %s", code, out.String(), errs.String())
	}
	out.Reset()
	if code := run([]string{"check", "--root", dir, "--json", "a.go", filepath.Join(dir, "b.go")}, &out, &errs); code != 1 {
		t.Fatalf("%d %s", code, out.String())
	}
	var rep struct {
		Files, Errors int
		Problems      []map[string]any
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err, out.String())
	}
	if rep.Files != 2 || rep.Errors != 1 || rep.Problems[0]["file"] != "b.go" || rep.Problems[0]["col"] != float64(20) ||
		!strings.Contains(rep.Problems[0]["hint"].(string), "did you mean s=?") {
		t.Fatalf("%+v", rep)
	}
}

// --staged checks the files as git's index holds them, not as the working tree has them.
func TestCheckStaged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	git("init", "-q")
	write(t, dir, "pkg/b.go", bad)
	git("add", "pkg/b.go")
	write(t, dir, "pkg/b.go", good) // fixed in the working tree only
	var out, errs bytes.Buffer
	if code := run([]string{"check", "--root", dir, "--staged"}, &out, &errs); code != 1 || !strings.Contains(out.String(), "pkg/b.go:3:20: error") {
		t.Fatalf("%d %s %s", code, out.String(), errs.String())
	}
	git("add", "pkg/b.go")
	out.Reset()
	if code := run([]string{"check", "--root", dir, "--staged"}, &out, &errs); code != 0 {
		t.Fatalf("%d %s", code, out.String())
	}
}

// ReadTree never enters the folders of dependencies, nor those outside include.
func TestTreeSkipsDependencies(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "src/a.go", good)
	write(t, dir, "node_modules/x/b.go", bad)
	write(t, dir, "other/c.go", bad)
	var out, errs bytes.Buffer
	if code := run([]string{"check", "--root", dir, "--include", "src"}, &out, &errs); code != 0 || !strings.Contains(out.String(), "1 files") {
		t.Fatalf("%d %s %s", code, out.String(), errs.String())
	}
}
