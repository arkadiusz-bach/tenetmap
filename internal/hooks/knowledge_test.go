package hooks

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func TestSessionStartEndsWithTheProjectKnowledge(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	defer store.Close()
	ctx := i18n.With(context.Background(), "en")
	start := func(session string) string {
		t.Helper()
		out, err := SessionStart(ctx, "orders", jsonval.NewDict("session_id", session), "claude", "http://127.0.0.1:1", nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	plain := start("s-1")

	prev := Knowledge
	t.Cleanup(func() { Knowledge = prev })
	Knowledge = func(ctx context.Context, projectID string) string { return "" }
	if got := start("s-2"); got != plain {
		t.Fatalf("expected no change when there is no knowledge, got %q", got)
	}

	Knowledge = func(ctx context.Context, projectID string) string { return "Pinned knowledge of " + projectID + "." }
	got := start("s-3")
	if got != plain+"\n\nPinned knowledge of orders." {
		t.Fatalf("expected the knowledge after the index, got %q", got)
	}

	// Knowledge that leaves the index half the room it needs: the index is shortened, and the whole stays in bounds.
	long := strings.Repeat("k", IndexChars-jsonval.Len(plain)/2-2)
	Knowledge = func(ctx context.Context, projectID string) string { return long }
	got = start("s-4")
	if !strings.HasSuffix(got, "\n\n"+long) {
		t.Fatalf("expected the knowledge whole at the end, got %d characters", jsonval.Len(got))
	}
	if rules := strings.TrimSuffix(got, "\n\n"+long); jsonval.Len(rules) >= jsonval.Len(plain) || jsonval.Len(got) > IndexChars {
		t.Fatalf("expected the index shortened from %d characters to fit %d in all, got %d (index %d)",
			jsonval.Len(plain), IndexChars, jsonval.Len(got), jsonval.Len(rules))
	}
}
