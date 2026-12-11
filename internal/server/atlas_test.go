package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcp"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const testPort = 8899

// ownerClient serves requests in process the way the owner's browser sends them: a local Host and, for writes, the
// same Origin and a JSON body.
type ownerClient struct {
	t *testing.T
	s *Server
}

func newOwnerClient(t *testing.T) ownerClient {
	t.Helper()
	t.Setenv("MAP_STATE_DIR", t.TempDir())
	t.Setenv("MAP_DB", "")
	s := New("../..", testPort)
	t.Cleanup(func() {
		atlas.CloseDefault()
		store.Close()
	})
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return ownerClient{t, s}
}

func (c ownerClient) do(method, path string, body any) (int, any) {
	c.t.Helper()
	host := "127.0.0.1:8899"
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, "http://"+host+path, strings.NewReader(ojson.Dumps(body, -1)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+host)
	} else {
		req = httptest.NewRequest(method, "http://"+host+path, nil)
	}
	req.Host = host
	rec := httptest.NewRecorder()
	c.s.ServeHTTP(rec, req)
	value, err := ojson.LoadsPy(rec.Body.Bytes())
	if err != nil {
		c.t.Fatalf("%s %s: %v\n%s", method, path, err, rec.Body.String())
	}
	return rec.Code, value
}

func (c ownerClient) ok(method, path string, body any) any {
	c.t.Helper()
	status, value := c.do(method, path, body)
	if status != 200 {
		c.t.Fatalf("%s %s: status %d, %v", method, path, status, value)
	}
	return value
}

// copyProject makes a second project on the map, a copy of orders under id.
func (c ownerClient) copyProject(id string) {
	c.t.Helper()
	document := c.ok("GET", "/api/project/export?project=orders", nil)
	c.ok("POST", "/api/project/import?as="+id+"&name=Copy", document)
}

func TestOwnerUpdatesResolvesAndDeletesMemoriesOfAProject(t *testing.T) {
	c := newOwnerClient(t)
	c.copyProject("copy")
	created := c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "scope", "long_term",
		"category", "pitfall", "title", "Retry storms", "content", "Cap the backoff.", "taskId", "t-retry")).(jsonval.Dict)
	id := created.Value("id").(string)
	if created.Value("status") != "active" {
		t.Fatalf("unexpected memory: %v", created)
	}

	updated := c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "id", id,
		"elementId", "payment", "pinned", true)).(jsonval.Dict)
	if updated.Value("id") != id || updated.Value("elementId") != "payment" || updated.Value("pinned") != true ||
		updated.Value("content") != "Cap the backoff." {
		t.Fatalf("expected an update of the given fields only, got %v", updated)
	}

	// The owner's form names the version it read: a note an agent changed in between is not overwritten.
	status, refused := c.do("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "id", id,
		"title", "Mine", "expectedUpdatedAt", "2000-01-01T00:00:00.000Z"))
	if status != 409 || !strings.Contains(jsonval.Str(refused.(jsonval.Dict).Value("error")), "changed this note in the meantime") {
		t.Fatalf("expected a change from an older version to be refused, got %d %v", status, refused)
	}
	if again := c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "id", id, "title", "Retry storms",
		"expectedUpdatedAt", updated.Value("updatedAt"))).(jsonval.Dict); again.Value("title") != "Retry storms" {
		t.Fatalf("expected a change from the current version to be saved, got %v", again)
	}

	byElement := c.ok("GET", "/api/atlas/memories?project=orders&element=payment&status=active&q=backoff", nil).([]any)
	byTask := c.ok("GET", "/api/atlas/memories?project=orders&task=t-retry", nil).([]any)
	if len(byElement) != 1 || len(byTask) != 1 {
		t.Fatalf("expected the memory by element and by task, got %v and %v", byElement, byTask)
	}

	resolved := c.ok("POST", "/api/atlas/memories/resolve", jsonval.NewDict("projectId", "orders", "id", id)).(jsonval.Dict)
	if resolved.Value("status") != "resolved" {
		t.Fatalf("expected a resolved memory, got %v", resolved)
	}
	if active := c.ok("GET", "/api/atlas/memories?project=orders&status=active", nil).([]any); len(active) != 0 {
		t.Fatalf("expected no active memories, got %v", active)
	}

	if status, _ := c.do("POST", "/api/atlas/memories/delete", jsonval.NewDict("id", id)); status != 400 {
		t.Fatalf("expected a delete without a project to be refused, got %d", status)
	}
	if gone := c.ok("POST", "/api/atlas/memories/delete", jsonval.NewDict("projectId", "copy", "id", id)).(jsonval.Dict); gone.Value("deleted") != false {
		t.Fatalf("expected no deletion through another project, got %v", gone)
	}
	if gone := c.ok("POST", "/api/atlas/memories/delete", jsonval.NewDict("projectId", "orders", "id", id)).(jsonval.Dict); gone.Value("deleted") != true {
		t.Fatalf("expected the deletion, got %v", gone)
	}
	if status, _ := c.do("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "id", id, "title", "x")); status != 404 {
		t.Fatalf("expected an update of a deleted memory to answer 404, got %d", status)
	}
}

