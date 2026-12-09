package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// logic generates the logic of a project's scenarios from the @logic annotations in its GitHub repositories, as
// the MCP tool logic_generate does (POST /api/logic): with --task the task's branch, otherwise --repo at --ref.
// The server reads the code; nothing is read here. --check only reports, --dry-run saves no draft, --json prints the
// whole answer. The exit code is 1 when the code has errors in its annotations.
func logic(a *args) (int, error) {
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
	body := ojson.NewObject()
	body.Set("project_id", project)
	body.Set("action", "generate")
	if a.flags["check"] {
		body.Set("action", "check")
	}
	for _, key := range []string{"task_id", "repo", "ref"} {
		if v := a.get(key); v != "" {
			body.Set(key, v)
		}
	}
	if v := a.get("include"); v != "" {
		var list []any
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				list = append(list, p)
			}
		}
		body.Set("include", list)
	}
	if a.flags["dry_run"] {
		body.Set("dry_run", true)
	}
	out, err := s.post("/api/logic", body, 5*time.Minute)
	if err != nil {
		return 0, err
	}
	if a.flags["json"] {
		fmt.Println(ojson.Dumps(out, 1))
	} else {
		printLogic(out)
	}
	if n, _ := out.Get("errors"); n != nil && fmt.Sprint(n) != "0" {
		return 1, nil
	}
	return 0, nil
}

func printLogic(out *ojson.Object) {
	for _, src := range list(out.Value("sources")) {
		o, _ := src.(*ojson.Object)
		if o == nil {
			continue
		}
		commit := o.String("commit")
		if len(commit) > 7 {
			commit = commit[:7]
		}
		fmt.Printf("%s@%s %s (%v %s)\n", o.String("repo"), o.String("ref"), commit, o.Value("files"), tr("files with @logic"))
	}
	fmt.Println(tr("{scenarios} scenarios, {errors} errors, {warnings} warnings", P{"scenarios": out.Value("scenarios"),
		"errors": out.Value("errors"), "warnings": out.Value("warnings")}))
	for _, p := range list(out.Value("problems")) {
		o, _ := p.(*ojson.Object)
		if o == nil {
			continue
		}
		place := o.String("file")
		if line := o.Value("line"); line != nil {
			place += fmt.Sprintf(":%v", line)
			if col := o.Value("col"); col != nil {
				place += fmt.Sprintf(":%v", col)
			}
		}
		text := o.String("level") + ": " + o.String("message")
		if hint := o.String("hint"); hint != "" {
			text += " (" + hint + ")"
		}
		if place != "" {
			text = place + ": " + text
		}
		fmt.Println(text)
	}
	for _, d := range list(out.Value("diff")) {
		o, _ := d.(*ojson.Object)
		if o == nil {
			continue
		}
		fmt.Printf("%s: +%d -%d ~%v\n", o.String("scenario"), len(list(o.Value("added"))), len(list(o.Value("removed"))),
			orZero(o.Value("moved")))
		for _, n := range list(o.Value("added")) {
			fmt.Println("  + " + fmt.Sprint(n))
		}
		for _, n := range list(o.Value("removed")) {
			fmt.Println("  - " + fmt.Sprint(n))
		}
	}
	if note := out.String("note"); note != "" {
		fmt.Println(note)
	}
	if p, _ := out.Value("proposal").(*ojson.Object); p != nil {
		fmt.Println(tr("Draft {id}, version {version}: the owner approves it in the app.", P{"id": p.String("id"),
			"version": p.Value("version")}))
	}
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func orZero(v any) any {
	if v == nil {
		return 0
	}
	return v
}
