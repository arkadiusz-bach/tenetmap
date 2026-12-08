package atlas

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// IndexedFileEntry is a lightweight file row for the Code Tree and Wiki views.
type IndexedFileEntry struct {
	Path      string `json:"path"`
	Language  string `json:"language"`
	LineCount int    `json:"lineCount"`
	SizeBytes int64  `json:"sizeBytes"`
	SHA       string `json:"sha"`
}

// FileContentDTO returns full file text for the Code Tree and Wiki reader.
type FileContentDTO struct {
	Path      string `json:"path"`
	Branch    string `json:"branch,omitempty"`
	Language  string `json:"language"`
	LineCount int    `json:"lineCount"`
	SHA       string `json:"sha"`
	Content   string `json:"content"`
}

// CodeMatch is one line match from SearchCode.
type CodeMatch struct {
	Path     string `json:"path"`
	Branch   string `json:"branch,omitempty"`
	Line     int    `json:"line"`
	Text     string `json:"text"`
	Language string `json:"language"`
	SHA      string `json:"sha"`
	Citation string `json:"citation"`
}

// SymbolResult is one symbol returned by FindSymbols or FileOutline.
type SymbolResult struct {
	FilePath   string `json:"filePath"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	ParentName string `json:"parentName,omitempty"`
	Signature  string `json:"signature"`
	StartLine  int    `json:"startLine"`
	EndLine    int    `json:"endLine"`
	Exported   bool   `json:"exported"`
	Citation   string `json:"citation"`
}

// FileOutlineDTO lists symbols and internal import relationships for one file.
type FileOutlineDTO struct {
	Path       string         `json:"path"`
	Branch     string         `json:"branch,omitempty"`
	Language   string         `json:"language"`
	LineCount  int            `json:"lineCount"`
	SHA        string         `json:"sha"`
	Symbols    []SymbolResult `json:"symbols"`
	Imports    []string       `json:"imports"`
	ImportedBy []string       `json:"importedBy"`
}

// CodeSliceDTO is a bounded numbered snippet with exact SHA citation.
type CodeSliceDTO struct {
	Path       string `json:"path"`
	Branch     string `json:"branch,omitempty"`
	Language   string `json:"language"`
	SHA        string `json:"sha"`
	StartLine  int    `json:"startLine"`
	EndLine    int    `json:"endLine"`
	TotalLines int    `json:"totalLines"`
	Citation   string `json:"citation"`
	Code       string `json:"code"`
}

// FlowNode & FlowEdge match the React Flow viewer contract.
type FlowNode struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Subtitle    string   `json:"subtitle,omitempty"`
	Kind        string   `json:"kind"`
	Group       string   `json:"group,omitempty"`
	Description string   `json:"description,omitempty"`
	Badge       string   `json:"badge,omitempty"`
	Fields      []string `json:"fields,omitempty"`
	Methods     []string `json:"methods,omitempty"`
	CodeRef     *CodeRef `json:"codeRef,omitempty"`
}

type FlowEdge struct {
	ID     string `json:"id,omitempty"`
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label,omitempty"`
	Kind   string `json:"kind"`
}

type ReactFlowGraph struct {
	Direction string     `json:"direction"`
	Nodes     []FlowNode `json:"nodes"`
	Edges     []FlowEdge `json:"edges"`
}

type ClassDiagramResult struct {
	Graph   ReactFlowGraph `json:"graph"`
	Mermaid string         `json:"mermaid"`
}

// ListFiles lists indexed files on the project's default branch.
func (s *Store) ListFiles(ctx context.Context, projectID, pathPrefix, language string) ([]IndexedFileEntry, error) {
	return s.ListFilesOnBranch(ctx, projectID, "", pathPrefix, language)
}