func TestDeletingAProjectForgetsWhatAtlasKeptForIt(t *testing.T) {
	c := newOwnerClient(t)
	c.copyProject("other")
	for _, project := range []string{"orders", "other"} {
		c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", project, "scope", "long_term", "category", "pitfall",
			"title", "Kept", "content", "Kept."))
		c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", project, "slug", "guide", "title", "Guide", "body", "Kept."))
	}
	project, err := store.MapData(context.Background(), "orders")
	if err != nil {
		t.Fatal(err)
	}
	c.ok("POST", "/api/project/delete", jsonval.NewDict("project_id", "orders", "expected_revision", project.Value("revision"),
		"confirmed_name", project.Value("name")))

	for _, path := range []string{"/api/atlas/memories?project=orders", "/api/atlas/pages?project=orders"} {
		if left := c.ok("GET", path, nil).([]any); len(left) != 0 {
			t.Fatalf("%s: expected nothing left of the deleted project, got %v", path, left)
		}
	}
	for _, path := range []string{"/api/atlas/memories?project=other", "/api/atlas/pages?project=other"} {
		if kept := c.ok("GET", path, nil).([]any); len(kept) != 1 {
			t.Fatalf("%s: expected the other project to keep its knowledge, got %v", path, kept)
		}
	}
}

// The map deletes the project first; an Atlas database that cannot forget it is logged, not reported as a failed delete.
func TestABrokenAtlasDoesNotFailAProjectDelete(t *testing.T) {
	c := newOwnerClient(t)
	c.copyProject("other")
	atlas.CloseDefault()
	broken := filepath.Join(os.Getenv("MAP_STATE_DIR"), "atlas.sqlite3")
	if err := os.WriteFile(broken, []byte(strings.Repeat("not a database ", 512)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := atlas.Default(); err == nil {
		t.Fatal("expected the garbage file to break the Atlas store")
	}
	project, err := store.MapData(context.Background(), "other")
	if err != nil {
		t.Fatal(err)
	}
	c.ok("POST", "/api/project/delete", jsonval.NewDict("project_id", "other", "expected_revision", project.Value("revision"),
		"confirmed_name", project.Value("name")))
	if _, err := store.MapData(context.Background(), "other"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected the project deleted, got %v", err)
	}
}

// Knowledge written for a project the map does not have would never be shown anywhere.
func TestOwnerAtlasWritesNeedAProjectOfTheMap(t *testing.T) {
	c := newOwnerClient(t)
	memory := c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "scope", "long_term",
		"title", "Kept", "content", "Kept.")).(jsonval.Dict)
	c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide", "title", "Guide", "body", "Kept."))
	id := memory.Value("id")
	for _, tc := range []struct {
		path string
		body jsonval.Dict
	}{
		{"/api/atlas/memories", jsonval.NewDict("projectId", "ghost", "scope", "long_term", "title", "T", "content", "C")},
		{"/api/atlas/memories", jsonval.NewDict("projectId", "ghost", "id", id, "title", "T")},
		{"/api/atlas/memories/resolve", jsonval.NewDict("projectId", "ghost", "id", id)},
		{"/api/atlas/memories/delete", jsonval.NewDict("projectId", "ghost", "id", id)},
		{"/api/atlas/pages", jsonval.NewDict("projectId", "ghost", "slug", "guide", "title", "Guide", "body", "B")},
		{"/api/atlas/pages", jsonval.NewDict("projectId", "ghost", "slug", "guide", "body", "B", "append", true)},
		{"/api/atlas/pages/archive", jsonval.NewDict("projectId", "ghost", "slug", "guide")},
		{"/api/atlas/pages/protect", jsonval.NewDict("projectId", "ghost", "slug", "guide", "pinned", true)},
		{"/api/atlas/pages/verify", jsonval.NewDict("projectId", "ghost", "slug", "guide")},
	} {
		status, value := c.do("POST", tc.path, tc.body)
		if status != 404 || !strings.Contains(ojson.Dumps(value, -1), "Project ghost not found.") {
			t.Errorf("POST %s %v: expected 404 Project ghost not found., got %d %v", tc.path, tc.body.Keys(), status, value)
		}
	}
	if status, _ := c.do("POST", "/api/atlas/pages", jsonval.NewDict("slug", "guide", "title", "Guide", "body", "B")); status != 400 {
		t.Errorf("expected a page without a project to be refused, got %d", status)
	}
	// Nothing of the refused writes reached orders.
	if list := c.ok("GET", "/api/atlas/memories?project=orders&status=active", nil).([]any); len(list) != 1 {
		t.Fatalf("expected the memory of orders untouched, got %v", list)
	}
	if page := c.ok("GET", "/api/atlas/page?project=orders&slug=guide", nil).(jsonval.Dict); page.Value("version") != int64(1) ||
		page.Value("pinned") != false {
		t.Fatalf("expected the page of orders untouched, got %v", page)
	}
}

