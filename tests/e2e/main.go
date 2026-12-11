// Command e2e checks a running Tenetmap end to end, for CI and for a release check by hand. It needs a fresh server.
//
//	go run ./tests/e2e --url http://127.0.0.1:8798 --token TOKEN [--protocol 2026-07-28|2025-11-25] [--steps mcp,transfer]
//
// Steps:
//
//	mcp       the MCP client scenario (mcp-client demo and demo-work) in one protocol version
//	transfer  tenetmap export, then tenetmap import of a copy, then the copy's map equals the original; the command
//	          line comes from the server's /download, as /install.sh fetches it
//
// The approval of an agent's draft in a browser is tests/e2e/browser.mjs. Locally, against an image built from this
// repository (the server answers only requests addressed to its own port, so publish it under the same number):
//
//	docker run -d --name tenetmap-check -p 127.0.0.1:8798:8798 IMAGE tenetmap-server --host 0.0.0.0 --port 8798 --root /app
//	go run ./tests/e2e --url http://127.0.0.1:8798 --token "$(docker exec tenetmap-check cat /data/agent.token)"
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcpclient"
)

var web = &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{Proxy: nil}}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Failed: "+format+"\n", args...)
	os.Exit(1)
}

func state(url, project string) map[string]any {
	resp, err := web.Get(url + "/api/state?project=" + project)
	if err != nil {
		fail("%v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		fail("state of %s: %v", project, err)
	}
	return out
}

func runMCP(url, token, protocol string) {
	client := mcpclient.New(url+"/mcp", token, protocol)
	if err := client.Connect(); err != nil {
		fail("connect: %v", err)
	}
	lines, err := client.Demo()
	if err != nil || !strings.HasPrefix(strings.Join(lines, "\n"), "Connected over MCP") {
		fail("demo: %v %v", lines, err)
	}
	work, err := client.DemoWork("orders", "t-retry")
	if err != nil {
		fail("demo-work: %v", err)
	}
	result, _ := work.Value("result").(jsonval.Dict)
	if result == nil || result.Value("status") != "review" || !jsonval.Truthy(work.Value("context_count")) {
		fail("demo-work: %v", work)
	}
	fmt.Printf("mcp %s: a draft of a new map, a draft change of the map orders and the result of t-retry in review\n", protocol)
}

func download(url, dir string) string {
	name := fmt.Sprintf("tenetmap-%s-%s", runtime.GOOS, runtime.GOARCH)
	resp, err := web.Get(url + "/download/" + name)
	if err != nil {
		fail("%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail("GET /download/%s: %s", name, resp.Status)
	}
	path := filepath.Join(dir, "tenetmap")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		fail("%v", err)
	}
	if _, err := io.Copy(file, resp.Body); err != nil {
		fail("%v", err)
	}
	file.Close()
	return path
}

func runTransfer(url string) {
	dir, err := os.MkdirTemp("", "tenetmap-e2e-")
	if err != nil {
		fail("%v", err)
	}
	defer os.RemoveAll(dir)
	cli := download(url, dir)
	file := filepath.Join(dir, "orders.json")
	for _, argv := range [][]string{{"export", "--project", "orders", "--output", file}, {"import", file, "--as", "orders-e2e"}} {
		cmd := exec.Command(cli, append(argv, "--server", url)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			fail("tenetmap %s: %v\n%s", argv[0], err, out)
		}
	}
	original, _ := state(url, "orders")["project"].(map[string]any)
	copied, _ := state(url, "orders-e2e")["project"].(map[string]any)
	for _, key := range []string{"nodes", "edges", "tasks"} {
		if !reflect.DeepEqual(original[key], copied[key]) {
			fail("the imported copy differs from the map orders in %s", key)
		}
	}
	fmt.Println("transfer: tenetmap export and tenetmap import --as gave the same map")
}

func main() {
	url := flag.String("url", "", "server address, e.g. http://127.0.0.1:8765")
	token := flag.String("token", "", "agent token (the file /data/agent.token in the container)")
	protocol := flag.String("protocol", mcpclient.Modern, mcpclient.Modern+" or "+mcpclient.Legacy)
	steps := flag.String("steps", "mcp,transfer", "mcp, transfer")
	flag.Parse()
	if *url == "" {
		fail("--url is required")
	}
	base := strings.TrimRight(*url, "/")
	for _, step := range strings.Split(*steps, ",") {
		switch step {
		case "mcp":
			if strings.TrimSpace(*token) == "" {
				fail("--token is required for the step mcp")
			}
			runMCP(base, strings.TrimSpace(*token), *protocol)
		case "transfer":
			runTransfer(base)
		default:
			fail("unknown step %s", step)
		}
	}
}
