package mcp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// atlasTestEnv turns Atlas on for one test, with a fresh map (the seeded demo projects orders and notes) and a
// fresh Atlas database. It does not call EnableAtlasTools: that changes the tool list the parity test records.
func atlasTestEnv(t *testing.T) (context.Context, *atlas.Store) {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	atlas.SetStateDir(t.TempDir())
	prevEnabled := atlasEnabled
	atlasEnabled = true
	t.Cleanup(func() {
		atlasEnabled = prevEnabled
		atlas.CloseDefault()
		store.Close()
	})
	st, err := atlas.Default()
	if err != nil {
		t.Fatal(err)
	}
	return i18n.With(context.Background(), "en"), st
}

func callAs(ctx context.Context, t *testing.T, actor, name string, pairs ...any) (jsonval.Dict, error) {
	t.Helper()
	out, err := CallTool(ctx, name, jsonval.NewDict(pairs...), actor, "http://127.0.0.1:1", "")
	if err != nil {
		return nil, err
	}
	d, _ := out.(jsonval.Dict)
	return d, nil
}

func TestAnAgentChangesOnlyItsOwnMemoriesButAnyoneResolves(t *testing.T) {
	ctx, _ := atlasTestEnv(t)
	saved, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "save",
		"title", "Retry budget", "content", "Three retries at most.", "category", "invariant", "element_id", "payment")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	id := saved.Value("id").(string)
	if saved.Value("elementId") != "payment" || saved.Value("status") != "active" {
		t.Fatalf("unexpected saved memory: %v", saved)
	}

	if _, err := callAs(ctx, t, "agent-b", "memory", "project_id", "orders", "action", "update", "memory_id", id,
		"content", "Ten retries."); !apperr.Is(err, apperr.Forbidden) {
		t.Fatalf("expected another agent's update to be forbidden, got %v", err)
	}
	if _, err := callAs(ctx, t, "agent-b", "memory", "project_id", "orders", "action", "delete", "memory_id", id); !apperr.Is(err, apperr.Forbidden) {
		t.Fatalf("expected another agent's delete to be forbidden, got %v", err)
	}

	updated, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "update", "memory_id", id,
		"content", "Three retries, then a dead letter.")
	if err != nil {
		t.Fatalf("update by the author: %v", err)
	}
	if updated.Value("content") != "Three retries, then a dead letter." || updated.Value("title") != "Retry budget" ||
		updated.Value("category") != "invariant" || updated.Value("elementId") != "payment" {
		t.Fatalf("expected only the content to change, got %v", updated)
	}

	resolved, err := callAs(ctx, t, "agent-b", "memory", "project_id", "orders", "action", "resolve", "memory_id", id)
	if err != nil || resolved.Value("status") != "resolved" || resolved.Value("updatedBy") != "agent-b" {
		t.Fatalf("expected any agent to resolve, got %v err=%v", resolved, err)
	}

	active, _ := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "query")
	all, _ := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "query", "status", "all")
	if active.Value("count") != int64(0) || all.Value("count") != int64(1) {
		t.Fatalf("expected the resolved memory only with status all, got %v and %v", active, all)
	}

	deleted, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "delete", "memory_id", id)
	if err != nil || deleted.Value("deleted") != true {
		t.Fatalf("expected the author to delete, got %v err=%v", deleted, err)
	}
	if _, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "resolve", "memory_id", id); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected a deleted memory not to be found, got %v", err)
	}
}

// The digest cuts a note's content and the session hook gives only its title and id: query with memory_id reads that
// note whole, whatever its status.
func TestMemoryQueryReadsANoteByItsID(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	long := strings.Repeat("Every retry waits twice as long. ", 40)
	note, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term", Title: "Use UTC",
		Content: long, Pinned: true, CreatedBy: "agent-z"})
	if err != nil {
		t.Fatal(err)
	}
	mustSaveOther := func(title string) {
		if _, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term", Title: title,
			Content: "x", CreatedBy: "agent-z"}); err != nil {
			t.Fatal(err)
		}
	}
	mustSaveOther("Other note")
	read := func() jsonval.Dict {
		t.Helper()
		got, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "query", "memory_id", note.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := read()
	memories := store.Dicts(store.List(got, "memories"))
	if got.Value("count") != int64(1) || got.Value("truncated") != false || len(memories) != 1 ||
		memories[0].Value("id") != note.ID || memories[0].Value("content") != strings.TrimSpace(long) {
		t.Fatalf("expected the one note whole, got %v", got)
	}
	if _, err := st.ResolveMemory(ctx, "orders", note.ID, "agent-b"); err != nil {
		t.Fatal(err)
	}
	if memories := store.Dicts(store.List(read(), "memories")); len(memories) != 1 || memories[0].Value("status") != "resolved" {
		t.Fatalf("expected a resolved note to be read by its id, got %v", memories)
	}
	if _, err := callAs(ctx, t, "agent-a", "memory", "project_id", "orders", "action", "query",
		"memory_id", "mem_missing"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected an unknown id not to be found, got %v", err)
	}
}

// A pinned note reaches every session's start and every task's knowledge, so the schema tells agents to pin only
// what every agent must know.
func TestTheMemorySchemaSaysWhatToPin(t *testing.T) {
	raw, err := ojson.LoadsPy([]byte(atlasToolsJSON))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range raw.([]any) {
		tool := item.(jsonval.Dict)
		if tool.Value("name") != "memory" {
			continue
		}
		pinned := tool.Value("inputSchema").(jsonval.Dict).Value("properties").(jsonval.Dict).Value("pinned").(jsonval.Dict)
		if text, _ := pinned.Value("description").(string); !strings.Contains(text, "every agent must know") {
			t.Fatalf("expected pinned to say it is for what every agent must know, got %q", text)
		}
		return
	}
	t.Fatal("no memory tool")
}

func TestKnowledgeWritesRefuseAProjectTheMapDoesNotHave(t *testing.T) {
	ctx, _ := atlasTestEnv(t)
	if _, err := callAs(ctx, t, "agent-a", "memory", "project_id", "ghost", "action", "save", "title", "T",
		"content", "C"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected memory save for an unknown project to be refused, got %v", err)
	}
	if _, err := callAs(ctx, t, "agent-a", "get_artifact", "project_id", "ghost", "action", "publish", "slug", "report",
		"kind", "markdown", "title", "T", "summary", "S", "content", jsonval.NewDict("markdown", "# Hi")); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected an artifact for an unknown project to be refused, got %v", err)
	}
}
