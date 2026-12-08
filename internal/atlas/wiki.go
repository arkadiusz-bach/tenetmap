package atlas

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// WikiDocSummary holds parsed frontmatter, drift, outgoing links, and backlinks for one Markdown doc.
type WikiDocSummary struct {
	Path         string   `json:"path"`
	Title        string   `json:"title"`
	Module       string   `json:"module,omitempty"`
	Status       string   `json:"status,omitempty"`
	Owner        string   `json:"owner,omitempty"`
	VerifiedAt   string   `json:"verifiedAt,omitempty"`
	LineCount    int      `json:"lineCount"`
	SHA          string   `json:"sha,omitempty"`
	RelatedPaths []string `json:"relatedPaths"`
	LinksTo      []string `json:"linksTo"`
	LinkedBy     []string `json:"linkedBy"`
	DriftCommits int      `json:"driftCommits"`
	LatestDrift  string   `json:"latestDriftSha,omitempty"`
	HasMermaid   bool     `json:"hasMermaid"`
	MermaidCount int      `json:"mermaidCount"`
}

// WikiGraphResponse is returned by GET /api/atlas/wiki/graph.
type WikiGraphResponse struct {
	Docs  []WikiDocSummary `json:"docs"`
	Graph ReactFlowGraph   `json:"graph"`
}

// WikiSearchHit is one FTS5 BM25 match strictly inside Markdown wiki documents.
type WikiSearchHit struct {
	Path      string  `json:"path"`
	Title     string  `json:"title"`
	Module    string  `json:"module,omitempty"`
	Snippet   string  `json:"snippet"`
	Score     float64 `json:"score"`
	LineCount int     `json:"lineCount"`
}

var (
	wikiFMRe   = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---\r?\n?`)
	wikiKVRe   = regexp.MustCompile(`^([A-Za-z0-9_]+):\s*(.*)$`)
	wikiListRe = regexp.MustCompile(`^\s*-\s+(.+)$`)
	wikiLinkRe = regexp.MustCompile(`!?\[[^\]]*\]\(([^)]+)\)`)
	wikiH1Re   = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	wikiDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type parsedDocMeta struct {
	title        string
	module       string
	status       string
	owner        string
	verifiedAt   string
	relatedPaths []string
	body         string
}

func parseWikiDoc(relPath, raw string) parsedDocMeta {
	res := parsedDocMeta{relatedPaths: []string{}, body: raw}
	if m := wikiFMRe.FindStringSubmatchIndex(raw); m != nil {
		fmText := raw[m[2]:m[3]]
		res.body = raw[m[1]:]
		curKey := ""
		for _, line := range strings.Split(fmText, "\n") {
			line = strings.TrimRight(line, "\r")
			if kv := wikiKVRe.FindStringSubmatch(line); kv != nil {
				curKey = kv[1]
				val := strings.TrimSpace(kv[2])
				unquote := func(s string) string { return strings.Trim(strings.TrimSpace(s), `"'`) }
				switch curKey {
				case "module":
					res.module = unquote(val)
				case "status":
					res.status = unquote(val)
				case "owner":
					res.owner = unquote(val)
				case "verified_at":
					res.verifiedAt = unquote(val)
				case "related_paths":
					if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
						for _, item := range strings.Split(val[1:len(val)-1], ",") {
							if s := unquote(item); s != "" {
								res.relatedPaths = append(res.relatedPaths, s)
							}
						}
					}
				}
			} else if curKey == "related_paths" {
				if li := wikiListRe.FindStringSubmatch(line); li != nil {
					if s := strings.Trim(strings.TrimSpace(li[1]), `"'`); s != "" {
						res.relatedPaths = append(res.relatedPaths, s)
					}
				}
			}
		}
	}
	if h := wikiH1Re.FindStringSubmatch(res.body); h != nil {
		res.title = strings.TrimSpace(h[1])
	}
	if res.title == "" {
		res.title = path.Base(relPath)
	}
	return res
}