// The catalog and the change log name their missing parameter in the reader's language.
func TestPageListsWithoutAProjectAnswerInTheReadersLanguage(t *testing.T) {
	c := newOwnerClient(t)
	for _, path := range []string{"/api/atlas/pages", "/api/atlas/pages/log"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8899"+path, nil)
		req.Host = "127.0.0.1:8899"
		req.Header.Set("Accept-Language", "pl")
		rec := httptest.NewRecorder()
		c.s.ServeHTTP(rec, req)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "Podaj projekt.") {
			t.Errorf("%s: expected 400 with the Polish message, got %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestPageReadsTheNewestRevisionsOrAllOfThem(t *testing.T) {
	c := newOwnerClient(t)
	c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "log", "title", "Log", "body", "Day 1."))
	for day := 2; day <= 25; day++ {
		c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "log", "body",
			fmt.Sprintf("Day %d.", day), "append", true))
	}
	page := c.ok("GET", "/api/atlas/page?project=orders&slug=log", nil).(jsonval.Dict)
	if revs := page.Value("revisions").([]any); len(revs) != atlas.PageRevisionsShown ||
		page.Value("revisionCount") != int64(25) || revs[0].(jsonval.Dict).Value("version") != int64(25) {
		t.Fatalf("expected the newest %d revisions and a count of 25, got %d and %v", atlas.PageRevisionsShown,
			len(revs), page.Value("revisionCount"))
	}
	all := c.ok("GET", "/api/atlas/page?project=orders&slug=log&revisions=all", nil).(jsonval.Dict)
	revs := all.Value("revisions").([]any)
	if len(revs) != 25 || all.Value("revisionCount") != int64(25) || revs[0].(jsonval.Dict).Value("version") != int64(25) ||
		revs[24].(jsonval.Dict).Value("version") != int64(1) {
		t.Fatalf("expected all 25 revisions newest first, got %d", len(revs))
	}
}

