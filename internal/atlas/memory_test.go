package atlas

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
)

func openMemoryStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func mustSaveMemory(t *testing.T, st *Store, in SaveMemoryInput) *Memory {
	t.Helper()
	if in.Scope == "" {
		in.Scope = "long_term"
	}
	m, err := st.SaveMemory(context.Background(), in)
	if err != nil {
		t.Fatalf("SaveMemory: %v", err)
	}
	return m
}

func ptr[T any](v T) *T { return &v }

func searchIDs(t *testing.T, st *Store, project, query, entityType string) []string {
	t.Helper()
	hits, err := st.SearchAll(context.Background(), project, query, []string{entityType}, 50)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, h := range hits {
		ids = append(ids, h.EntityID)
	}
	return ids
}

func TestMemoryNewFieldsAreSavedAndListed(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "pitfall", Title: "Retry storms",
		Content: "Backoff must be capped.", TaskID: "t-retry", ElementID: "payment", Pinned: true, CreatedBy: "agent-a"})
	if m.Status != "active" || !m.Pinned || m.ElementID != "payment" || m.UpdatedBy != "agent-a" {
		t.Fatalf("unexpected saved memory: %+v", m)
	}
	list, err := st.ListMemories(ctx, "orders", MemoryQuery{ElementID: "payment"})
	if err != nil || len(list) != 1 || list[0].ID != m.ID || !list[0].Pinned || list[0].Status != "active" {
		t.Fatalf("expected the memory by element, got %+v err=%v", list, err)
	}
	if _, err := st.SaveMemory(ctx, SaveMemoryInput{ProjectID: "orders", Scope: "long_term", Title: "x", Content: "y",
		Status: "done"}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected an unknown status to be refused, got %v", err)
	}
}

func TestUpdateMemoryChangesOnlyGivenFieldsAndRefreshesSearch(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "decision", Title: "Ledger choice",
		Content: "We chose quokkaledger.", Tags: []string{"ledger"}, TaskID: "t-1", CreatedBy: "agent-a"})

	updated, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Content: ptr("We chose wombatledger."),
		ElementID: ptr("payment"), Pinned: ptr(true)}, "agent-b")
	if err != nil {
		t.Fatalf("UpdateMemory: %v", err)
	}
	if updated.Content != "We chose wombatledger." || updated.Title != "Ledger choice" || updated.Category != "decision" ||
		updated.TaskID != "t-1" || updated.ElementID != "payment" || !updated.Pinned || updated.UpdatedBy != "agent-b" ||
		updated.CreatedBy != "agent-a" || len(updated.Tags) != 1 {
		t.Fatalf("unexpected updated memory: %+v", updated)
	}
	if ids := searchIDs(t, st, "orders", "wombatledger", "memory"); len(ids) != 1 || ids[0] != m.ID {
		t.Fatalf("expected the new text in search, got %v", ids)
	}
	if ids := searchIDs(t, st, "orders", "quokkaledger", "memory"); len(ids) != 0 {
		t.Fatalf("expected the old text gone from search, got %v", ids)
	}

	cleared, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{TaskID: ptr(""), Tags: ptr([]string{})}, "owner")
	if err != nil || cleared.TaskID != "" || len(cleared.Tags) != 0 {
		t.Fatalf("expected task and tags cleared, got %+v err=%v", cleared, err)
	}
	if _, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Title: ptr("  ")}, "owner"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected an empty title to be refused, got %v", err)
	}
	if _, err := st.UpdateMemory(ctx, "notes", m.ID, MemoryPatch{Title: ptr("Other project")}, "owner"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected a memory of another project not to be found, got %v", err)
	}
}

// A writer that names the version it read never overwrites a change made since, as with tasks; one that names none
// changes the note as before.
func TestUpdateMemoryFromAnOlderVersionIsRefused(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Ledger choice", Content: "Quokka.",
		CreatedBy: "agent-a"})
	_, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Content: ptr("Mine."),
		ExpectedUpdatedAt: ptr("2000-01-01T00:00:00.000Z")}, "owner")
	if !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("expected a change from an older version to be refused, got %v", err)
	}
	if got, _ := st.GetMemory(ctx, "orders", m.ID); got.Content != "Quokka." {
		t.Fatalf("expected the refused change to leave the note, got %+v", got)
	}
	updated, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Content: ptr("Wombat."),
		ExpectedUpdatedAt: ptr(m.UpdatedAt)}, "owner")
	if err != nil || updated.Content != "Wombat." {
		t.Fatalf("expected a change from the current version, got %+v err=%v", updated, err)
	}
	if _, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Content: ptr("Any.")}, "agent-a"); err != nil {
		t.Fatalf("expected a change without a version to be saved, got %v", err)
	}
}

