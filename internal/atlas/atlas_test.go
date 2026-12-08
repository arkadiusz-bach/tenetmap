package atlas

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func createFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")

	write := func(rel, body string) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/fixture\n\ngo 1.24\n")
	write("engine/policy.go", "package engine\n\ntype OrderPolicy struct {\n\tAccountID string\n}\n\nfunc (p *OrderPolicy) Allow() bool { return true }\n")
	write("engine/runner.go", "package engine\n\nimport _ \"example.com/fixture/engine\"\n\nfunc Tick() error { return nil }\n")
	write("web/base.ts", "export interface Policy { check(): boolean }\nexport class BasePolicy implements Policy { check() { return true } }\n")
	write("web/order.ts", "import { BasePolicy } from './base'\nexport class WebOrderPolicy extends BasePolicy { run() { return true } }\n")
	write("py/worker.py", "class PaymentWorker:\n    queue: str\n    def start(self):\n        return True\n")
	write("docs/guide.md", "---\nmodule: engine\nstatus: current\n---\n# Order Guide\nAlways pass OrderPolicy.\n")
	write(".env", "DUMMY_TEST_TOKEN=fixture_must_be_ignored\n")

	run("add", ".")
	run("commit", "-m", "init fixture")
	return dir
}

func TestAtlasIndexerGraphsArtifactsMemoryAndFTS5(t *testing.T) {
	ctx := context.Background()
	repo := createFixtureRepo(t)

	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if _, err := st.SetRepo(ctx, "fixture", repo); err != nil {
		t.Fatalf("SetRepo: %v", err)
	}
	rep, err := st.IndexProject(ctx, "fixture")
	if err != nil {
		t.Fatalf("IndexProject: %v", err)
	}
	if rep.Indexed != 6 {
		t.Fatalf("expected 6 indexed files (excluding .env and go.mod), got %d (skipped=%d)", rep.Indexed, rep.Skipped)
	}
	if rep.SHA == "" {
		t.Fatal("expected non-empty HEAD SHA")
	}

	// Secret must not be indexed
	secretHits, err := st.SearchCode(ctx, "fixture", "fixture_must_be_ignored", false, "", "", 10)
	if err != nil || len(secretHits) != 0 {
		t.Fatalf("expected .env secret to be skipped, got %v err=%v", secretHits, err)
	}

	// Go AST + TS + Py symbols
	syms, err := st.FindSymbols(ctx, "fixture", "OrderPolicy", "", "", false, 20)
	if err != nil || len(syms) < 2 {
		t.Fatalf("expected OrderPolicy symbols in Go & TS, got %v err=%v", syms, err)
	}

	// Dependency graph + Class diagram
	dep, err := st.BuildDependencyGraph(ctx, "fixture", "", 20)
	if err != nil {
		t.Fatalf("BuildDependencyGraph: %v", err)
	}
	foundImport := false
	for _, e := range dep.Edges {
		if e.Source == "web/order.ts" && e.Target == "web/base.ts" {
			foundImport = true
		}
	}
	if !foundImport {
		t.Fatalf("expected web/order.ts -> web/base.ts edge, got %+v", dep.Edges)
	}

	cls, err := st.BuildClassDiagram(ctx, "fixture", "", 20)
	if err != nil {
		t.Fatalf("BuildClassDiagram: %v", err)
	}
	if !strings.Contains(cls.Mermaid, "BasePolicy <|-- WebOrderPolicy") {
		t.Fatalf("expected Mermaid inheritance edge, got:\n%s", cls.Mermaid)
	}

	// Publish versioned ReactFlow artifact
	rawGraph, _ := json.Marshal(dep)
	a1, err := st.PublishArtifact(ctx, PublishArtifactInput{
		ProjectID: "fixture", Slug: "order-flow", Kind: "reactflow",
		Title: "Order Flow v1", Summary: "First version", Content: rawGraph,
		RelatedPaths: []string{"engine/policy.go"},
	})
	if err != nil || a1.Version != 1 {
		t.Fatalf("PublishArtifact v1: %+v err=%v", a1, err)
	}
	a2, err := st.PublishArtifact(ctx, PublishArtifactInput{
		ProjectID: "fixture", Slug: "order-flow", Kind: "reactflow",
		Title: "Order Flow v2", Summary: "Second version", Content: rawGraph,
		RelatedPaths: []string{"engine/policy.go"},
	})
	if err != nil || a2.Version != 2 {
		t.Fatalf("PublishArtifact v2: %+v err=%v", a2, err)
	}

	// Save long-term & short-term memory + FTS5 SearchAll
	if _, err := st.SaveMemory(ctx, SaveMemoryInput{
		ProjectID: "fixture", Scope: "long_term", Category: "invariant",
		Title: "OrderPolicy mandatory", Content: "Every order must pass OrderPolicy.",
		RelatedPaths: []string{"engine/policy.go"},
	}); err != nil {
		t.Fatalf("SaveMemory: %v", err)
	}
	hits, err := st.SearchAll(ctx, "fixture", "OrderPolicy", nil, 20)
	if err != nil || len(hits) == 0 {
		t.Fatalf("SearchAll FTS5 failed: hits=%v err=%v", hits, err)
	}

	// Incremental reindex sees 0 changed files
	rep2, err := st.IndexProject(ctx, "fixture")
	if err != nil || rep2.Indexed != 0 || rep2.Unchanged != 6 {
		t.Fatalf("expected 0 indexed / 6 unchanged on second pass, got %+v err=%v", rep2, err)
	}
}