// ListFilesOnBranch lists indexed files (without body) on a specific branch.
func (s *Store) ListFilesOnBranch(ctx context.Context, projectID, branch, pathPrefix, language string) ([]IndexedFileEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	clauses := []string{"project_id = ?", "branch = ?"}
	args := []any{projectID, br}
	if pathPrefix != "" {
		clauses = append(clauses, "path LIKE ?")
		args = append(args, pathPrefix+"%")
	}
	if language != "" {
		clauses = append(clauses, "language = ?")
		args = append(args, language)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT path, language, line_count, size_bytes, indexed_sha FROM files WHERE `+strings.Join(clauses, " AND ")+` ORDER BY path ASC`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IndexedFileEntry{}
	for rows.Next() {
		var f IndexedFileEntry
		if err := rows.Scan(&f.Path, &f.Language, &f.LineCount, &f.SizeBytes, &f.SHA); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetFileContent returns full content for an indexed file on the default branch.
func (s *Store) GetFileContent(ctx context.Context, projectID, relPath string) (*FileContentDTO, error) {
	return s.GetFileContentOnBranch(ctx, projectID, "", relPath)
}

// GetFileContentOnBranch returns full content for an indexed file on a specific branch.
func (s *Store) GetFileContentOnBranch(ctx context.Context, projectID, branch, relPath string) (*FileContentDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	var f FileContentDTO
	f.Branch = br
	err := s.db.QueryRowContext(ctx,
		`SELECT f.path, f.language, f.line_count, f.indexed_sha,
		        COALESCE(NULLIF(f.content, ''), b.content, '')
		 FROM files f LEFT JOIN blobs b ON f.blob_sha = b.blob_sha
		 WHERE f.project_id = ? AND f.branch = ? AND f.path = ?`,
		projectID, br, relPath).Scan(&f.Path, &f.Language, &f.LineCount, &f.SHA, &f.Content)
	if err != nil {
		return nil, fmt.Errorf("file %q not indexed in project %q (branch %q)", relPath, projectID, br)
	}
	return &f, nil
}

// SearchCode performs literal or regex search on the default branch.
func (s *Store) SearchCode(ctx context.Context, projectID, query string, isRegex bool, pathPrefix, language string, limit int) ([]CodeMatch, error) {
	return s.SearchCodeOnBranch(ctx, projectID, "", query, isRegex, pathPrefix, language, limit)
}

// SearchCodeOnBranch performs FTS5-accelerated literal search or regex search on a specific branch.
func (s *Store) SearchCodeOnBranch(ctx context.Context, projectID, branch, query string, isRegex bool, pathPrefix, language string, limit int) ([]CodeMatch, error) {
	if strings.TrimSpace(query) == "" {
		return []CodeMatch{}, nil
	}
	if limit <= 0 {
		limit = 40
	}
	if limit > 200 {
		limit = 200
	}
	pat := query
	if !isRegex {
		pat = regexp.QuoteMeta(query)
	}
	re, err := regexp.Compile("(?i)" + pat)
	if err != nil {
		return nil, fmt.Errorf("invalid pattern: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)

	clauses := []string{"f.project_id = ?", "f.branch = ?"}
	args := []any{projectID, br}
	if pathPrefix != "" {
		clauses = append(clauses, "f.path LIKE ?")
		args = append(args, pathPrefix+"%")
	}
	if language != "" {
		clauses = append(clauses, "f.language = ?")
		args = append(args, language)
	}
	// Exact substring filter in SQLite for literal queries: zero missed substrings (unlike FTS prefix-only)
	// while avoiding loading non-matching file bodies into Go.
	if !isRegex {
		clauses = append(clauses, "instr(lower(COALESCE(NULLIF(f.content, ''), b.content, '')), lower(?)) > 0")
		args = append(args, query)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT f.path, f.language, f.indexed_sha,
		        COALESCE(NULLIF(f.content, ''), b.content, '')
		 FROM files f LEFT JOIN blobs b ON f.blob_sha = b.blob_sha
		 WHERE `+strings.Join(clauses, " AND ")+` ORDER BY f.path ASC`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matches := []CodeMatch{}
	for rows.Next() {
		var p, lang, sha, content string
		if err := rows.Scan(&p, &lang, &sha, &content); err != nil {
			return nil, err
		}
		for i, line := range strings.Split(content, "\n") {
			if re.MatchString(line) {
				ln := i + 1
				cit := fmt.Sprintf("%s:%d", p, ln)
				if sha != "" {
					cit += "@" + sha
				}
				matches = append(matches, CodeMatch{
					Path: p, Branch: br, Line: ln, Text: trunc(strings.TrimSpace(line), 220),
					Language: lang, SHA: sha, Citation: cit,
				})
				if len(matches) >= limit {
					return matches, nil
				}
			}
		}
	}
	return matches, rows.Err()
}

// FindSymbols queries indexed AST symbols on the default branch.
func (s *Store) FindSymbols(ctx context.Context, projectID, query, kind, pathPrefix string, exportedOnly bool, limit int) ([]SymbolResult, error) {
	return s.FindSymbolsOnBranch(ctx, projectID, "", query, kind, pathPrefix, exportedOnly, limit)
}

// FindSymbolsOnBranch queries indexed AST symbols on a specific branch.
func (s *Store) FindSymbolsOnBranch(ctx context.Context, projectID, branch, query, kind, pathPrefix string, exportedOnly bool, limit int) ([]SymbolResult, error) {
	if limit <= 0 {
		limit = 60
	}
	if limit > 250 {
		limit = 250
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}
	clauses := []string{"project_id = ?", "branch = ?"}
	args := []any{projectID, br}
	if query != "" {
		clauses = append(clauses, "(name LIKE ? OR signature LIKE ? OR parent_name LIKE ?)")
		args = append(args, "%"+query+"%", "%"+query+"%", "%"+query+"%")
	}
	if kind != "" {
		clauses = append(clauses, "kind = ?")
		args = append(args, kind)
	}
	if pathPrefix != "" {
		clauses = append(clauses, "file_path LIKE ?")
		args = append(args, pathPrefix+"%")
	}
	if exportedOnly {
		clauses = append(clauses, "exported = 1")
	}
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx,
		`SELECT file_path, name, kind, parent_name, signature, start_line, end_line, exported
		 FROM symbols WHERE `+strings.Join(clauses, " AND ")+`
		 ORDER BY exported DESC, file_path ASC, start_line ASC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SymbolResult{}
	for rows.Next() {
		var r SymbolResult
		var exp int
		if err := rows.Scan(&r.FilePath, &r.Name, &r.Kind, &r.ParentName, &r.Signature, &r.StartLine, &r.EndLine, &exp); err != nil {
			return nil, err
		}
		r.Exported = exp != 0
		r.Citation = fmt.Sprintf("%s:%d", r.FilePath, r.StartLine)
		if sha != "" {
			r.Citation += "@" + sha
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetFileOutline returns symbols, imports, and reverse imports for one file on the default branch.
func (s *Store) GetFileOutline(ctx context.Context, projectID, relPath string) (*FileOutlineDTO, error) {
	return s.GetFileOutlineOnBranch(ctx, projectID, "", relPath)
}

// GetFileOutlineOnBranch returns symbols, imports, and reverse imports for one file on a specific branch.
func (s *Store) GetFileOutlineOnBranch(ctx context.Context, projectID, branch, relPath string) (*FileOutlineDTO, error) {
	s.mu.Lock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	var out FileOutlineDTO
	out.Branch = br
	err := s.db.QueryRowContext(ctx,
		`SELECT path, language, line_count, indexed_sha FROM files WHERE project_id = ? AND branch = ? AND path = ?`,
		projectID, br, relPath).Scan(&out.Path, &out.Language, &out.LineCount, &out.SHA)
	if err != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("file %q not indexed in project %q (branch %q)", relPath, projectID, br)
	}

	out.Imports = []string{}
	if rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT target_path FROM code_edges WHERE project_id = ? AND branch = ? AND source_path = ? AND kind = 'imports' ORDER BY target_path`,
		projectID, br, relPath); err == nil {
		for rows.Next() {
			var t string
			if rows.Scan(&t) == nil {
				out.Imports = append(out.Imports, t)
			}
		}
		rows.Close()
	}

	out.ImportedBy = []string{}
	if rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT source_path FROM code_edges WHERE project_id = ? AND branch = ? AND target_path = ? AND kind = 'imports' ORDER BY source_path`,
		projectID, br, relPath); err == nil {
		for rows.Next() {
			var src string
			if rows.Scan(&src) == nil {
				out.ImportedBy = append(out.ImportedBy, src)
			}
		}
		rows.Close()
	}
	s.mu.Unlock()

	syms, err := s.FindSymbolsOnBranch(ctx, projectID, br, "", "", relPath, false, 250)
	if err != nil {
		return nil, err
	}
	out.Symbols = []SymbolResult{}
	for _, sym := range syms {
		if sym.FilePath == relPath {
			out.Symbols = append(out.Symbols, sym)
		}
	}
	return &out, nil
}

// GetCodeSlice reads a bounded range of lines on the default branch.
func (s *Store) GetCodeSlice(ctx context.Context, projectID, relPath string, startLine, endLine int) (*CodeSliceDTO, error) {
	return s.GetCodeSliceOnBranch(ctx, projectID, "", relPath, startLine, endLine)
}

// GetCodeSliceOnBranch reads a bounded range of lines with exact SHA citation on a specific branch.
// It reads strictly from the indexed branch snapshot so citations path:line@sha are always reproducible
// and excluded/secret files (e.g. .env) can never leak from the local worktree.
func (s *Store) GetCodeSliceOnBranch(ctx context.Context, projectID, branch, relPath string, startLine, endLine int) (*CodeSliceDTO, error) {
	s.mu.Lock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	var content, lang, sha string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(NULLIF(f.content, ''), b.content, ''), f.language, f.indexed_sha
		 FROM files f LEFT JOIN blobs b ON f.blob_sha = b.blob_sha
		 WHERE f.project_id = ? AND f.branch = ? AND f.path = ?`,
		projectID, br, relPath).Scan(&content, &lang, &sha)
	s.mu.Unlock()

	if err != nil {
		return nil, fmt.Errorf("file %q not indexed on branch %q", relPath, br)
	}

	lines := strings.Split(content, "\n")
	if startLine < 1 {
		startLine = 1
	}
	if endLine < startLine {
		endLine = startLine + 75
	}
	if endLine > startLine+250 {
		endLine = startLine + 250
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}
	if startLine > len(lines) {
		startLine = len(lines)
	}

	var sb strings.Builder
	for i := startLine; i <= endLine; i++ {
		if i > startLine {
			sb.WriteByte('\n')
		}
		fmt.Fprintf(&sb, "%4d | %s", i, lines[i-1])
	}
	cit := fmt.Sprintf("%s:%d-%d", relPath, startLine, endLine)
	if sha != "" {
		cit += "@" + sha
	}
	return &CodeSliceDTO{
		Path: relPath, Branch: br, Language: lang, SHA: sha,
		StartLine: startLine, EndLine: endLine, TotalLines: len(lines),
		Citation: cit, Code: sb.String(),
	}, nil
}

