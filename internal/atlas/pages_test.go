package atlas

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

func mustSavePage(t *testing.T, st *Store, in SavePageInput) *Page {
	t.Helper()
	if in.ProjectID == "" {
		in.ProjectID = "orders"
	}
	if in.Author == "" {
		in.Author = "agent-a"
	}
	p, err := st.SavePage(context.Background(), in)
	if err != nil {
		t.Fatalf("SavePage %s: %v", in.Slug, err)
	}
	return p
}

func TestTwoAgentsSavingFromTheSameBaseVersionLoseNothing(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	first := mustSavePage(t, st, SavePageInput{Slug: "payments/retries", Title: "Retries", Body: "Start.", Agent: true})
	if first.Version != 1 || first.Kind != PageWiki || first.CreatedBy != "agent-a" {
		t.Fatalf("unexpected new page: %+v", first)
	}

	a := mustSavePage(t, st, SavePageInput{Slug: "payments/retries", Title: "Retries", Body: "Text of agent A.",
		BaseVersion: 1, Note: "A's change", Author: "agent-a", Agent: true})
	if a.Version != 2 {
		t.Fatalf("expected version 2, got %d", a.Version)
	}
	_, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "payments/retries", Title: "Retries",
		Body: "Text of agent B.", BaseVersion: 1, Author: "agent-b", Agent: true})
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "version 2") || !strings.Contains(err.Error(), "get") {
		t.Fatalf("expected a conflict that names version 2 and tells to read the page again, got %v", err)
	}
	page, err := st.GetPage(ctx, "orders", "payments/retries")
	if err != nil || page.Body != "Text of agent A." || len(page.Revisions) != 2 {
		t.Fatalf("expected agent A's text kept with two revisions, got %+v err=%v", page, err)
	}

	b := mustSavePage(t, st, SavePageInput{Slug: "payments/retries", Title: "Retries", Body: "Text of A and B.",
		BaseVersion: 2, Author: "agent-b", Agent: true})
	if b.Version != 3 || b.UpdatedBy != "agent-b" || b.CreatedBy != "agent-a" {
		t.Fatalf("unexpected page after B's retry: %+v", b)
	}
	old, err := st.GetPageVersion(ctx, "orders", "payments/retries", 2)
	if err != nil || old.Body != "Text of agent A." || old.Author != "agent-a" || old.Note != "A's change" {
		t.Fatalf("expected revision 2 to keep A's text, got %+v err=%v", old, err)
	}

	// Two agents creating the same new page: the second one learns that it exists.
	mustSavePage(t, st, SavePageInput{Slug: "fresh", Title: "Fresh", Body: "One.", Agent: true})
	if _, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "fresh", Title: "Fresh", Body: "Two.",
		Author: "agent-b", Agent: true}); !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("expected a conflict for a second create, got %v", err)
	}
}

func TestProtectedPageRefusesAgentWrites(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "handbook", Kind: PageDoc, Title: "Handbook", Body: "Rules.", Author: "Owner"})
	if _, err := st.SetPageFlags(ctx, "orders", "handbook", ptr(true), nil); err != nil {
		t.Fatal(err)
	}
	refused := func(what string, err error) {
		t.Helper()
		if !apperr.Is(err, apperr.Forbidden) || !strings.Contains(err.Error(), "memory") || !strings.Contains(err.Error(), "ask_owner") {
			t.Fatalf("expected %s by an agent to be forbidden with a hint to memory or ask_owner, got %v", what, err)
		}
	}
	_, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "handbook", Title: "Handbook", Body: "Mine.",
		BaseVersion: 1, Author: "agent-a", Agent: true})
	refused("a save", err)
	_, err = st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "handbook", Body: "More.", Author: "agent-a",
		Agent: true})
	refused("an append", err)
	_, err = st.VerifyPage(ctx, "orders", "handbook", "agent-a", true)
	refused("a verify", err)

	owner, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "handbook", Title: "Handbook",
		Body: "Owner's rules.", BaseVersion: 1, Author: "Owner"})
	if err != nil || owner.Version != 2 || !owner.Protected {
		t.Fatalf("expected the owner to save a protected page, got %+v err=%v", owner, err)
	}
}

