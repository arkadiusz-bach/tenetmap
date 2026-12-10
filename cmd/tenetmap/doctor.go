package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/toml"
)

var sessionStartHook = regexp.MustCompile(`/api/hook/session-start\?project=([A-Za-z0-9_.:%-]+)`)

func configuredProject(root string) string {
	for _, path := range []string{filepath.Join(root, ".claude", "settings.json"), filepath.Join(root, ".codex", "hooks.json")} {
		text, ok, err := readText(path)
		if err != nil || !ok {
			continue
		}
		if m := sessionStartHook.FindStringSubmatch(text); m != nil {
			return strings.ReplaceAll(m[1], "%3A", ":")
		}
	}
	return ""
}

// when shows an ISO time in local time, like datetime.fromisoformat(stamp).astimezone().
func when(stamp any) string {
	text, ok := stamp.(string)
	if !ok {
		return "?"
	}
	withZone := []string{"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04Z07:00", "2006-01-02T15Z07:00"}
	for _, layout := range withZone {
		if t, err := time.Parse(layout, text); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	local := []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04",
		"2006-01-02T15", "2006-01-02"}
	for _, layout := range local {
		if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return t.Format("2006-01-02 15:04")
		}
	}
	return "?"
}

type report struct{ problems int }

func (r *report) ok(text string) { fmt.Printf("  ✓ %s\n", text) }

func (r *report) bad(text, fix string) {
	r.problems++
	fmt.Printf("  ✗ %s\n", text)
	if fix != "" {
		fmt.Printf("    → %s\n", fix)
	}
}

func (r *report) note(text string) { fmt.Printf("  · %s\n", text) }

// hooksState says whether our hooks for this project and server are present, and whether any Tenetmap hooks are.
func hooksState(path, project string, s *Server) (bool, bool) {
	config, err := readJSON(path)
	if err != nil {
		return false, false
	}
	var commands []string
	if hooks, ok := config.Value("hooks").(*ojson.Object); ok {
		for _, event := range hooks.Keys() {
			groups, ok := hooks.Value(event).([]any)
			if !ok {
				continue
			}
			for _, item := range groups {
				o, ok := item.(*ojson.Object)
				if !ok {
					continue
				}
				inner, _ := o.Value("hooks").([]any)
				for _, h := range inner {
					if ho, ok := h.(*ojson.Object); ok {
						command := ho.Value("command")
						if command == nil {
							command = ""
						}
						commands = append(commands, pyStr(command))
					}
				}
			}
		}
	}
	present := true
	for _, event := range []string{"session-start", "prompt"} {
		wanted := fmt.Sprintf("%s/api/hook/%s?project=%s", s.url, event, quote(project))
		found := false
		for _, c := range commands {
			if strings.Contains(c, wanted) {
				found = true
			}
		}
		present = present && found
	}
	anyOurs := false
	for _, c := range commands {
		if strings.Contains(c, hookPath) {
			anyOurs = true
		}
	}
	return present, anyOurs
}

// mcpServer is the MCP server entry named tenetmap in the repository's config of this client, or nil.
func mcpServer(root, client string) map[string]any {
	if client == "claude" {
		config, err := readJSON(filepath.Join(root, ".mcp.json"))
		if err != nil {
			return nil
		}
		servers, ok := config.Value("mcpServers").(*ojson.Object)
		if !ok {
			return nil
		}
		entry, ok := servers.Value(serverName).(*ojson.Object)
		if !ok {
			return nil
		}
		out := map[string]any{}
		for _, k := range entry.Keys() {
			out[k] = entry.Value(k)
		}
		return out
	}
	text, ok, err := readText(filepath.Join(root, ".codex", "config.toml"))
	if err != nil || !ok {
		return nil
	}
	doc, err := toml.Parse(text)
	if err != nil {
		return nil
	}
	servers, _ := doc["mcp_servers"].(toml.Table)
	entry, ok := servers[serverName].(toml.Table)
	if !ok {
		return nil
	}
	return entry
}

