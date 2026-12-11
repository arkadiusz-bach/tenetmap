package logicrepo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const shopCode = "../../examples/sklep-testowy/kod"
const shopModel = "../store/pattern/units-sklep-testowy.json"

// tarball packs files as GitHub does: under one folder owner-name-sha/.
type entry struct {
	name string
	body string
	kind byte
	link string
}

func tarball(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "abc"}})
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Typeflag: kind, Mode: 0o644, Linkname: e.link}
		if kind == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if kind == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// dirEntries reads a folder into archive entries under prefix, with edits applied (path → replace old by new).
func dirEntries(t *testing.T, root, prefix string, edit func(path, text string) string) []entry {
	t.Helper()
	var out []entry
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		b, _ := os.ReadFile(p)
		text := string(b)
		if edit != nil {
			text = edit(filepath.ToSlash(rel), text)
		}
		out = append(out, entry{name: prefix + "/" + filepath.ToSlash(rel), body: text})
		return nil
	})
	return out
}

// Unpacking keeps only plain text files inside the archive: no links, no paths out of it, no binaries, no
// dependencies, no tests, and only what include names.
func TestUnpackReadsOnlyPlainTextFiles(t *testing.T) {
	logic := "// @logic fn A.B start=x\n"
	raw := tarball(t, []entry{
		{name: "o-r-abc/", kind: tar.TypeDir},
		{name: "o-r-abc/api/a.go", body: logic},
		{name: "o-r-abc/api/a_test.go", body: logic},
		{name: "o-r-abc/api/link.go", kind: tar.TypeSymlink, link: "/etc/passwd"},
		{name: "o-r-abc/api/hard.go", kind: tar.TypeLink, link: "o-r-abc/api/a.go"},
		{name: "o-r-abc/../evil.go", body: logic},
		{name: "/abs.go", body: logic},
		{name: "o-r-abc/node_modules/x/y.js", body: logic},
		{name: "o-r-abc/api/bin.go", body: "\x00\x01" + logic},
		{name: "o-r-abc/docs/spec.md", body: "<!-- @logic act \"x\" -->"},
		{name: "o-r-abc/api/plain.go", body: "package api\n"},
		{name: "o-r-abc/model/m.go", body: "type M struct{}\n"},
	})
	snap, err := Unpack(bytes.NewReader(raw), []string{"api"}, map[string]bool{"model/m.go": true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range snap.Files {
		names = append(names, f.Path)
	}
	if strings.Join(names, ",") != "api/a.go" {
		t.Fatalf("files %v", names)
	}
	if string(snap.Other["model/m.go"]) != "type M struct{}\n" || len(snap.Other) != 1 {
		t.Fatalf("other %v", snap.Other)
	}
}

func TestUnpackRefusesWhatIsTooLarge(t *testing.T) {
	defer func(v int64) { MaxUnpackedBytes = v }(MaxUnpackedBytes)
	MaxUnpackedBytes = 10
	raw := tarball(t, []entry{{name: "o-r-abc/a.go", body: strings.Repeat("x", 20)}})
	if _, err := Unpack(bytes.NewReader(raw), nil, nil); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("got %v", err)
	}
	if _, err := Unpack(strings.NewReader("not gzip"), nil, nil); err == nil {
		t.Fatal("a broken archive was read")
	}
}

// fakeGitHub answers the commit of a ref and the archive of a commit, with a redirect to another host as GitHub
// does. It counts the requests that reached the archive host with the token: there must be none.
type fakeGitHub struct {
	api, load *httptest.Server
	archives  map[string][]byte // sha → tar.gz
	refs      map[string]string // repo@ref → sha
	leaked    atomic.Int32
	asked     []string
	holds     map[string]bool // "base...head" whose head the base holds: compare answers ahead_by 0
}

func newFake(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{archives: map[string][]byte{}, refs: map[string]string{}, holds: map[string]bool{}}
	f.load = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			f.leaked.Add(1)
		}
		sha := strings.TrimPrefix(r.URL.Path, "/")
		if b, ok := f.archives[sha]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	f.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r.URL.Path)
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/"), "/")
		if len(parts) == 2 {
			w.Write([]byte(`{"default_branch":"main"}`))
			return
		}
		repo := parts[0] + "/" + parts[1]
		switch parts[2] {
		case "commits":
			ref := strings.Join(parts[3:], "/")
			if sha, ok := f.refs[repo+"@"+ref]; ok {
				w.Write([]byte(sha))
				return
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"No commit found for SHA"}`))
		case "tarball":
			http.Redirect(w, r, f.load.URL+"/"+parts[3], http.StatusFound)
		case "compare":
			ahead := 1
			if f.holds[parts[3]] {
				ahead = 0
			}
			fmt.Fprintf(w, `{"ahead_by":%d}`, ahead)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { f.api.Close(); f.load.Close() })
	return f
}

func (f *fakeGitHub) add(repo, ref, sha string, archive []byte) {
	f.refs[repo+"@"+ref] = sha
	f.refs[repo+"@"+sha] = sha
	f.archives[sha] = archive
}

func sha(c byte) string { return strings.Repeat(string(c), 40) }

func TestFetchFollowsTheArchiveWithoutTheToken(t *testing.T) {
	f := newFake(t)
	f.add("anna/sklep", "main", sha('a'), tarball(t, dirEntries(t, shopCode, "anna-sklep-aaa", nil)))
	g := &GitHub{API: f.api.URL, Token: "ghp_secret"}
	snap, err := g.Fetch(context.Background(), "anna/sklep", "main", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Commit != sha('a') || len(snap.Files) == 0 {
		t.Fatalf("snapshot %s %d", snap.Commit, len(snap.Files))
	}
	if f.leaked.Load() != 0 {
		t.Fatal("the token went to the archive host")
	}
	if _, err := g.Fetch(context.Background(), "anna/sklep", "nope", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "does not know") {
		t.Fatalf("unknown ref: %v", err)
	}
	if _, err := g.Fetch(context.Background(), "../etc", "main", nil, nil); err == nil {
		t.Fatal("a path was taken as a repository")
	}
}

// The merge in Go gives the model the build script of the test shop made from the same code: generating from the
// shop's code into its model changes nothing.
func TestMergeMatchesTheBuildScript(t *testing.T) {
	raw, err := os.ReadFile(shopModel)
	if err != nil {
		t.Fatal(err)
	}
	units, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	model, err := logicgen.ParseModel(raw)
	if err != nil {
		t.Fatal(err)
	}
	files, err := logicgen.ReadTree(shopCode)
	if err != nil {
		t.Fatal(err)
	}
	read := func(file string) ([]byte, error) { return os.ReadFile(filepath.Join(shopCode, file)) }
	report := logicgen.Check(files, model, read)
	if report.Errors > 0 {
		t.Fatalf("errors: %v", report.Problems)
	}
	merged, changed, unknown, err := Merge(units.(jsonval.Dict), report.Result)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Result.Scenarios) == 0 || len(unknown) > 0 {
		t.Fatalf("scenarios %d, unknown %v", len(report.Result.Scenarios), unknown)
	}
	if len(changed) > 0 || !jsonval.Equal(merged, units) {
		a, b := store.JSON(units), store.JSON(merged)
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		t.Fatalf("the merge changed the model: %v at …%s… / …%s…", changed, a[max(0, i-200):min(len(a), i+80)],
			b[max(0, i-200):min(len(b), i+80)])
	}
}

func TestDiffNamesAddedRemovedAndMovedNodes(t *testing.T) {
	logic := func(nodes string) jsonval.Dict {
		v, err := ojson.LoadsPy([]byte(`{"scenarios":[{"id":"s","logic":{"lanes":[],"nodes":` + nodes + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return v.(jsonval.Dict)
	}
	before := logic(`[{"t":"act","in":"a","l":"Wczytaj","line":3},{"t":"end","in":"a","k":"ok","line":9}]`)
	after := logic(`[{"t":"act","in":"a","l":"Wczytaj","line":4},{"t":"if","in":"a","c":"pusty?","line":5,
		"br":[{"g":"tak","do":[{"t":"end","in":"a","k":"err","l":"400","line":6}]}]},{"t":"end","in":"a","k":"ok","line":9}]`)
	d := Diff(before, after, []string{"s"})
	if len(d) != 1 || d[0].Moved != 1 || len(d[0].Added) != 2 || len(d[0].Removed) != 0 {
		t.Fatalf("%+v", d)
	}
	if d[0].Added[0] != "if pusty? (line 5)" {
		t.Fatalf("%q", d[0].Added[0])
	}
}

// setup is a database with one project that has the test shop as its System, one repository and a fake GitHub
// with the shop's code on main.
func setup(t *testing.T) (context.Context, string, *fakeGitHub) {
	t.Helper()
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	raw, err := os.ReadFile(shopModel)
	if err != nil {
		t.Fatal(err)
	}
	units, _ := ojson.LoadsPy(raw)
	data, err := store.MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ProposeUnits(ctx, id, units, "Owner", "Sklep", data.Value("revision"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Save(ctx, id, jsonval.NewDict("repos", []any{jsonval.NewDict("repo", "anna/sklep", "purpose", "",
		"branch", "")})); err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	f.add("anna/sklep", "main", sha('a'), tarball(t, dirEntries(t, shopCode, "anna-sklep-aaa", nil)))
	old := NewReader
	NewReader = func(token string) Reader { return &GitHub{API: f.api.URL, Token: token} }
	t.Cleanup(func() { NewReader = old })
	return ctx, id, f
}

// The code on main gives the logic the map already has: no draft. A push to the task's branch that adds a
// decision gives a draft with the task, the diff names the new nodes, and the next push revises the same draft.
func TestGenerateFromTheTaskBranch(t *testing.T) {
	ctx, id, f := setup(t)
	out, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Value("status") != "unchanged" || out.Value("errors") != int64(0) {
		t.Fatalf("main: %s", store.JSON(out.Value("problems"))[len(store.JSON(out.Value("problems")))-900:])
	}
	src := store.Dicts(out.Value("sources").([]any))[0]
	if store.Str(src, "ref") != "main" || store.Str(src, "commit") != sha('a') {
		t.Fatalf("source %s", store.JSON(src))
	}

	// a task with a branch
	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r1",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: "claude/rabat"}})
	if err != nil {
		t.Fatal(err)
	}
	refs := store.Dicts(task.Value("code_ref").([]any))
	if len(refs) != 1 || store.Str(refs[0], "repo") != "anna/sklep" || store.Str(refs[0], "branch") != "claude/rabat" {
		t.Fatalf("code_ref %s", store.JSON(task.Value("code_ref")))
	}
	edit := func(c string) func(string, string) string {
		return func(path, text string) string {
			if path != "api/orders/service.go" {
				return text
			}
			at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
			if at < 0 {
				t.Fatal("the shop's code changed: no call Wczytaj koszyk")
			}
			return text[:at] + "\t// @logic act \"" + c + "\"\n\t_ = 0\n" + text[at:]
		}
	}
	f.add("anna/sklep", "claude/rabat", sha('b'), tarball(t, dirEntries(t, shopCode, "anna-sklep-bbb", edit("Policz rabat"))))
	out, err = Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Value("status") != "proposed" {
		t.Fatalf("branch: %s", store.JSON(out))
	}
	if !strings.Contains(store.JSON(out.Value("diff")), "act „Policz rabat”") {
		t.Fatalf("diff %s", store.JSON(out.Value("diff")))
	}
	first := out.Value("proposal").(jsonval.Dict)
	all, _ := store.Proposals(ctx, id)
	var draft jsonval.Dict
	for _, p := range store.Dicts(all) {
		if jsonval.Equal(p.Value("id"), first.Value("id")) {
			draft = p
		}
	}
	if draft == nil || !jsonval.Equal(draft.Value("task_id"), task.Value("id")) || draft.Value("logic_source") == nil {
		t.Fatalf("draft %v", draft)
	}
	// the card counts the task against main's code, as the view Code lays it over main
	listed, err := store.UnitsDrafts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var counted jsonval.Dict
	for _, d := range store.Dicts(store.List(listed, "drafts")) {
		for _, sc := range store.Dicts(store.List(d, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" {
				counted = sc
			}
		}
	}
	if counted == nil || !jsonval.Equal(counted.Value("added"), int64(1)) || !jsonval.Equal(counted.Value("removed"), int64(0)) {
		t.Fatalf("counts against main: %s", store.JSON(counted))
	}
	f.add("anna/sklep", "claude/rabat", sha('c'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ccc", edit("Policz rabat 10%"))))
	out, err = Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	second := out.Value("proposal").(jsonval.Dict)
	if !jsonval.Equal(second.Value("id"), first.Value("id")) || !jsonval.Equal(second.Value("version"), int64(2)) {
		t.Fatalf("not a new version of the same draft: %s %s", store.JSON(first), store.JSON(second))
	}
	runs, err := Runs(ctx, id, task.Value("id"), 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs %v %v", runs, err)
	}
	if store.Str(store.Dicts(runs[0].(jsonval.Dict).Value("sources").([]any))[0], "commit") != sha('c') {
		t.Fatalf("run %s", store.JSON(runs[0]))
	}

	// Approving the task's logic changes nothing before the merge: the plan stays, the view still lays the approved
	// branch over main while the task is open.
	before, _ := store.Units(ctx, id)
	approved, err := store.Decide(ctx, second.Value("id"), second.Value("version"), "approve", "Owner", "", false)
	if err != nil || approved.Value("status") != "approved" {
		t.Fatalf("approve: %v %v", approved, err)
	}
	after, _ := store.Units(ctx, id)
	if !jsonval.Equal(before.Value("revision"), after.Value("revision")) || strings.Contains(store.JSON(after.Value("units")), "Policz rabat") {
		t.Fatalf("the approval wrote the branch into the plan: revision %v → %v", before.Value("revision"), after.Value("revision"))
	}
	view, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "task", Task: task.Value("id")})
	if err != nil || !strings.Contains(store.JSON(view.Value("logic")), "Policz rabat 10%") {
		t.Fatalf("the approved branch is gone from the view: %v %v", view, err)
	}
	// and the task, its card and window keep it with its counts until the task closes
	listed, _ = store.UnitsDrafts(ctx, id)
	if !strings.Contains(store.JSON(store.List(listed, "drafts")), store.Str(second, "id")) {
		t.Fatalf("the approved logic of an open task left its drafts: %s", store.JSON(listed))
	}
}

// A task's approved plan of a scenario main's code opens stays pinned to the task: a push to main, even the merge of
// another task that changes the scenario's code, does not take it away; once the task closes, main writes itself
// with the code. A canceled task takes its plan back.
func TestMainKeepsATasksPlanUntilTheTaskCloses(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	planFor := func(request, label string) jsonval.Dict {
		task, err := store.CreateTask(ctx, id, nil, label, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}})
		if err != nil {
			t.Fatal(err)
		}
		units, _ := store.Units(ctx, id)
		plan := store.CopyDict(units.Value("units").(jsonval.Dict))
		for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" {
				logic := sc.Value("logic").(jsonval.Dict)
				nodes := append([]any{jsonval.NewDict("t", "act", "in", store.Str(store.Dicts(store.List(logic, "nodes"))[0], "in"),
					"l", label)}, store.List(logic, "nodes")...)
				logic.Set("nodes", nodes)
			}
		}
		answer, err := store.ProposeUnits(ctx, id, plan, "Claude", "Plan", units.Value("revision"), false,
			store.ProposeArgs{TaskID: task.Value("id"), NeedTask: true})
		if err != nil {
			t.Fatal(err)
		}
		p := answer.Value("proposal").(jsonval.Dict)
		if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "approve", "Owner", "", true); err != nil {
			t.Fatal(err)
		}
		return task
	}
	has := func(text string) bool {
		u, _ := store.Units(ctx, id)
		return strings.Contains(store.JSON(u.Value("units")), text)
	}
	task := planFor("r-plan", "Planowany rabat")
	// the approved plan stays with its task, laid over the map as it was before it
	listed, _ := store.UnitsDrafts(ctx, id)
	var pinned jsonval.Dict
	for _, d := range store.Dicts(store.List(listed, "drafts")) {
		if jsonval.Equal(d.Value("task_id"), task.Value("id")) && d.Value("pinned") == true {
			pinned = d
		}
	}
	if pinned == nil {
		t.Fatalf("the approved plan left its task: %s", store.JSON(listed))
	}
	view, err := store.UnitsDraft(ctx, id, pinned.Value("id"), nil)
	if err != nil || view.Value("base_units") == nil || strings.Contains(store.JSON(view.Value("base_units")), "Planowany rabat") ||
		!strings.Contains(store.JSON(view.Value("units")), "Planowany rabat") || len(store.List(view, "changes")) == 0 {
		t.Fatalf("the plan is not laid over the map before it: %v", err)
	}
	// the view Code lists the task with its planned logic before any code
	code, err := View(ctx, ViewRequest{ProjectID: id, Scenario: "zamowienie", Source: "tasks"})
	if err != nil {
		t.Fatal(err)
	}
	var entry jsonval.Dict
	for _, e := range store.Dicts(store.List(code, "tasks")) {
		if jsonval.Equal(e.Value("task_id"), task.Value("id")) {
			entry = e
		}
	}
	if entry == nil || entry.Value("kind") != "plan" || !strings.Contains(store.JSON(entry.Value("logic")), "Planowany rabat") {
		t.Fatalf("the task's plan is not in the view Code: %s", store.JSON(code.Value("tasks")))
	}
	if before := store.JSON(entry.Value("plan_before")); before == "null" || strings.Contains(before, "Planowany rabat") {
		t.Fatalf("the plan does not carry the logic it was made on: %s", before)
	}
	f.add("anna/sklep", "main", sha('d'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ddd", nil)))
	out, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !has("Planowany rabat") || store.JSON(out.Value("kept_plan")) != `["zamowienie"]` {
		t.Fatalf("a push to main took the plan away: %s %v", store.JSON(out.Value("kept_plan")), out.Value("note"))
	}
	if main, _ := MainLogic(ctx, id); len(store.List(main, "pins")) != 1 {
		t.Fatalf("main does not remember the plan it kept: %v", main)
	}
	// the merge of another task changes the scenario's code: the plan of the open task stays
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep", "main", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	if !has("Planowany rabat") {
		t.Fatal("the merge of another task took the plan away")
	}
	// the task closes: main writes itself with its code
	if _, err := team.CloseTask(ctx, id, task.Value("id"), "Owner", "Scalone", nil); err != nil {
		t.Fatal(err)
	}
	if out, err = Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	if has("Planowany rabat") || !has("Policz rabat") || out.Value("kept_plan") != nil {
		t.Fatalf("the closed task's plan stays: %s", store.JSON(out))
	}
	// a canceled task takes its plan back
	other := planFor("r-other", "Rabat dla stałych klientów")
	if !has("Rabat dla stałych klientów") {
		t.Fatal("the approved plan is not in the plan")
	}
	if _, err := team.MoveTask(ctx, id, other.Value("id"), "Owner", "canceled", nil, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if has("Rabat dla stałych klientów") || !has("Policz rabat") {
		t.Fatal("the canceled task's plan was not taken back")
	}
	data, _ := store.MapData(ctx, id)
	noted := false
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && jsonval.Equal(e.Value("task_id"), other.Value("id")) &&
			strings.Contains(jsonval.Str(e.Value("comment")), "taken back") {
			noted = true
		}
	}
	if !noted {
		t.Error("the task does not say its plan was taken back")
	}
	// a task moved to the trash takes its plan back too (the owner's decision)
	gone := planFor("r-gone", "Rabat dla nowych klientów")
	if !has("Rabat dla nowych klientów") {
		t.Fatal("the approved plan is not in the plan")
	}
	if _, err := team.DeleteTask(ctx, id, gone.Value("id"), "Owner", nil); err != nil {
		t.Fatal(err)
	}
	if has("Rabat dla nowych klientów") {
		t.Fatal("the deleted task's plan was not taken back")
	}
	data, _ = store.MapData(ctx, id)
	noted = false
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && jsonval.Equal(e.Value("task_id"), gone.Value("id")) &&
			strings.Contains(jsonval.Str(e.Value("comment")), "taken back") {
			noted = true
		}
	}
	if !noted {
		t.Error("the history of the deleted task does not say its plan was taken back")
	}
}

// An annotation with a mistake gives no draft, and logic_check names the file, line and hint; dry_run saves
// nothing; a repository the project does not list, a path as a ref and an unknown branch are refused.
func TestGenerateRefusals(t *testing.T) {
	ctx, id, f := setup(t)
	broken := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		return strings.Replace(text, "// @logic call \"Wczytaj koszyk\"", "// @logic call \"Wczytaj koszyk\" step=6", 1)
	}
	f.add("anna/sklep", "zla", sha('d'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ddd", broken)))
	out, err := Generate(ctx, Request{ProjectID: id, Repo: "anna/sklep", Ref: "zla", Actor: "Claude"}, true)
	if err != nil {
		t.Fatal(err)
	}
	text := store.JSON(out.Value("problems"))
	if out.Value("errors") == int64(0) || !strings.Contains(text, "api/orders/service.go") || !strings.Contains(text, "s=") {
		t.Fatalf("check: %s", store.JSON(out))
	}
	out, err = Generate(ctx, Request{ProjectID: id, Repo: "anna/sklep", Ref: "zla", Actor: "Claude"}, false)
	if err != nil || out.Value("status") != "failed" || out.Value("proposal") != nil {
		t.Fatalf("errors gave a draft: %v %v", out, err)
	}
	for _, r := range []Request{
		{ProjectID: id, Repo: "obcy/repo", Actor: "Claude"},
		{ProjectID: id, Repo: "anna/sklep", Ref: "../../etc", Actor: "Claude"},
		{ProjectID: id, Repo: "anna/sklep", Ref: "nie-ma", Actor: "Claude"},
		{ProjectID: id, Include: []any{"../x"}, Actor: "Claude"},
	} {
		if _, err := Generate(ctx, r, false); err == nil {
			t.Fatalf("not refused: %+v", r)
		}
	}
	before, _ := store.Proposals(ctx, id)
	f.add("anna/sklep", "dry", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", func(p, text string) string {
		return strings.Replace(text, "\"Wczytaj koszyk\"", "\"Wczytaj cały koszyk\"", 1)
	})))
	out, err = Generate(ctx, Request{ProjectID: id, Repo: "anna/sklep", Ref: "dry", DryRun: true, Actor: "Claude"}, false)
	if err != nil || out.Value("status") != "dry_run" {
		t.Fatalf("dry run: %v %v", out, err)
	}
	after, _ := store.Proposals(ctx, id)
	if len(after) != len(before) {
		t.Fatal("dry_run saved a draft")
	}
}