func TestPageBodyOfExactly512KiBSavesAndOneByteMoreIsRefused(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	body := strings.Repeat("a", 512*1024)
	if p, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "big", Title: "Big", Body: body,
		Author: "agent-a"}); err != nil || p.Version != 1 {
		t.Fatalf("expected a body of exactly 512 KiB to save, got %+v err=%v", p, err)
	}
	_, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: "bigger", Title: "Bigger", Body: body + "a",
		Author: "agent-a"})
	if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "512 KiB") || !strings.Contains(err.Error(), "524289") {
		t.Fatalf("expected a clear refusal of 524289 bytes, got %v", err)
	}
	if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "big", Body: "x", Author: "agent-a"}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected an append over the limit to be refused, got %v", err)
	}
	// In Polish the size takes its plural form.
	pl := i18n.With(ctx, "pl")
	for extra, want := range map[int]string{4: "ta ma 524292 bajty.", 12: "ta ma 524300 bajtów."} {
		_, err := st.SavePage(pl, SavePageInput{ProjectID: "orders", Slug: "bigger", Title: "Bigger",
			Body: body + strings.Repeat("a", extra), Author: "agent-a"})
		if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected the Polish refusal to say %q, got %v", want, err)
		}
	}
}

func TestPageInputIsValidated(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	for _, tc := range []struct {
		name string
		in   SavePageInput
	}{
		{"spaces in the slug", SavePageInput{Slug: "Bad Slug", Title: "T", Body: "B"}},
		{"an empty segment", SavePageInput{Slug: "a//b", Title: "T", Body: "B"}},
		{"a leading dash", SavePageInput{Slug: "-x", Title: "T", Body: "B"}},
		{"a slug over 120 characters", SavePageInput{Slug: strings.Repeat("a", 121), Title: "T", Body: "B"}},
		{"an unknown kind", SavePageInput{Slug: "ok", Kind: "blog", Title: "T", Body: "B"}},
		{"no title", SavePageInput{Slug: "ok", Body: "B"}},
		{"no body", SavePageInput{Slug: "ok", Title: "T", Body: "  "}},
		{"a long title", SavePageInput{Slug: "ok", Title: strings.Repeat("ł", 201), Body: "B"}},
		{"a long summary", SavePageInput{Slug: "ok", Title: "T", Summary: ptr(strings.Repeat("ś", 401)), Body: "B"}},
	} {
		tc.in.ProjectID, tc.in.Author = "orders", "agent-a"
		if _, err := st.SavePage(ctx, tc.in); !apperr.Is(err, apperr.Invalid) {
			t.Errorf("%s: expected an invalid input, got %v", tc.name, err)
		}
	}
	// A page without a project would be stored where no catalog ever shows it.
	if _, err := st.SavePage(ctx, SavePageInput{ProjectID: " ", Slug: "ok", Title: "T", Body: "B", Author: "agent-a"}); !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "project") {
		t.Errorf("no project: expected an invalid input naming the project, got %v", err)
	}
	long := strings.Repeat("a", 120)
	if _, err := st.SavePage(ctx, SavePageInput{ProjectID: "orders", Slug: long, Title: strings.Repeat("ł", 200),
		Summary: ptr(strings.Repeat("ś", 400)), Body: "B", Author: "agent-a"}); err != nil {
		t.Fatalf("expected the longest allowed slug, title and summary to save, got %v", err)
	}
}

func TestArchivedPageLeavesListsAndSearchAndComesBackWhenSaved(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "old-notes", Title: "Old notes", Body: "kangarooword lives here"})
	if ids := searchIDs(t, st, "orders", "kangarooword", "page"); len(ids) != 1 || ids[0] != "old-notes" {
		t.Fatalf("expected the page in search, got %v", ids)
	}
	if err := st.ArchivePage(ctx, "orders", "old-notes", "Owner"); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListPages(ctx, "orders", "", ""); len(list) != 0 {
		t.Fatalf("an archived page came back in the catalog: %+v", list)
	}
	if ids := searchIDs(t, st, "orders", "kangarooword", "page"); len(ids) != 0 {
		t.Fatalf("an archived page came back from search: %v", ids)
	}
	if log, _ := st.RecentPageChanges(ctx, "orders", 10); len(log) != 0 {
		t.Fatalf("an archived page came back in the change log: %+v", log)
	}
	if p, err := st.GetPage(ctx, "orders", "old-notes"); err != nil || p.ArchivedAt == "" {
		t.Fatalf("expected the archived page readable with its archive time, got %+v err=%v", p, err)
	}

	restored := mustSavePage(t, st, SavePageInput{Slug: "old-notes", Title: "Old notes", Body: "kangarooword again"})
	if restored.Version != 2 || restored.ArchivedAt != "" {
		t.Fatalf("expected a restored page at version 2, got %+v", restored)
	}
	if list, _ := st.ListPages(ctx, "orders", "", ""); len(list) != 1 {
		t.Fatalf("expected the restored page in the catalog, got %+v", list)
	}
	if ids := searchIDs(t, st, "orders", "kangarooword", "page"); len(ids) != 1 {
		t.Fatalf("expected the restored page in search, got %v", ids)
	}
}