func extractDocLinks(relPath, body string, mdSet map[string]bool) []string {
	// Strip fenced code blocks before scanning links
	inFence := false
	var cleanLines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			cleanLines = append(cleanLines, line)
		}
	}
	cleaned := strings.Join(cleanLines, "\n")
	seen := map[string]bool{}
	var out []string
	for _, m := range wikiLinkRe.FindAllStringSubmatch(cleaned, -1) {
		if strings.HasPrefix(m[0], "!") {
			continue // image
		}
		target := strings.TrimSpace(m[1])
		if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			continue
		}
		if idx := strings.IndexByte(target, '#'); idx != -1 {
			target = target[:idx]
		}
		if idx := strings.IndexByte(target, '?'); idx != -1 {
			target = target[:idx]
		}
		target = strings.TrimSpace(target)
		if target == "" {
			continue
		}
		resolved := path.Clean(path.Join(path.Dir(relPath), target))
		if mdSet[resolved] && resolved != relPath && !seen[resolved] {
			seen[resolved] = true
			out = append(out, resolved)
		}
	}
	sort.Strings(out)
	return out
}

func countDriftAfterDate(ctx context.Context, root, verifiedAt string, relatedPaths []string) (int, string) {
	if root == "" || !wikiDateRe.MatchString(verifiedAt) || len(relatedPaths) == 0 {
		return 0, ""
	}
	safe := make([]string, 0, len(relatedPaths))
	for _, p := range relatedPaths {
		p = strings.TrimSpace(p)
		if p != "" && !filepath.IsAbs(p) && IsInsideRoot(root, p) {
			safe = append(safe, p)
		}
	}
	if len(safe) == 0 {
		return 0, ""
	}
	args := append([]string{"log", "--after=" + verifiedAt + "T23:59:59Z", "--format=%h", "--"}, safe...)
	out, err := runGit(ctx, root, args...)
	if err != nil {
		return 0, ""
	}
	var shas []string
	for _, line := range strings.Split(string(out), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			shas = append(shas, s)
		}
	}
	if len(shas) == 0 {
		return 0, ""
	}
	return len(shas), shas[0]
}

// BuildWikiGraph parses all Markdown docs on the default branch.
func (s *Store) BuildWikiGraph(ctx context.Context, projectID, scope string) (*WikiGraphResponse, error) {
	return s.BuildWikiGraphOnBranch(ctx, projectID, "", scope)
}