func TestOwnerWritesProtectsArchivesAndReadsPages(t *testing.T) {
	c := newOwnerClient(t)
	created := c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide", "kind", "doc",
		"title", "Guide", "summary", "How we work.", "body", "Write tests first.", "note", "Start")).(jsonval.Dict)
	if created.Value("version") != int64(1) || created.Value("kind") != "doc" || created.Value("createdBy") == "" {
		t.Fatalf("unexpected page: %v", created)
	}
	if status, _ := c.do("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide",
		"title", "Guide", "body", "Other.")); status != 409 {
		t.Fatalf("expected a save without the base version to conflict, got %d", status)
	}
	if v := c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide", "title", "Guide",
		"body", "Write tests first. See [[setup]].", "baseVersion", 1)).(jsonval.Dict); v.Value("version") != int64(2) ||
		v.Value("summary") != "How we work." {
		t.Fatalf("expected version 2 keeping the summary, got %v", v)
	}
	if v := c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide", "body", "Then refactor.",
		"append", true)).(jsonval.Dict); v.Value("version") != int64(3) {
		t.Fatalf("expected an append to make version 3, got %v", v)
	}
	c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "setup", "title", "Setup", "body", "Run make."))

	if docs := c.ok("GET", "/api/atlas/pages?project=orders&kind=doc", nil).([]any); len(docs) != 1 {
		t.Fatalf("expected one doc page, got %v", docs)
	}
	if found := c.ok("GET", "/api/atlas/pages?project=orders&q=setup", nil).([]any); len(found) != 1 {
		t.Fatalf("expected the query to find one page, got %v", found)
	}
	page := c.ok("GET", "/api/atlas/page?project=orders&slug=guide", nil).(jsonval.Dict)
	if page.Value("body") != "Write tests first. See [[setup]].\n\nThen refactor." || len(page.Value("revisions").([]any)) != 3 ||
		len(page.Value("linksTo").([]any)) != 1 {
		t.Fatalf("unexpected page: %v", page)
	}
	if setup := c.ok("GET", "/api/atlas/page?project=orders&slug=setup", nil).(jsonval.Dict); len(setup.Value("linkedBy").([]any)) != 1 {
		t.Fatalf("expected setup to be linked by guide, got %v", setup)
	}
	if old := c.ok("GET", "/api/atlas/page?project=orders&slug=guide&version=1", nil).(jsonval.Dict); old.Value("body") != "Write tests first." {
		t.Fatalf("expected version 1, got %v", old)
	}
	if status, _ := c.do("GET", "/api/atlas/page?project=orders&slug=missing", nil); status != 404 {
		t.Fatalf("expected a missing page to answer 404, got %d", status)
	}
	if status, _ := c.do("GET", "/api/atlas/pages", nil); status != 400 {
		t.Fatalf("expected the catalog without a project to answer 400, got %d", status)
	}
	if changes := c.ok("GET", "/api/atlas/pages/log?project=orders", nil).([]any); len(changes) != 4 {
		t.Fatalf("expected four changes, got %v", changes)
	}

	flags := c.ok("POST", "/api/atlas/pages/protect", jsonval.NewDict("projectId", "orders", "slug", "guide",
		"protected", true, "pinned", true)).(jsonval.Dict)
	if flags.Value("protected") != true || flags.Value("pinned") != true {
		t.Fatalf("expected a protected, pinned page, got %v", flags)
	}
	if v := c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "guide", "title", "Guide",
		"body", "The owner still writes.", "baseVersion", 3)).(jsonval.Dict); v.Value("version") != int64(4) {
		t.Fatalf("expected the owner to save a protected page, got %v", v)
	}
	if status, _ := c.do("POST", "/api/atlas/pages/verify", jsonval.NewDict("projectId", "orders", "slug", "guide")); status != 400 {
		t.Fatalf("expected verify without a repository to answer 400, got %d", status)
	}
	big := strings.Repeat("a", atlas.MaxPageBody+1)
	if status, value := c.do("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "big", "title", "Big",
		"body", big)); status != 400 || !strings.Contains(ojson.Dumps(value, -1), "512 KiB") {
		t.Fatalf("expected an oversized body to be refused clearly, got %d %v", status, value)
	}

	if archived := c.ok("POST", "/api/atlas/pages/archive", jsonval.NewDict("projectId", "orders", "slug", "guide")).(jsonval.Dict); archived.Value("archived") != true {
		t.Fatalf("expected the archive, got %v", archived)
	}
	if left := c.ok("GET", "/api/atlas/pages?project=orders", nil).([]any); len(left) != 1 {
		t.Fatalf("expected only setup after the archive, got %v", left)
	}
	if status, _ := c.do("POST", "/api/atlas/pages/archive", jsonval.NewDict("projectId", "orders", "slug", "missing")); status != 404 {
		t.Fatalf("expected archiving a missing page to answer 404, got %d", status)
	}
}

// in is the client reporting to t, a subtest.
func (c ownerClient) in(t *testing.T) ownerClient { return ownerClient{t, c.s} }

// knowledge reads GET /api/atlas/knowledge with the query and expects 200.
func (c ownerClient) knowledge(query string) jsonval.Dict {
	c.t.Helper()
	k, ok := c.ok("GET", "/api/atlas/knowledge?"+query, nil).(jsonval.Dict)
	if !ok {
		c.t.Fatalf("%s: expected an object", query)
	}
	return k
}

// fieldOf lists one field of each item under key of a knowledge object.
func fieldOf(k jsonval.Dict, key, name string) []any {
	var out []any
	items, _ := k.Value(key).([]any)
	for _, item := range items {
		out = append(out, item.(jsonval.Dict).Value(name))
	}
	return out
}

// createTask creates a task the way an agent does and answers its id.
func createTask(t *testing.T, pairs ...any) string {
	t.Helper()
	out, err := mcp.CallTool(context.Background(), "create_task", jsonval.NewDict(pairs...), "agent-a", "http://127.0.0.1:1", "")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := out.(jsonval.Dict).Value("id").(string)
	if id == "" {
		t.Fatalf("expected the id of the new task, got %v", out)
	}
	return id
}

