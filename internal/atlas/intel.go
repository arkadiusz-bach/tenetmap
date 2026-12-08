package atlas

import (
	"context"
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
)

// RepoMapFile is one ranked file in the PageRank architectural repository map.
type RepoMapFile struct {
	Path      string   `json:"path"`
	Language  string   `json:"language"`
	Rank      float64  `json:"rank"`
	InDegree  int      `json:"inDegree"`
	OutDegree int      `json:"outDegree"`
	LineCount int      `json:"lineCount"`
	SHA       string   `json:"sha,omitempty"`
	Symbols   []string `json:"symbols"`
}

// RepoMapResult is returned by BuildRepoMap for both MCP agents and the UI.
type RepoMapResult struct {
	ProjectID       string        `json:"projectId"`
	Branch          string        `json:"branch"`
	SHA             string        `json:"sha,omitempty"`
	TotalFiles      int           `json:"totalFiles"`
	IncludedFiles   int           `json:"includedFiles"`
	EstimatedTokens int           `json:"estimatedTokens"`
	MaxTokens       int           `json:"maxTokens"`
	FocusPaths      []string      `json:"focusPaths,omitempty"`
	Files           []RepoMapFile `json:"files"`
	MapText         string        `json:"mapText"`
}

// SymbolReference is one call site, type reference, or named import of a symbol.
type SymbolReference struct {
	FilePath        string `json:"filePath"`
	Line            int    `json:"line"`
	EnclosingSymbol string `json:"enclosingSymbol,omitempty"`
	Qualifier       string `json:"qualifier,omitempty"`
	Kind            string `json:"kind"` // call | type_ref | import_sym
	Text            string `json:"text"`
	Citation        string `json:"citation"`
}

// ReferencesResult bundles definitions, references, and reverse importers for a symbol.
type ReferencesResult struct {
	ProjectID     string            `json:"projectId"`
	Branch        string            `json:"branch"`
	Symbol        string            `json:"symbol"`
	Source        string            `json:"source,omitempty"` // ast | lsp+ast
	Note          string            `json:"note,omitempty"`
	OtherBranches []string          `json:"otherBranches,omitempty"`
	Definitions   []SymbolResult    `json:"definitions"`
	References    []SymbolReference `json:"references"`
	Importers     []string          `json:"importers"`
}

func isRepoMapExcluded(relPath, lang string) bool {
	switch lang {
	case "go", "typescript", "javascript", "python", "rust":
	default:
		return true
	}
	lower := strings.ToLower(relPath)
	base := path.Base(lower)
	if strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") || strings.HasPrefix(base, "test_") {
		return true
	}
	for _, seg := range strings.Split(lower, "/") {
		switch seg {
		case "locales", "locale", "testdata", "fixtures", "mocks", "__tests__", "tests", "docs", "paritytest":
			return true
		}
	}
	return false
}

