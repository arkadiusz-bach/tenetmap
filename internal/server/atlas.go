package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/mcp"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func atlasJSON(status int, v any) (*answer, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return raw(status, b, "application/json"), nil
}

func (s *Server) atlasGet(ctx context.Context, path string, q query) (*answer, error) {
	st, err := atlas.Default()
	if err != nil {
		return nil, err
	}
	project, _ := q.get("project")
	branch, _ := q.get("branch")

	switch path {
	case "/api/atlas/repo":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		cfg, err := st.GetRepoForBranch(ctx, project, branch)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, cfg)

	case "/api/atlas/branches":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		branches, err := st.ListBranches(ctx, project)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, branches)

	case "/api/atlas/files":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		prefix, _ := q.get("path_prefix")
		lang, _ := q.get("language")
		files, err := st.ListFilesOnBranch(ctx, project, branch, prefix, lang)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, files)

	case "/api/atlas/file":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		fp := q.must("path")
		fc, err := st.GetFileContentOnBranch(ctx, project, branch, fp)
		if err != nil {
			return failure(404, err.Error()), nil
		}
		return atlasJSON(200, fc)

	case "/api/atlas/code/search":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		queryText := q.must("q")
		regexStr, _ := q.get("regex")
		prefix, _ := q.get("path_prefix")
		lang, _ := q.get("language")
		limit := 50
		if l, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(l); err == nil {
				limit = n
			}
		}
		res, err := st.SearchCodeOnBranch(ctx, project, branch, queryText, regexStr == "true" || regexStr == "1", prefix, lang, limit)
		if err != nil {
			return failure(400, err.Error()), nil
		}
		return atlasJSON(200, res)

	case "/api/atlas/code/symbols":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		queryText, _ := q.get("q")
		kind, _ := q.get("kind")
		prefix, _ := q.get("path_prefix")
		expStr, _ := q.get("exported")
		limit := 80
		if l, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(l); err == nil {
				limit = n
			}
		}
		res, err := st.FindSymbolsOnBranch(ctx, project, branch, queryText, kind, prefix, expStr == "true" || expStr == "1", limit)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, res)

	case "/api/atlas/code/outline":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		fp := q.must("path")
		out, err := st.GetFileOutlineOnBranch(ctx, project, branch, fp)
		if err != nil {
			return failure(404, err.Error()), nil
		}
		return atlasJSON(200, out)

	case "/api/atlas/code/slice":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		fp := q.must("path")
		startLine, endLine := 1, 80
		if v, ok := q.get("start"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				startLine = n
			}
		}
		if v, ok := q.get("end"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				endLine = n
			}
		}
		sl, err := st.GetCodeSliceOnBranch(ctx, project, branch, fp, startLine, endLine)
		if err != nil {
			return failure(404, err.Error()), nil
		}
		return atlasJSON(200, sl)

	case "/api/atlas/code/repomap":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		prefix, _ := q.get("path_prefix")
		var focusPaths []string
		if rawFocus, ok := q.get("focus"); ok && rawFocus != "" {
			for _, fp := range strings.Split(rawFocus, ",") {
				if fp = strings.TrimSpace(fp); fp != "" {
					focusPaths = append(focusPaths, fp)
				}
			}
		}
		maxTokens := 2400
		if v, ok := q.get("max_tokens"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				maxTokens = n
			}
		}
		rm, err := st.BuildRepoMap(ctx, project, branch, focusPaths, prefix, maxTokens)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, rm)

	case "/api/atlas/code/references":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		sym := q.must("symbol")
		prefix, _ := q.get("path_prefix")
		limit := 80
		if v, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		refs, err := st.FindReferences(ctx, project, branch, sym, prefix, limit)
		if err != nil {
			return failure(400, err.Error()), nil
		}
		return atlasJSON(200, refs)

	case "/api/atlas/code/diff":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		baseBr := q.must("base_branch")
		targetBr := q.must("target_branch")
		diff, err := st.CompareBranches(ctx, project, baseBr, targetBr)
		if err != nil {
			return failure(400, err.Error()), nil
		}
		return atlasJSON(200, diff)

	case "/api/atlas/anchors":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		tType, _ := q.get("target_type")
		tID, _ := q.get("target_id")
		anchors, err := st.ListCodeAnchors(ctx, project, tType, tID)
		if err != nil {
			return failure(400, err.Error()), nil
		}
		return atlasJSON(200, anchors)

	case "/api/atlas/graphs/dependencies":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		prefix, _ := q.get("path_prefix")
		maxNodes := 40
		if v, ok := q.get("max_nodes"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				maxNodes = n
			}
		}
		g, err := st.BuildDependencyGraphOnBranch(ctx, project, branch, prefix, maxNodes)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, g)

	case "/api/atlas/graphs/classes":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		prefix, _ := q.get("path_prefix")
		maxNodes := 28
		if v, ok := q.get("max_nodes"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				maxNodes = n
			}
		}
		res, err := st.BuildClassDiagramOnBranch(ctx, project, branch, prefix, maxNodes)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, res)

	case "/api/atlas/graphs/calls":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		sym, _ := q.get("symbol")
		depth := 2
		if v, ok := q.get("depth"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				depth = n
			}
		}
		maxNodes := 40
		if v, ok := q.get("max_nodes"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				maxNodes = n
			}
		}
		g, err := st.BuildCallGraph(ctx, project, branch, sym, depth, maxNodes)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, g)

	case "/api/atlas/commits":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		cfg, err := st.GetRepoForBranch(ctx, project, branch)
		if err != nil {
			return nil, err
		}
		limit := 25
		if v, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		return atlasJSON(200, atlas.RecentCommitsForRef(ctx, cfg.RootPath, branch, limit))

	case "/api/atlas/search":
		queryText, _ := q.get("q")
		if strings.TrimSpace(queryText) == "" {
			return atlasJSON(200, []atlas.SearchHit{})
		}
		var types []string
		if rawTypes, ok := q.get("types"); ok && rawTypes != "" {
			for _, t := range strings.Split(rawTypes, ",") {
				if t = strings.TrimSpace(t); t != "" {
					types = append(types, t)
				}
			}
		}
		limit := 40
		if v, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		hits, err := st.SearchAllOnBranch(ctx, project, branch, queryText, types, limit)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, hits)

	case "/api/atlas/artifacts":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		kind, _ := q.get("kind")
		items, err := st.ListLatestArtifacts(ctx, project, kind)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, items)

	case "/api/atlas/artifact":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		slug := q.must("slug")
		vers, err := st.ListArtifactVersions(ctx, project, slug)
		if err != nil {
			return nil, err
		}
		if len(vers) == 0 {
			return failure(404, "Artifact not found"), nil
		}
		return atlasJSON(200, map[string]any{"latest": vers[0], "versions": vers})

	case "/api/atlas/artifact/raw":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		slug := q.must("slug")
		vers, err := st.ListArtifactVersions(ctx, project, slug)
		if err != nil {
			return nil, err
		}
		if len(vers) == 0 {
			return failure(404, "Artifact not found"), nil
		}
		selected := vers[0]
		if vStr, ok := q.get("version"); ok && vStr != "" {
			if vn, nerr := strconv.Atoi(vStr); nerr == nil {
				for _, item := range vers {
					if item.Version == vn {
						selected = item
						break
					}
				}
			}
		}
		if selected.Kind != "html" {
			return failure(400, "Raw HTML serving is supported only for html artifacts"), nil
		}
		var payload struct {
			HTML string `json:"html"`
		}
		if err := json.Unmarshal(selected.Content, &payload); err != nil || strings.TrimSpace(payload.HTML) == "" {
			return failure(500, "Invalid HTML artifact payload"), nil
		}
		// Enforce opaque-origin sandbox CSP so the artifact can run inline JS/CSS/SVG
		// safely in its own browser tab without accessing Tenetmap origin, cookies, or API.
		const sandboxCSP = "sandbox allow-scripts allow-forms allow-modals allow-popups; default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval' data: blob:; style-src 'unsafe-inline' data:; img-src data: blob: https:; font-src data: https:; connect-src 'none';"
		return raw(200, []byte(payload.HTML), "text/html; charset=utf-8",
			[2]string{"Content-Security-Policy", sandboxCSP},
			[2]string{"X-Content-Type-Options", "nosniff"},
			[2]string{"Referrer-Policy", "no-referrer"},
		), nil

	case "/api/atlas/memories":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		scope, _ := q.get("scope")
		cat, _ := q.get("category")
		taskID, ok := q.get("task")
		if !ok {
			taskID, _ = q.get("task_id") // the name the interface sent before
		}
		element, _ := q.get("element")
		status, _ := q.get("status")
		text, _ := q.get("q")
		expired, _ := q.get("include_expired")
		items, err := st.ListMemories(ctx, project, atlas.MemoryQuery{Scope: scope, Category: cat, TaskID: taskID,
			ElementID: element, Status: status, Query: text, IncludeExpired: expired == "1" || expired == "true"})
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, items)

	case "/api/atlas/knowledge":
		// What an agent is handed under knowledge: for a task, as get_task gives it, or for one element of the map,
		// as get_element_context gives it. Nothing known answers {}.
		taskID, _ := q.get("task")
		element, _ := q.get("element")
		if project == "" || (taskID == "" && element == "") {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the project and a task or an element of its System."))
		}
		var k *atlas.Knowledge
		if taskID != "" {
			var data, task jsonval.Dict
			if data, err = store.MapData(ctx, project); err == nil {
				task, err = store.Task(ctx, data, taskID)
			}
			if err == nil {
				k, err = mcp.TaskKnowledge(ctx, project, task)
			}
		} else {
			var res jsonval.Dict
			if res, err = store.ElementContext(ctx, project, element); err == nil {
				if found, ok := res.Value("element").(jsonval.Dict); ok && found != nil {
					element, _ = found.Value("id").(string)
				}
				k, err = mcp.ElementKnowledge(ctx, project, element)
			}
		}
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, k)

	case "/api/atlas/pages":
		if project == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the project."))
		}
		kind, _ := q.get("kind")
		text, _ := q.get("q")
		pages, err := st.ListPages(ctx, project, kind, text)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, pages)

	case "/api/atlas/page":
		slug, _ := q.get("slug")
		if project == "" || slug == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the project and the slug of the page."))
		}
		var page any
		if v, ok := q.get("version"); ok {
			version, convErr := strconv.Atoi(v)
			if convErr != nil || version < 1 {
				return nil, apperr.Invalidf(i18n.T(ctx, "The version of a page is a whole number from 1."))
			}
			page, err = st.GetPageVersion(ctx, project, slug, version)
		} else if revisions, _ := q.get("revisions"); revisions == "all" {
			page, err = st.GetPageWithAllRevisions(ctx, project, slug)
		} else {
			page, err = st.GetPage(ctx, project, slug)
		}
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, page)

	case "/api/atlas/pages/log":
		if project == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the project."))
		}
		limit := 50
		if v, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		changes, err := st.RecentPageChanges(ctx, project, limit)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, changes)

	case "/api/atlas/wiki/graph":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		scope, _ := q.get("scope")
		res, err := st.BuildWikiGraphOnBranch(ctx, project, branch, scope)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, res)

	case "/api/atlas/wiki/search":
		if project == "" {
			return failure(400, "Missing project"), nil
		}
		queryText, _ := q.get("q")
		limit := 30
		if v, ok := q.get("limit"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		hits, err := st.SearchWikiOnBranch(ctx, project, branch, queryText, limit)
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, hits)
	}
	return failure(404, "Atlas resource not found."), nil
}