// BuildWikiGraphOnBranch parses all Markdown docs for (projectID, branch), computes backlinks
// and verified_at git drift, and builds an interactive ReactFlow dependency graph.
func (s *Store) BuildWikiGraphOnBranch(ctx context.Context, projectID, branch, scope string) (*WikiGraphResponse, error) {
	s.mu.Lock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	repo, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.path, f.line_count, f.indexed_sha,
		        COALESCE(NULLIF(f.content, ''), b.content, '')
		 FROM files f LEFT JOIN blobs b ON f.blob_sha = b.blob_sha
		 WHERE f.project_id = ? AND f.branch = ? AND f.language = 'markdown' ORDER BY f.path ASC`, projectID, br)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	type rawDoc struct {
		path, sha, content string
		lines              int
	}
	var rawDocs []rawDoc
	mdSet := map[string]bool{}
	for rows.Next() {
		var rd rawDoc
		if rows.Scan(&rd.path, &rd.lines, &rd.sha, &rd.content) == nil {
			rawDocs = append(rawDocs, rd)
			mdSet[rd.path] = true
		}
	}
	rows.Close()
	s.mu.Unlock()

	rootPath := ""
	if repo != nil {
		rootPath = repo.RootPath
	}

	docs := make([]WikiDocSummary, 0, len(rawDocs))
	backlinks := map[string][]string{}
	byPath := map[string]int{}

	for _, rd := range rawDocs {
		meta := parseWikiDoc(rd.path, rd.content)
		links := extractDocLinks(rd.path, meta.body, mdSet)
		for _, tgt := range links {
			backlinks[tgt] = append(backlinks[tgt], rd.path)
		}
		driftCount, driftSHA := 0, ""
		if rootPath != "" && meta.verifiedAt != "" && len(meta.relatedPaths) > 0 {
			driftCount, driftSHA = countDriftAfterDate(ctx, rootPath, meta.verifiedAt, meta.relatedPaths)
		}
		mermaidCount := strings.Count(rd.content, "```mermaid")
		summary := WikiDocSummary{
			Path:         rd.path,
			Title:        meta.title,
			Module:       meta.module,
			Status:       meta.status,
			Owner:        meta.owner,
			VerifiedAt:   meta.verifiedAt,
			LineCount:    rd.lines,
			SHA:          rd.sha,
			RelatedPaths: meta.relatedPaths,
			LinksTo:      links,
			LinkedBy:     []string{},
			DriftCommits: driftCount,
			LatestDrift:  driftSHA,
			HasMermaid:   mermaidCount > 0,
			MermaidCount: mermaidCount,
		}
		byPath[rd.path] = len(docs)
		docs = append(docs, summary)
	}

	for tgt, srcs := range backlinks {
		if idx, ok := byPath[tgt]; ok {
			sort.Strings(srcs)
			docs[idx].LinkedBy = srcs
		}
	}

	// Build focused ReactFlow dependency graph (default: docs/ + CLAUDE.md + root README)
	var graphDocs []WikiDocSummary
	for _, d := range docs {
		switch scope {
		case "docs":
			if !strings.HasPrefix(d.Path, "docs/") {
				continue
			}
		case "claude":
			if !strings.HasSuffix(d.Path, "CLAUDE.md") {
				continue
			}
		case "drift":
			if d.DriftCommits == 0 {
				continue
			}
		default:
			if !strings.HasPrefix(d.Path, "docs/") && !strings.HasSuffix(d.Path, "CLAUDE.md") && d.Path != "README.md" {
				continue
			}
		}
		graphDocs = append(graphDocs, d)
	}
	if len(graphDocs) == 0 && scope != "drift" {
		graphDocs = docs
	}
	// Prioritize connected docs (links, backlinks, related_paths, drift) so dense repos show meaningful graphs.
	sort.SliceStable(graphDocs, func(i, j int) bool {
		score := func(d WikiDocSummary) int {
			sc := len(d.LinksTo)*3 + len(d.LinkedBy)*3 + len(d.RelatedPaths)*2
			if d.DriftCommits > 0 {
				sc += 4
			}
			if d.HasMermaid {
				sc += 1
			}
			if strings.HasSuffix(d.Path, "CLAUDE.md") || d.Path == "README.md" {
				sc += 5
			}
			return sc
		}
		si, sj := score(graphDocs[i]), score(graphDocs[j])
		if si != sj {
			return si > sj
		}
		return graphDocs[i].Path < graphDocs[j].Path
	})
	if len(graphDocs) > 45 {
		graphDocs = graphDocs[:45]
	}

	docInGraph := map[string]bool{}
	nodes := make([]FlowNode, 0, len(graphDocs)+20)
	edges := []FlowEdge{}
	codeNodes := map[string]bool{}

	for _, d := range graphDocs {
		docInGraph[d.Path] = true
		kind := "file"
		badge := d.Module
		if strings.HasSuffix(d.Path, "CLAUDE.md") {
			kind = "service"
			badge = "CLAUDE.md"
		} else if d.DriftCommits > 0 {
			kind = "decision"
			badge = fmt.Sprintf("+%d comm.", d.DriftCommits)
		} else if d.Status == "current" {
			kind = "class"
			if badge == "" {
				badge = "current"
			}
		}
		if badge == "" {
			badge = "doc"
		}
		desc := fmt.Sprintf("%d linii", d.LineCount)
		if d.VerifiedAt != "" {
			desc += " · verified " + d.VerifiedAt
		}
		if d.DriftCommits > 0 {
			desc += fmt.Sprintf(" · drift +%d commitów", d.DriftCommits)
		}
		nodes = append(nodes, FlowNode{
			ID:          "doc:" + d.Path,
			Label:       d.Title,
			Subtitle:    d.Path,
			Kind:        kind,
			Group:       d.Module,
			Badge:       badge,
			Description: desc,
			CodeRef:     &CodeRef{Path: d.Path, StartLine: 1, SHA: d.SHA},
		})
	}

	seenEdge := map[string]bool{}
	for _, d := range graphDocs {
		for _, tgt := range d.LinksTo {
			if !docInGraph[tgt] {
				continue
			}
			k := "doc:" + d.Path + "->doc:" + tgt
			if !seenEdge[k] {
				seenEdge[k] = true
				edges = append(edges, FlowEdge{
					ID:     k,
					Source: "doc:" + d.Path,
					Target: "doc:" + tgt,
					Kind:   "flow",
				})
			}
		}
		// Connect related_paths (grouped to top 2 levels to keep graph crisp)
		for _, rp := range d.RelatedPaths {
			parts := strings.Split(rp, "/")
			groupTarget := rp
			if len(parts) > 2 {
				groupTarget = strings.Join(parts[:2], "/")
			}
			cid := "code:" + groupTarget
			if !codeNodes[cid] && len(codeNodes) < 28 {
				codeNodes[cid] = true
				nodes = append(nodes, FlowNode{
					ID:       cid,
					Label:    groupTarget,
					Subtitle: "kod źródłowy",
					Kind:     "module",
					Group:    parts[0],
					Badge:    "code",
					CodeRef:  &CodeRef{Path: rp, StartLine: 1, SHA: d.SHA},
				})
			}
			if codeNodes[cid] {
				k := "doc:" + d.Path + "->" + cid
				if !seenEdge[k] {
					seenEdge[k] = true
					edges = append(edges, FlowEdge{
						ID:     k,
						Source: "doc:" + d.Path,
						Target: cid,
						Label:  "opisuje",
						Kind:   "depends",
					})
				}
			}
		}
	}

	if len(nodes) == 0 {
		nodes = []FlowNode{{
			ID:    "empty",
			Label: "Brak dokumentów Wiki w tym projekcie",
			Kind:  "note",
		}}
	}

	return &WikiGraphResponse{
		Docs:  docs,
		Graph: ReactFlowGraph{Direction: "LR", Nodes: nodes, Edges: edges},
	}, nil
}