// BuildRepoMap computes a personalized PageRank architectural map for (projectID, branch)
// and packs the highest-signal files and symbol signatures within maxTokens.
func (s *Store) BuildRepoMap(ctx context.Context, projectID, branch string, focusPaths []string, pathPrefix string, maxTokens int) (*RepoMapResult, error) {
	if maxTokens <= 0 {
		maxTokens = 2400
	}
	if maxTokens > 12000 {
		maxTokens = 12000
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}

	type fileMeta struct {
		path, lang, sha string
		lines           int
	}
	files := map[string]fileMeta{}
	fileOrder := []string{}

	rows, err := s.db.QueryContext(ctx,
		`SELECT path, language, line_count, indexed_sha FROM files
		 WHERE project_id = ? AND branch = ? AND language <> 'markdown'
		   AND (? = '' OR path LIKE ?)
		 ORDER BY path ASC`, projectID, br, pathPrefix, pathPrefix+"%")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var fm fileMeta
		if rows.Scan(&fm.path, &fm.lang, &fm.lines, &fm.sha) == nil {
			if isRepoMapExcluded(fm.path, fm.lang) {
				continue
			}
			files[fm.path] = fm
			fileOrder = append(fileOrder, fm.path)
		}
	}
	rows.Close()

	n := len(fileOrder)
	if n == 0 {
		return &RepoMapResult{
			ProjectID: projectID, Branch: br, SHA: sha, MaxTokens: maxTokens,
			Files: []RepoMapFile{}, MapText: "# Empty repository map (no indexed code files for branch)",
		}, nil
	}

	// Build weighted directed graph: outEdges[src][tgt] = weight
	outEdges := make(map[string]map[string]float64, n)
	inDeg := make(map[string]int, n)
	outDeg := make(map[string]int, n)
	addWeight := func(src, tgt string, w float64) {
		if src == tgt || files[src].path == "" || files[tgt].path == "" {
			return
		}
		if outEdges[src] == nil {
			outEdges[src] = map[string]float64{}
		}
		if outEdges[src][tgt] == 0 {
			outDeg[src]++
			inDeg[tgt]++
		}
		outEdges[src][tgt] += w
	}

	// 1. Import edges (weight 1.0)
	if erows, qerr := s.db.QueryContext(ctx,
		`SELECT source_path, target_path FROM code_edges
		 WHERE project_id = ? AND branch = ? AND kind = 'imports'`, projectID, br); qerr == nil {
		for erows.Next() {
			var src, tgt string
			if erows.Scan(&src, &tgt) == nil {
				addWeight(src, tgt, 1.0)
			}
		}
		erows.Close()
	}

	// 2. Map exported symbol names -> defining files (skip overly common names > 6 defs)
	symDefs := map[string][]string{}
	fileSyms := map[string][]string{}
	if srows, qerr := s.db.QueryContext(ctx,
		`SELECT file_path, name, kind, parent_name, signature, exported FROM symbols
		 WHERE project_id = ? AND branch = ? AND kind IN ('class','interface','struct','function','method','type')
		 ORDER BY exported DESC, start_line ASC`, projectID, br); qerr == nil {
		for srows.Next() {
			var fp, name, kind, parent, sig string
			var exp int
			if srows.Scan(&fp, &name, &kind, &parent, &sig, &exp) == nil {
				if files[fp].path == "" {
					continue
				}
				if exp != 0 && len(name) >= 3 {
					symDefs[name] = append(symDefs[name], fp)
				}
				if len(fileSyms[fp]) < 14 {
					label := trunc(sig, 88)
					if parent != "" && !strings.Contains(label, parent) {
						label = parent + "." + label
					}
					fileSyms[fp] = append(fileSyms[fp], label)
				}
			}
		}
		srows.Close()
	}

	// 3. Cross-file symbol reference edges (weight 1.5)
	if rrows, qerr := s.db.QueryContext(ctx,
		`SELECT file_path, target_name FROM symbol_refs
		 WHERE project_id = ? AND branch = ?`, projectID, br); qerr == nil {
		for rrows.Next() {
			var fp, tgtName string
			if rrows.Scan(&fp, &tgtName) == nil {
				defs := symDefs[tgtName]
				if len(defs) == 0 || len(defs) > 6 {
					continue
				}
				w := 1.5 / float64(len(defs))
				for _, defPath := range defs {
					addWeight(fp, defPath, w)
				}
			}
		}
		rrows.Close()
	}

	// Personalized restart vector (if focusPaths provided)
	focusSet := map[string]bool{}
	for _, fp := range focusPaths {
		fp = strings.TrimSpace(fp)
		if fp == "" {
			continue
		}
		if files[fp].path != "" {
			focusSet[fp] = true
		} else {
			// Prefix match if focusPath is a directory
			for _, candidate := range fileOrder {
				if strings.HasPrefix(candidate, fp) {
					focusSet[candidate] = true
				}
			}
		}
	}

	restart := make(map[string]float64, n)
	if len(focusSet) > 0 {
		baseShare := 0.25 / float64(n)
		focusShare := 0.75 / float64(len(focusSet))
		for _, p := range fileOrder {
			restart[p] = baseShare
			if focusSet[p] {
				restart[p] += focusShare
			}
		}
	} else {
		uniform := 1.0 / float64(n)
		for _, p := range fileOrder {
			restart[p] = uniform
		}
	}

	// Power iteration PageRank (d = 0.85, 22 iterations)
	const damping = 0.85
	rank := make(map[string]float64, n)
	for _, p := range fileOrder {
		rank[p] = restart[p]
	}
	for iter := 0; iter < 22; iter++ {
		next := make(map[string]float64, n)
		dangling := 0.0
		for _, p := range fileOrder {
			outs := outEdges[p]
			if len(outs) == 0 {
				dangling += rank[p]
				continue
			}
			totalW := 0.0
			for _, w := range outs {
				totalW += w
			}
			if totalW <= 0 {
				dangling += rank[p]
				continue
			}
			for tgt, w := range outs {
				next[tgt] += damping * rank[p] * (w / totalW)
			}
		}
		for _, p := range fileOrder {
			next[p] += (1.0-damping)*restart[p] + damping*dangling*restart[p]
		}
		rank = next
	}

	// Rank architectural modules higher than pure leaf utility sinks (out==0) and skip symbol-less files
	ranked := make([]RepoMapFile, 0, n)
	for _, p := range fileOrder {
		if len(fileSyms[p]) == 0 && !focusSet[p] {
			continue
		}
		fm := files[p]
		score := rank[p] * 1000.0
		if focusSet[p] {
			score *= 1.45
		}
		// Dampen pure sink utility files (heavily imported leaves with no outgoing domain edges)
		if outDeg[p] == 0 && inDeg[p] > 0 && !focusSet[p] {
			score *= 0.45
		} else if inDeg[p] > 0 && outDeg[p] > 0 {
			// Boost architectural connectors (both imported and orchestrating other modules)
			score *= 1.25
		}
		ranked = append(ranked, RepoMapFile{
			Path:      p,
			Language:  fm.lang,
			Rank:      math.Round(score*100) / 100,
			InDegree:  inDeg[p],
			OutDegree: outDeg[p],
			LineCount: fm.lines,
			SHA:       fm.sha,
			Symbols:   fileSyms[p],
		})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Rank != ranked[j].Rank {
			return ranked[i].Rank > ranked[j].Rank
		}
		return ranked[i].Path < ranked[j].Path
	})

	// Pack top files into token-budgeted text map
	maxChars := maxTokens * 4
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Repo Map · project=%s · branch=%s", projectID, br)
	if sha != "" {
		fmt.Fprintf(&sb, " @%s", sha)
	}
	fmt.Fprintf(&sb, " (%d code files)\n", n)

	included := make([]RepoMapFile, 0, 60)
	for _, rf := range ranked {
		var entry strings.Builder
		fmt.Fprintf(&entry, "\n%s (rank=%.2f, in=%d, out=%d, %dL)\n", rf.Path, rf.Rank, rf.InDegree, rf.OutDegree, rf.LineCount)
		maxSyms := 10
		if len(included) > 25 {
			maxSyms = 5
		}
		for i, sym := range rf.Symbols {
			if i >= maxSyms {
				fmt.Fprintf(&entry, "  … +%d more\n", len(rf.Symbols)-maxSyms)
				break
			}
			fmt.Fprintf(&entry, "  │ %s\n", sym)
		}
		if sb.Len()+entry.Len() > maxChars && len(included) >= 5 {
			break
		}
		sb.WriteString(entry.String())
		included = append(included, rf)
		if len(included) >= 80 {
			break
		}
	}

	mapText := sb.String()
	return &RepoMapResult{
		ProjectID:       projectID,
		Branch:          br,
		SHA:             sha,
		TotalFiles:      n,
		IncludedFiles:   len(included),
		EstimatedTokens: (len(mapText) + 3) / 4,
		MaxTokens:       maxTokens,
		FocusPaths:      focusPaths,
		Files:           included,
		MapText:         mapText,
	}, nil
}