func TestPageLinksRevisionsAndOldVersions(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "glossary", Title: "Glossary", Body: "Terms."})
	mustSavePage(t, st, SavePageInput{Slug: "payments/retries", Title: "Retries", Body: "Backoff."})
	mustSavePage(t, st, SavePageInput{Slug: "overview", Title: "Overview", Note: "first draft",
		Body: "See [[Glossary]], [[missing-page|a label]] and [retries](wiki:payments/retries#backoff).\n" +
			"```\n[[in-code]]\n```\nAnd [[overview]] itself."})
	updated := mustSavePage(t, st, SavePageInput{Slug: "overview", Title: "Overview", BaseVersion: 1,
		Body: "Now only [[glossary]] and [[payments/retries|retries]].", Note: "trimmed", Author: "agent-b"})

	page, err := st.GetPage(ctx, "orders", "overview")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(page.LinksTo, []string{"glossary", "payments/retries"}) {
		t.Fatalf("unexpected linksTo: %v", page.LinksTo)
	}
	glossary, _ := st.GetPage(ctx, "orders", "glossary")
	if !reflect.DeepEqual(glossary.LinkedBy, []string{"overview"}) || len(glossary.LinksTo) != 0 {
		t.Fatalf("unexpected links of the glossary: to %v by %v", glossary.LinksTo, glossary.LinkedBy)
	}
	if len(page.Revisions) != 2 || page.Revisions[0].Version != 2 || page.Revisions[0].Note != "trimmed" ||
		page.Revisions[0].Author != "agent-b" || page.Revisions[0].Body != "" || page.Revisions[1].Note != "first draft" {
		t.Fatalf("unexpected revisions (newest first, no bodies): %+v", page.Revisions)
	}
	if updated.Body != "" {
		t.Fatal("a save answers without the body")
	}
	first, err := st.GetPageVersion(ctx, "orders", "overview", 1)
	if err != nil || !strings.HasPrefix(first.Body, "See [[Glossary]]") || first.Title != "Overview" {
		t.Fatalf("unexpected first version: %+v err=%v", first, err)
	}
	if _, err := st.GetPageVersion(ctx, "orders", "overview", 9); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected a missing version not to be found, got %v", err)
	}
	if _, err := st.GetPage(ctx, "notes", "overview"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected the page not to be found in another project, got %v", err)
	}
}

func TestAppendPageAddsToTheEndWithoutABaseVersion(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Work log", Body: "Day 1: started.\n"})
	p, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "log", Body: "Day 2: retries done.",
		Note: "day 2", Author: "agent-b", Agent: true})
	if err != nil || p.Version != 2 || p.UpdatedBy != "agent-b" {
		t.Fatalf("AppendPage: %+v err=%v", p, err)
	}
	page, _ := st.GetPage(ctx, "orders", "log")
	if page.Body != "Day 1: started.\n\nDay 2: retries done." || page.Revisions[0].Note != "day 2" {
		t.Fatalf("unexpected body after append: %q, revisions %+v", page.Body, page.Revisions)
	}
	if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "nothing-here", Body: "x",
		Author: "agent-b"}); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected an append to a missing page not to be found, got %v", err)
	}
}