func doctor(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	root := repoRoot(a.get("dir"))
	r := &report{}
	project := a.get("project")
	if project == "" {
		project = configuredProject(root)
	}
	fmt.Printf("Tenetmap: %s\n", s.url)
	if !s.alive() {
		r.bad(tr("the server does not answer"), tr("start Tenetmap: docker compose up -d in its directory"))
		return 1, nil
	}
	r.ok(tr("the server works"))
	if project == "" {
		r.bad(tr("{root} has no Tenetmap hooks, so the project is unknown", P{"root": root}),
			tr("connect the repository: tenetmap connect --project ID, or give --project"))
		return 1, nil
	}
	rules, err := projectRules(s, project)
	if err != nil {
		if f, ok := err.(*Failure); ok {
			r.bad(f.msg, "")
			return 1, nil
		}
		return 0, err
	}
	revision := rules.Value("revision")
	r.ok(tr("project {project}: revision {revision}, binding rules: {count}",
		P{"project": project, "revision": revision, "count": rules.Value("count")}))
	status, err := s.get("/api/hook/status?project=" + quote(project))
	if err != nil {
		return 0, err
	}
	sessions := status.List("sessions")
	connectCmd := "tenetmap connect --project " + project
	fmt.Println("\n" + tr("Repository: {root}", P{"root": root}))
	checked := 0
	for _, info := range clients {
		client := info.key
		fmt.Printf("\n%s\n", info.program)
		hooksRel := ".codex/hooks.json"
		where := ".codex/config.toml"
		if client == "claude" {
			hooksRel, where = ".claude/settings.json", ".mcp.json"
		}
		hooksPath := filepath.Join(root, hooksRel)
		present, anyOurs := hooksState(hooksPath, project, s)
		entry := mcpServer(root, client)
		headers := savedHeaders(project, client)
		if !(anyOurs || len(entry) > 0 || headers != nil) {
			r.note(tr("not connected; to connect: {command} --clients {client}", P{"command": connectCmd, "client": client}))
			continue
		}
		checked++
		switch {
		case present:
			r.ok(tr("the hooks in {file} ask the server for the rules of the project {project}",
				P{"file": hooksRel, "project": project}))
		case anyOurs:
			r.bad(tr("the hooks in {file} are for another project or server address", P{"file": hooksRel}), connectCmd)
		default:
			r.bad(tr("no Tenetmap hooks in {file}", P{"file": hooksRel}), connectCmd)
		}
		helperKey := "http_headers_helper"
		if client == "claude" {
			helperKey = "headersHelper"
		}
		if len(entry) == 0 || entry["url"] != s.url+"/mcp" {
			r.bad(tr("no MCP server “{name}” with the address {url} in {file}",
				P{"name": serverName, "url": s.url + "/mcp", "file": where}), connectCmd)
		} else if entry[helperKey] != helperCommand(project, client) {
			r.bad(tr("the MCP server “{name}” in {file} does not take the token from this project's file",
				P{"name": serverName, "file": where}), connectCmd)
		} else {
			r.ok(tr("the MCP server “{name}” in {file}", P{"name": serverName, "file": where}))
		}
		var member *ojson.Object
		if headers != nil {
			if member, err = s.connection(headers); err != nil {
				return 0, err
			}
		}
		var latest *ojson.Object
		for _, x := range sessions {
			if o, ok := x.(*ojson.Object); ok && o.Value("client") == client {
				latest = o
				break
			}
		}
		switch {
		case headers == nil:
			r.bad(tr("no token file {file}", P{"file": headersFile(project, client)}), connectCmd)
		case member == nil:
			r.bad(tr("the server does not accept the token: the connection was switched off or got a new token"),
				tr("{command} issues a new token", P{"command": connectCmd}))
		case member.Value("project_id") != nil && member.Value("project_id") != project:
			r.bad(tr("the token belongs to the connection “{name}” of the project {project}",
				P{"name": member.Value("name"), "project": member.Value("project_id")}), connectCmd)
		default:
			r.ok(tr("the token belongs to the connection “{name}”", P{"name": member.Value("name")}))
			if truthy(member.Value("last_seen")) {
				r.ok(tr("the agent's last MCP call: {time}", P{"time": when(member.Value("last_seen"))}))
			} else if latest != nil {
				fix := tr("mark the repository as trusted in Codex, otherwise it skips .codex/config.toml")
				if client == "claude" {
					fix = tr("run `claude` in the repository without -p, accept trust in the folder and approve the " +
						"server “tenetmap” (the /mcp command); without trust Claude Code does not run headersHelper")
				}
				r.bad(tr("{program} worked in the repository but did not connect to Tenetmap's MCP", P{"program": info.program}), fix)
			} else {
				r.note(tr("{program} has not connected to Tenetmap's MCP yet", P{"program": info.program}))
			}
		}
		if latest != nil {
			text := tr("the session from {time} got the rules index (revision {revision})",
				P{"time": when(latest.Value("started_at")), "revision": latest.Value("revision")})
			if latest.Value("seen_at") != latest.Value("started_at") {
				text += tr(", last checked for changes {time}", P{"time": when(latest.Value("seen_at"))})
			}
			r.ok(text)
			if number(latest.Value("revision")) < number(revision) {
				r.note(tr("the project is at revision {revision} now; the agent gets the rule changes with its next prompt",
					P{"revision": revision}))
			}
		} else {
			fix := tr("mark the repository as trusted and approve the hooks in /hooks, then run `codex`")
			if client == "claude" {
				fix = tr("run `claude` in the repository")
			}
			r.bad(tr("no session has fetched the rules index yet"), fix)
		}
	}
	if checked == 0 {
		fmt.Println()
		r.bad(tr("{root} is not connected to the project {project}", P{"root": root, "project": project}), connectCmd)
	}
	fmt.Println()
	if r.problems > 0 {
		fmt.Println(tr("Problems to fix: {count}.", P{"count": r.problems}))
		return 1, nil
	}
	fmt.Println(tr("Everything works."))
	return 0, nil
}

func number(v any) float64 {
	var f float64
	_, _ = fmt.Sscan(pyStr(v), &f)
	return f
}
