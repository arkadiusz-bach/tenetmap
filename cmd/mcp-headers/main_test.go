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

// The Go helper prints the same headers and errors as scripts/mcp_headers.py for a token from the
// environment and from .local/ of a checkout.
func TestParityWithPython(t *testing.T) {
	recording := os.Getenv("PARITY_RECORD") != ""
	wd, _ := os.Getwd()
	repo := filepath.Clean(filepath.Join(wd, "..", ".."))
	script := filepath.Join(repo, "scripts", "mcp_headers.py")
	dir := t.TempDir()
	binary := filepath.Join(dir, "mcp-headers")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// A fake checkout: the Python script needs scripts/ next to .local/; the Go one finds it by TENETMAP_ROOT.
	root := filepath.Join(dir, "root")
	_ = os.MkdirAll(filepath.Join(root, "scripts"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, ".local"), 0o700)
	if recording {
		data, _ := os.ReadFile(script)
		_ = os.WriteFile(filepath.Join(root, "scripts", "mcp_headers.py"), data, 0o644)
	}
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
	// testdata/expected.json holds what scripts/mcp_headers.py, the Python helper this one replaced, answered.
	type answer struct {
		Stdout, Stderr string
		Code           int
	}
	var want []answer
	if recording {
		for _, c := range cases {
			o, e, code := run(append([]string{"python3", filepath.Join(root, "scripts", "mcp_headers.py")}, c.args...), c.env)
			want = append(want, answer{o, e, code})
		}
		data, _ := json.MarshalIndent(want, "", " ")
		if err := os.WriteFile("testdata/expected.json", append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		data, err := os.ReadFile("testdata/expected.json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cases {
		gout, ge, gc := run(append([]string{binary}, c.args...), c.env)
		if w := want[i]; w.Stdout != gout || w.Stderr != ge || w.Code != gc {
			t.Errorf("%v %v:\nwant %q %q %d\n got %q %q %d", c.args, c.env, w.Stdout, w.Stderr, w.Code, gout, ge, gc)
		}
	}
}
