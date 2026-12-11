package logicrepo

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// only keeps the entries of an archive under one folder of the code (api or web), as a repository of its own.
func only(entries []entry, prefix, folder string) []entry {
	var out []entry
	for _, e := range entries {
		if strings.HasPrefix(e.name, prefix+"/"+folder+"/") {
			out = append(out, e)
		}
	}
	return out
}

// The scenario of an order runs through two repositories: the page in anna/sklep-web and the API in anna/sklep-api.
// A task with a branch in the API only reads that branch there and main in the web; the view Logic shows both refs
// with their commits, the files of each, and compares the branch with main (whose code gave the map's logic).
func TestViewOfTheTaskBranchAcrossTwoRepositories(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := settings.Save(ctx, id, jsonval.NewDict("repos", []any{
		jsonval.NewDict("repo", "anna/sklep-api", "purpose", "", "branch", ""),
		jsonval.NewDict("repo", "anna/sklep-web", "purpose", "", "branch", ""),
	})); err != nil {
		t.Fatal(err)
	}
	f.add("anna/sklep-api", "main", sha('1'), tarball(t, only(dirEntries(t, shopCode, "x", nil), "x", "api")))
	f.add("anna/sklep-web", "main", sha('2'), tarball(t, only(dirEntries(t, shopCode, "x", nil), "x", "web")))

	// Before any generation main has nothing to show, and says how to get it.
	view, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Value("logic") != nil || !strings.Contains(jsonval.Str(view.Value("note")), "logic_generate") {
		t.Fatalf("main before a run: %s", store.JSON(view))
	}
	out, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false)
	if err != nil || out.Value("status") != "unchanged" {
		t.Fatalf("main: %v %v", out, err)
	}
	view, err = View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Value("logic") == nil || !jsonval.Equal(view.Value("logic"), view.Value("base").(jsonval.Dict).Value("logic")) {
		t.Fatalf("main unchanged is not the map's logic: %s", store.JSON(view))
	}

	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r2",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Repo: "anna/sklep-api", Branch: "claude/rabat"}})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep-api", "claude/rabat", sha('3'), tarball(t, only(dirEntries(t, shopCode, "x", edit), "x", "api")))
	out, err = Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil || out.Value("status") != "proposed" {
		t.Fatalf("branch: %v %v", out, err)
	}

	view, err = View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "task", Task: task.Value("id")})
	if err != nil {
		t.Fatal(err)
	}
	srcs := store.Dicts(view.Value("sources").([]any))
	if len(srcs) != 2 {
		t.Fatalf("sources %s", store.JSON(view.Value("sources")))
	}
	byRepo := map[string]jsonval.Dict{}
	for _, s := range srcs {
		byRepo[store.Str(s, "repo")] = s
	}
	api, web := byRepo["anna/sklep-api"], byRepo["anna/sklep-web"]
	if store.Str(api, "ref") != "claude/rabat" || store.Str(api, "commit") != sha('3') || api.Value("task_branch") != true {
		t.Fatalf("api %s", store.JSON(api))
	}
	if store.Str(web, "ref") != "main" || store.Str(web, "commit") != sha('2') || web.Value("task_branch") != nil {
		t.Fatalf("web %s", store.JSON(web))
	}
	paths := func(s jsonval.Dict) string { return strings.Join(store.StrList(s.Value("paths")), ",") }
	if !strings.Contains(paths(api), "api/orders/service.go") || strings.Contains(paths(api), "web/") ||
		!strings.Contains(paths(web), "web/src/pages/CheckoutPage.tsx") {
		t.Fatalf("paths: api %s, web %s", paths(api), paths(web))
	}
	base := view.Value("base").(jsonval.Dict)
	// main left the map's logic unchanged: the base is main, read at its commits, with the map's logic
	if base.Value("source") != "main" || jsonval.Equal(base.Value("logic"), view.Value("logic")) ||
		!strings.Contains(store.JSON(base.Value("sources")), sha('1')) {
		t.Fatalf("base %s", store.JSON(base))
	}
	if !strings.Contains(store.JSON(view.Value("logic")), "Policz rabat") || strings.Contains(store.JSON(base.Value("logic")), "Policz rabat") {
		t.Fatal("the branch's logic does not have the new action, or the base has it")
	}
	p := view.Value("proposal").(jsonval.Dict)
	if p.Value("id") == nil || !jsonval.Equal(view.Value("task_id"), task.Value("id")) {
		t.Fatalf("proposal %s", store.JSON(view))
	}
	tasks := store.Dicts(view.Value("choices").(jsonval.Dict).Value("tasks").([]any))
	if len(tasks) != 1 || !jsonval.Equal(tasks[0].Value("task_id"), task.Value("id")) || store.Str(tasks[0], "label") != "Rabat" {
		t.Fatalf("choices %s", store.JSON(view.Value("choices")))
	}
	if view.Value("choices").(jsonval.Dict).Value("main") != true {
		t.Fatal("main was generated but is not a choice")
	}

	// The tasks that change the scenario, for the view to lay their changes over main: each with its logic.
	for _, ids := range [][]string{nil, {jsonval.Str(task.Value("id"))}} {
		all, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "tasks", Tasks: ids})
		if err != nil {
			t.Fatal(err)
		}
		each := store.Dicts(all.Value("tasks").([]any))
		if len(each) != 1 || !jsonval.Equal(each[0].Value("task_id"), task.Value("id")) || store.Str(each[0], "label") != "Rabat" ||
			!strings.Contains(store.JSON(each[0].Value("logic")), "Policz rabat") {
			t.Fatalf("tasks %v: %s", ids, store.JSON(all.Value("tasks")))
		}
		if strings.Contains(store.JSON(all.Value("logic")), "Policz rabat") || all.Value("logic") == nil {
			t.Fatalf("the logic under the tasks is not main's: %s", store.JSON(all.Value("logic")))
		}
	}

	// Many runs of the branch and a check of main later: main is still the generation from main, and the base.
	for i := 0; i < 22; i++ {
		if _, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude", DryRun: true}, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, true); err != nil {
		t.Fatal(err)
	}
	again, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "task", Task: task.Value("id")})
	if err != nil {
		t.Fatal(err)
	}
	if again.Value("base").(jsonval.Dict).Value("source") != "main" || again.Value("choices").(jsonval.Dict).Value("main") != true {
		t.Fatalf("main lost among the runs of the branch: %s", store.JSON(again.Value("base")))
	}

	// The link from the review of the draft reads the same logic, compared with the map.
	draft, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "draft", Draft: p.Value("id")})
	if err != nil {
		t.Fatal(err)
	}
	if !jsonval.Equal(draft.Value("logic"), view.Value("logic")) || draft.Value("base").(jsonval.Dict).Value("source") != "plan" {
		t.Fatalf("draft %s", store.JSON(draft))
	}
	// The review lists the draft with what it read.
	drafts, err := store.UnitsDrafts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range store.Dicts(store.List(drafts, "drafts")) {
		if jsonval.Equal(d.Value("id"), p.Value("id")) && d.Value("logic_source") != nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("drafts %s", store.JSON(drafts))
	}

	for _, r := range []ViewRequest{
		{ProjectID: id, Scenario: "zamowienie", Source: "nope"},
		{ProjectID: id, Source: "plan"},
		{ProjectID: id, Scenario: "zamowienie", Source: "task"},
		{ProjectID: id, Scenario: "zamowienie", Source: "draft", Draft: "nie-ma"},
	} {
		if _, err := View(ctx, r); err == nil {
			t.Fatalf("not refused: %+v", r)
		}
	}
}
