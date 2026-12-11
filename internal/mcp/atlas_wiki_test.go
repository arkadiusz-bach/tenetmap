package mcp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func TestWikiToolSavesReadsSearchesAndLogsPages(t *testing.T) {
	ctx, _ := atlasTestEnv(t)
	saved, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "save", "slug", "payments/retries",
		"title", "Payment retries", "summary", "How payments are retried.", "content", "Retry three times.\n\nSee [[glossary]].",
		"tags", []any{"payments"}, "note", "First draft")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.Value("version") != int64(1) || saved.Value("createdBy") != "agent-a" || saved.Value("kind") != "wiki" {
		t.Fatalf("unexpected saved page: %v", saved)
	}
	if _, ok := saved.Get("body"); ok {
		t.Fatalf("a save answer should leave the body out, got %v", saved)
	}

	// Two agents that read version 1: the first save wins, the second is told to read again.
	if _, err := callAs(ctx, t, "agent-b", "wiki", "project_id", "orders", "action", "save", "slug", "payments/retries",
		"title", "Payment retries", "content", "Retry three times, then park the payment.", "base_version", 1); err != nil {
		t.Fatalf("save from version 1: %v", err)
	}
	_, err = callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "save", "slug", "payments/retries",
		"title", "Payment retries", "content", "Retry five times.", "base_version", 1)
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "base_version 2") {
		t.Fatalf("expected a conflict naming the current version, got %v", err)
	}

	page, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "get", "slug", "payments/retries")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if page.Value("body") != "Retry three times, then park the payment." || page.Value("version") != int64(2) ||
		page.Value("summary") != "How payments are retried." {
		t.Fatalf("expected agent-b's version with the summary kept, got %v", page)
	}
	if revs, _ := page.Value("revisions").([]any); len(revs) != 2 || page.Value("revisionCount") != int64(2) {
		t.Fatalf("expected two revisions and their count, got %v (%v)", page.Value("revisions"), page.Value("revisionCount"))
	}
	old, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "get", "slug", "payments/retries",
		"version", 1)
	if err != nil || !strings.HasPrefix(old.Value("body").(string), "Retry three times.") || old.Value("author") != "agent-a" {
		t.Fatalf("expected version 1 with its body, got %v err=%v", old, err)
	}

	appended, err := callAs(ctx, t, "agent-c", "wiki", "project_id", "orders", "action", "append", "slug", "payments/retries",
		"content", "Parked payments are retried nightly.", "note", "Nightly job")
	if err != nil || appended.Value("version") != int64(3) || appended.Value("updatedBy") != "agent-c" {
		t.Fatalf("expected an append to make version 3, got %v err=%v", appended, err)
	}

	index, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "index")
	if err != nil || index.Value("count") != int64(1) {
		t.Fatalf("expected one page in the index, got %v err=%v", index, err)
	}
	if pages := index.Value("pages").([]any); pages[0].(jsonval.Dict).Value("slug") != "payments/retries" {
		t.Fatalf("unexpected index: %v", index)
	}
	none, _ := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "index", "kind", "doc")
	if none.Value("count") != int64(0) {
		t.Fatalf("expected no doc pages, got %v", none)
	}

	found, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "search", "query", "nightly")
	if err != nil || found.Value("count") != int64(1) {
		t.Fatalf("expected the search to find the appended text, got %v err=%v", found, err)
	}
	hit := found.Value("hits").([]any)[0].(jsonval.Dict)
	if hit.Value("entityType") != "page" || hit.Value("entityId") != "payments/retries" {
		t.Fatalf("expected a page hit, got %v", hit)
	}

	log, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "log", "limit", 2)
	if err != nil || log.Value("count") != int64(2) {
		t.Fatalf("expected the two newest changes, got %v err=%v", log, err)
	}
	if first := log.Value("changes").([]any)[0].(jsonval.Dict); first.Value("version") != int64(3) || first.Value("note") != "Nightly job" {
		t.Fatalf("expected the newest change first, got %v", first)
	}

	if _, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "verify", "slug", "payments/retries"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected verify without a repository to be refused, got %v", err)
	}
	if _, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "get", "slug", "missing"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected a missing page to be not found, got %v", err)
	}
	if _, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "publish"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected an unknown action to be refused, got %v", err)
	}
}

func TestWikiToolRefusesAgentWritesToAProtectedPage(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	if _, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "orders", "action", "save", "slug", "handbook",
		"kind", "doc", "title", "Handbook", "content", "Rules."); err != nil {
		t.Fatal(err)
	}
	protected := true
	if _, err := st.SetPageFlags(ctx, "orders", "handbook", &protected, nil); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]any{
		{"action", "save", "title", "Handbook", "content", "Mine.", "base_version", 1},
		{"action", "append", "content", "More."},
	} {
		pairs := append([]any{"project_id", "orders", "slug", "handbook"}, args...)
		_, err := callAs(ctx, t, "agent-a", "wiki", pairs...)
		if !apperr.Is(err, apperr.Forbidden) || !strings.Contains(err.Error(), "ask_owner") {
			t.Fatalf("expected %v on a protected page to be forbidden, got %v", args[1], err)
		}
	}
	if _, err := callAs(ctx, t, "agent-a", "wiki", "project_id", "ghost", "action", "save", "slug", "x", "title", "X",
		"content", "Y"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected a page for an unknown project to be refused, got %v", err)
	}
}

// A catalog of hundreds of pages would fill an agent's context with summaries: index answers the first 100 unless
// limit says otherwise, and says when there are more.
func TestWikiIndexKeepsToItsLimit(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	for i := range 101 {
		if _, err := st.SavePage(ctx, atlas.SavePageInput{ProjectID: "orders", Slug: fmt.Sprintf("page-%03d", i),
			Title: fmt.Sprintf("Page %d", i), Body: "Body.", Author: "agent-a"}); err != nil {
			t.Fatal(err)
		}
	}
	index := func(pairs ...any) jsonval.Dict {
		t.Helper()
		got, err := callAs(ctx, t, "agent-a", "wiki", append([]any{"project_id", "orders", "action", "index"}, pairs...)...)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []struct {
		got       jsonval.Dict
		count     int64
		truncated bool
		last      string
	}{
		{index(), 100, true, "page-099"},
		{index("limit", 2), 2, true, "page-001"},
		{index("limit", 200), 101, false, "page-100"},
		{index("query", "page-05"), 10, false, "page-059"},
	} {
		pages := store.Dicts(store.List(c.got, "pages"))
		if c.got.Value("count") != c.count || c.got.Value("truncated") != c.truncated || int64(len(pages)) != c.count ||
			pages[len(pages)-1].Value("slug") != c.last {
			t.Fatalf("expected %d pages up to %s (truncated %v), got count %v, truncated %v, %d pages", c.count, c.last,
				c.truncated, c.got.Value("count"), c.got.Value("truncated"), len(pages))
		}
	}
}

func TestWikiToolDescriptionIsShort(t *testing.T) {
	raw, err := ojson.LoadsPy([]byte(atlasToolsJSON))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range raw.([]any) {
		tool := item.(jsonval.Dict)
		if tool.Value("name") == "wiki" {
			if words := len(strings.Fields(tool.Value("description").(string))); words > 60 {
				t.Fatalf("the wiki description has %d words, at most 60", words)
			}
			return
		}
	}
	t.Fatal("no wiki tool")
}
