// Package contract holds the contract tests of the Tenetmap server: they talk to it only over HTTP and MCP,
// so they check any build of the server the same way.
//
// By default the tests build cmd/tenetmap-server and start a fresh one with its own state directory. Other servers:
//
//	TENETMAP_CONTRACT_SERVER='./tenetmap-server --port {port}'  a command to start, run in the repository root;
//	                                                         {port} is a free port, MAP_STATE_DIR is set
//	TENETMAP_CONTRACT_URL=http://127.0.0.1:8798 TENETMAP_CONTRACT_STATE=/path/to/state
//	                                                         a fresh server that is already running
//
// Each test uses its own IDs, so the tests can share one server.
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	baseURL  string
	stateDir string
	client   = &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "contract:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func run(m *testing.M) (int, error) {
	if url := os.Getenv("TENETMAP_CONTRACT_URL"); url != "" {
		baseURL, stateDir = strings.TrimRight(url, "/"), os.Getenv("TENETMAP_CONTRACT_STATE")
		return m.Run(), nil
	}
	root, _ := filepath.Abs("..")
	command := os.Getenv("TENETMAP_CONTRACT_SERVER")
	if command == "" {
		bin, err := os.MkdirTemp("", "tenetmap-contract-bin-")
		if err != nil {
			return 0, err
		}
		defer os.RemoveAll(bin)
		build := exec.Command("go", "build", "-o", filepath.Join(bin, "tenetmap-server"), "./cmd/tenetmap-server")
		build.Dir = root
		if out, err := build.CombinedOutput(); err != nil {
			return 0, fmt.Errorf("go build: %v\n%s", err, out)
		}
		command = filepath.Join(bin, "tenetmap-server") + " --port {port} --root ."
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir, err := os.MkdirTemp("", "tenetmap-contract-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	stateDir = dir
	cmd := exec.Command("sh", "-c", "exec "+strings.ReplaceAll(command, "{port}", fmt.Sprint(port)))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "MAP_STATE_DIR="+dir)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(20 * time.Second)
	for {
		if resp, err := client.Get(baseURL + "/healthz"); err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("the server did not start:\n%s", log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	code := m.Run()
	if code != 0 {
		fmt.Fprintf(os.Stderr, "server log:\n%s\n", log.String())
	}
	return code, nil
}

// token reads a built-in agent connection's token from the server's state directory.
func token(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(stateDir, name+".token"))
	if err != nil {
		t.Fatalf("token %s: %v", name, err)
	}
	return strings.TrimSpace(string(data))
}

type reply struct {
	status int
	header http.Header
	raw    []byte
}

func (r reply) json(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(r.raw, &v); err != nil {
		t.Fatalf("not a JSON object (%d): %s", r.status, r.raw)
	}
	return v
}

func (r reply) errorText(t *testing.T) string {
	t.Helper()
	s, _ := r.json(t)["error"].(string)
	return s
}

func do(t *testing.T, method, path string, body any, headers map[string]string) reply {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header, raw}
}

func get(t *testing.T, path string) reply { t.Helper(); return do(t, "GET", path, nil, nil) }

// ui posts as the local map interface: with the page's own origin and no Authorization.
func ui(t *testing.T, path string, body any) reply {
	t.Helper()
	return do(t, "POST", path, body, map[string]string{"Origin": baseURL})
}

func mustOK(t *testing.T, r reply) map[string]any {
	t.Helper()
	if r.status != 200 {
		t.Fatalf("status %d: %s", r.status, r.raw)
	}
	return r.json(t)
}

func state(t *testing.T, project string) map[string]any {
	t.Helper()
	return mustOK(t, get(t, "/api/state?project="+project))
}

func list(v any) []any { l, _ := v.([]any); return l }

func obj(v any) map[string]any { o, _ := v.(map[string]any); return o }

func find(items any, id string) map[string]any {
	for _, x := range list(items) {
		if o := obj(x); o["id"] == id {
			return o
		}
	}
	return nil
}
