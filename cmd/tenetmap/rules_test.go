package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRulesPrintsTheAssumptionsTheServerGivesAgents(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String()
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write([]byte("# Assumptions\n\n- z-a: Rule"))
	}))
	defer srv.Close()
	read, write, _ := os.Pipe()
	stdout := os.Stdout
	os.Stdout = write
	code := run([]string{"rules", "--project", "shop", "--server", srv.URL, "--ids", "z-a,z-b", "--full"})
	write.Close()
	os.Stdout = stdout
	out := make([]byte, 4096)
	n, _ := read.Read(out)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, part := range []string{"/api/rules?", "project=shop", "format=md", "ids=z-a%2Cz-b", "full=1"} {
		if !strings.Contains(asked, part) {
			t.Fatalf("asked %s, missing %s", asked, part)
		}
	}
	if string(out[:n]) != "# Assumptions\n\n- z-a: Rule\n" {
		t.Fatalf("printed %q", out[:n])
	}
}
