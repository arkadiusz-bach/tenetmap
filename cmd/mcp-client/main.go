// Command mcp-client is a test client of the MCP server of Tenetmap.
//
//	mcp-client [--url URL] [--token-file FILE] [--protocol 2026-07-28|2025-11-25] COMMAND
//
//	list                          the names and schemas of the tools
//	call NAME [JSON | -]          call a tool with JSON arguments ('-' reads them from stdin)
//	demo                          create and revise a draft of a new diagram and propose a payment change
//	demo-work [--project P] [--task T]  claim a task and record its result
//	large-map                     send a draft of a map with 1000 nodes and 899 arrows, as a new project
//
// The token comes from --token-file, else from MAP_AGENT_TOKEN, else from $MAP_STATE_DIR/agent.token (in the image
// /data/agent.token), else from .local/agent.token.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcpclient"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "MCP client error:", err)
		os.Exit(1)
	}
}

func run(argv []string) error {
	flags := flag.NewFlagSet("mcp-client", flag.ContinueOnError)
	url := os.Getenv("MAP_URL")
	if url == "" {
		url = "http://127.0.0.1:8765/mcp"
	}
	flags.StringVar(&url, "url", url, "server address")
	tokenFile := flags.String("token-file", "", "token file")
	protocol := flags.String("protocol", mcpclient.Modern, "MCP version: "+mcpclient.Modern+" or "+mcpclient.Legacy)
	if err := flags.Parse(argv); err != nil {
		return err
	}
	if *protocol != mcpclient.Modern && *protocol != mcpclient.Legacy {
		return fmt.Errorf("unknown protocol %s", *protocol)
	}
	args := flags.Args()
	if len(args) == 0 {
		return errors.New("name a command: list, call, demo, demo-work or large-map")
	}
	token := ""
	if *tokenFile == "" {
		token = os.Getenv("MAP_AGENT_TOKEN")
	}
	if token == "" {
		path := *tokenFile
		if path == "" {
			dir := os.Getenv("MAP_STATE_DIR")
			if dir == "" {
				dir = ".local"
			}
			path = filepath.Join(dir, "agent.token")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(data))
	}
	if token == "" {
		return errors.New("the agent token is empty")
	}
	client := mcpclient.New(url, token, *protocol)
	if err := client.Connect(); err != nil {
		return err
	}
	var result any
	switch args[0] {
	case "list":
		r, err := client.Send("tools/list", nil, false)
		if err != nil {
			return err
		}
		result = r
	case "call":
		if len(args) < 2 {
			return errors.New("call needs the name of a tool")
		}
		raw := "{}"
		if len(args) > 2 {
			raw = args[2]
		}
		if raw == "-" {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				return err
			}
			raw = string(data)
		}
		value, err := ojson.LoadsPy([]byte(raw))
		if err != nil {
			return err
		}
		arguments, ok := value.(jsonval.Dict)
		if !ok {
			return errors.New("the arguments must be a JSON object")
		}
		if result, err = client.Call(args[1], arguments); err != nil {
			return err
		}
	case "demo", "large-map":
		demo := client.Demo
		if args[0] == "large-map" {
			demo = client.LargeMap
		}
		lines, err := demo()
		if err != nil {
			return err
		}
		fmt.Println(strings.Join(lines, "\n"))
		return nil
	case "demo-work":
		work := flag.NewFlagSet("demo-work", flag.ContinueOnError)
		project := work.String("project", "orders", "project")
		task := work.String("task", "t-retry", "task")
		if err := work.Parse(args[1:]); err != nil {
			return err
		}
		r, err := client.DemoWork(*project, *task)
		if err != nil {
			return err
		}
		result = r
	default:
		return fmt.Errorf("unknown command %s", args[0])
	}
	fmt.Println(ojson.Dumps(result, 2))
	return nil
}