// A log that agents append to with every task keeps one revision per append: storing the whole page again each time
// would grow the database with the square of the appends. The revisions grow by what was added.
func TestAppendedRevisionsGrowByTheAddedTextOnly(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	first := "# Changelog\n"
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Changelog", Body: first})
	line := strings.Repeat("x", 90) + " done."
	const appends = 300
	for range appends {
		if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "log", Body: line,
			Author: "agent-a"}); err != nil {
			t.Fatal(err)
		}
	}
	var stored int
	if err := st.db.QueryRowContext(ctx, `SELECT SUM(LENGTH(body)) FROM page_revisions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if want := len(first) + appends*len(line); stored != want {
		t.Fatalf("expected the revisions to hold %d bytes (the first body and each added text), got %d", want, stored)
	}
	page, err := st.GetPage(ctx, "orders", "log")
	if err != nil {
		t.Fatal(err)
	}
	last, err := st.GetPageVersion(ctx, "orders", "log", appends+1)
	if err != nil || last.Body != page.Body {
		t.Fatalf("expected the newest version to read back as the page, got %d bytes, want %d (err %v)",
			len(last.Body), len(page.Body), err)
	}
}

// Every version reads back as it was saved, whether it came from a save or an append, also across saves that
// replaced the whole body in between.
func TestEveryVersionOfAnAppendedPageReadsBackAsItWas(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	var bodies []string // bodies[v-1] is the body of version v, as the page had it right after the write
	keep := func() {
		t.Helper()
		page, err := st.GetPage(ctx, "orders", "log")
		if err != nil {
			t.Fatal(err)
		}
		if page.Version != len(bodies)+1 {
			t.Fatalf("expected version %d, got %d", len(bodies)+1, page.Version)
		}
		bodies = append(bodies, page.Body)
	}
	add := func(text string) {
		t.Helper()
		if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "log", Body: text,
			Author: "agent-b"}); err != nil {
			t.Fatal(err)
		}
		keep()
	}
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Work log", Body: "Day 1: started.\n\n\n"})
	keep()
	add("Day 2: retries done.\n")
	add("Day 3: **queue**\n\n- one\n- two")
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Work log", Body: "Rewritten from scratch.",
		BaseVersion: len(bodies)})
	keep()
	add("Day 4: after the rewrite.")
	add("Day 5.\n\n")
	add("Day 6.")
	if bodies[2] != "Day 1: started.\n\nDay 2: retries done.\n\nDay 3: **queue**\n\n- one\n- two" {
		t.Fatalf("unexpected body of version 3: %q", bodies[2])
	}
	for i, want := range bodies {
		got, err := st.GetPageVersion(ctx, "orders", "log", i+1)
		if err != nil {
			t.Fatal(err)
		}
		if got.Body != want || got.Version != i+1 || got.Title != "Work log" {
			t.Fatalf("version %d reads back as %q (title %q), want %q", i+1, got.Body, got.Title, want)
		}
	}
}

// A database of a build whose appends stored the whole body gets the appended column on its next start; its old
// revisions read back as they were, and appends after the upgrade build on them.
func TestRevisionsStoredBeforeTheAppendedColumnReadBackWhole(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "atlas.sqlite3")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Work log", Body: "Day 1."})
	for _, stmt := range []string{
		`ALTER TABLE page_revisions DROP COLUMN appended`,
		`INSERT INTO page_revisions (page_id, version, title, summary, body, author, note, created_at)
		 SELECT id, 2, title, summary, 'Day 1.' || char(10) || char(10) || 'Day 2.', 'agent-a', '', updated_at FROM pages`,
		`UPDATE pages SET version = 2, body = 'Day 1.' || char(10) || char(10) || 'Day 2.'`,
	} {
		if _, err := st.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	if st, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "log", Body: "Day 3.",
		Author: "agent-a"}); err != nil {
		t.Fatal(err)
	}
	for version, want := range map[int]string{1: "Day 1.", 2: "Day 1.\n\nDay 2.", 3: "Day 1.\n\nDay 2.\n\nDay 3."} {
		got, err := st.GetPageVersion(ctx, "orders", "log", version)
		if err != nil || got.Body != want {
			t.Fatalf("version %d reads back as %+v (err %v), want %q", version, got, err, want)
		}
	}
}

// A log that agents append to daily must not make every read carry its whole history.
func TestGetPageListsTheNewestRevisionsAndCountsAll(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "log", Title: "Work log", Body: "Day 1."})
	for day := 2; day <= 25; day++ {
		if _, err := st.AppendPage(ctx, SavePageInput{ProjectID: "orders", Slug: "log", Body: fmt.Sprintf("Day %d.", day),
			Author: "agent-a"}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := st.GetPage(ctx, "orders", "log")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Revisions) != PageRevisionsShown || page.RevisionCount != 25 || page.Revisions[0].Version != 25 ||
		page.Revisions[PageRevisionsShown-1].Version != 6 {
		t.Fatalf("expected the newest %d of 25 revisions, got %d (count %d, first %d)", PageRevisionsShown,
			len(page.Revisions), page.RevisionCount, page.Revisions[0].Version)
	}
	all, err := st.GetPageWithAllRevisions(ctx, "orders", "log")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Revisions) != 25 || all.RevisionCount != 25 || all.Revisions[0].Version != 25 || all.Revisions[24].Version != 1 {
		t.Fatalf("expected all 25 revisions newest first, got %d (count %d)", len(all.Revisions), all.RevisionCount)
	}
}

func TestListPagesIsACatalogOrderedBySlug(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "zeta", Title: "Zeta", Summary: ptr("Last one"), Body: "z",
		Tags: []string{"ops"}, TaskID: ptr("t-retry")})
	mustSavePage(t, st, SavePageInput{Slug: "alpha", Kind: PageDoc, Title: "Alpha", Body: "a", ElementID: ptr("payment")})
	mustSavePage(t, st, SavePageInput{Slug: "beta", Title: "Beta", Body: "b"})

	all, err := st.ListPages(ctx, "orders", "", "")
	if err != nil || len(all) != 3 || all[0].Slug != "alpha" || all[2].Slug != "zeta" {
		t.Fatalf("expected three pages by slug, got %+v err=%v", all, err)
	}
	if z := all[2]; z.Summary != "Last one" || z.TaskID != "t-retry" || z.Version != 1 || z.UpdatedBy != "agent-a" ||
		len(z.Tags) != 1 {
		t.Fatalf("unexpected catalog entry: %+v", z)
	}
	docs, _ := st.ListPages(ctx, "orders", PageDoc, "")
	if len(docs) != 1 || docs[0].ElementID != "payment" {
		t.Fatalf("expected the doc page only, got %+v", docs)
	}
	byQuery, _ := st.ListPages(ctx, "orders", "", "OPS")
	if len(byQuery) != 1 || byQuery[0].Slug != "zeta" {
		t.Fatalf("expected the page tagged ops, got %+v", byQuery)
	}
	if other, _ := st.ListPages(ctx, "notes", "", ""); len(other) != 0 {
		t.Fatalf("expected no pages in another project, got %+v", other)
	}
}

func TestRecentPageChangesAreNewestFirst(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{Slug: "one", Title: "One", Body: "1", Note: "created one"})
	mustSavePage(t, st, SavePageInput{Slug: "two", Title: "Two", Body: "2", Note: "created two", Author: "agent-b"})
	mustSavePage(t, st, SavePageInput{Slug: "one", Title: "One", Body: "1b", BaseVersion: 1, Note: "edited one"})

	log, err := st.RecentPageChanges(ctx, "orders", 2)
	if err != nil || len(log) != 2 {
		t.Fatalf("expected two changes, got %+v err=%v", log, err)
	}
	if log[0].Slug != "one" || log[0].Version != 2 || log[0].Note != "edited one" || log[1].Slug != "two" ||
		log[1].Author != "agent-b" {
		t.Fatalf("unexpected change log: %+v", log)
	}
}

func TestVerifyPageMarksItCheckedAgainstTheCode(t *testing.T) {
	ctx := context.Background()
	repo := createFixtureRepo(t)
	st := openMemoryStore(t)
	mustSavePage(t, st, SavePageInput{ProjectID: "fixture", Slug: "policy", Title: "Policy", Body: "How OrderPolicy works.",
		RelatedPaths: []string{"engine/policy.go"}})
	if _, err := st.VerifyPage(ctx, "fixture", "policy", "agent-a", true); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected verify without a repository to be refused, got %v", err)
	}
	if _, err := st.SetRepo(ctx, "fixture", repo); err != nil {
		t.Fatal(err)
	}
	verified, err := st.VerifyPage(ctx, "fixture", "policy", "agent-a", true)
	if err != nil || verified.SourceSHA != HeadSHA(ctx, repo) || verified.UpdatedBy != "agent-a" {
		t.Fatalf("expected the source SHA at HEAD, got %+v err=%v", verified, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "engine", "policy.go"), []byte("package engine\n\n// changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "change policy"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	page, _ := st.GetPage(ctx, "fixture", "policy")
	if page.Drift == nil || page.Drift.Status != "drifted" || page.Drift.CommitsBehind != 1 {
		t.Fatalf("expected the page drifted by one commit, got %+v", page.Drift)
	}
	if _, err := st.VerifyPage(ctx, "fixture", "policy", "agent-a", true); err != nil {
		t.Fatal(err)
	}
	page, _ = st.GetPage(ctx, "fixture", "policy")
	if page.Drift == nil || page.Drift.Status != "fresh" {
		t.Fatalf("expected the page fresh after a new verify, got %+v", page.Drift)
	}
}
