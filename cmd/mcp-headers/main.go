// Command mcp-headers prints MCP auth headers for Tenetmap as JSON, for Claude Code's `headersHelper`.
//
// It reads the token of a built-in agent connection, first match wins:
//  1. $TENETMAP_TOKEN
//  2. <repo>/.local/<name>.token (server started from sources)
//  3. `docker compose exec` in the Tenetmap container (/data/<name>.token)
//
// <repo> is $TENETMAP_ROOT, or the first directory with compose.yaml above the program, or above the
// current directory. Usage in a project's .mcp.json:
//
//	"headersHelper": "/path/to/mcp-headers agent-b"
//
// It replaced scripts/mcp_headers.py and prints the same headers and errors.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var keyName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func root() string {
	if r := os.Getenv("TENETMAP_ROOT"); r != "" {
		return r
	}
	var starts []string
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		starts = append(starts, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	for _, dir := range starts {
		for d := dir; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "compose.yaml")); err == nil {
				return d
			}
			if d == filepath.Dir(d) {
				break
			}
		}
	}
	if len(starts) > 0 {
		return starts[len(starts)-1]
	}
	return "."
}

// pyStrip is Python's str.strip(): whitespace at both ends.
func pyStrip(s string) string { return strings.TrimFunc(s, unicode.IsSpace) }

func token(name string) (string, error) {
	if v := os.Getenv("TENETMAP_TOKEN"); v != "" {
		return pyStrip(v), nil
	}
	r := root()
	local := filepath.Join(r, ".local", name+".token")
	if info, err := os.Stat(local); err == nil && info.Mode().IsRegular() {
		data, err := os.ReadFile(local)
		if err != nil {
			return "", err
		}
		return pyStrip(string(data)), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", filepath.Join(r, "compose.yaml"), "exec", "-T", "tenetmap",
		"cat", "/data/"+name+".token")
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("Command '%s' returned non-zero exit status %d.", strings.Join(cmd.Args, " "), exit.ExitCode())
		}
		return "", err
	}
	return pyStrip(string(out)), nil
}

func main() {
	name := "agent-b"
	if len(os.Args) > 1 {
		name = os.Args[1]
	}
	if !keyName.MatchString(name) {
		fmt.Fprintln(os.Stderr, "Invalid key name.")
		os.Exit(1)
	}
	value, err := token(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read the Tenetmap key %s: %s\n", name, err)
		os.Exit(1)
	}
	if value == "" {
		fmt.Fprintf(os.Stderr, "The Tenetmap key %s is empty.\n", name)
		os.Exit(1)
	}
	fmt.Printf("{\"Authorization\": \"Bearer %s\"}\n", jsonASCII(value))
}

// jsonASCII escapes a token as json.dumps does inside a string.
func jsonASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || (r > 0x7e && r <= 0xffff):
			fmt.Fprintf(&b, `\u%04x`, r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
