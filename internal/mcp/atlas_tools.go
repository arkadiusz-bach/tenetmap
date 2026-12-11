package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

var (
	atlasOnce    sync.Once
	atlasEnabled bool
)

const atlasInstructionsSuffix = " Atlas Code-Aware Governance is enabled: use list_branches, get_repo_map, find_references, and query_code (search|symbols|outline|slice|knowledge|diff|anchors) to inspect non-checked-out branches with reproducible path:line@sha citations; pass paths or base_branch/target_branch to check_change to include rules anchored to changed code. Agents share knowledge: before you start, read the knowledge key of get_task or claim_task (notes, pages and artifacts about the task); keep notes with memory (query|save|update|resolve|delete) and anchor rules to code with memory (anchor|unanchor); keep the wiki current with wiki (index|get|search|save|append|log|verify); publish reports and diagrams with get_artifact action=publish; leave a handoff for the next agent in record_result (or memory save, category handoff)."

func effectiveInstructions() string {
	if atlasEnabled {
		return Instructions + atlasInstructionsSuffix
	}
	return Instructions
}

// Lean Atlas MCP surface (7 compact, high-ROI tools).
// UI-only graph payloads and admin repository binding stay on the owner-only /api/atlas/* HTTP API.
const atlasToolsJSON = `[
  {
    "name": "list_branches",
    "description": "List git branches for a project with Atlas index status (SHA, staleness, file/symbol counts).",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" }
      },
      "required": ["project_id"]
    }
  },
  {
    "name": "get_repo_map",
    "description": "PageRank architectural map of highest-signal files and symbol signatures for a branch, bounded by token budget. Call first on unfamiliar or non-checked-out branches.",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "branch": { "type": "string" },
        "path_prefix": { "type": "string" },
        "focus_paths": { "type": "array", "items": { "type": "string" } },
        "max_tokens": { "type": "integer", "minimum": 200 }
      },
      "required": ["project_id"]
    }
  },
  {
    "name": "find_references",
    "description": "Find definitions, package/importer-scoped call/type references (with enclosingSymbol & path:line@sha), importers, and cross-branch hints.",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "branch": { "type": "string" },
        "symbol": { "type": "string" },
        "path_prefix": { "type": "string" },
        "limit": { "type": "integer", "minimum": 1 }
      },
      "required": ["project_id", "symbol"]
    }
  },
  {
    "name": "query_code",
    "description": "Branch-aware code & governance queries: mode='search' (literal/regex), 'symbols' (definitions), 'outline' (file symbols+imports), 'slice' (bounded lines@sha), 'knowledge' (FTS over files/symbols/artifacts/memories/pages), 'diff' (structural & anchor impact between base_branch and target_branch), or 'anchors' (rule/element/task code anchors with git drift).",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "mode": { "type": "string", "enum": ["search", "symbols", "outline", "slice", "knowledge", "diff", "anchors"] },
        "branch": { "type": "string" },
        "base_branch": { "type": "string" },
        "target_branch": { "type": "string" },
        "query": { "type": "string" },
        "regex": { "type": "boolean" },
        "path": { "type": "string" },
        "path_prefix": { "type": "string" },
        "language": { "type": "string" },
        "kind": { "type": "string" },
        "exported_only": { "type": "boolean" },
        "start_line": { "type": "integer", "minimum": 1 },
        "end_line": { "type": "integer", "minimum": 1 },
        "types": { "type": "array", "items": { "type": "string" } },
        "target_type": { "type": "string", "enum": ["rule", "element", "task"] },
        "target_id": { "type": "string" },
        "limit": { "type": "integer", "minimum": 1 }
      },
      "required": ["project_id", "mode"]
    }
  },
  {
    "name": "get_artifact",
    "description": "Read (default action='get') or publish (action='publish') versioned Atlas artifacts including interactive sandboxed HTML pages (kind='html' with content={html}), React Flow graphs, Mermaid, or Markdown reports with git drift.",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "action": { "type": "string", "enum": ["get", "publish"] },
        "slug": { "type": "string" },
        "include_versions": { "type": "boolean" },
        "kind": { "type": "string", "enum": ["html", "reactflow", "class_diagram", "mermaid", "markdown", "code_report"] },
        "title": { "type": "string" },
        "summary": { "type": "string" },
        "content": { "type": "object" },
        "related_paths": { "type": "array", "items": { "type": "string" } },
        "tags": { "type": "array", "items": { "type": "string" } },
        "task_id": { "type": "string" },
        "element_id": { "type": "string" }
      },
      "required": ["project_id", "slug"]
    }
  },
  {
    "name": "memory",
    "description": "Notes agents keep for each other, separate from the binding rules in get_rules. action: query (active notes unless status says otherwise; memory_id reads one note whole), save (category e.g. architecture, invariant, pitfall, decision, workflow, session_context, hypothesis, handoff), update or delete a note you wrote, resolve any note (memory_id); anchor/unanchor a rule, element or task to code.",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "action": { "type": "string", "enum": ["query", "save", "update", "resolve", "delete", "anchor", "unanchor"] },
        "memory_id": { "type": "string" },
        "query": { "type": "string" },
        "limit": { "type": "integer", "minimum": 1 },
        "status": { "type": "string", "enum": ["active", "resolved", "all"] },
        "scope": { "type": "string", "enum": ["long_term", "short_term"] },
        "category": { "type": "string" },
        "task_id": { "type": "string" },
        "element_id": { "type": "string" },
        "pinned": { "type": "boolean", "description": "Only for what every agent must know: a pinned note reaches every session and every task." },
        "title": { "type": "string" },
        "content": { "type": "string" },
        "related_paths": { "type": "array", "items": { "type": "string" } },
        "tags": { "type": "array", "items": { "type": "string" } },
        "ttl_minutes": { "type": "integer", "minimum": 0 },
        "confidence": { "type": "string", "enum": ["verified", "inferred", "stale"] },
        "target_type": { "type": "string", "enum": ["rule", "element", "task"] },
        "target_id": { "type": "string" },
        "path": { "type": "string" },
        "symbol": { "type": "string" },
        "verified_sha": { "type": "string" },
        "note": { "type": "string" },
        "anchor_id": { "type": "string" }
      },
      "required": ["project_id", "action"]
    }
  },
  {
    "name": "wiki",
    "description": "The project's wiki and docs: Markdown pages agents keep current. action: index (catalog), get (slug; version for an old one), search (query), save (title, content; base_version is the version you read, 0 for a new page), append (content added at the end), log (recent changes), verify (checked against the code now). Link pages with [[slug]].",
    "inputSchema": {
      "type": "object",
      "properties": {
        "project_id": { "type": "string" },
        "action": { "type": "string", "enum": ["index", "get", "search", "save", "append", "log", "verify"] },
        "slug": { "type": "string" },
        "version": { "type": "integer", "minimum": 1 },
        "query": { "type": "string" },
        "kind": { "type": "string", "enum": ["wiki", "doc"] },
        "title": { "type": "string" },
        "summary": { "type": "string" },
        "content": { "type": "string" },
        "base_version": { "type": "integer", "minimum": 0 },
        "note": { "type": "string" },
        "tags": { "type": "array", "items": { "type": "string" } },
        "related_paths": { "type": "array", "items": { "type": "string" } },
        "task_id": { "type": "string" },
        "element_id": { "type": "string" },
        "limit": { "type": "integer", "minimum": 1 }
      },
      "required": ["project_id", "action"]
    }
  }
]`

