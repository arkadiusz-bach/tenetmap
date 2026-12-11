package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// repo is the root of the repository, seen from the folder of this package, where the tests run.
const repo = "../.."

func parsed(t *testing.T, text string) any {
	t.Helper()
	value, err := ojson.Loads([]byte(text))
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return value
}

// stopsWith runs a piece of the story and gives the reason it stopped with, or "" when it went on.
func stopsWith(run func()) (reason string) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case failed:
			reason = string(r)
		default:
			panic(r)
		}
	}()
	run()
	return ""
}

func theData(t *testing.T) J {
	t.Helper()
	data, err := readObject(repo, dataFile)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// labelsOf counts the labels of the nodes of a scenario's Logic, in every branch and loop.
func labelsOf(nodes []any, out map[string]int) {
	for _, item := range nodes {
		n, ok := item.(J)
		if !ok || n == nil {
			continue
		}
		for _, key := range []string{"l", "c"} {
			if label, ok := n.Value(key).(string); ok {
				out[label]++
			}
		}
		labelsOf(n.List("do"), out)
		for _, branch := range n.List("br") {
			if b, ok := branch.(J); ok && b != nil {
				labelsOf(b.List("do"), out)
			}
		}
	}
}

// data.json names lines of the code of both shops and nodes of their Logic: an edit of a branch goes before the one
// line of a file that holds its anchor, a plan adds a node after the one node with a label, and a step of a story is
// one the loader knows. A rewording of the code or of a model that leaves the demo data behind fails here, not at the
// next load.
func TestDemoDataNamesWhatBothShopsHave(t *testing.T) {
	data := theData(t)
	// The stand-in makes every branch of both shops, as it does when it starts.
	if _, err := repositories(repo, data); err != nil {
		t.Error(err)
	}
	for _, lang := range languages {
		d := pick(data, lang).(J)
		project := d.Object("project")
		edits := 0
		for _, r := range d.List("repos") {
			for _, b := range r.(J).List("branches") {
				branch := b.(J)
				for _, e := range branch.List("edits") {
					edits++
					file, before := e.(J).String("file"), e.(J).String("before")
					if !strings.HasPrefix(file, r.(J).String("folder")+"/") {
						t.Errorf("%s, branch %s: %s is not in the folder %s of its repository", lang,
							branch.String("name"), file, r.(J).String("folder"))
						continue
					}
					text, err := os.ReadFile(filepath.Join(repo, project.String("code"), file))
					if err != nil {
						t.Errorf("%s, branch %s: %v", lang, branch.String("name"), err)
						continue
					}
					held := 0
					for _, line := range strings.Split(string(text), "\n") {
						if strings.Contains(line, before) {
							held++
						}
					}
					if before == "" || held != 1 {
						t.Errorf("%s, branch %s: %d lines of %s hold %q, an edit needs exactly one", lang,
							branch.String("name"), held, file, before)
					}
				}
			}
		}
		model, err := readObject(repo, project.String("model"))
		if err != nil {
			t.Fatal(err)
		}
		plans := 0
		for _, item := range d.List("tasks") {
			task := item.(J)
			for _, s := range task.List("then") {
				step := s.(J)
				if _, known := steps[step.String("do")]; !known {
					t.Errorf("%s, the task %s: the loader does not know the step %q", lang, task.String("ref"),
						step.String("do"))
				}
				if step.String("do") != "plan" {
					continue
				}
				labels := map[string]int{}
				var nodes []any
				for _, sc := range model.List("scenarios") {
					if sc.(J).String("id") == step.String("scenario") {
						nodes = sc.(J).Object("logic").List("nodes")
						labelsOf(nodes, labels)
					}
				}
				for _, c := range step.List("changes") {
					plans++
					after := c.(J).String("after")
					if labels[after] != 1 {
						t.Errorf("%s, the plan of the task %s: %d nodes of the Logic of %q are named %q, a change needs "+
							"exactly one", lang, task.String("ref"), labels[after], step.String("scenario"), after)
					}
					if _, found := addAfter(nodes, after, c.(J).Value("add")); !found {
						t.Errorf("%s, the plan of the task %s: the loader finds no node %q in the Logic of %q", lang,
							task.String("ref"), after, step.String("scenario"))
					}
				}
			}
		}
		// The story has branches with edits and a plan: without them the test would pass on nothing.
		if edits == 0 || plans == 0 {
			t.Errorf("%s: %d edits of branches and %d changes of plans read from %s", lang, edits, plans, dataFile)
		}
	}
}

func TestPickTakesOneSideOfEveryPair(t *testing.T) {
	both := parsed(t, `{"name": {"pl": "Sklep", "en": "Shop"}, "port": 8811,
		"tasks": [{"title": {"en": "Pay", "pl": "Zapłać"}, "scope": {"pl": ["a", "ą"], "en": ["a", "b"]}}],
		"three": {"pl": "x", "en": "y", "de": "z"}, "one": {"pl": "tylko"}}`)
	for lang, want := range map[string]string{
		"pl": `{"name": "Sklep", "port": 8811, "tasks": [{"title": "Zapłać", "scope": ["a", "ą"]}], ` +
			`"three": {"pl": "x", "en": "y", "de": "z"}, "one": {"pl": "tylko"}}`,
		"en": `{"name": "Shop", "port": 8811, "tasks": [{"title": "Pay", "scope": ["a", "b"]}], ` +
			`"three": {"pl": "x", "en": "y", "de": "z"}, "one": {"pl": "tylko"}}`,
	} {
		if got := ojson.Dumps(pick(both, lang), -1); got != want {
			t.Errorf("pick(%s):\n got %s\nwant %s", lang, got, want)
		}
	}
}

func TestEditAddsItsLinesBeforeTheOneLineWithItsAnchor(t *testing.T) {
	edit := func(text string) J { return parsed(t, text).(J) }
	text := "package pay\n\nfunc Pay() {\n\tcharge()\n}\n"
	edits := []J{
		edit(`{"file": "pay/pay.go", "before": "charge()", "add": ["\t// @logic step Check the limit", "\tcheck()"]}`),
		edit(`{"file": "pay/other.go", "before": "func Pay", "add": ["// not this file"]}`),
		edit(`{"file": "pay/pay.go", "before": "func Pay", "add": ["// Pay charges the card."]}`),
	}
	want := "package pay\n\n// Pay charges the card.\nfunc Pay() {\n\t// @logic step Check the limit\n\tcheck()\n\tcharge()\n}\n"
	if got := edited("pay/pay.go", text, edits); got != want {
		t.Errorf("edited:\n got %q\nwant %q", got, want)
	}
	if got := edited("pay/unnamed.go", text, edits); got != text {
		t.Errorf("a file no edit names changed: %q", got)
	}
	for anchor, lines := range map[string]string{"refund()": "0 lines", "a": "3 lines"} {
		one := []J{obj("file", "pay/pay.go", "before", anchor, "add", []any{"x"})}
		reason := stopsWith(func() { edited("pay/pay.go", text, one) })
		if !strings.Contains(reason, lines) || !strings.Contains(reason, "exactly one") {
			t.Errorf("an edit before %q, which %s hold, stopped with %q", anchor, lines, reason)
		}
	}
}

// A branch is its repository's folder with edits, so its commit is another one than main's, and the same on every
// run; an edit of a file that the folder does not have stops the stand-in.
func TestRepositoriesOfBothShops(t *testing.T) {
	data := theData(t)
	repos, err := repositories(repo, data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := repositories(repo, data)
	if err != nil {
		t.Fatal(err)
	}
	branches := 0
	for _, lang := range languages {
		d := pick(data, lang).(J)
		for _, r := range d.List("repos") {
			name := r.(J).String("name")
			made := repos[name]
			if made == nil {
				t.Fatalf("no repository %s", name)
			}
			main := made.commits["main"]
			if len(main) != 40 || made.commits[main] != main || len(made.files[main]) == 0 {
				t.Errorf("%s: main is the commit %q with %d files", name, main, len(made.files[main]))
			}
			for path := range made.files["main"] {
				if !strings.HasPrefix(path, r.(J).String("folder")+"/") {
					t.Errorf("%s holds %s, which is not in its folder %s", name, path, r.(J).String("folder"))
				}
			}
			for _, b := range r.(J).List("branches") {
				branches++
				branch := b.(J).String("name")
				commit := made.commits[branch]
				if commit == "" || commit == main {
					t.Errorf("%s: the branch %s is the commit %q, main is %q", name, branch, commit, main)
				}
				if commit != again[name].commits[branch] {
					t.Errorf("%s: the branch %s is another commit on the second run", name, branch)
				}
				for _, e := range b.(J).List("edits") {
					file := e.(J).String("file")
					if made.files[branch][file] == made.files["main"][file] {
						t.Errorf("%s: %s is the same on %s as on main", name, file, branch)
					}
				}
			}
			if got, want := strings.Join(made.branches(), ","), len(r.(J).List("branches"))+1; len(made.branches()) != want {
				t.Errorf("%s: the refs with a name are %s, wanted main and %d branches", name, got, want-1)
			}
		}
	}
	if branches == 0 {
		t.Errorf("no branches read from %s", dataFile)
	}

	// A copy of the data whose first edit names a file outside the folder of its repository.
	broken := ojson.Clone(data).(J)
	edit := broken.List("repos")[0].(J).List("branches")[0].(J).List("edits")[0].(J)
	edit.Set("file", "no-such-folder/file.go")
	if _, err := repositories(repo, broken); err == nil || !strings.Contains(err.Error(), "no-such-folder/file.go") {
		t.Errorf("an edit of a file the repository does not have gave the error %v", err)
	}
}

func TestCommitIsOfTheNameAndTheFiles(t *testing.T) {
	files := map[string]string{"a/one.go": "package a\n", "a/two.go": "package a // ą\n"}
	commit := commitOf("shop/pay", files)
	if commit != commitOf("shop/pay", map[string]string{"a/two.go": "package a // ą\n", "a/one.go": "package a\n"}) {
		t.Error("the same name and files are two commits")
	}
	if commit == commitOf("shop/cart", files) {
		t.Error("another repository with the same files is the same commit")
	}
	if commit == commitOf("shop/pay", map[string]string{"a/one.go": "package a\n", "a/two.go": "package a // a\n"}) {
		t.Error("another text of a file is the same commit")
	}
	if commit == commitOf("shop/pay", map[string]string{"a/one.go": "package a\n", "a/2.go": "package a // ą\n"}) {
		t.Error("another path of a file is the same commit")
	}
}

func TestStandInAnswersWhatTenetmapAsksGitHub(t *testing.T) {
	main := map[string]string{"pay/pay.go": "package pay\n", "pay/README.md": "# Płatności\n"}
	branch := map[string]string{"pay/pay.go": "package pay\n\n// new\n", "pay/README.md": "# Płatności\n"}
	one := &repository{files: map[string]map[string]string{}, commits: map[string]string{}}
	for ref, files := range map[string]map[string]string{"main": main, "claude/pay-limit": branch} {
		commit := commitOf("shop/pay", files)
		one.files[ref], one.files[commit] = files, files
		one.commits[ref], one.commits[commit] = commit, commit
	}
	server := httptest.NewServer(github{"shop/pay": one})
	defer server.Close()
	get := func(path string) (int, string, []byte) {
		t.Helper()
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, resp.Header.Get("Content-Type"), body
	}
	onMain, onBranch := one.commits["main"], one.commits["claude/pay-limit"]
	for _, c := range []struct {
		path string
		code int
		kind string
		body string
	}{
		{"/repos/shop/pay", 200, "application/json", `{"default_branch":"main"}`},
		{"/repos/shop/pay/commits/main", 200, "text/plain", onMain},
		{"/repos/shop/pay/commits/claude%2Fpay-limit", 200, "text/plain", onBranch},
		{"/repos/shop/pay/commits/claude/pay-limit", 200, "text/plain", onBranch},
		{"/repos/shop/pay/commits/" + onBranch, 200, "text/plain", onBranch},
		{"/repos/shop/pay/commits/no-such-branch", 422, "application/json", `{"message":"No commit found for SHA"}`},
		{"/repos/shop/pay/compare/main...claude%2Fpay-limit", 200, "application/json", `{"ahead_by": 1}`},
		{"/repos/shop/pay/compare/" + onMain + "..." + onBranch, 200, "application/json", `{"ahead_by": 1}`},
		{"/repos/shop/pay/compare/main..." + onMain, 200, "application/json", `{"ahead_by": 0}`},
		{"/repos/shop/pay/compare/main...no-such-branch", 404, "application/json", `{"message":"Not Found"}`},
		{"/repos/shop/pay/pulls?state=open&head=shop:claude/pay-limit", 200, "application/json", `[]`},
		{"/repos/shop/pay/tarball/no-such-branch", 404, "application/json", `{"message":"Not Found"}`},
		{"/repos/shop/pay/issues", 404, "application/json", `{"message":"Not Found"}`},
		{"/repos/shop/cart", 404, "application/json", `{"message":"Not Found"}`},
		{"/user", 404, "application/json", `{"message":"Not Found"}`},
	} {
		if code, kind, body := get(c.path); code != c.code || kind != c.kind || string(body) != c.body {
			t.Errorf("GET %s: %d %s %s, wanted %d %s %s", c.path, code, kind, body, c.code, c.kind, c.body)
		}
	}

	// The archive of a commit, by the commit and by the name of its branch: one top folder, the files of the branch.
	for _, ref := range []string{onBranch, "claude%2Fpay-limit"} {
		code, kind, body := get("/repos/shop/pay/tarball/" + ref)
		if code != 200 || kind != "application/x-gzip" {
			t.Fatalf("GET tarball/%s: %d %s", ref, code, kind)
		}
		unpacked, err := gzip.NewReader(strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for entries := tar.NewReader(unpacked); ; {
			header, err := entries.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			text, err := io.ReadAll(entries)
			if err != nil {
				t.Fatal(err)
			}
			got[header.Name] = string(text)
		}
		top := "shop-pay-" + onBranch[:7] + "/"
		if len(got) != 2 || got[top+"pay/pay.go"] != branch["pay/pay.go"] || got[top+"pay/README.md"] != branch["pay/README.md"] {
			t.Errorf("the archive of %s holds %v, wanted the two files of the branch under %s", ref, got, top)
		}
	}

	resp, err := http.Post(server.URL+"/repos/shop/pay", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d, the stand-in only answers GET", resp.StatusCode)
	}
}

func TestPlanAddsANodeAfterTheNodeWithItsLabel(t *testing.T) {
	const logic = `[{"l": "Read the cart"},
		{"c": "Is the cart empty?", "br": [{"l": "yes", "do": [{"l": "Say so"}]}, {"l": "no", "do": [{"l": "Count the sum"}]}]},
		{"l": "For every item", "do": [{"l": "Reserve it"}]}]`
	added := obj("l", "New")
	for label, want := range map[string]string{
		"Read the cart": `[{"l": "Read the cart"}, {"l": "New"}, {"c": "Is the cart empty?", "br": [{"l": "yes", "do": [{"l": "Say so"}]}, ` +
			`{"l": "no", "do": [{"l": "Count the sum"}]}]}, {"l": "For every item", "do": [{"l": "Reserve it"}]}]`,
		"Is the cart empty?": `[{"l": "Read the cart"}, {"c": "Is the cart empty?", "br": [{"l": "yes", "do": [{"l": "Say so"}]}, ` +
			`{"l": "no", "do": [{"l": "Count the sum"}]}]}, {"l": "New"}, {"l": "For every item", "do": [{"l": "Reserve it"}]}]`,
		"Count the sum": `[{"l": "Read the cart"}, {"c": "Is the cart empty?", "br": [{"l": "yes", "do": [{"l": "Say so"}]}, ` +
			`{"l": "no", "do": [{"l": "Count the sum"}, {"l": "New"}]}]}, {"l": "For every item", "do": [{"l": "Reserve it"}]}]`,
		"Reserve it": `[{"l": "Read the cart"}, {"c": "Is the cart empty?", "br": [{"l": "yes", "do": [{"l": "Say so"}]}, ` +
			`{"l": "no", "do": [{"l": "Count the sum"}]}]}, {"l": "For every item", "do": [{"l": "Reserve it"}, {"l": "New"}]}]`,
	} {
		nodes, found := addAfter(parsed(t, logic).([]any), label, added)
		if got := ojson.Dumps(nodes, -1); !found || got != want {
			t.Errorf("after %q (found: %v):\n got %s\nwant %s", label, found, got, want)
		}
	}
	nodes, found := addAfter(parsed(t, logic).([]any), "No such node", added)
	if got, want := ojson.Dumps(nodes, -1), ojson.Dumps(parsed(t, logic), -1); found || got != want {
		t.Errorf("after a label no node has (found: %v): %s", found, got)
	}
}

func TestStoryStopsUnlessTheLogicWasMade(t *testing.T) {
	went := stopsWith(func() {
		generated(parsed(t, `{"status": "unchanged"}`), []string{"applied", "unchanged"}, "the Logic of main")
	})
	if went != "" {
		t.Errorf("a wanted outcome stopped the story: %s", went)
	}
	reason := stopsWith(func() {
		generated(parsed(t, `{"status": "problems", "note": "nothing was made", "problems": [
			{"level": "warning", "text": "a step without a function"}, {"level": "error", "text": "an unknown word"}]}`),
			[]string{"proposed"}, "the Logic of the branch of SHOP-4")
	})
	for _, part := range []string{"the Logic of the branch of SHOP-4: wanted proposed", "problems", "nothing was made", "an unknown word"} {
		if !strings.Contains(reason, part) {
			t.Errorf("the reason %q does not say %q", reason, part)
		}
	}
	if strings.Contains(reason, "a step without a function") {
		t.Errorf("the reason names a warning beside the error: %q", reason)
	}
	reason = stopsWith(func() {
		generated(parsed(t, `{"status": "unchanged", "problems": [{"level": "warning", "text": "a step without a function"}]}`),
			[]string{"proposed"}, "the Logic of the branch")
	})
	if !strings.Contains(reason, "unchanged") || !strings.Contains(reason, "a step without a function") {
		t.Errorf("without errors the reason names the warnings, got %q", reason)
	}
	if reason = stopsWith(func() { generated("no such task", []string{"proposed"}, "the Logic") }); !strings.Contains(reason, "the app answered no such task") {
		t.Errorf("an answer that is a text: %q", reason)
	}
}

func TestTaskTextsAndPlaces(t *testing.T) {
	if got := bullets([]any{"one", "two"}); got != "- one\n- two" {
		t.Errorf("bullets: %q", got)
	}
	if got := bullets(nil); got != "" {
		t.Errorf("no lines: %q", got)
	}
	values := obj("description", "why", "label", "old")
	if got := ojson.Dumps(with(values, "label", "new", "x", 1), -1); got != `{"description": "why", "label": "new", "x": 1}` {
		t.Errorf("with: %s", got)
	}
	if got := ojson.Dumps(values, -1); got != `{"description": "why", "label": "old"}` {
		t.Errorf("with changed the object it copies: %s", got)
	}
	// Assumptions stand in two columns of their group, a row for every two.
	item := obj("id", "a-3", "label", "Third", "description", "d", "rationale", "r")
	want := `{"op": "add", "kind": "node", "id": "a-3", "values": {"description": "d", "rationale": "r", "label": "Third", ` +
		`"type": "assumption", "parent": "g", "x": %d, "y": %d}}`
	for place, at := range map[int][2]int{0: {20, 90}, 1: {280, 90}, 2: {20, 210}, 5: {280, 330}} {
		if got := ojson.Dumps(assumption(item, "g", place), -1); got != fmt.Sprintf(want, at[0], at[1]) {
			t.Errorf("the assumption at place %d: %s", place, got)
		}
	}
}

// The loader names the owner, adds people and takes new tokens, so on an instance that already has a project of
// somebody it must stop before it changes anything.
func TestLoadChangesNothingUnlessTheInstanceIsFresh(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"items": [{"id": "orders"}, {"id": "my-work"}]}`)
	}))
	defer server.Close()
	var out strings.Builder
	err := load(repo, dataFile, server.URL+"/", time.Now(), &out)
	if err == nil || !strings.Contains(err.Error(), "my-work") || !strings.Contains(err.Error(), "fresh instance") {
		t.Errorf("the load of an instance with the project my-work gave the error %v", err)
	}
	if len(asked) != 1 || asked[0] != "GET /api/projects" || out.Len() != 0 {
		t.Errorf("the loader asked %v and said %q, wanted one look at the projects", asked, out.String())
	}
}

// What the app refuses stops the story with the app's own words.
func TestLoadStopsWithWhatTheAppAnswers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/projects" {
			io.WriteString(w, `{"items": [{"id": "orders"}]}`)
			return
		}
		if r.Header.Get("Origin") == "" || r.Header.Get("Accept-Language") == "" {
			t.Errorf("%s %s came without Origin or Accept-Language", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"error": "the owner is already named"}`)
	}))
	defer server.Close()
	err := load(repo, dataFile, server.URL, time.Now(), io.Discard)
	if err == nil || err.Error() != `POST /api/members: HTTP 403 {"error": "the owner is already named"}` {
		t.Errorf("the load stopped with %v", err)
	}
}