// FindReferences returns symbol definitions, call/type/import references, and importers on (projectID, branch).
func (s *Store) FindReferences(ctx context.Context, projectID, branch, symbolName, pathPrefix string, limit int) (*ReferencesResult, error) {
	symbolName = strings.TrimSpace(symbolName)
	if symbolName == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	if limit <= 0 {
		limit = 80
	}
	if limit > 250 {
		limit = 250
	}

	// Support "Parent.Method" input by extracting base target name while keeping parent hint
	parentHint := ""
	targetName := symbolName
	if idx := strings.LastIndexByte(symbolName, '.'); idx != -1 {
		parentHint = symbolName[:idx]
		targetName = symbolName[idx+1:]
	}

	s.mu.Lock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}

	// 1. Definitions (exact-case first, fallback case-insensitive)
	defs := []SymbolResult{}
	queryDefs := func(caseInsensitive bool) {
		nameCond := "name = ?"
		parentCond := "(? = '' OR parent_name = ?)"
		if caseInsensitive {
			nameCond = "lower(name) = lower(?)"
			parentCond = "(? = '' OR lower(parent_name) = lower(?))"
		}
		if drows, err := s.db.QueryContext(ctx,
			`SELECT file_path, name, kind, parent_name, signature, start_line, end_line, exported
			 FROM symbols
			 WHERE project_id = ? AND branch = ? AND `+nameCond+`
			   AND `+parentCond+`
			   AND (? = '' OR file_path LIKE ?)
			 ORDER BY exported DESC, file_path ASC, start_line ASC
			 LIMIT 30`, projectID, br, targetName, parentHint, parentHint, pathPrefix, pathPrefix+"%"); err == nil {
			for drows.Next() {
				var r SymbolResult
				var exp int
				if drows.Scan(&r.FilePath, &r.Name, &r.Kind, &r.ParentName, &r.Signature, &r.StartLine, &r.EndLine, &exp) == nil {
					r.Exported = exp != 0
					r.Citation = fmt.Sprintf("%s:%d", r.FilePath, r.StartLine)
					if sha != "" {
						r.Citation += "@" + sha
					}
					defs = append(defs, r)
				}
			}
			drows.Close()
		}
	}
	queryDefs(false)
	if len(defs) == 0 {
		queryDefs(true)
	}

	// 2. Reverse importers & package/language scope of defining files
	importersSet := map[string]bool{}
	importers := []string{}
	allowedDirs := map[string]bool{}
	allowedLangs := map[string]bool{}
	defFiles := map[string]bool{}
	langFamily := func(lang string) string {
		if lang == "typescript" || lang == "javascript" {
			return "js_ts"
		}
		return lang
	}
	for _, d := range defs {
		defFiles[d.FilePath] = true
		dir := path.Dir(d.FilePath)
		allowedDirs[dir] = true
		allowedLangs[langFamily(detectLanguage(d.FilePath))] = true
		// Match imports targeting either this exact file or any sibling file in the same Go package directory
		dirLike := dir + "/%"
		if dir == "." {
			dirLike = "%"
		}
		if irows, err := s.db.QueryContext(ctx,
			`SELECT DISTINCT source_path FROM code_edges
			 WHERE project_id = ? AND branch = ? AND kind = 'imports'
			   AND (target_path = ? OR (? = 'go' AND target_path LIKE ? AND target_path NOT LIKE ?))
			 ORDER BY source_path ASC`,
			projectID, br, d.FilePath, detectLanguage(d.FilePath), dirLike, dir+"/%/%"); err == nil {
			for irows.Next() {
				var src string
				if irows.Scan(&src) == nil && !importersSet[src] {
					importersSet[src] = true
					importers = append(importers, src)
				}
			}
			irows.Close()
		}
	}
	sort.Strings(importers)

	// 3. References from symbol_refs scoped by definition language + package + importers
	refs := []SymbolReference{}
	refMatchCond := "target_name = ?"
	if len(defs) == 0 {
		refMatchCond = "lower(target_name) = lower(?)"
	}
	if rrows, err := s.db.QueryContext(ctx,
		`SELECT file_path, enclosing_symbol, qualifier, kind, line
		 FROM symbol_refs
		 WHERE project_id = ? AND branch = ? AND `+refMatchCond+`
		   AND (? = '' OR file_path LIKE ?)
		 ORDER BY file_path ASC, line ASC
		 LIMIT ?`, projectID, br, targetName, pathPrefix, pathPrefix+"%", limit*4); err == nil {
		for rrows.Next() {
			var ref SymbolReference
			if rrows.Scan(&ref.FilePath, &ref.EnclosingSymbol, &ref.Qualifier, &ref.Kind, &ref.Line) == nil {
				if len(defs) > 0 {
					// Keep only same language family
					if !allowedLangs[langFamily(detectLanguage(ref.FilePath))] {
						continue
					}
					// Keep only defining files, same-package siblings, or files importing the defining package/file
					if !defFiles[ref.FilePath] && !allowedDirs[path.Dir(ref.FilePath)] && !importersSet[ref.FilePath] {
						continue
					}
				}
				ref.Citation = fmt.Sprintf("%s:%d", ref.FilePath, ref.Line)
				if sha != "" {
					ref.Citation += "@" + sha
				}
				refs = append(refs, ref)
				if len(refs) >= limit {
					break
				}
			}
		}
		rrows.Close()
	}

	fileLinesCache := map[string][]string{}
	getLineText := func(fp string, ln int) string {
		lines, ok := fileLinesCache[fp]
		if !ok {
			var content string
			if s.db.QueryRowContext(ctx,
				`SELECT COALESCE(NULLIF(f.content, ''), b.content, '')
				 FROM files f LEFT JOIN blobs b ON f.blob_sha = b.blob_sha
				 WHERE f.project_id = ? AND f.branch = ? AND f.path = ?`,
				projectID, br, fp).Scan(&content) == nil {
				lines = strings.Split(content, "\n")
			}
			fileLinesCache[fp] = lines
		}
		if ln >= 1 && ln <= len(lines) {
			return trunc(strings.TrimSpace(lines[ln-1]), 200)
		}
		return ""
	}
	for i := range refs {
		refs[i].Text = getLineText(refs[i].FilePath, refs[i].Line)
	}

	sourceKind := "name-only"
	if len(defs) > 0 {
		if allowedLangs["go"] && len(allowedLangs) == 1 {
			sourceKind = "go-ast"
		} else {
			sourceKind = "regex"
		}
	}

	// 4. Diagnostic hints when symbol is missing on this branch or has no indexed references
	var otherBranches []string
	var note string
	if len(defs) == 0 {
		if brows, berr := s.db.QueryContext(ctx,
			`SELECT DISTINCT branch FROM symbols
			 WHERE project_id = ? AND branch <> ? AND lower(name) = lower(?)
			 ORDER BY branch ASC`, projectID, br, targetName); berr == nil {
			for brows.Next() {
				var ob string
				if brows.Scan(&ob) == nil && ob != "" {
					otherBranches = append(otherBranches, ob)
				}
			}
			brows.Close()
		}
		if len(otherBranches) > 0 {
			note = fmt.Sprintf("Symbol %q not found on branch %q; found on indexed branches: %s", symbolName, br, strings.Join(otherBranches, ", "))
		} else if len(refs) == 0 {
			note = fmt.Sprintf("Symbol %q not found in index on branch %q (may be untracked, unindexed, or defined externally).", symbolName, br)
		}
	} else if len(refs) == 0 {
		note = fmt.Sprintf("Definition found on branch %q, but 0 references were found in defining package or importers (dynamic dispatch, interface call, or unused).", br)
	}
	s.mu.Unlock()

	return &ReferencesResult{
		ProjectID:     projectID,
		Branch:        br,
		Symbol:        symbolName,
		Source:        sourceKind,
		Note:          note,
		OtherBranches: otherBranches,
		Definitions:   defs,
		References:    refs,
		Importers:     importers,
	}, nil
}

