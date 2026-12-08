package atlas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func noteTitles(k *Knowledge) []string {
	var out []string
	for _, n := range k.Notes {
		out = append(out, n.Title)
	}
	return out
}

func TestKnowledgeOrdersTaskParentElementsThenPinned(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "pinned", Content: "c", Pinned: true})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "element", Content: "c", ElementID: "payment"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "parent", Content: "c", TaskID: "t-parent"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "task", Content: "c", TaskID: "t-1"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "unrelated", Content: "c", TaskID: "t-other"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "notes", Title: "other project", Content: "c", TaskID: "t-1", Pinned: true})

	k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "t-1", ParentTaskID: "t-parent", ElementIDs: []string{"payment"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(noteTitles(k), ","); got != "task,parent,element,pinned" {
		t.Fatalf("expected task, parent, element, then pinned notes, got %s", got)
	}

	// A task without anchors or a parent still gets its own notes and the pinned ones.
	k, err = st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(noteTitles(k), ","); got != "task,pinned" {
		t.Fatalf("expected the task's and the pinned notes, got %s", got)
	}
	// Nothing asked: only what is pinned.
	k, err = st.Knowledge(ctx, "orders", KnowledgeQuery{})
	if err != nil || strings.Join(noteTitles(k), ",") != "pinned" {
		t.Fatalf("expected only the pinned note, got %v err=%v", noteTitles(k), err)
	}
}

// Every result leaves a handoff on its task's first element, so a busy element gathers more of them than a digest
// holds. Those of other tasks come after what is pinned for every agent, and after the element's own decisions.
func TestHandoffsOfOtherTasksComeAfterThePinnedNotes(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "pinned", Content: "c", Pinned: true})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "decision", Title: "decision", Content: "c",
		ElementID: "payment"})
	for i := range KnowledgeNotes {
		mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "handoff",
			Title: fmt.Sprintf("handoff %d", i), Content: "c", TaskID: fmt.Sprintf("ORD-%d", i), ElementID: "payment"})
	}
	own := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Category: "handoff", Title: "own handoff",
		Content: "c", TaskID: "ORD-100", ElementID: "payment"})

	k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "ORD-100", ElementIDs: []string{"payment"}})
	if err != nil {
		t.Fatal(err)
	}
	titles := noteTitles(k)
	if len(titles) != KnowledgeNotes || strings.Join(titles[:3], ",") != "own handoff,decision,pinned" {
		t.Fatalf("expected the task's handoff, the element's decision and the pinned note before other handoffs, got %v",
			titles)
	}
	if titles[3] != fmt.Sprintf("handoff %d", KnowledgeNotes-1) {
		t.Fatalf("expected the newest handoff of another task next, got %v", titles)
	}
	if k.Notes[0].ID != own.ID {
		t.Fatalf("expected the task's own handoff first, got %v", k.Notes[0])
	}
}

func TestKnowledgeLeavesOutResolvedExpiredDeletedAndArchived(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	resolved := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "resolved", Content: "c", TaskID: "t-1"})
	if _, err := st.ResolveMemory(ctx, "orders", resolved.ID, "agent-b"); err != nil {
		t.Fatal(err)
	}
	expired := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Scope: "short_term", Title: "expired", Content: "c",
		TaskID: "t-1"})
	if _, err := st.db.Exec(`UPDATE memories SET ttl_expires_at = '2000-01-01T00:00:00Z' WHERE id = ?`, expired.ID); err != nil {
		t.Fatal(err)
	}
	deleted := mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "deleted", Content: "c", Pinned: true})
	if _, err := st.DeleteMemory(ctx, "orders", deleted.ID); err != nil {
		t.Fatal(err)
	}
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "kept", Content: "c", TaskID: "t-1"})
	mustSavePage(t, st, SavePageInput{Slug: "archived", Title: "Archived", Body: "b", TaskID: ptr("t-1")})
	if err := st.ArchivePage(ctx, "orders", "archived", "Owner"); err != nil {
		t.Fatal(err)
	}
	mustSavePage(t, st, SavePageInput{Slug: "live", Title: "Live", Body: "b", TaskID: ptr("t-1")})

	k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(noteTitles(k), ","); got != "kept" {
		t.Fatalf("expected only the active, unexpired note, got %s", got)
	}
	if len(k.Pages) != 1 || k.Pages[0].Slug != "live" {
		t.Fatalf("expected only the live page, got %+v", k.Pages)
	}
}

