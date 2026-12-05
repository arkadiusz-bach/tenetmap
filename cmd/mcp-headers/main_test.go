package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Go helper prints the same headers and errors as scripts/mcp_headers.py for a token from the
// environment and from .local/ of a checkout.
func TestParityWithPython(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	wd, _ := os.Getwd()
	repo := filepath.Clean(filepath.Join(wd, "..", ".."))
	script := filepath.Join(repo, "scripts", "mcp_headers.py")
	if _, err := os.Stat(script); err != nil {
		t.Skip("scripts/mcp_headers.py is gone")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "mcp-headers")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// A fake checkout: the Python script needs scripts/ next to .local/; the Go one finds it by TENETMAP_ROOT.
	root := filepath.Join(dir, "root")
	_ = os.MkdirAll(filepath.Join(root, "scripts"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, ".local"), 0o700)
	data, _ := os.ReadFile(script)
	_ = os.WriteFile(filepath.Join(root, "scripts", "mcp_headers.py"), data, 0o644)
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
		return out.String(), errb.String(), code
	}
	for _, c := range cases {
		po, pe, pc := run(append([]string{python, filepath.Join(root, "scripts", "mcp_headers.py")}, c.args...), c.env)
		gout, ge, gc := run(append([]string{binary}, c.args...), c.env)
		if po != gout || pe != ge || pc != gc {
			t.Errorf("%v %v:\npython %q %q %d\n    go %q %q %d", c.args, c.env, po, pe, pc, gout, ge, gc)
		}
	}
}