// BuildCallGraph builds an interactive React Flow caller/callee graph centered on symbolName.
func (s *Store) BuildCallGraph(ctx context.Context, projectID, branch, symbolName string, depth, maxNodes int) (*ReactFlowGraph, error) {
	symbolName = strings.TrimSpace(symbolName)
	if symbolName == "" {
		return &ReactFlowGraph{
			Direction: "LR",
			Nodes:     []FlowNode{{ID: "empty", Label: "Wpisz nazwę symbolu, aby zbudować graf wywołań", Kind: "note"}},
			Edges:     []FlowEdge{},
		}, nil
	}
	if depth <= 0 {
		depth = 2
	}
	if depth > 3 {
		depth = 3
	}
	if maxNodes <= 0 {
		maxNodes = 40
	}
	if maxNodes > 90 {
		maxNodes = 90
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}

	baseSym := symbolName
	if idx := strings.LastIndexByte(symbolName, '.'); idx != -1 {
		baseSym = symbolName[idx+1:]
	}

	// Build lookup of known symbols on this branch for resolving callees & callers
	type symMeta struct {
		file, name, parent, kind, sig string
		line                          int
	}
	byName := map[string][]symMeta{}
	byFull := map[string]symMeta{}
	if srows, err := s.db.QueryContext(ctx,
		`SELECT file_path, name, parent_name, kind, signature, start_line
		 FROM symbols
		 WHERE project_id = ? AND branch = ? AND kind IN ('function','method','class','struct','interface')`,
		projectID, br); err == nil {
		for srows.Next() {
			var sm symMeta
			if srows.Scan(&sm.file, &sm.name, &sm.parent, &sm.kind, &sm.sig, &sm.line) == nil {
				byName[strings.ToLower(sm.name)] = append(byName[strings.ToLower(sm.name)], sm)
				full := sm.name
				if sm.parent != "" {
					full = sm.parent + "." + sm.name
				}
				byFull[strings.ToLower(full)] = sm
			}
		}
		srows.Close()
	}

	nodes := []FlowNode{}
	nodeSet := map[string]bool{}
	edges := []FlowEdge{}
	edgeSet := map[string]bool{}

	addNode := func(id, label, subtitle, kind, badge string, ref *CodeRef) bool {
		if nodeSet[id] {
			return true
		}
		if len(nodes) >= maxNodes {
			return false
		}
		nodeSet[id] = true
		nodes = append(nodes, FlowNode{
			ID: id, Label: label, Subtitle: subtitle, Kind: kind, Badge: badge, CodeRef: ref,
		})
		return true
	}
	addEdge := func(src, tgt, label, kind string) {
		if !nodeSet[src] || !nodeSet[tgt] || src == tgt {
			return
		}
		k := src + "->" + tgt
		if edgeSet[k] {
			return
		}
		edgeSet[k] = true
		edges = append(edges, FlowEdge{ID: k, Source: src, Target: tgt, Label: label, Kind: kind})
	}

	// Center node(s)
	centerDefs := byName[strings.ToLower(baseSym)]
	centerIDs := []string{}
	centerNames := []string{}
	if len(centerDefs) == 0 {
		cid := "sym:" + symbolName
		addNode(cid, symbolName, br, "service", "cel", nil)
		centerIDs = append(centerIDs, cid)
		centerNames = append(centerNames, baseSym)
	} else {
		for i, d := range centerDefs {
			if i >= 4 {
				break
			}
			full := d.name
			if d.parent != "" {
				full = d.parent + "." + d.name
			}
			cid := d.file + "::" + full
			addNode(cid, full, fmt.Sprintf("%s:%d", d.file, d.line), "service", "cel",
				&CodeRef{Path: d.file, StartLine: d.line, Symbol: full, SHA: sha})
			centerIDs = append(centerIDs, cid)
			centerNames = append(centerNames, full)
			if full != d.name {
				centerNames = append(centerNames, d.name)
			}
		}
	}

	// BFS incoming callers (up to `depth` hops)
	type frontierItem struct {
		nodeID  string
		symName string
	}
	callerFrontier := make([]frontierItem, 0, len(centerIDs))
	for i, cid := range centerIDs {
		nm := baseSym
		if i < len(centerDefs) {
			nm = centerDefs[i].name
		}
		callerFrontier = append(callerFrontier, frontierItem{nodeID: cid, symName: nm})
	}

	for hop := 0; hop < depth && len(callerFrontier) > 0 && len(nodes) < maxNodes; hop++ {
		var nextFrontier []frontierItem
		for _, cur := range callerFrontier {
			rows, err := s.db.QueryContext(ctx,
				`SELECT file_path, enclosing_symbol, kind, MIN(line)
				 FROM symbol_refs
				 WHERE project_id = ? AND branch = ? AND lower(target_name) = lower(?)
				 GROUP BY file_path, enclosing_symbol, kind
				 ORDER BY file_path ASC LIMIT 18`, projectID, br, cur.symName)
			if err != nil {
				continue
			}
			for rows.Next() {
				var fp, enc, rk string
				var ln int
				if rows.Scan(&fp, &enc, &rk, &ln) != nil {
					continue
				}
				label := enc
				if label == "" {
					label = path.Base(fp)
				}
				nid := fp + "::" + label
				if addNode(nid, label, fmt.Sprintf("%s:%d", fp, ln), "step", "caller",
					&CodeRef{Path: fp, StartLine: ln, Symbol: enc, SHA: sha}) {
					addEdge(nid, cur.nodeID, rk, "calls")
					if enc != "" {
						shortEnc := enc
						if idx := strings.LastIndexByte(enc, '.'); idx != -1 {
							shortEnc = enc[idx+1:]
						}
						nextFrontier = append(nextFrontier, frontierItem{nodeID: nid, symName: shortEnc})
					}
				}
			}
			rows.Close()
		}
		callerFrontier = nextFrontier
	}

	// Outgoing callees from center symbol(s)
	for i, cid := range centerIDs {
		if len(nodes) >= maxNodes {
			break
		}
		var encFilter, fileFilter string
		if i < len(centerDefs) {
			d := centerDefs[i]
			fileFilter = d.file
			encFilter = d.name
			if d.parent != "" {
				encFilter = d.parent + "." + d.name
			}
		} else {
			encFilter = symbolName
		}
		rows, err := s.db.QueryContext(ctx,
			`SELECT target_name, qualifier, kind, MIN(line)
			 FROM symbol_refs
			 WHERE project_id = ? AND branch = ? AND lower(enclosing_symbol) = lower(?)
			   AND (? = '' OR file_path = ?)
			 GROUP BY target_name, qualifier, kind
			 ORDER BY MIN(line) ASC LIMIT 18`, projectID, br, encFilter, fileFilter, fileFilter)
		if err != nil {
			continue
		}
		for rows.Next() {
			var tgt, qual, rk string
			var ln int
			if rows.Scan(&tgt, &qual, &rk, &ln) != nil {
				continue
			}
			// Prefer resolving to an indexed symbol definition in this branch
			resolvedList := byName[strings.ToLower(tgt)]
			if len(resolvedList) > 0 {
				rd := resolvedList[0]
				full := rd.name
				if rd.parent != "" {
					full = rd.parent + "." + rd.name
				}
				nid := rd.file + "::" + full
				if addNode(nid, full, fmt.Sprintf("%s:%d", rd.file, rd.line), "class", rd.kind,
					&CodeRef{Path: rd.file, StartLine: rd.line, Symbol: full, SHA: sha}) {
					addEdge(cid, nid, rk, "calls")
				}
			} else if qual != "" {
				lbl := qual + "." + tgt
				nid := "ext:" + lbl
				if addNode(nid, lbl, "zewnętrzne / metoda", "module", rk,
					&CodeRef{Path: fileFilter, StartLine: ln, SHA: sha}) {
					addEdge(cid, nid, rk, "depends")
				}
			}
		}
		rows.Close()
	}

	return &ReactFlowGraph{Direction: "LR", Nodes: nodes, Edges: edges}, nil
}