func TestKnowledgeCutsLongNotesAndLinksPagesAndArtifacts(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	long := strings.Repeat("ż", 700)
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "long", Content: long, TaskID: "t-1"})
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: "short", Content: "short", ElementID: "payment"})
	mustSavePage(t, st, SavePageInput{Slug: "retries", Kind: PageDoc, Title: "Retries", Summary: ptr("How we retry."),
		Body: "b", ElementID: ptr("payment")})
	mustSavePage(t, st, SavePageInput{Slug: "handbook", Title: "Handbook", Body: "b"})
	if _, err := st.SetPageFlags(ctx, "orders", "handbook", nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	mustSavePage(t, st, SavePageInput{Slug: "elsewhere", Title: "Elsewhere", Body: "b", ElementID: ptr("other")})
	for _, in := range []PublishArtifactInput{
		{ProjectID: "orders", Slug: "flow", Kind: "markdown", Title: "Flow", Summary: "s", TaskID: "t-1"},
		{ProjectID: "orders", Slug: "flow", Kind: "markdown", Title: "Flow v2", Summary: "s", TaskID: "t-1"},
		{ProjectID: "orders", Slug: "unrelated", Kind: "markdown", Title: "Unrelated", Summary: "s", TaskID: "t-9"},
	} {
		in.Content = json.RawMessage(`{"markdown":"# hi"}`)
		if _, err := st.PublishArtifact(ctx, in); err != nil {
			t.Fatal(err)
		}
	}

	k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "t-1", ElementIDs: []string{"payment", ""}})
	if err != nil {
		t.Fatal(err)
	}
	if len(k.Notes) != 2 || utf8.RuneCountInString(k.Notes[0].Content) != KnowledgeNoteChars || !k.Notes[0].Truncated ||
		k.Notes[1].Content != "short" || k.Notes[1].Truncated {
		t.Fatalf("expected the long note cut with truncated and the short one whole, got %+v", k.Notes)
	}
	if len(k.Pages) != 2 || k.Pages[0].Slug != "retries" || k.Pages[0].Summary != "How we retry." || k.Pages[0].Kind != PageDoc ||
		k.Pages[1].Slug != "handbook" {
		t.Fatalf("expected the element's page, then the pinned one, got %+v", k.Pages)
	}
	if len(k.Artifacts) != 1 || k.Artifacts[0].Slug != "flow" || k.Artifacts[0].Version != 2 || k.Artifacts[0].Title != "Flow v2" {
		t.Fatalf("expected the latest version of the task's artifact, got %+v", k.Artifacts)
	}
}

func TestKnowledgeStaysWithinBoundsOnALargeProject(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	for i := range 500 {
		mustSaveMemory(t, st, SaveMemoryInput{ProjectID: "orders", Title: fmt.Sprintf("note %d", i),
			Content: strings.Repeat("x", 2000), TaskID: "t-1", ElementID: "payment", Pinned: i%2 == 0})
	}
	for i := range 200 {
		mustSavePage(t, st, SavePageInput{Slug: fmt.Sprintf("page-%d", i), Title: "Page", Body: strings.Repeat("y", 4000),
			TaskID: ptr("t-1"), ElementID: ptr("payment")})
	}
	for i := range 20 {
		if _, err := st.PublishArtifact(ctx, PublishArtifactInput{ProjectID: "orders", Slug: fmt.Sprintf("art-%d", i),
			Kind: "markdown", Title: "A", Summary: "s", Content: json.RawMessage(`{"markdown":"x"}`), TaskID: "t-1"}); err != nil {
			t.Fatal(err)
		}
	}
	k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{TaskID: "t-1", ParentTaskID: "t-0", ElementIDs: []string{"payment"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(k.Notes) != KnowledgeNotes || len(k.Pages) != KnowledgePages || len(k.Artifacts) != KnowledgeArtifacts {
		t.Fatalf("expected %d notes, %d pages and %d artifacts, got %d, %d, %d", KnowledgeNotes, KnowledgePages,
			KnowledgeArtifacts, len(k.Notes), len(k.Pages), len(k.Artifacts))
	}
	raw, _ := json.Marshal(k)
	if len(raw) > 16000 {
		t.Fatalf("expected the knowledge to stay small, got %d bytes", len(raw))
	}
}