// BuildDependencyGraph generates a ReactFlow graph of internal imports on the default branch.
func (s *Store) BuildDependencyGraph(ctx context.Context, projectID, pathPrefix string, maxNodes int) (*ReactFlowGraph, error) {
	return s.BuildDependencyGraphOnBranch(ctx, projectID, "", pathPrefix, maxNodes)
}

// BuildDependencyGraphOnBranch generates a ReactFlow graph of internal imports on a specific branch.
func (s *Store) BuildDependencyGraphOnBranch(ctx context.Context, projectID, branch, pathPrefix string, maxNodes int) (*ReactFlowGraph, error) {
	if maxNodes <= 0 {
		maxNodes = 40
	}
	if maxNodes > 120 {
		maxNodes = 120
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT source_path, target_path FROM code_edges
		 WHERE project_id = ? AND branch = ? AND kind = 'imports'
		   AND (? = '' OR source_path LIKE ? OR target_path LIKE ?)`,
		projectID, br, pathPrefix, pathPrefix+"%", pathPrefix+"%")
	if err != nil {
		return nil, err
	}
	type pair struct{ src, tgt string }
	var pairs []pair
	degree := map[string]int{}
	for rows.Next() {
		var p pair
		if rows.Scan(&p.src, &p.tgt) == nil {
			pairs = append(pairs, p)
			degree[p.src]++
			degree[p.tgt]++
		}
	}
	rows.Close()

	type ranked struct {
		path string
		deg  int
	}
	list := make([]ranked, 0, len(degree))
	for p, d := range degree {
		list = append(list, ranked{p, d})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].deg != list[j].deg {
			return list[i].deg > list[j].deg
		}
		return list[i].path < list[j].path
	})
	if len(list) > maxNodes {
		list = list[:maxNodes]
	}
	selected := map[string]bool{}
	nodes := make([]FlowNode, 0, len(list))
	for _, item := range list {
		selected[item.path] = true
		var methods []string
		if srows, err := s.db.QueryContext(ctx,
			`SELECT kind, name FROM symbols WHERE project_id = ? AND branch = ? AND file_path = ? AND kind IN ('class','interface','struct','function') AND exported = 1 LIMIT 4`,
			projectID, br, item.path); err == nil {
			for srows.Next() {
				var k, n string
				if srows.Scan(&k, &n) == nil {
					methods = append(methods, k+" "+n)
				}
			}
			srows.Close()
		}
		dir := path.Dir(item.path)
		if dir == "." {
			dir = ""
		}
		nodes = append(nodes, FlowNode{
			ID:       item.path,
			Label:    path.Base(item.path),
			Subtitle: dir,
			Kind:     "module",
			Group:    strings.Split(item.path, "/")[0],
			Badge:    fmt.Sprintf("%d", item.deg),
			Methods:  methods,
			CodeRef:  &CodeRef{Path: item.path, StartLine: 1, SHA: sha},
		})
	}

	seenEdge := map[string]bool{}
	edges := []FlowEdge{}
	for _, p := range pairs {
		if !selected[p.src] || !selected[p.tgt] {
			continue
		}
		k := p.src + "->" + p.tgt
		if seenEdge[k] {
			continue
		}
		seenEdge[k] = true
		edges = append(edges, FlowEdge{ID: k, Source: p.src, Target: p.tgt, Kind: "depends"})
	}

	if len(nodes) == 0 {
		nodes = []FlowNode{{
			ID:          "empty",
			Label:       "Brak krawędzi importów dla wybranego filtra",
			Kind:        "note",
			Description: fmt.Sprintf("Filtr: '%s' · gałąź: %s", pathPrefix, br),
		}}
	}
	return &ReactFlowGraph{Direction: "LR", Nodes: nodes, Edges: edges}, nil
}

var mermaidSafeRe = regexp.MustCompile(`[^A-Za-z0-9_]`)

// BuildClassDiagram builds both a ReactFlow UML diagram and Mermaid classDiagram on the default branch.
func (s *Store) BuildClassDiagram(ctx context.Context, projectID, pathPrefix string, maxNodes int) (*ClassDiagramResult, error) {
	return s.BuildClassDiagramOnBranch(ctx, projectID, "", pathPrefix, maxNodes)
}

// BuildClassDiagramOnBranch builds both a ReactFlow UML diagram and Mermaid classDiagram on a specific branch.
func (s *Store) BuildClassDiagramOnBranch(ctx context.Context, projectID, branch, pathPrefix string, maxNodes int) (*ClassDiagramResult, error) {
	if maxNodes <= 0 {
		maxNodes = 28
	}
	if maxNodes > 80 {
		maxNodes = 80
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	sha := ""
	if cfg != nil {
		sha = cfg.LastIndexedSHA
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT file_path, name, kind, start_line, end_line
		 FROM symbols
		 WHERE project_id = ? AND branch = ? AND kind IN ('class','interface','struct')
		   AND (? = '' OR file_path LIKE ?)
		 ORDER BY exported DESC, file_path ASC, start_line ASC
		 LIMIT ?`, projectID, br, pathPrefix, pathPrefix+"%", maxNodes)
	if err != nil {
		return nil, err
	}

	type typeRow struct {
		file, name, kind string
		start, end       int
	}
	var types []typeRow
	for rows.Next() {
		var tr typeRow
		if rows.Scan(&tr.file, &tr.name, &tr.kind, &tr.start, &tr.end) == nil {
			types = append(types, tr)
		}
	}
	rows.Close()

	nameToID := map[string]string{}
	nodeSet := map[string]bool{}
	nodes := make([]FlowNode, 0, len(types))
	mmd := []string{"classDiagram"}

	for _, tr := range types {
		nid := tr.file + "::" + tr.name
		nameToID[tr.name] = nid
		nodeSet[nid] = true

		var fields, methods []string
		if mrows, err := s.db.QueryContext(ctx,
			`SELECT kind, signature FROM symbols WHERE project_id = ? AND branch = ? AND file_path = ? AND parent_name = ? ORDER BY kind ASC, start_line ASC LIMIT 12`,
			projectID, br, tr.file, tr.name); err == nil {
			for mrows.Next() {
				var mk, msig string
				if mrows.Scan(&mk, &msig) == nil {
					if mk == "field" {
						fields = append(fields, msig)
					} else {
						methods = append(methods, msig)
					}
				}
			}
			mrows.Close()
		}

		nodes = append(nodes, FlowNode{
			ID:       nid,
			Label:    tr.name,
			Subtitle: tr.file,
			Kind:     tr.kind,
			Group:    strings.Split(tr.file, "/")[0],
			Badge:    tr.kind,
			Fields:   fields,
			Methods:  methods,
			CodeRef:  &CodeRef{Path: tr.file, StartLine: tr.start, EndLine: tr.end, Symbol: tr.name, SHA: sha},
		})

		safe := mermaidSafeRe.ReplaceAllString(tr.name, "_")
		mmd = append(mmd, "  class "+safe+" {")
		if tr.kind == "interface" || tr.kind == "struct" {
			mmd = append(mmd, "    <<"+tr.kind+">>")
		}
		for i, f := range fields {
			if i >= 6 {
				break
			}
			mmd = append(mmd, "    "+trunc(strings.NewReplacer("{", "", "}", "", "<", "", ">", "", "`", "").Replace(f), 60))
		}
		for i, m := range methods {
			if i >= 6 {
				break
			}
			mmd = append(mmd, "    "+trunc(strings.NewReplacer("{", "", "}", "", "<", "", ">", "", "`", "").Replace(m), 60))
		}
		mmd = append(mmd, "  }")
	}

	edges := []FlowEdge{}
	if erows, err := s.db.QueryContext(ctx,
		`SELECT source_path, source_symbol, target_symbol, kind FROM code_edges
		 WHERE project_id = ? AND branch = ? AND kind IN ('extends','implements')
		   AND (? = '' OR source_path LIKE ?)`, projectID, br, pathPrefix, pathPrefix+"%"); err == nil {
		for erows.Next() {
			var sp, ss, ts, ek string
			if erows.Scan(&sp, &ss, &ts, &ek) == nil {
				srcID := sp + "::" + ss
				tgtID := nameToID[ts]
				if tgtID == "" || !nodeSet[srcID] {
					continue
				}
				edges = append(edges, FlowEdge{
					ID: srcID + "-" + ek + "-" + tgtID, Source: srcID, Target: tgtID, Label: ek, Kind: ek,
				})
				sSafe := mermaidSafeRe.ReplaceAllString(ss, "_")
				tSafe := mermaidSafeRe.ReplaceAllString(ts, "_")
				if ek == "implements" {
					mmd = append(mmd, "  "+tSafe+" <|.. "+sSafe)
				} else {
					mmd = append(mmd, "  "+tSafe+" <|-- "+sSafe)
				}
			}
		}
		erows.Close()
	}

	if len(nodes) == 0 {
		nodes = []FlowNode{{
			ID:          "empty",
			Label:       "Brak klas / structów / interfejsów dla wybranego filtra",
			Kind:        "note",
			Description: fmt.Sprintf("Filtr: '%s' · gałąź: %s", pathPrefix, br),
		}}
	}

	return &ClassDiagramResult{
		Graph:   ReactFlowGraph{Direction: "TB", Nodes: nodes, Edges: edges},
		Mermaid: strings.Join(mmd, "\n"),
	}, nil
}