func TestUpdateMemoryToShortTermSetsAnExpiry(t *testing.T) {
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Session", Content: "Working on retries."})
	updated, err := st.UpdateMemory(context.Background(), "orders", m.ID,
		MemoryPatch{Scope: ptr("short_term"), TTLMinutes: ptr(30)}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	expires, err := time.Parse(time.RFC3339, updated.TTLExpiresAt)
	if err != nil || time.Until(expires) < 25*time.Minute || time.Until(expires) > 31*time.Minute {
		t.Fatalf("expected an expiry in about 30 minutes, got %q err=%v", updated.TTLExpiresAt, err)
	}
	back, err := st.UpdateMemory(context.Background(), "orders", m.ID, MemoryPatch{Scope: ptr("long_term")}, "owner")
	if err != nil || back.TTLExpiresAt != "" {
		t.Fatalf("expected a long-term memory without expiry, got %+v err=%v", back, err)
	}
}

func TestResolveMemoryKeepsItOutOfActiveLists(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Flaky test", Content: "Retry once.",
		CreatedBy: "agent-a"})
	resolved, err := st.ResolveMemory(ctx, "orders", m.ID, "agent-b")
	if err != nil || resolved.Status != "resolved" || resolved.UpdatedBy != "agent-b" {
		t.Fatalf("ResolveMemory: %+v err=%v", resolved, err)
	}
	active, _ := st.ListMemories(ctx, "orders", MemoryQuery{Status: "active"})
	done, _ := st.ListMemories(ctx, "orders", MemoryQuery{Status: "resolved"})
	all, _ := st.ListMemories(ctx, "orders", MemoryQuery{})
	if len(active) != 0 || len(done) != 1 || len(all) != 1 {
		t.Fatalf("expected 0 active, 1 resolved, 1 in all; got %d %d %d", len(active), len(done), len(all))
	}
	if _, err := st.ResolveMemory(ctx, "notes", m.ID, "owner"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected not found in another project, got %v", err)
	}
}

// Search is how agents find what is true now, so a resolved note leaves it; lists still show it.
func TestResolvedMemoryLeavesSearchButStaysInLists(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Numbat note", Content: "numbatword holds"})
	if _, err := st.ResolveMemory(ctx, "orders", m.ID, "agent-b"); err != nil {
		t.Fatal(err)
	}
	if ids := searchIDs(t, st, "orders", "numbatword", "memory"); len(ids) != 0 {
		t.Fatalf("a resolved memory came back from search: %v", ids)
	}
	if hits, _ := st.SearchAll(ctx, "", "numbatword", nil, 50); len(hits) != 0 {
		t.Fatalf("a resolved memory came back from the search of every project: %+v", hits)
	}
	if list, _ := st.ListMemories(ctx, "orders", MemoryQuery{Status: "resolved"}); len(list) != 1 {
		t.Fatalf("expected the resolved memory in the resolved list, got %+v", list)
	}
	if list, _ := st.ListMemories(ctx, "orders", MemoryQuery{Query: "NUMBATWORD"}); len(list) != 1 {
		t.Fatalf("expected a text query over every status to find the resolved memory, got %+v", list)
	}

	if _, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Status: ptr(MemoryActive)}, "agent-a"); err != nil {
		t.Fatal(err)
	}
	if ids := searchIDs(t, st, "orders", "numbatword", "memory"); len(ids) != 1 {
		t.Fatalf("expected a memory made active again back in search, got %v", ids)
	}
	if _, err := st.UpdateMemory(ctx, "orders", m.ID, MemoryPatch{Status: ptr(MemoryResolved)}, "agent-a"); err != nil {
		t.Fatal(err)
	}
	if ids := searchIDs(t, st, "orders", "numbatword", "memory"); len(ids) != 0 {
		t.Fatalf("expected an update to resolved to leave search, got %v", ids)
	}

	saved := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Bilby note", Content: "bilbyword",
		Status: MemoryResolved})
	if ids := searchIDs(t, st, "orders", "bilbyword", "memory"); len(ids) != 0 {
		t.Fatalf("a memory saved as resolved came into search: %v (%s)", ids, saved.ID)
	}
}

