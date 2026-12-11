package hooks

// Tests of a late start: a session whose start hook could not reach the map gets with its first prompt what a start
// gives, the rules index, the plan and the kept knowledge, within the hook's limit.

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

func TestALateStartGetsThePlanAndTheKnowledge(t *testing.T) {
	ctx, start := planDemo(t)
	block := plan(t, ctx)
	handoff := "Pinned knowledge of this project, kept by its agents and owner:\n" +
		"- Handoff: Handle a payment retry (memory mem_handoff_1)"
	Knowledge = func(ctx context.Context, projectID string) string { return handoff }
	prompt := func(session string) string {
		t.Helper()
		out, err := Prompt(ctx, "orders", jsonval.NewDict("session_id", session), "claude", "http://127.0.0.1:1", int64(0), nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// A session that never started gets the index, then the plan and the knowledge, as a start gives them.
	intro := i18n.T(ctx, late) + "\n\n"
	started := start("s-started")
	late := prompt("s-late")
	if !strings.HasPrefix(late, intro) {
		t.Fatalf("expected the late start's intro first, got:\n%s", jsonval.Slice(late, 0, 400))
	}
	if !strings.HasSuffix(late, "\n\n"+block+"\n\n"+handoff) {
		t.Fatalf("expected the plan and the knowledge after the index of a late start, got:\n%s", late)
	}
	if body := strings.TrimPrefix(late, intro); body != started {
		t.Fatalf("expected a late start to give what a start gives, got:\n%s\nwant\n%s", body, started)
	}
	// Its next prompt repeats none of it.
	if again := prompt("s-late"); again != "" {
		t.Fatalf("expected nothing on the next prompt, got:\n%s", again)
	}

	// Knowledge that leaves the index half the room it needs: the index shrinks, the plan and the knowledge stay
	// whole, and the whole stays within the hook's limit.
	long := strings.Repeat("k", IndexChars-jsonval.Len(started)/2-jsonval.Len(block)-4)
	Knowledge = func(ctx context.Context, projectID string) string { return long }
	got := prompt("s-late-long")
	if !strings.HasSuffix(got, "\n\n"+block+"\n\n"+long) || jsonval.Len(got) > IndexChars {
		t.Fatalf("expected the plan and the knowledge whole within %d characters, got %d:\n%s", IndexChars,
			jsonval.Len(got), jsonval.Slice(got, 0, 1500))
	}
}
