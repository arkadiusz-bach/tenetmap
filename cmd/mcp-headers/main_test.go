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

// The helper prints the headers and errors of testdata/expected.json, which scripts/mcp_headers.py, the Python helper
// it replaced, printed, for a token from the environment and from .local/ of a checkout.
func TestHeaders(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mcp-headers")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// A fake checkout, which the helper finds by TENETMAP_ROOT.
	root := filepath.Join(dir, "root")
	_ = os.MkdirAll(filepath.Join(root, ".local"), 0o700)
	_ = os.WriteFile(filepath.Join(root, ".local", "agent-b.token"), []byte("  tok-local\n"), 0o600)
	_ = os.WriteFile(filepath.Join(root, ".local", "empty.token"), []byte("\n"), 0o600)
	cases := []struct {
		args []string
		env  []string
	}{
		{nil, nil},
		{[]string{"agent-b"}, []string{"TENETMAP_TOKEN= tok-env\t"}},
		{[]string{"empty"}, nil},
		{[]string{"Bad_Name"}, nil},
		{[]string{"agent-b"}, []string{"TENETMAP_TOKEN=zażółć\"x"}},
	}
	run := func(argv []string, env []string) (string, string, int) {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "TENETMAP_ROOT=" + root}, env...)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		code := 0
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		}
		clean := func(s string) string { return strings.ReplaceAll(s, root, "{root}") }
		return clean(out.String()), clean(errb.String()), code
	}
	type answer struct {
		Stdout, Stderr string
		Code           int
	}
	var want []answer
	data, err := os.ReadFile("testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		gout, ge, gc := run(append([]string{binary}, c.args...), c.env)
		if w := want[i]; w.Stdout != gout || w.Stderr != ge || w.Code != gc {
			t.Errorf("%v %v:\nwant %q %q %d\n got %q %q %d", c.args, c.env, w.Stdout, w.Stderr, w.Code, gout, ge, gc)
		}
	}
}