func TestWikiGraphBacklinksAndSearch(t *testing.T) {
	ctx := context.Background()
	repo := createFixtureRepo(t)

	// Add a second doc linking to docs/guide.md with Mermaid and related_paths
	archPath := filepath.Join(repo, "docs", "arch.md")
	archBody := strings.Join([]string{
		"---",
		"module: core",
		"status: current",
		"owner: platform",
		"verified_at: 2020-01-01",
		"related_paths:",
		"  - engine/policy.go",
		"---",
		"# Architecture Overview",
		"",
		"See [Order Guide](./guide.md#policy) for invariant details.",
		"",
		"```mermaid",
		"flowchart LR",
		"  A[Order] --> B[OrderPolicy]",
		"```",
		"",
		"Unique search term: idempotent-settlement-check.",
	}, "\n")
	if err := os.WriteFile(archPath, []byte(archBody), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "add", "docs/arch.md")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add failed: %v\n%s", err, string(out))
	}
	cmd = exec.Command("git", "commit", "-m", "add architecture doc")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit failed: %v\n%s", err, string(out))
	}

	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if _, err := st.SetRepo(ctx, "fixture", repo); err != nil {
		t.Fatalf("SetRepo: %v", err)
	}
	if _, err := st.IndexProject(ctx, "fixture"); err != nil {
		t.Fatalf("IndexProject: %v", err)
	}

	wg, err := st.BuildWikiGraph(ctx, "fixture", "all")
	if err != nil {
		t.Fatalf("BuildWikiGraph: %v", err)
	}
	if len(wg.Docs) != 2 {
		t.Fatalf("expected 2 wiki docs, got %d", len(wg.Docs))
	}

	byPath := map[string]WikiDocSummary{}
	for _, d := range wg.Docs {
		byPath[d.Path] = d
	}
	arch := byPath["docs/arch.md"]
	guide := byPath["docs/guide.md"]

	if arch.Title != "Architecture Overview" || arch.Module != "core" {
		t.Fatalf("unexpected arch metadata: %+v", arch)
	}
	if !arch.HasMermaid || arch.MermaidCount != 1 {
		t.Fatalf("expected HasMermaid=true MermaidCount=1, got %+v", arch)
	}
	if len(arch.LinksTo) != 1 || arch.LinksTo[0] != "docs/guide.md" {
		t.Fatalf("expected arch.LinksTo=[docs/guide.md], got %+v", arch.LinksTo)
	}
	if len(guide.LinkedBy) != 1 || guide.LinkedBy[0] != "docs/arch.md" {
		t.Fatalf("expected guide.LinkedBy=[docs/arch.md], got %+v", guide.LinkedBy)
	}
	if arch.DriftCommits < 1 {
		t.Fatalf("expected drift commits > 0 for verified_at 2020-01-01, got %d", arch.DriftCommits)
	}

	// Graph should connect doc:docs/arch.md -> doc:docs/guide.md and doc:docs/arch.md -> code:engine/policy.go
	var hasDocEdge, hasCodeEdge bool
	for _, e := range wg.Graph.Edges {
		if e.Source == "doc:docs/arch.md" && e.Target == "doc:docs/guide.md" {
			hasDocEdge = true
		}
		if e.Source == "doc:docs/arch.md" && e.Target == "code:engine/policy.go" {
			hasCodeEdge = true
		}
	}
	if !hasDocEdge || !hasCodeEdge {
		t.Fatalf("missing expected wiki graph edges: docEdge=%v codeEdge=%v edges=%+v", hasDocEdge, hasCodeEdge, wg.Graph.Edges)
	}

	// FTS5 Wiki search matches only markdown docs with highlight snippet
	hits, err := st.SearchWiki(ctx, "fixture", "idempotent settlement", 10)
	if err != nil {
		t.Fatalf("SearchWiki: %v", err)
	}
	if len(hits) != 1 || hits[0].Path != "docs/arch.md" {
		t.Fatalf("expected 1 wiki hit for docs/arch.md, got %+v", hits)
	}
	if !strings.Contains(hits[0].Snippet, "[[HL]]") {
		t.Fatalf("expected [[HL]] highlight marker in snippet, got %q", hits[0].Snippet)
	}
	// Go-only identifier should not appear in SearchWiki
	goOnly, err := st.SearchWiki(ctx, "fixture", "PaymentWorker", 10)
	if err != nil || len(goOnly) != 0 {
		t.Fatalf("expected 0 markdown hits for PaymentWorker, got %+v err=%v", goOnly, err)
	}
}

