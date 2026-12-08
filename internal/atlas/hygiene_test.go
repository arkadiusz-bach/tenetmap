package atlas

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A source SHA comes from people and agents (verified_sha, sourceSha). One that starts with "--" must never reach
// git as an option: git log --output=<file> would write a file anywhere the server can.
func TestComputeDriftRefusesARefThatIsAnOption(t *testing.T) {
	ctx := context.Background()
	repo := createFixtureRepo(t)
	target := filepath.Join(t.TempDir(), "written-by-git")

	got := ComputeDrift(ctx, repo, "--output="+target, []string{"engine/policy.go"})

	if got.Status != "unknown" {
		t.Fatalf("expected drift status unknown for an option-like ref, got %+v", got)
	}
	matches, _ := filepath.Glob(target + "*")
	if len(matches) != 0 {
		t.Fatalf("git wrote %v: the ref reached git as an option", matches)
	}
}

// fillProject gives a project everything Atlas keeps: an indexed repository, a note, an artifact, a page with links
// and revisions, and a code anchor.
func fillProject(t *testing.T, st *Store, project, repo string) {
	t.Helper()
	ctx := context.Background()
	if _, err := st.SetRepo(ctx, project, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := st.IndexBranch(ctx, project, "main", ""); err != nil {
		t.Fatal(err)
	}
	mustSaveMemory(t, st, SaveMemoryInput{ProjectID: project, Title: "Policy note " + project, Content: "kept", Pinned: true})
	if _, err := st.PublishArtifact(ctx, PublishArtifactInput{ProjectID: project, Slug: "report", Kind: "markdown",
		Title: "Report", Summary: "s", Content: json.RawMessage(`{"markdown":"# policy"}`)}); err != nil {
		t.Fatal(err)
	}
	mustSavePage(t, st, SavePageInput{ProjectID: project, Slug: "policy", Title: "Policy", Body: "See [[glossary]]."})
	mustSavePage(t, st, SavePageInput{ProjectID: project, Slug: "glossary", Title: "Glossary", Body: "Terms."})
	if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: project, Slug: "policy", Body: "More.", Author: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertCodeAnchor(ctx, UpsertCodeAnchorInput{ProjectID: project, TargetType: "rule", TargetID: "r-1",
		Path: "engine/policy.go", CreatedBy: "owner"}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteProjectRemovesEverythingOfThatProjectOnly(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	fillProject(t, st, "orders", createFixtureRepo(t))
	other := createFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(other, "notes.go"), []byte("package notes\n\nfunc Only() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "notes only"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = other
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	fillProject(t, st, "notes", other)
	// A blob only orders has, so the cleanup has something to collect.
	if _, err := st.db.Exec(`INSERT INTO blobs (blob_sha, content) VALUES ('orders-only', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE files SET blob_sha = 'orders-only' WHERE project_id = 'orders' AND path = 'go.mod'`); err != nil {
		t.Fatal(err)
	}

	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := st.db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	perProject := []string{"repos", "branch_index", "artifacts", "memories", "files", "code_edges", "search_fts",
		"code_anchors", "pages", "page_links"}
	for _, table := range perProject {
		if count(`SELECT COUNT(*) FROM `+table+` WHERE project_id = 'orders'`) == 0 {
			t.Fatalf("the fixture left %s empty for orders", table)
		}
	}
	notesBefore := map[string]int{}
	for _, table := range perProject {
		notesBefore[table] = count(`SELECT COUNT(*) FROM ` + table + ` WHERE project_id = 'notes'`)
	}

	if err := st.DeleteProject(ctx, "orders"); err != nil {
		t.Fatal(err)
	}
	for _, table := range perProject {
		if n := count(`SELECT COUNT(*) FROM ` + table + ` WHERE project_id = 'orders'`); n != 0 {
			t.Fatalf("%s still has %d rows of orders", table, n)
		}
		if n := count(`SELECT COUNT(*) FROM ` + table + ` WHERE project_id = 'notes'`); n != notesBefore[table] {
			t.Fatalf("%s lost rows of notes: %d, was %d", table, n, notesBefore[table])
		}
	}
	if n := count(`SELECT COUNT(*) FROM page_revisions WHERE page_id NOT IN (SELECT id FROM pages)`); n != 0 {
		t.Fatalf("%d revisions of deleted pages are left", n)
	}
	if n := count(`SELECT COUNT(*) FROM blobs WHERE blob_sha NOT IN (SELECT blob_sha FROM files)`); n != 0 {
		t.Fatalf("%d blobs no file uses are left", n)
	}
	if n := count(`SELECT COUNT(*) FROM files f WHERE f.project_id = 'notes' AND f.blob_sha <> ''
		AND NOT EXISTS (SELECT 1 FROM blobs b WHERE b.blob_sha = f.blob_sha)`); n != 0 {
		t.Fatalf("%d files of notes lost their content", n)
	}
	for _, kind := range []string{"memory", "page", "artifact"} {
		if hits := searchIDs(t, st, "notes", "policy", kind); len(hits) == 0 {
			t.Fatalf("expected the %s of notes to stay searchable", kind)
		}
	}
	if k, err := st.Knowledge(ctx, "orders", KnowledgeQuery{}); err != nil || !k.Empty() {
		t.Fatalf("expected no knowledge of a deleted project, got %+v err=%v", k, err)
	}
}