// EnableAtlasTools registers the 7 Lean Atlas MCP tools and extends core tools with optional Atlas parameters
// (extendToolsForAtlas). Parity tests do not call EnableAtlasTools.
func EnableAtlasTools() {
	atlasOnce.Do(func() {
		raw, err := ojson.LoadsPy([]byte(atlasToolsJSON))
		if err != nil {
			panic(err)
		}
		for _, item := range raw.([]any) {
			tool := item.(jsonval.Dict)
			name := tool.Value("name").(string)
			if _, exists := byName[name]; !exists {
				Tools = append(Tools, tool)
				byName[name] = tool
			}
		}
		extendToolsForAtlas(byName)
		atlasEnabled = true
	})
}

// extendToolsForAtlas adds the optional Atlas parameters to core tools: code-aware fields to check_change and
// get_review_brief, and a handoff to record_result. Tests pass a fresh copy of the tools, never the shared ones.
func extendToolsForAtlas(byName map[string]jsonval.Dict) {
	properties := func(tool string) jsonval.Dict {
		if t, ok := byName[tool]; ok {
			if schema, ok := t.Value("inputSchema").(jsonval.Dict); ok {
				if props, ok := schema.Value("properties").(jsonval.Dict); ok {
					return props
				}
			}
		}
		return nil
	}
	if props := properties("check_change"); props != nil {
		props.Set("paths", jsonval.NewDict("type", "array", "items", jsonval.NewDict("type", "string"),
			"description", "Optional repo file paths changed or planned to change; adds rules anchored to these files or their importers."))
		props.Set("base_branch", jsonval.NewDict("type", "string",
			"description", "Optional base git branch for diff-based code anchor impact."))
		props.Set("target_branch", jsonval.NewDict("type", "string",
			"description", "Optional target git branch for diff-based code anchor impact."))
	}
	if props := properties("get_review_brief"); props != nil {
		props.Set("base_branch", jsonval.NewDict("type", "string",
			"description", "Optional base git branch for structural code diff and impacted anchors in the review brief."))
		props.Set("target_branch", jsonval.NewDict("type", "string",
			"description", "Optional target git branch (e.g. task/PR branch) for structural code diff in the review brief."))
	}
	if props := properties("record_result"); props != nil {
		props.Set("handoff", jsonval.NewDict("type", "string", "maxLength", int64(MaxHandoffChars),
			"description", "Optional note for the next agent on this task: what is done, what is left, what to watch "+
				"out for. Saved as a memory (category handoff) that get_task shows."))
	}
}