func TestMultiBranchGitTreeRepoMapReferencesAndCallGraph(t *testing.T) {
	ctx := context.Background()
	repo := createFixtureRepo(t)
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	// Create a second branch `feat/billing` with a new Go file that calls OrderPolicy.Allow, then return to `main`.
	git("checkout", "-b", "feat/billing")
	billingCode := `package engine

func ChargeOrder(p *OrderPolicy) bool {
	if !p.Allow() {
		return false
	}
	return Tick() == nil
}
`
	if err := os.WriteFile(filepath.Join(repo, "engine", "billing.go"), []byte(billingCode), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "engine/billing.go")
	git("commit", "-m", "add billing on feature branch")
	// Switch back to main so `feat/billing` is NOT checked out on disk!
	git("checkout", "main")

	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if _, err := st.SetRepo(ctx, "multi", repo); err != nil {
		t.Fatalf("SetRepo: %v", err)
	}

	// 1. Index main (worktree mode)
	repMain, err := st.IndexBranch(ctx, "multi", "main", "")
	if err != nil {
		t.Fatalf("IndexBranch main: %v", err)
	}
	if repMain.Branch != "main" || repMain.SourceMode != "worktree" {
		t.Fatalf("unexpected main report: %+v", repMain)
	}

	// 2. Index feat/billing WITHOUT checkout (git-tree mode)
	repFeat, err := st.IndexBranch(ctx, "multi", "feat/billing", "")
	if err != nil {
		t.Fatalf("IndexBranch feat/billing: %v", err)
	}
	if repFeat.Branch != "feat/billing" || repFeat.SourceMode != "git-tree" {
		t.Fatalf("expected git-tree mode for feat/billing, got %+v", repFeat)
	}
	if repFeat.ReusedBlobs < 5 {
		t.Fatalf("expected unchanged blobs from main to be reused via blob_sha cache, got ReusedBlobs=%d (%+v)", repFeat.ReusedBlobs, repFeat)
	}
	if CurrentBranch(ctx, repo) != "main" {
		t.Fatalf("working tree branch was unexpectedly changed to %q", CurrentBranch(ctx, repo))
	}

	// Verify branch isolation: billing.go exists on feat/billing, NOT on main
	mainFiles, _ := st.ListFilesOnBranch(ctx, "multi", "main", "engine/", "")
	featFiles, _ := st.ListFilesOnBranch(ctx, "multi", "feat/billing", "engine/", "")
	if len(mainFiles) != 2 || len(featFiles) != 3 {
		t.Fatalf("expected 2 engine files on main and 3 on feat/billing, got main=%d feat=%d", len(mainFiles), len(featFiles))
	}

	// ListBranches shows both branches indexed
	branches, err := st.ListBranches(ctx, "multi")
	if err != nil || len(branches) < 2 {
		t.Fatalf("ListBranches: %+v err=%v", branches, err)
	}

	// 3. FindReferences on feat/billing finds ChargeOrder calling Allow and Tick
	refs, err := st.FindReferences(ctx, "multi", "feat/billing", "Allow", "", 20)
	if err != nil {
		t.Fatalf("FindReferences: %v", err)
	}
	if len(refs.Definitions) == 0 {
		t.Fatalf("expected Allow definition on feat/billing, got %+v", refs)
	}
	foundCaller := false
	for _, r := range refs.References {
		if r.FilePath == "engine/billing.go" && r.EnclosingSymbol == "ChargeOrder" {
			foundCaller = true
		}
	}
	if !foundCaller {
		t.Fatalf("expected ChargeOrder in engine/billing.go referencing Allow, got %+v", refs.References)
	}

	// 4. BuildCallGraph for Allow includes ChargeOrder -> OrderPolicy.Allow edge
	cg, err := st.BuildCallGraph(ctx, "multi", "feat/billing", "Allow", 2, 30)
	if err != nil {
		t.Fatalf("BuildCallGraph: %v", err)
	}
	if len(cg.Nodes) < 2 || len(cg.Edges) < 1 {
		t.Fatalf("expected non-empty call graph for Allow, got nodes=%d edges=%d", len(cg.Nodes), len(cg.Edges))
	}

	// 5. BuildRepoMap (PageRank) returns ranked files and formatted mapText
	rm, err := st.BuildRepoMap(ctx, "multi", "feat/billing", []string{"engine/billing.go"}, "", 1500)
	if err != nil {
		t.Fatalf("BuildRepoMap: %v", err)
	}
	if rm.Branch != "feat/billing" || rm.IncludedFiles == 0 || !strings.Contains(rm.MapText, "engine/billing.go") {
		t.Fatalf("unexpected RepoMap: %+v", rm)
	}

	// 6. SearchCodeOnBranch FTS5 pre-filter finds ChargeOrder on feat/billing, not on main
	featHits, err := st.SearchCodeOnBranch(ctx, "multi", "feat/billing", "ChargeOrder", false, "", "", 10)
	if err != nil || len(featHits) == 0 {
		t.Fatalf("expected ChargeOrder hit on feat/billing, got %+v err=%v", featHits, err)
	}
	mainHits, err := st.SearchCodeOnBranch(ctx, "multi", "main", "ChargeOrder", false, "", "", 10)
	if err != nil || len(mainHits) != 0 {
		t.Fatalf("expected 0 ChargeOrder hits on main, got %+v err=%v", mainHits, err)
	}
}