// The owner's browser reads what agents are handed under knowledge, for a task or for one element of the map.
func TestOwnerReadsTheKnowledgeAgentsAreHanded(t *testing.T) {
	c := newOwnerClient(t)
	long := strings.Repeat("r", atlas.KnowledgeNoteChars+50)
	c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "scope", "long_term", "category", "pitfall",
		"title", "Retry note", "content", long, "taskId", "t-retry"))
	c.ok("POST", "/api/atlas/memories", jsonval.NewDict("projectId", "orders", "scope", "long_term", "category", "decision",
		"title", "Payment note", "content", "About payment.", "elementId", "payment"))
	c.ok("POST", "/api/atlas/pages", jsonval.NewDict("projectId", "orders", "slug", "retry-guide", "title", "Retry guide",
		"body", "How retries work.", "taskId", "t-retry"))
	c.ok("POST", "/api/atlas/artifacts", jsonval.NewDict("projectId", "orders", "slug", "retry-flow", "kind", "markdown",
		"title", "Retry flow", "summary", "s", "content", jsonval.NewDict("markdown", "# Retry"), "taskId", "t-retry"))

	t.Run("a task with a note, a page and an artifact", func(t *testing.T) {
		k := c.in(t).knowledge("project=orders&task=t-retry")
		if keys := k.Keys(); fmt.Sprint(keys) != "[notes pages artifacts]" {
			t.Fatalf("expected notes, pages and artifacts, got %v", k)
		}
		if titles := fieldOf(k, "notes", "title"); fmt.Sprint(titles) != "[Retry note Payment note]" {
			t.Fatalf("expected the task's note, then its anchor's, got %v", titles)
		}
		first := k.Value("notes").([]any)[0].(jsonval.Dict)
		if content, _ := first.Value("content").(string); len(content) != atlas.KnowledgeNoteChars ||
			first.Value("truncated") != true || first.Value("taskId") != "t-retry" {
			t.Fatalf("expected the long note cut to %d characters, got %v", atlas.KnowledgeNoteChars, first)
		}
		if slugs := fieldOf(k, "pages", "slug"); fmt.Sprint(slugs) != "[retry-guide]" {
			t.Fatalf("expected the task's page, got %v", slugs)
		}
		if slugs := fieldOf(k, "artifacts", "slug"); fmt.Sprint(slugs) != "[retry-flow]" {
			t.Fatalf("expected the task's artifact, got %v", slugs)
		}
	})

	t.Run("a task whose parent has a note", func(t *testing.T) {
		child := createTask(t, "project_id", "orders", "task_id", "kb-child", "label", "Child of the retry",
			"parent", "t-retry", "anchors", []any{"cart"})
		k := c.in(t).knowledge("project=orders&task=" + child)
		if titles := fieldOf(k, "notes", "title"); fmt.Sprint(titles) != "[Retry note]" {
			t.Fatalf("expected the parent's note, got %v", titles)
		}
	})

	t.Run("an element", func(t *testing.T) {
		k := c.in(t).knowledge("project=orders&element=payment")
		if keys, titles := k.Keys(), fieldOf(k, "notes", "title"); fmt.Sprint(keys) != "[notes]" ||
			fmt.Sprint(titles) != "[Payment note]" {
			t.Fatalf("expected only the element's note, got %v", k)
		}
	})

	t.Run("a task without anchors", func(t *testing.T) {
		free := createTask(t, "project_id", "orders", "task_id", "kb-free", "label", "Free task", "anchors", []any{"payment"})
		ctx := context.Background()
		err := store.Transaction(ctx, true, func(tx *store.Tx) error {
			project, err := store.Project(tx, "orders")
			if err != nil {
				return err
			}
			task, err := store.Task(ctx, project, free)
			if err != nil {
				return err
			}
			task.Set("anchors", []any{})
			return store.Save(tx, project)
		})
		if err != nil {
			t.Fatal(err)
		}
		if k := c.in(t).knowledge("project=orders&task=" + free); len(k.Keys()) != 0 {
			t.Fatalf("expected nothing known about a task without anchors, got %v", k)
		}
	})

	t.Run("missing parameters", func(t *testing.T) {
		for _, query := range []string{"", "task=t-retry", "project=orders"} {
			if status, value := c.in(t).do("GET", "/api/atlas/knowledge?"+query, nil); status != 400 {
				t.Errorf("%q: expected 400, got %d %v", query, status, value)
			}
		}
	})

	t.Run("unknown project, task or element", func(t *testing.T) {
		for query, message := range map[string]string{
			"project=ghost&task=t-retry":  "Project ghost not found.",
			"project=orders&task=nope":    "Task nope not found.",
			"project=orders&element=nope": "Element nope not found.",
		} {
			if status, value := c.in(t).do("GET", "/api/atlas/knowledge?"+query, nil); status != 404 ||
				!strings.Contains(ojson.Dumps(value, -1), message) {
				t.Errorf("%q: expected 404 %s, got %d %v", query, message, status, value)
			}
		}
	})
}