func enrichReviewBriefWithAtlas(ctx context.Context, project string, res jsonval.Dict, a jsonval.Dict) {
	if !atlasEnabled || project == "" {
		return
	}
	st, err := atlas.Default()
	if err != nil {
		return
	}

	taskID := ""
	mapAnchors := map[string]bool{}
	baseBr := strOpt(a.Value("base_branch"))
	targetBr := strOpt(a.Value("target_branch"))

	if task, ok := res.Value("task").(jsonval.Dict); ok && task != nil {
		taskID = strOpt(task.Value("id"))
		// The elements of the anchors, in both forms of an element of the System (knowledgeElements).
		for _, ma := range knowledgeElements(strList(task.Value("anchors"))) {
			mapAnchors[ma] = true
		}
		if targetBr == "" {
			if code, ok := task.Value("code").(jsonval.Dict); ok && code != nil {
				targetBr = strOpt(code.Value("branch"))
			}
		}
	}

	allAnchors, _ := st.ListCodeAnchors(ctx, project, "", "")
	relevant := []atlas.CodeAnchor{}
	driftedCount := 0
	for _, anc := range allAnchors {
		match := (anc.TargetType == "task" && anc.TargetID == taskID) ||
			((anc.TargetType == "element" || anc.TargetType == "rule") && mapAnchors[anc.TargetID])
		if match {
			relevant = append(relevant, anc)
			if anc.Drift != nil && anc.Drift.Status == "drifted" {
				driftedCount++
			}
		}
	}

	var diff *atlas.BranchDiffResult
	if targetBr != "" {
		if baseBr == "" {
			if repo, rerr := st.GetRepo(ctx, project); rerr == nil && repo != nil && repo.DefaultBranch != "" && repo.DefaultBranch != targetBr {
				baseBr = repo.DefaultBranch
			}
		}
		if baseBr != "" && baseBr != targetBr {
			if d, derr := st.CompareBranches(ctx, project, baseBr, targetBr); derr == nil {
				diff = d
			}
		}
	}

	if len(relevant) == 0 && diff == nil {
		return
	}
	evidence := map[string]any{
		"codeAnchors":        relevant,
		"driftedAnchorCount": driftedCount,
	}
	if diff != nil {
		evidence["codeDiff"] = diff
	}
	if v, verr := toPyValue(evidence); verr == nil {
		res.Set("atlas_evidence", v)
	}
}