// SearchWiki runs FTS5 BM25 full-text search across Markdown Wiki docs on the default branch.
func (s *Store) SearchWiki(ctx context.Context, projectID, rawQuery string, limit int) ([]WikiSearchHit, error) {
	return s.SearchWikiOnBranch(ctx, projectID, "", rawQuery, limit)
}

// SearchWikiOnBranch runs FTS5 BM25 full-text search exclusively across Markdown Wiki documents on a branch.
func (s *Store) SearchWikiOnBranch(ctx context.Context, projectID, branch, rawQuery string, limit int) ([]WikiSearchHit, error) {
	fts := sanitizeFTSQuery(rawQuery)
	if fts == "" {
		return []WikiSearchHit{}, nil
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 80 {
		limit = 80
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	br := s.resolveBranchLocked(ctx, projectID, branch)

	rows, err := s.db.QueryContext(ctx,
		`SELECT f.path,
		        snippet(blobs_fts, 0, '[[HL]]', '[[/HL]]', ' … ', 22),
		        bm25(blobs_fts),
		        f.line_count,
		        b.content
		 FROM blobs_fts
		 INNER JOIN blobs b ON b.rowid = blobs_fts.rowid
		 INNER JOIN files f ON f.blob_sha = b.blob_sha
		 WHERE blobs_fts MATCH ?
		   AND f.project_id = ?
		   AND f.branch = ?
		   AND f.language = 'markdown'
		 ORDER BY 3 ASC
		 LIMIT ?`, fts, projectID, br, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := []WikiSearchHit{}
	for rows.Next() {
		var h WikiSearchHit
		var content string
		if err := rows.Scan(&h.Path, &h.Snippet, &h.Score, &h.LineCount, &content); err != nil {
			return nil, err
		}
		meta := parseWikiDoc(h.Path, content)
		h.Title = meta.title
		h.Module = meta.module
		if strings.TrimSpace(h.Snippet) == "" {
			body := strings.TrimSpace(meta.body)
			if len(body) > 180 {
				body = body[:180] + " …"
			}
			h.Snippet = body
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