func TestSecurityAndQualityImprovements(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 1. SetRepo rejects non-git directory
	nonGit := t.TempDir()
	if _, err := st.SetRepo(ctx, "bad", nonGit); err == nil {
		t.Fatal("expected SetRepo to reject a non-git directory")
	}

	// 2. Fixture repo with locale noise, test file, object-method JS, and substring search
	repo := createFixtureRepo(t)
	writeFile := func(rel, body string) {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("locales/pl.json", `{"hello": "czesc"}`)
	writeFile("engine/policy_test.go", "package engine\nimport \"testing\"\nfunc TestAllow(t *testing.T) { _ = (&OrderPolicy{}).Allow() }\n")
	writeFile("web/api.js", "export const atlasApi = {\n  getRepo: (id) => fetch(id),\n  reindex(id) { return fetch(id); }\n};\n")
	writeFile("engine/sub.go", "package engine\nfunc subBranchHelper() string { return \"ok\" }\n")

	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	git("add", ".")
	git("commit", "-m", "add noise, js object api, and substring helper")

	// Path traversal & symlink outside repo must be rejected by safePathWithinRoot
	outside := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(outside, []byte("SECRET"), 0o644)
	_ = os.Symlink(outside, filepath.Join(repo, "leak.go"))
	if _, err := safePathWithinRoot(repo, "../etc/passwd"); err == nil {
		t.Fatal("expected path traversal rejection")
	}
	if _, err := safePathWithinRoot(repo, "leak.go"); err == nil {
		t.Fatal("expected symlink escape rejection")
	}

	if _, err := st.SetRepo(ctx, "q", repo); err != nil {
		t.Fatal(err)
	}
	if _, err := st.IndexProject(ctx, "q"); err != nil {
		t.Fatal(err)
	}

	// 3. BuildRepoMap excludes locales/ and *_test.go
	rm, err := st.BuildRepoMap(ctx, "q", "main", nil, "", 2000)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rm.Files {
		if strings.HasPrefix(f.Path, "locales/") || strings.HasSuffix(f.Path, "_test.go") {
			t.Fatalf("unexpected excluded file %q in RepoMap", f.Path)
		}
	}

	// 4. SearchCode literal matches mid-word substring ("Branch" inside "subBranchHelper") just like regex
	litHits, err := st.SearchCodeOnBranch(ctx, "q", "main", "Branch", false, "", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	rxHits, err := st.SearchCodeOnBranch(ctx, "q", "main", "Branch", true, "", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(litHits) == 0 || len(litHits) != len(rxHits) {
		t.Fatalf("expected literal hits (%d) == regex hits (%d) for mid-word substring", len(litHits), len(rxHits))
	}

	// 5. JS object methods are indexed (atlasApi.getRepo & atlasApi.reindex)
	syms, err := st.FindSymbolsOnBranch(ctx, "q", "main", "reindex", "method", "web/api.js", false, 10)
	if err != nil || len(syms) == 0 || syms[0].ParentName != "atlasApi" {
		t.Fatalf("expected atlasApi.reindex method symbol, got %+v err=%v", syms, err)
	}

	// 6. FindReferences reports otherBranches when symbol only exists on another branch
	git("checkout", "-b", "feat/only")
	writeFile("engine/only.go", "package engine\nfunc ExclusiveFeatFn() {}\n")
	git("add", "engine/only.go")
	git("commit", "-m", "feat only")
	git("checkout", "main")
	if _, err := st.IndexBranch(ctx, "q", "feat/only", ""); err != nil {
		t.Fatal(err)
	}
	missing, err := st.FindReferences(ctx, "q", "main", "ExclusiveFeatFn", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing.OtherBranches) != 1 || missing.OtherBranches[0] != "feat/only" || missing.Note == "" {
		t.Fatalf("expected cross-branch hint for ExclusiveFeatFn on main, got %+v", missing)
	}

	// 7. ListGitBranches discovers an unindexed branch directly from git for-each-ref (%1f fix)
	git("branch", "feat/unindexed")
	gitBranches, err := ListGitBranches(ctx, repo)
	if err != nil {
		t.Fatalf("ListGitBranches: %v", err)
	}
	foundUnindexed := false
	for _, b := range gitBranches {
		if b.Name == "feat/unindexed" && b.HeadSHA != "" {
			foundUnindexed = true
		}
	}
	if !foundUnindexed {
		t.Fatalf("expected ListGitBranches to find unindexed branch feat/unindexed, got %+v", gitBranches)
	}

	// 8. GetCodeSliceOnBranch never leaks excluded worktree files (e.g. .env)
	writeFile(".env", "SUPER_SECRET=12345\n")
	if _, err := st.GetCodeSliceOnBranch(ctx, "q", "main", ".env", 1, 10); err == nil {
		t.Fatal("expected GetCodeSliceOnBranch to reject unindexed secret .env file")
	}

	// 9. FindReferences with Parent.Method ("OrderPolicy.Allow") finds Go callers and scopes by language
	refs, err := st.FindReferences(ctx, "q", "main", "OrderPolicy.Allow", "", 20)
	if err != nil {
		t.Fatalf("FindReferences OrderPolicy.Allow: %v", err)
	}
	if refs.Source != "go-ast" || len(refs.Definitions) == 0 || len(refs.References) == 0 {
		t.Fatalf("expected go-ast defs & refs for OrderPolicy.Allow, got %+v", refs)
	}

	// 10. Code-Aware Governance: code_anchors + CompareBranches + CheckAnchorsImpact
	anc, err := st.UpsertCodeAnchor(ctx, UpsertCodeAnchorInput{
		ProjectID:  "q",
		TargetType: "rule",
		TargetID:   "rule-only",
		Path:       "engine/only.go",
		Symbol:     "ExclusiveFeatFn",
		Note:       "Exclusive billing rule",
		CreatedBy:  "tester",
	})
	if err != nil || anc.ID == "" {
		t.Fatalf("UpsertCodeAnchor: %v", err)
	}
	diff, err := st.CompareBranches(ctx, "q", "main", "feat/only")
	if err != nil {
		t.Fatalf("CompareBranches: %v", err)
	}
	if len(diff.ChangedFiles) == 0 || len(diff.AddedSymbols) == 0 || len(diff.ImpactedAnchors) != 1 {
		t.Fatalf("expected changed files, added symbols, and 1 impacted anchor in diff, got %+v", diff)
	}
	if diff.ImpactedAnchors[0].TargetID != "rule-only" || diff.ImpactedAnchors[0].Match != "direct" {
		t.Fatalf("unexpected impacted anchor: %+v", diff.ImpactedAnchors[0])
	}
	if err := st.DeleteCodeAnchor(ctx, "q", anc.ID); err != nil {
		t.Fatalf("DeleteCodeAnchor: %v", err)
	}
}
