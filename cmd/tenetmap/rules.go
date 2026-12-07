package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// rules prints the assumptions of a project from the server (GET /api/rules?format=md): the index of the binding ones,
// or the whole text of the chosen ones, a search, or the changes since a revision. It only reads, so an agent without
// MCP gets the same text as get_rules. The project comes from --project or from the repository's hooks.
func rules(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	project := a.get("project")
	if project == "" {
		project = configuredProject(repoRoot(a.get("dir")))
	}
	if project == "" {
		return 0, fail(tr("the project is unknown: give --project or run this in a repository connected with tenetmap connect"))
	}
	q := url.Values{"project": {project}, "format": {"md"}}
	// The IDs come as arguments (tenetmap rules z-status z-token) or with --ids, or both.
	ids := strings.Trim(strings.Join([]string{a.get("ids"), a.get("ID")}, ","), ",")
	if ids != "" {
		q.Set("ids", ids)
	}
	for _, key := range []string{"q", "since"} {
		if v := a.get(key); v != "" {
			q.Set(key, v)
		}
	}
	if a.flags["full"] {
		q.Set("full", "1")
	}
	path := "/api/rules?" + q.Encode()
	status, data, err := s.request(path, nil, nil, 15*time.Second)
	if err != nil {
		return 0, err
	}
	if status != 200 {
		return 0, fail(tr("The server answered {status} to {path}: {detail}", P{"status": status, "path": path, "detail": detailOf(data)}))
	}
	text, _ := data.(string)
	fmt.Print(text)
	if len(text) > 0 && text[len(text)-1] != '\n' {
		fmt.Println()
	}
	return 0, nil
}