// projectWrites are the owner's writes of notes, pages, artifacts and code anchors; each needs a project of the map.
var projectWrites = map[string]bool{
	"/api/atlas/memories": true, "/api/atlas/memories/resolve": true, "/api/atlas/memories/delete": true,
	"/api/atlas/pages": true, "/api/atlas/pages/archive": true, "/api/atlas/pages/protect": true,
	"/api/atlas/pages/verify": true, "/api/atlas/artifacts": true, "/api/atlas/anchors": true,
}

// bodyProject is the project a write's body names, read the way its route reads it into a field tagged projectId
// (encoding/json takes the key in any letter case, the last one of several) and trimmed as the stores trim it.
func bodyProject(raw []byte) string {
	var in struct {
		ProjectID string `json:"projectId"`
	}
	_ = json.Unmarshal(raw, &in) // a body that does not decode is refused by its route
	return strings.TrimSpace(in.ProjectID)
}

func (s *Server) atlasPost(ctx context.Context, path string, d jsonval.Dict) (*answer, error) {
	st, err := atlas.Default()
	if err != nil {
		return nil, err
	}
	rawJSON := []byte(ojson.Dumps(d, -1))
	if projectWrites[path] {
		// Knowledge of a project the map does not have would never be shown anywhere. A write without a project is
		// refused by its route.
		if project := bodyProject(rawJSON); project != "" {
			if err := mcp.RequireProject(ctx, project); notFound(err) {
				return failure(404, err.Error()), nil
			} else if err != nil {
				return nil, err
			}
		}
	}

	switch path {
	case "/api/atlas/repo":
		var in struct {
			ProjectID string `json:"project_id"`
			RootPath  string `json:"root_path"`
			Branch    string `json:"branch"`
			AutoIndex *bool  `json:"auto_index"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		cfg, err := st.SetRepo(ctx, in.ProjectID, in.RootPath)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		var rep *atlas.IndexReport
		if in.AutoIndex == nil || *in.AutoIndex {
			rep, err = st.IndexBranch(ctx, in.ProjectID, in.Branch, "")
			if err != nil {
				return nil, apperr.Invalidf(err.Error())
			}
			cfg, _ = st.GetRepoForBranch(ctx, in.ProjectID, in.Branch)
		}
		return atlasJSON(200, map[string]any{"repo": cfg, "report": rep})

	case "/api/atlas/index":
		var in struct {
			ProjectID    string `json:"project_id"`
			Branch       string `json:"branch"`
			WorktreePath string `json:"worktree_path"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil || in.ProjectID == "" {
			return nil, apperr.Invalidf("project_id is required")
		}
		rep, err := st.IndexBranch(ctx, in.ProjectID, in.Branch, in.WorktreePath)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		cfg, _ := st.GetRepoForBranch(ctx, in.ProjectID, rep.Branch)
		return atlasJSON(200, map[string]any{"repo": cfg, "report": rep})

	case "/api/atlas/artifacts":
		var in atlas.PublishArtifactInput
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		if in.CreatedBy == "" {
			in.CreatedBy = ownerName(ctx)
		}
		art, err := st.PublishArtifact(ctx, in)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return atlasJSON(200, art)

	case "/api/atlas/memories":
		if _, update := d.Get("id"); update {
			// With an id the body is a change: the fields it has replace the stored ones.
			var in struct {
				ID        string `json:"id"`
				ProjectID string `json:"projectId"`
				atlas.MemoryPatch
			}
			if err := json.Unmarshal(rawJSON, &in); err != nil {
				return nil, apperr.Invalidf(err.Error())
			}
			mem, err := st.UpdateMemory(ctx, in.ProjectID, in.ID, in.MemoryPatch, ownerName(ctx))
			if notFound(err) {
				return failure(404, err.Error()), nil
			}
			if err != nil {
				return nil, err
			}
			return atlasJSON(200, mem)
		}
		var in atlas.SaveMemoryInput
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		if in.CreatedBy == "" {
			in.CreatedBy = ownerName(ctx)
		}
		mem, err := st.SaveMemory(ctx, in)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return atlasJSON(200, mem)

	case "/api/atlas/memories/resolve", "/api/atlas/memories/delete":
		var in struct {
			ProjectID string `json:"projectId"`
			ID        string `json:"id"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil || in.ProjectID == "" || in.ID == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the projectId and the id of the memory."))
		}
		if path == "/api/atlas/memories/delete" {
			ok, err := st.DeleteMemory(ctx, in.ProjectID, in.ID)
			if err != nil {
				return nil, err
			}
			return atlasJSON(200, map[string]any{"deleted": ok})
		}
		mem, err := st.ResolveMemory(ctx, in.ProjectID, in.ID, ownerName(ctx))
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, mem)

	case "/api/atlas/pages":
		// The owner writes: a protected page takes the save. With append the body is added at the end.
		var in struct {
			atlas.SavePageInput
			Append bool `json:"append"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		in.Author = ownerName(ctx)
		var page *atlas.Page
		if in.Append {
			page, err = st.AppendPage(ctx, in.SavePageInput)
		} else {
			page, err = st.SavePage(ctx, in.SavePageInput)
		}
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, page)

	case "/api/atlas/pages/archive", "/api/atlas/pages/protect", "/api/atlas/pages/verify":
		var in struct {
			ProjectID string `json:"projectId"`
			Slug      string `json:"slug"`
			Protected *bool  `json:"protected"`
			Pinned    *bool  `json:"pinned"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil || in.ProjectID == "" || in.Slug == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the projectId and the slug of the page."))
		}
		var res any
		switch path {
		case "/api/atlas/pages/archive":
			err = st.ArchivePage(ctx, in.ProjectID, in.Slug, ownerName(ctx))
			res = map[string]any{"archived": true}
		case "/api/atlas/pages/protect":
			res, err = st.SetPageFlags(ctx, in.ProjectID, in.Slug, in.Protected, in.Pinned)
		default:
			res, err = st.VerifyPage(ctx, in.ProjectID, in.Slug, ownerName(ctx), false)
		}
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		return atlasJSON(200, res)

	case "/api/atlas/anchors":
		var in atlas.UpsertCodeAnchorInput
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		if in.CreatedBy == "" {
			in.CreatedBy = ownerName(ctx)
		}
		anc, err := st.UpsertCodeAnchor(ctx, in)
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return atlasJSON(200, anc)

	case "/api/atlas/anchors/delete":
		var in struct {
			ProjectID string `json:"projectId"`
			ID        string `json:"id"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil || in.ProjectID == "" || in.ID == "" {
			return nil, apperr.Invalidf("projectId and id are required")
		}
		if err := st.DeleteCodeAnchor(ctx, in.ProjectID, in.ID); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return atlasJSON(200, map[string]any{"deleted": true})
	}
	return failure(404, "Atlas operation not found."), nil
}
