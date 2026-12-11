package mcp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func TestAtlasToolsLeanSchemaDispatchAndScopeIsolation(t *testing.T) {
	// 1. Validate Lean atlasToolsJSON declares exactly the 7 expected tools
	//    and excludes admin/IDE/UI-only tools (index_repo, get_diagnostics, lsp_hover, graphs).
	v, err := ojson.LoadsPy([]byte(atlasToolsJSON))
	if err != nil {
		t.Fatalf("atlasToolsJSON invalid: %v", err)
	}
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array, got %T", v)
	}
	names := map[string]bool{}
	for _, item := range list {
		d := item.(jsonval.Dict)
		names[d.Value("name").(string)] = true
	}
	want := []string{"list_branches", "get_repo_map", "find_references", "query_code", "get_artifact", "memory", "wiki"}
	if len(names) != len(want) {
		t.Fatalf("expected %d Lean Atlas tools, got %d (%v)", len(want), len(names), names)
	}
	for _, n := range want {
		if !names[n] {
			t.Fatalf("missing expected Lean Atlas MCP tool %q", n)
		}
	}
	for _, removed := range []string{"index_repo", "get_diagnostics", "lsp_hover", "get_call_graph", "get_dependency_graph", "get_class_diagram"} {
		if names[removed] {
			t.Fatalf("tool %q should not be exposed in Lean Atlas MCP", removed)
		}
	}

	// 2. End-to-end dispatch + Code-Aware Governance (diff/anchors) + strict two-project token isolation.
	makeRepo := func(secretToken string, withFeatureBranch bool) string {
		repo := t.TempDir()
		runGit := func(args ...string) {
			cmd := exec.Command("git", args...)
			cmd.Dir = repo
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, string(out))
			}
		}
		runGit("init", "-b", "main")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\n\nfunc Hello() string { return \""+secretToken+"\" }\n\nfunc Run() string { return Hello() }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".")
		runGit("commit", "-m", "init")
		if withFeatureBranch {
			runGit("checkout", "-b", "feat/gov")
			if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\n\nfunc Hello() string { return \""+secretToken+"\" }\n\nfunc Audit() bool { return true }\n\nfunc Run() string { return Hello() }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			runGit("add", ".")
			runGit("commit", "-m", "add Audit")
			runGit("checkout", "main")
		}
		return repo
	}

	repoA := makeRepo("ALPHA_ONLY_MARKER", true)
	repoB := makeRepo("BETA_ONLY_MARKER", false)

	// Writes of knowledge need a project on the map: the seeded demo has orders and notes.
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	stateDir := t.TempDir()
	atlas.SetStateDir(stateDir)
	prevEnabled := atlasEnabled
	atlasEnabled = true
	t.Cleanup(func() {
		atlasEnabled = prevEnabled
		atlas.CloseDefault()
		store.Close()
	})

	ctx := context.Background()
	st, err := atlas.Default()
	if err != nil {
		t.Fatalf("atlas.Default: %v", err)
	}
	if _, err := st.SetRepo(ctx, "orders", repoA); err != nil {
		t.Fatal(err)
	}
	if _, err := st.IndexProject(ctx, "orders"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRepo(ctx, "notes", repoB); err != nil {
		t.Fatal(err)
	}
	if _, err := st.IndexProject(ctx, "notes"); err != nil {
		t.Fatal(err)
	}

	callScoped := func(scope, name string, pairs ...any) (any, error) {
		args := jsonval.NewDict(pairs...)
		project, _ := args.Value("project_id").(string)
		res, handled, err := callAtlasTool(ctx, name, args, "tester", project, scope)
		if !handled {
			t.Fatalf("tool %s not handled", name)
		}
		return res, err
	}

	// Token scoped to orders can query orders
	if _, err := callScoped("orders", "list_branches", "project_id", "orders"); err != nil {
		t.Fatalf("list_branches orders: %v", err)
	}
	rmRaw, err := callScoped("orders", "get_repo_map", "project_id", "orders", "branch", "main", "max_tokens", int64(1200))
	if err != nil {
		t.Fatalf("get_repo_map: %v", err)
	}
	rm := rmRaw.(jsonval.Dict)
	if _, hasDupFiles := rm.Get("files"); hasDupFiles {
		t.Fatalf("Lean get_repo_map MCP response should not duplicate files array alongside mapText")
	}
	if rm.Value("includedFiles").(int64) < 1 || rm.Value("indexedSha").(string) == "" {
		t.Fatalf("expected includedFiles >= 1 and indexedSha, got %+v", rm)
	}

	// Unknown branch must return a clear error listing available branches
	if _, err := callScoped("orders", "find_references", "project_id", "orders", "branch", "nonexistent-branch", "symbol", "Hello"); err == nil || !strings.Contains(err.Error(), "main") {
		t.Fatalf("expected clear error listing available branches, got err=%v", err)
	}

	if _, err := callScoped("orders", "find_references", "project_id", "orders", "branch", "main", "symbol", "Hello"); err != nil {
		t.Fatalf("find_references: %v", err)
	}

	// Anchor a rule to app.go via memory(action=anchor) and inspect diff & anchors
	ancRaw, err := callScoped("orders", "memory", "project_id", "orders", "action", "anchor",
		"target_type", "rule", "target_id", "r-audit", "path", "app.go", "symbol", "Hello")
	if err != nil {
		t.Fatalf("memory anchor: %v", err)
	}
	ancID := ancRaw.(jsonval.Dict).Value("id").(string)

	for _, tc := range []struct {
		mode string
		args []any
	}{
		{"search", []any{"project_id", "orders", "mode", "search", "query", "ALPHA_ONLY_MARKER"}},
		{"symbols", []any{"project_id", "orders", "mode", "symbols", "query", "Hello"}},
		{"outline", []any{"project_id", "orders", "mode", "outline", "path", "app.go"}},
		{"slice", []any{"project_id", "orders", "mode", "slice", "path", "app.go", "start_line", int64(1), "end_line", int64(10)}},
		{"knowledge", []any{"project_id", "orders", "mode", "knowledge", "query", "ALPHA_ONLY_MARKER"}},
		{"diff", []any{"project_id", "orders", "mode", "diff", "base_branch", "main", "target_branch", "feat/gov"}},
		{"anchors", []any{"project_id", "orders", "mode", "anchors", "target_type", "rule"}},
	} {
		res, err := callScoped("orders", "query_code", tc.args...)
		if err != nil {
			t.Fatalf("query_code mode=%s: %v", tc.mode, err)
		}
		if tc.mode == "diff" {
			diffDict := res.(jsonval.Dict)
			imp := diffDict.Value("impactedAnchors").([]any)
			if len(imp) != 1 {
				t.Fatalf("expected 1 impacted anchor in diff, got %+v", diffDict)
			}
		}
	}

	// Memory save defaults to confidence="inferred", memory query supports filter & limit
	savedRaw, err := callScoped("orders", "memory", "project_id", "orders", "action", "save", "title", "Note", "content", "ALPHA_NOTE")
	if err != nil {
		t.Fatalf("memory save: %v", err)
	}
	if savedRaw.(jsonval.Dict).Value("confidence") != "inferred" {
		t.Fatalf("expected default confidence=inferred, got %v", savedRaw.(jsonval.Dict).Value("confidence"))
	}
	memQRaw, err := callScoped("orders", "memory", "project_id", "orders", "action", "query", "query", "ALPHA_NOTE", "limit", int64(5))
	if err != nil {
		t.Fatalf("memory query: %v", err)
	}
	if memQRaw.(jsonval.Dict).Value("count").(int64) != 1 {
		t.Fatalf("expected 1 matching memory, got %+v", memQRaw)
	}
	if _, err := callScoped("orders", "memory", "project_id", "orders", "action", "unanchor", "anchor_id", ancID); err != nil {
		t.Fatalf("memory unanchor: %v", err)
	}

	// Token scoped to orders MUST be forbidden from accessing notes
	if _, err := callScoped("orders", "query_code", "project_id", "notes", "mode", "search", "query", "BETA_ONLY_MARKER"); err == nil {
		t.Fatal("expected forbidden error when orders token accesses notes")
	}
	// Even if project_id is omitted in mode=knowledge, orders token must NEVER see notes results
	crossRaw, err := callScoped("orders", "query_code", "mode", "knowledge", "query", "BETA_ONLY_MARKER")
	if err != nil {
		t.Fatalf("knowledge query with omitted project_id should default to scope orders, got err=%v", err)
	}
	hits := crossRaw.(jsonval.Dict).Value("hits").([]any)
	if len(hits) != 0 {
		t.Fatalf("expected 0 cross-project hits for orders token searching BETA_ONLY_MARKER, got %+v", hits)
	}

	// 3. enrichReviewBriefWithAtlas attaches codeAnchors and codeDiff to review brief without affecting parity mode
	if _, err := callScoped("orders", "memory", "project_id", "orders", "action", "anchor",
		"target_type", "element", "target_id", "el-auth", "path", "app.go", "symbol", "Hello"); err != nil {
		t.Fatalf("anchor element: %v", err)
	}
	brief := jsonval.NewDict("stage", "result", "task", jsonval.NewDict("id", "t-1", "anchors", []any{"el-auth"}))
	enrichReviewBriefWithAtlas(ctx, "orders", brief, jsonval.NewDict("base_branch", "main", "target_branch", "feat/gov"))
	evRaw, ok := brief.Get("atlas_evidence")
	if !ok {
		t.Fatal("expected atlas_evidence to be attached to review brief")
	}
	ev := evRaw.(jsonval.Dict)
	if len(ev.Value("codeAnchors").([]any)) != 1 {
		t.Fatalf("expected 1 codeAnchor in atlas_evidence, got %+v", ev)
	}
	if _, hasDiff := ev.Get("codeDiff"); !hasDiff {
		t.Fatalf("expected codeDiff in atlas_evidence, got %+v", ev)
	}
	// A task pinned as unit:<address> concerns the element whose id is the address: the code anchors of that element,
	// made in the System's panel, come with its brief too.
	if _, err := callScoped("orders", "memory", "project_id", "orders", "action", "anchor",
		"target_type", "element", "target_id", "u-auth", "path", "app.go", "symbol", "Hello"); err != nil {
		t.Fatalf("anchor an element of the System: %v", err)
	}
	unitBrief := jsonval.NewDict("stage", "result", "task", jsonval.NewDict("id", "t-2", "anchors", []any{"unit:u-auth"}))
	enrichReviewBriefWithAtlas(ctx, "orders", unitBrief, jsonval.NewDict())
	unitEv, ok := unitBrief.Value("atlas_evidence").(jsonval.Dict)
	if !ok {
		t.Fatalf("expected atlas_evidence for a task pinned as unit:u-auth, got %v", unitBrief)
	}
	if anchors, _ := unitEv.Value("codeAnchors").([]any); len(anchors) != 1 || anchors[0].(jsonval.Dict).Value("targetId") != "u-auth" {
		t.Fatalf("expected the code anchor of u-auth, got %+v", unitEv)
	}

	// 4. Publish and read an interactive HTML artifact via MCP get_artifact
	pubRaw, err := callScoped("orders", "get_artifact",
		"project_id", "orders", "action", "publish",
		"slug", "demo-page", "kind", "html",
		"title", "Interactive Demo Page", "summary", "Sandboxed HTML artifact",
		"content", jsonval.NewDict("html", "<!doctype html><html><body><h1>Hello Artifact</h1></body></html>"))
	if err != nil {
		t.Fatalf("publish html artifact: %v", err)
	}
	if pubRaw.(jsonval.Dict).Value("kind") != "html" {
		t.Fatalf("expected kind=html, got %+v", pubRaw)
	}
	gotArt, err := callScoped("orders", "get_artifact", "project_id", "orders", "slug", "demo-page")
	if err != nil || gotArt.(jsonval.Dict).Value("latest") == nil {
		t.Fatalf("get html artifact: %+v err=%v", gotArt, err)
	}
}