func TestDeleteMemoryIsScopedToTheProjectAndLeavesSearch(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Platypus note", Content: "platypusword"})
	if ok, err := st.DeleteMemory(ctx, "notes", m.ID); err != nil || ok {
		t.Fatalf("expected no deletion through another project, got ok=%v err=%v", ok, err)
	}
	if ids := searchIDs(t, st, "orders", "platypusword", "memory"); len(ids) != 1 {
		t.Fatalf("expected the memory still searchable, got %v", ids)
	}
	if ok, err := st.DeleteMemory(ctx, "orders", m.ID); err != nil || !ok {
		t.Fatalf("expected deletion, got ok=%v err=%v", ok, err)
	}
	if ids := searchIDs(t, st, "orders", "platypusword", "memory"); len(ids) != 0 {
		t.Fatalf("a deleted memory came back from search: %v", ids)
	}
}

func TestExpiredMemoryNeverComesBackUnlessAsked(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	m := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Scope: "short_term", TTLMinutes: 60,
		Title: "Session context", Content: "echidnaword in progress"})
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	if _, err := st.db.Exec(`UPDATE memories SET ttl_expires_at = ? WHERE id = ?`, past, m.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListMemories(ctx, "orders", MemoryQuery{}); len(list) != 0 {
		t.Fatalf("an expired memory came back in a list: %+v", list)
	}
	if ids := searchIDs(t, st, "orders", "echidnaword", "memory"); len(ids) != 0 {
		t.Fatalf("an expired memory came back from search: %v", ids)
	}
	var rows int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM search_fts WHERE entity_type = 'memory' AND entity_id = ?`, m.ID).
		Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("expected the search row of the expired memory dropped, got %d err=%v", rows, err)
	}
	if list, _ := st.ListMemories(ctx, "orders", MemoryQuery{IncludeExpired: true}); len(list) != 1 {
		t.Fatalf("expected the expired memory with IncludeExpired, got %+v", list)
	}
	// The memory is marked as out of search, so later searches do not look for its row again.
	pending, err := st.expiredInSearchLocked(ctx, "")
	if err != nil || len(pending) != 0 {
		t.Fatalf("expected no expired memory left in search, got %v err=%v", pending, err)
	}
}

// Searches and lists look in the small memories table for expired notes that still have a search row, and touch
// the search table only when there is one.
func TestExpirySweepFindsOnlyMemoriesStillInSearch(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	live := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Scope: "short_term", Title: "Live", Content: "x"})
	gone := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "notes", Scope: "short_term", Title: "Gone", Content: "x"})
	if pending, err := st.expiredInSearchLocked(ctx, ""); err != nil || len(pending) != 0 {
		t.Fatalf("expected nothing to sweep before any expiry, got %v err=%v", pending, err)
	}
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	if _, err := st.db.Exec(`UPDATE memories SET ttl_expires_at = ? WHERE id = ?`, past, gone.ID); err != nil {
		t.Fatal(err)
	}
	if pending, _ := st.expiredInSearchLocked(ctx, "orders"); len(pending) != 0 {
		t.Fatalf("expected the sweep of orders to leave notes alone, got %v", pending)
	}
	if pending, _ := st.expiredInSearchLocked(ctx, ""); len(pending) != 1 || pending[0] != gone.ID {
		t.Fatalf("expected only the expired memory to sweep, got %v", pending)
	}
	if _, err := st.SearchAll(ctx, "", "anything", nil, 10); err != nil {
		t.Fatal(err)
	}
	if pending, _ := st.expiredInSearchLocked(ctx, ""); len(pending) != 0 {
		t.Fatalf("expected the sweep to be done once, got %v", pending)
	}
	if ids := searchIDs(t, st, "orders", "live", "memory"); len(ids) != 1 || ids[0] != live.ID {
		t.Fatalf("expected the live memory to stay searchable, got %v", ids)
	}
}

// A build without the in_search column resolved notes and kept their search rows; the migration then counted them as
// in search. The next sweep takes them out, once.
func TestNotesResolvedBeforeTheInSearchColumnLeaveSearch(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	old := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Quokka note", Content: "quokkaword"})
	live := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "Wombat note", Content: "quokkaword too"})
	if _, err := st.db.Exec(`UPDATE memories SET status = ?, in_search = 1 WHERE id = ?`, MemoryResolved, old.ID); err != nil {
		t.Fatal(err)
	}
	if pending, err := st.expiredInSearchLocked(ctx, "orders"); err != nil || len(pending) != 1 || pending[0] != old.ID {
		t.Fatalf("expected the sweep to find the resolved note still in search, got %v err=%v", pending, err)
	}
	if ids := searchIDs(t, st, "orders", "quokkaword", "memory"); len(ids) != 1 || ids[0] != live.ID {
		t.Fatalf("expected only the active note in search, got %v", ids)
	}
	if pending, _ := st.expiredInSearchLocked(ctx, ""); len(pending) != 0 {
		t.Fatalf("expected the sweep to be done once, got %v", pending)
	}
	if list, _ := st.ListMemories(ctx, "orders", MemoryQuery{Status: MemoryResolved}); len(list) != 1 || list[0].ID != old.ID {
		t.Fatalf("expected the resolved note to stay in the resolved list, got %+v", list)
	}
}

func TestListMemoriesFiltersByTaskQueryAndLimit(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "handoff", Title: "Handoff: retries",
		Content: "Zażółć gęślą jaźń", TaskID: "t-retry"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "pitfall", Title: "Other",
		Content: "nothing", TaskID: "t-other"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "notes", Title: "Elsewhere", Content: "ZAŻÓŁĆ", TaskID: "t-retry"})

	byTask, _ := st.ListMemories(ctx, "orders", MemoryQuery{TaskID: "t-retry"})
	if len(byTask) != 1 || byTask[0].Category != "handoff" {
		t.Fatalf("expected one memory of t-retry in orders, got %+v", byTask)
	}
	byQuery, _ := st.ListMemories(ctx, "orders", MemoryQuery{Query: "ZAŻÓŁĆ"})
	if len(byQuery) != 1 || byQuery[0].TaskID != "t-retry" {
		t.Fatalf("expected a case-insensitive match with diacritics, got %+v", byQuery)
	}
	limited, _ := st.ListMemories(ctx, "orders", MemoryQuery{Limit: 1})
	if len(limited) != 1 {
		t.Fatalf("expected the limit to apply, got %d", len(limited))
	}
	byCategory, _ := st.ListMemories(ctx, "orders", MemoryQuery{Category: "pitfall"})
	if len(byCategory) != 1 || byCategory[0].Title != "Other" {
		t.Fatalf("expected the pitfall, got %+v", byCategory)
	}
}

func TestSaveMemoryWithAChosenIDUpdatesInsteadOfDuplicating(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	first := mustSaveMemory(t, st, SaveMemoryInput{ID: "mem_handoff_x", ProjectID: "orders", Category: "handoff",
		Title: "Handoff: A", Content: "first", CreatedBy: "agent-a"})
	second := mustSaveMemory(t, st, SaveMemoryInput{ID: "mem_handoff_x", ProjectID: "orders", Category: "handoff",
		Title: "Handoff: A", Content: "second", CreatedBy: "agent-a"})
	if first.ID != "mem_handoff_x" || second.ID != first.ID || second.Content != "second" || second.CreatedAt != first.CreatedAt {
		t.Fatalf("unexpected memories: %+v %+v", first, second)
	}
	list, _ := st.ListMemories(ctx, "orders", MemoryQuery{})
	if len(list) != 1 {
		t.Fatalf("expected one memory, got %d", len(list))
	}
}

// A database written before memories had element, status, pin and editor keeps its rows: they read as active and
// not pinned.
func TestOldMemoriesTableGainsTheNewColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.sqlite3")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE memories (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, scope TEXT NOT NULL, category TEXT NOT NULL,
			title TEXT NOT NULL, content TEXT NOT NULL, citations_json TEXT NOT NULL DEFAULT '[]',
			related_paths_json TEXT NOT NULL DEFAULT '[]', tags_json TEXT NOT NULL DEFAULT '[]',
			task_id TEXT NOT NULL DEFAULT '', source_sha TEXT NOT NULL DEFAULT '', ttl_expires_at TEXT NOT NULL DEFAULT '',
			confidence TEXT NOT NULL DEFAULT 'verified', created_by TEXT NOT NULL DEFAULT 'agent',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO memories (id, project_id, scope, category, title, content, created_by, created_at, updated_at)
			VALUES ('mem_old', 'orders', 'long_term', 'invariant', 'Old', 'Old note', 'owner', '2025-01-01T00:00:00Z',
			'2025-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open old database: %v", err)
	}
	defer st.Close()
	list, err := st.ListMemories(context.Background(), "orders", MemoryQuery{})
	if err != nil || len(list) != 1 {
		t.Fatalf("expected the old memory, got %+v err=%v", list, err)
	}
	if m := list[0]; m.Status != "active" || m.Pinned || m.ElementID != "" || m.UpdatedBy != "owner" {
		t.Fatalf("unexpected old memory: %+v", m)
	}
	if !strings.HasPrefix(list[0].CreatedAt, "2025-") {
		t.Fatalf("expected the old creation time, got %q", list[0].CreatedAt)
	}
}