func enrichCheckChangeWithAtlas(ctx context.Context, project string, res jsonval.Dict, a jsonval.Dict) {
	if !atlasEnabled || project == "" {
		return
	}
	paths := strList(a.Value("paths"))
	baseBr := strOpt(a.Value("base_branch"))
	targetBr := strOpt(a.Value("target_branch"))
	if len(paths) == 0 && (baseBr == "" || targetBr == "") {
		return
	}
	st, err := atlas.Default()
	if err != nil {
		return
	}
	impact, err := st.CheckAnchorsImpact(ctx, project, baseBr, targetBr, paths)
	if err != nil || impact == nil {
		return
	}
	if v, verr := toPyValue(impact); verr == nil {
		res.Set("code_anchors_impact", v)
	}
}

func toPyValue(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return ojson.LoadsPy(b)
}

func strList(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func strOpt(v any) string {
	s, _ := v.(string)
	return s
}

func boolOpt(v any) bool {
	b, _ := v.(bool)
	return b
}

func intArg(v any, def int) int {
	if n, ok := jsonval.Number(v); ok && n > 0 {
		return int(n)
	}
	return def
}

// ensureBranchIndexed validates that branch exists in the bound git repo, lazily indexes it
// if missing or stale, and returns live BranchHealthInfo (or a clear error with available branches).
func ensureBranchIndexed(ctx context.Context, st *atlas.Store, project, branch string) (atlas.BranchHealthInfo, error) {
	if branch == "" {
		health := st.GetBranchHealth(ctx, project, "")
		if health.Branch != "" && health.Stale {
			_, _ = st.IndexBranch(ctx, project, health.Branch, "")
			health = st.GetBranchHealth(ctx, project, health.Branch)
		}
		return health, nil
	}
	branches, err := st.ListBranches(ctx, project)
	if err != nil {
		return atlas.BranchHealthInfo{}, apperr.Invalidf(err.Error())
	}
	avail := make([]string, 0, len(branches))
	for _, b := range branches {
		avail = append(avail, b.Name)
		if b.Name == branch {
			if !b.Indexed || b.Stale {
				if _, ierr := st.IndexBranch(ctx, project, branch, ""); ierr != nil {
					return atlas.BranchHealthInfo{}, apperr.Invalidf(fmt.Sprintf("failed indexing branch %q: %v", branch, ierr))
				}
			}
			return st.GetBranchHealth(ctx, project, branch), nil
		}
	}
	if len(avail) == 0 {
		return atlas.BranchHealthInfo{}, apperr.Invalidf(fmt.Sprintf("branch %q not found (no repository or branches available for project %q)", branch, project))
	}
	return atlas.BranchHealthInfo{}, apperr.Invalidf(fmt.Sprintf("branch %q not found; available branches: %s", branch, strings.Join(avail, ", ")))
}

// callAtlasTool dispatches the 7 Lean Atlas MCP tools with strict token scope isolation.
func callAtlasTool(ctx context.Context, name string, a jsonval.Dict, actor, project, scope string) (any, bool, error) {
	if !atlasEnabled {
		return nil, false, nil
	}
	switch name {
	case "list_branches", "get_repo_map", "find_references", "query_code", "get_artifact", "memory", "wiki":
	default:
		return nil, false, nil
	}

	// Enforce hard project isolation when the token is scoped to a single project.
	if scope != "" {
		if project == "" {
			project = scope
		} else if project != scope {
			return nil, true, apperr.Forbiddenf(fmt.Sprintf("This connection has access only to the project %s.", scope))
		}
	}
	if project == "" {
		return nil, true, apperr.Invalidf("project_id is required")
	}

	st, err := atlas.Default()
	if err != nil {
		return nil, true, err
	}
	arg := a.Value

	switch name {
	case "list_branches":
		res, err := st.ListBranches(ctx, project)
		if err != nil {
			return nil, true, apperr.Invalidf(err.Error())
		}
		out, err := toPyValue(res)
		return out, true, err

	case "get_repo_map":
		branch := strOpt(arg("branch"))
		health, herr := ensureBranchIndexed(ctx, st, project, branch)
		if herr != nil {
			return nil, true, herr
		}
		res, err := st.BuildRepoMap(ctx, project, health.Branch, strList(arg("focus_paths")), strOpt(arg("path_prefix")), intArg(arg("max_tokens"), 2500))
		if err != nil {
			return nil, true, apperr.Invalidf(err.Error())
		}
		// Compact MCP payload: omit redundant files[] array since mapText already carries ranked signatures.
		compact := map[string]any{
			"projectId":       res.ProjectID,
			"branch":          res.Branch,
			"sha":             res.SHA,
			"indexedSha":      health.IndexedSHA,
			"headSha":         health.HeadSHA,
			"stale":           health.Stale,
			"totalFiles":      res.TotalFiles,
			"includedFiles":   res.IncludedFiles,
			"estimatedTokens": res.EstimatedTokens,
			"maxTokens":       res.MaxTokens,
			"focusPaths":      res.FocusPaths,
			"mapText":         res.MapText,
		}
		out, err := toPyValue(compact)
		return out, true, err

	case "find_references":
		branch := strOpt(arg("branch"))
		health, herr := ensureBranchIndexed(ctx, st, project, branch)
		if herr != nil {
			return nil, true, herr
		}
		limit := intArg(arg("limit"), 80)
		res, err := st.FindReferences(ctx, project, health.Branch, strOpt(arg("symbol")), strOpt(arg("path_prefix")), limit)
		if err != nil {
			return nil, true, apperr.Invalidf(err.Error())
		}
		payload := map[string]any{
			"projectId":     res.ProjectID,
			"branch":        res.Branch,
			"symbol":        res.Symbol,
			"source":        res.Source,
			"indexedSha":    health.IndexedSHA,
			"headSha":       health.HeadSHA,
			"stale":         health.Stale,
			"truncated":     len(res.References) >= limit,
			"note":          res.Note,
			"otherBranches": res.OtherBranches,
			"definitions":   res.Definitions,
			"references":    res.References,
			"importers":     res.Importers,
		}
		out, err := toPyValue(payload)
		return out, true, err

	case "query_code":
		mode := strOpt(arg("mode"))
		branch := strOpt(arg("branch"))

		switch mode {
		case "diff":
			baseBr := strOpt(arg("base_branch"))
			targetBr := strOpt(arg("target_branch"))
			if baseBr == "" || targetBr == "" {
				return nil, true, apperr.Invalidf("base_branch and target_branch are required for mode=diff")
			}
			res, err := st.CompareBranches(ctx, project, baseBr, targetBr)
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(res)
			return out, true, err

		case "anchors":
			res, err := st.ListCodeAnchors(ctx, project, strOpt(arg("target_type")), strOpt(arg("target_id")))
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(res)
			return out, true, err
		}

		health, herr := ensureBranchIndexed(ctx, st, project, branch)
		if herr != nil {
			return nil, true, herr
		}
		switch mode {
		case "search":
			q := strOpt(arg("query"))
			if q == "" {
				return nil, true, apperr.Invalidf("query is required for mode=search")
			}
			limit := intArg(arg("limit"), 40)
			res, err := st.SearchCodeOnBranch(ctx, project, health.Branch, q, boolOpt(arg("regex")), strOpt(arg("path_prefix")), strOpt(arg("language")), limit)
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			payload := map[string]any{
				"branch":     health.Branch,
				"indexedSha": health.IndexedSHA,
				"headSha":    health.HeadSHA,
				"stale":      health.Stale,
				"truncated":  len(res) >= limit,
				"count":      len(res),
				"matches":    res,
			}
			out, err := toPyValue(payload)
			return out, true, err

		case "symbols":
			limit := intArg(arg("limit"), 60)
			res, err := st.FindSymbolsOnBranch(ctx, project, health.Branch, strOpt(arg("query")), strOpt(arg("kind")), strOpt(arg("path_prefix")), boolOpt(arg("exported_only")), limit)
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			payload := map[string]any{
				"branch":     health.Branch,
				"indexedSha": health.IndexedSHA,
				"headSha":    health.HeadSHA,
				"stale":      health.Stale,
				"truncated":  len(res) >= limit,
				"count":      len(res),
				"symbols":    res,
			}
			out, err := toPyValue(payload)
			return out, true, err

		case "outline":
			p := strOpt(arg("path"))
			if p == "" {
				return nil, true, apperr.Invalidf("path is required for mode=outline")
			}
			res, err := st.GetFileOutlineOnBranch(ctx, project, health.Branch, p)
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(res)
			return out, true, err

		case "slice":
			p := strOpt(arg("path"))
			if p == "" {
				return nil, true, apperr.Invalidf("path is required for mode=slice")
			}
			res, err := st.GetCodeSliceOnBranch(ctx, project, health.Branch, p, intArg(arg("start_line"), 1), intArg(arg("end_line"), 0))
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(res)
			return out, true, err

		case "knowledge":
			q := strOpt(arg("query"))
			if q == "" {
				return nil, true, apperr.Invalidf("query is required for mode=knowledge")
			}
			limit := intArg(arg("limit"), 35)
			res, err := st.SearchAllOnBranch(ctx, project, health.Branch, q, strList(arg("types")), limit)
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			payload := map[string]any{
				"branch":     health.Branch,
				"indexedSha": health.IndexedSHA,
				"headSha":    health.HeadSHA,
				"stale":      health.Stale,
				"truncated":  len(res) >= limit,
				"count":      len(res),
				"hits":       res,
			}
			out, err := toPyValue(payload)
			return out, true, err

		default:
			return nil, true, apperr.Invalidf(fmt.Sprintf("invalid mode %q (expected search|symbols|outline|slice|knowledge|diff|anchors)", mode))
		}

	case "get_artifact":
		action := strOpt(arg("action"))
		slug := strOpt(arg("slug"))
		if action == "publish" {
			contentVal := arg("content")
			if contentVal == nil {
				return nil, true, apperr.Invalidf("content is required for action=publish")
			}
			if err := RequireProject(ctx, project); err != nil {
				return nil, true, err
			}
			rawContent := json.RawMessage(ojson.Dumps(contentVal, -1))
			art, err := st.PublishArtifact(ctx, atlas.PublishArtifactInput{
				ProjectID:    project,
				Slug:         slug,
				Kind:         strOpt(arg("kind")),
				Title:        strOpt(arg("title")),
				Summary:      strOpt(arg("summary")),
				Content:      rawContent,
				RelatedPaths: strList(arg("related_paths")),
				Tags:         strList(arg("tags")),
				TaskID:       strOpt(arg("task_id")),
				ElementID:    strOpt(arg("element_id")),
				CreatedBy:    actor,
			})
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(art)
			return out, true, err
		}
		if slug == "" {
			res, err := st.ListLatestArtifacts(ctx, project, "")
			if err != nil {
				return nil, true, apperr.Invalidf(err.Error())
			}
			out, err := toPyValue(res)
			return out, true, err
		}
		versions, err := st.ListArtifactVersions(ctx, project, slug)
		if err != nil {
			return nil, true, apperr.Invalidf(err.Error())
		}
		var latest any
		if len(versions) > 0 {
			latest = versions[0]
		}
		resp := map[string]any{"latest": latest}
		if boolOpt(arg("include_versions")) {
			resp["versions"] = versions
		} else {
			summaries := make([]map[string]any, 0, len(versions))
			for _, v := range versions {
				summaries = append(summaries, map[string]any{
					"version":   v.Version,
					"title":     v.Title,
					"sourceSha": v.SourceSHA,
					"createdBy": v.CreatedBy,
					"createdAt": v.CreatedAt,
				})
			}
			resp["versionSummaries"] = summaries
		}
		out, err := toPyValue(resp)
		return out, true, err

	case "memory":
		out, err := callMemory(ctx, st, a, actor, project)
		return out, true, err

	case "wiki":
		out, err := callWiki(ctx, st, a, actor, project)
		return out, true, err
	}
	return nil, false, nil
}
