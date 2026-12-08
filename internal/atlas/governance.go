package atlas

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// CodeAnchor links a Tenetmap map rule, element, or task to a code path (and optional symbol)
// so Atlas can track git drift and impact across branches without changing map.sqlite3.
type CodeAnchor struct {
	ID          string       `json:"id"`
	ProjectID   string       `json:"projectId"`
	TargetType  string       `json:"targetType"` // rule | element | task
	TargetID    string       `json:"targetId"`
	Path        string       `json:"path"`
	Symbol      string       `json:"symbol,omitempty"`
	VerifiedSHA string       `json:"verifiedSha,omitempty"`
	Note        string       `json:"note,omitempty"`
	CreatedBy   string       `json:"createdBy,omitempty"`
	UpdatedAt   string       `json:"updatedAt"`
	Drift       *DriftStatus `json:"drift,omitempty"`
}

// UpsertCodeAnchorInput creates or updates a code anchor.
type UpsertCodeAnchorInput struct {
	ProjectID   string `json:"projectId"`
	TargetType  string `json:"targetType"`
	TargetID    string `json:"targetId"`
	Path        string `json:"path"`
	Symbol      string `json:"symbol"`
	VerifiedSHA string `json:"verifiedSha"`
	Note        string `json:"note"`
	CreatedBy   string `json:"createdBy"`
}

// ImpactedAnchor describes one code anchor touched directly or via import edges by a change.
type ImpactedAnchor struct {
	CodeAnchor
	Match       string `json:"match"` // direct | importer
	MatchedPath string `json:"matchedPath"`
}

// SymbolChange describes a symbol added, removed, or modified between two branches.
type SymbolChange struct {
	FilePath     string `json:"filePath"`
	Name         string `json:"name"`
	ParentName   string `json:"parentName,omitempty"`
	Kind         string `json:"kind"`
	Change       string `json:"change"` // added | removed | modified
	BaseSig      string `json:"baseSignature,omitempty"`
	TargetSig    string `json:"targetSignature,omitempty"`
	BaseCitation string `json:"baseCitation,omitempty"`
	Citation     string `json:"citation,omitempty"`
}

// BranchDiffResult summarizes structural code and governance impact between two git branches.
type BranchDiffResult struct {
	ProjectID         string           `json:"projectId"`
	BaseBranch        string           `json:"baseBranch"`
	BaseSHA           string           `json:"baseSha"`
	TargetBranch      string           `json:"targetBranch"`
	TargetSHA         string           `json:"targetSha"`
	ChangedFiles      []DiffFileChange `json:"changedFiles"`
	AddedSymbols      []SymbolChange   `json:"addedSymbols"`
	RemovedSymbols    []SymbolChange   `json:"removedSymbols"`
	ModifiedSymbols   []SymbolChange   `json:"modifiedSymbols"`
	AffectedImporters []string         `json:"affectedImporters"`
	ImpactedAnchors   []ImpactedAnchor `json:"impactedAnchors"`
	Truncated         bool             `json:"truncated,omitempty"`
}

// AnchorImpactResult summarizes code anchors impacted by a list of paths and/or branch diff.
type AnchorImpactResult struct {
	ProjectID       string           `json:"projectId"`
	BaseBranch      string           `json:"baseBranch,omitempty"`
	BaseSHA         string           `json:"baseSha,omitempty"`
	TargetBranch    string           `json:"targetBranch,omitempty"`
	TargetSHA       string           `json:"targetSha,omitempty"`
	ChangedPaths    []string         `json:"changedPaths"`
	ImpactedAnchors []ImpactedAnchor `json:"impactedAnchors"`
}

// BranchHealthInfo reports the indexed SHA, live git HEAD SHA, and staleness for a branch.
type BranchHealthInfo struct {
	Branch     string `json:"branch"`
	IndexedSHA string `json:"indexedSha,omitempty"`
	HeadSHA    string `json:"headSha,omitempty"`
	Stale      bool   `json:"stale"`
}

// GetBranchHealth returns live HEAD vs indexed SHA status for a project branch.
func (s *Store) GetBranchHealth(ctx context.Context, projectID, branch string) BranchHealthInfo {
	s.mu.Lock()
	br := s.resolveBranchLocked(ctx, projectID, branch)
	cfg, _ := s.getRepoForBranchLocked(ctx, projectID, br)
	s.mu.Unlock()

	info := BranchHealthInfo{Branch: br}
	if cfg == nil {
		return info
	}
	info.IndexedSHA = cfg.LastIndexedSHA
	if cfg.RootPath != "" && br != "" {
		if live, err := ResolveRefSHA(ctx, cfg.RootPath, br); err == nil {
			info.HeadSHA = live
		}
	}
	if info.HeadSHA != "" && info.IndexedSHA != "" && info.HeadSHA != info.IndexedSHA {
		info.Stale = true
	}
	return info
}

// UpsertCodeAnchor creates or updates a code anchor linking a Tenetmap rule/element/task to code.
func (s *Store) UpsertCodeAnchor(ctx context.Context, in UpsertCodeAnchorInput) (*CodeAnchor, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.TargetType = strings.ToLower(strings.TrimSpace(in.TargetType))
	in.TargetID = strings.TrimSpace(in.TargetID)
	in.Path = strings.TrimPrefix(strings.TrimSpace(in.Path), "./")
	in.Symbol = strings.TrimSpace(in.Symbol)
	if in.ProjectID == "" || in.TargetID == "" || in.Path == "" {
		return nil, fmt.Errorf("project_id, target_id and path are required")
	}
	if in.TargetType != "rule" && in.TargetType != "element" && in.TargetType != "task" {
		return nil, fmt.Errorf("target_type must be rule, element, or task")
	}
	if in.CreatedBy == "" {
		in.CreatedBy = "owner"
	}

	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, in.ProjectID)
	s.mu.Unlock()

	if in.VerifiedSHA == "" && repo != nil && repo.RootPath != "" {
		in.VerifiedSHA = HeadSHA(ctx, repo.RootPath)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := nowISO()
	id := makeID("anc")
	var existingID string
	_ = s.db.QueryRowContext(ctx,
		`SELECT id FROM code_anchors
		 WHERE project_id = ? AND target_type = ? AND target_id = ? AND path = ? AND symbol = ?`,
		in.ProjectID, in.TargetType, in.TargetID, in.Path, in.Symbol).Scan(&existingID)
	if existingID != "" {
		id = existingID
		_, err := s.db.ExecContext(ctx,
			`UPDATE code_anchors SET verified_sha = ?, note = ?, created_by = ?, updated_at = ? WHERE id = ?`,
			in.VerifiedSHA, in.Note, in.CreatedBy, now, id)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.db.ExecContext(ctx,
			`INSERT INTO code_anchors (id, project_id, target_type, target_id, path, symbol, verified_sha, note, created_by, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.ProjectID, in.TargetType, in.TargetID, in.Path, in.Symbol, in.VerifiedSHA, in.Note, in.CreatedBy, now)
		if err != nil {
			return nil, err
		}
	}

	anc := &CodeAnchor{
		ID:          id,
		ProjectID:   in.ProjectID,
		TargetType:  in.TargetType,
		TargetID:    in.TargetID,
		Path:        in.Path,
		Symbol:      in.Symbol,
		VerifiedSHA: in.VerifiedSHA,
		Note:        in.Note,
		CreatedBy:   in.CreatedBy,
		UpdatedAt:   now,
	}
	if repo != nil && repo.RootPath != "" && anc.VerifiedSHA != "" {
		d := ComputeDrift(ctx, repo.RootPath, anc.VerifiedSHA, []string{anc.Path})
		anc.Drift = &d
	}
	return anc, nil
}

// ListCodeAnchors returns all code anchors for a project (optionally filtered by targetType/targetID)
// annotated with live git drift relative to verified_sha.
func (s *Store) ListCodeAnchors(ctx context.Context, projectID, targetType, targetID string) ([]CodeAnchor, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	clauses := []string{"project_id = ?"}
	args := []any{projectID}
	if targetType != "" {
		clauses = append(clauses, "target_type = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(targetType)))
	}
	if targetID != "" {
		clauses = append(clauses, "target_id = ?")
		args = append(args, strings.TrimSpace(targetID))
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, target_type, target_id, path, symbol, verified_sha, note, created_by, updated_at
		 FROM code_anchors
		 WHERE `+strings.Join(clauses, " AND ")+`
		 ORDER BY target_type ASC, target_id ASC, path ASC`, args...)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	out := []CodeAnchor{}
	for rows.Next() {
		var a CodeAnchor
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.TargetType, &a.TargetID, &a.Path, &a.Symbol, &a.VerifiedSHA, &a.Note, &a.CreatedBy, &a.UpdatedAt); err != nil {
			rows.Close()
			s.mu.Unlock()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	s.mu.Unlock()

	if repo != nil && repo.RootPath != "" {
		for i := range out {
			if out[i].VerifiedSHA != "" {
				d := ComputeDrift(ctx, repo.RootPath, out[i].VerifiedSHA, []string{out[i].Path})
				out[i].Drift = &d
			}
		}
	}
	return out, nil
}

// DeleteCodeAnchor removes a code anchor by ID within projectID.
func (s *Store) DeleteCodeAnchor(ctx context.Context, projectID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `DELETE FROM code_anchors WHERE project_id = ? AND id = ?`, projectID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("code anchor %q not found", id)
	}
	return nil
}

// CheckAnchorsImpact computes which code anchors are directly or transitively (via imports)
// affected by changedPaths and/or a baseBranch..targetBranch diff.
func (s *Store) CheckAnchorsImpact(ctx context.Context, projectID, baseBranch, targetBranch string, explicitPaths []string) (*AnchorImpactResult, error) {
	s.mu.Lock()
	repo, err := s.getRepoLocked(ctx, projectID)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}

	res := &AnchorImpactResult{
		ProjectID:       projectID,
		BaseBranch:      baseBranch,
		TargetBranch:    targetBranch,
		ChangedPaths:    []string{},
		ImpactedAnchors: []ImpactedAnchor{},
	}

	pathSet := map[string]bool{}
	for _, p := range explicitPaths {
		p = strings.TrimPrefix(strings.TrimSpace(p), "./")
		if p != "" {
			pathSet[p] = true
		}
	}

	if baseBranch != "" && targetBranch != "" && repo != nil && repo.RootPath != "" {
		if sha, serr := ResolveRefSHA(ctx, repo.RootPath, baseBranch); serr == nil {
			res.BaseSHA = sha
		}
		if sha, serr := ResolveRefSHA(ctx, repo.RootPath, targetBranch); serr == nil {
			res.TargetSHA = sha
		}
		if changes, derr := DiffBranches(ctx, repo.RootPath, baseBranch, targetBranch); derr == nil {
			for _, ch := range changes {
				pathSet[ch.Path] = true
				if ch.OldPath != "" {
					pathSet[ch.OldPath] = true
				}
			}
		}
	}

	for p := range pathSet {
		res.ChangedPaths = append(res.ChangedPaths, p)
	}
	sort.Strings(res.ChangedPaths)

	anchors, err := s.ListCodeAnchors(ctx, projectID, "", "")
	if err != nil || len(anchors) == 0 || len(res.ChangedPaths) == 0 {
		return res, err
	}

	// Build importer map for target branch (or default branch) so we also catch indirect impact
	s.mu.Lock()
	edgeBranch := s.resolveBranchLocked(ctx, projectID, targetBranch)
	importersOf := map[string]map[string]bool{}
	if rows, qerr := s.db.QueryContext(ctx,
		`SELECT source_path, target_path FROM code_edges WHERE project_id = ? AND branch = ? AND kind = 'imports'`,
		projectID, edgeBranch); qerr == nil {
		for rows.Next() {
			var src, tgt string
			if rows.Scan(&src, &tgt) == nil {
				if importersOf[tgt] == nil {
					importersOf[tgt] = map[string]bool{}
				}
				importersOf[tgt][src] = true
			}
		}
		rows.Close()
	}
	s.mu.Unlock()

	for _, anc := range anchors {
		// Direct match (exact path or directory prefix anchor ending in "/")
		directHit := ""
		if pathSet[anc.Path] {
			directHit = anc.Path
		} else if strings.HasSuffix(anc.Path, "/") {
			for _, cp := range res.ChangedPaths {
				if strings.HasPrefix(cp, anc.Path) {
					directHit = cp
					break
				}
			}
		}
		if directHit != "" {
			res.ImpactedAnchors = append(res.ImpactedAnchors, ImpactedAnchor{
				CodeAnchor:  anc,
				Match:       "direct",
				MatchedPath: directHit,
			})
			continue
		}
		// Indirect match: anchor path imports one of the changed files
		for _, cp := range res.ChangedPaths {
			if importersOf[cp][anc.Path] {
				res.ImpactedAnchors = append(res.ImpactedAnchors, ImpactedAnchor{
					CodeAnchor:  anc,
					Match:       "importer",
					MatchedPath: cp,
				})
				break
			}
		}
	}
	return res, nil
}

// CompareBranches computes structural diff (changed files, added/removed/modified symbols,
// affected importers, and impacted code anchors) between baseBranch and targetBranch without checkout.
func (s *Store) CompareBranches(ctx context.Context, projectID, baseBranch, targetBranch string) (*BranchDiffResult, error) {
	baseBranch = strings.TrimSpace(baseBranch)
	targetBranch = strings.TrimSpace(targetBranch)
	if baseBranch == "" || targetBranch == "" {
		return nil, fmt.Errorf("base_branch and target_branch are required")
	}

	s.mu.Lock()
	repo, err := s.getRepoLocked(ctx, projectID)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo == nil || repo.RootPath == "" {
		return nil, fmt.Errorf("no repository bound for project %q", projectID)
	}

	baseSHA, err := ResolveRefSHA(ctx, repo.RootPath, baseBranch)
	if err != nil {
		return nil, fmt.Errorf("base_branch %q: %w", baseBranch, err)
	}
	targetSHA, err := ResolveRefSHA(ctx, repo.RootPath, targetBranch)
	if err != nil {
		return nil, fmt.Errorf("target_branch %q: %w", targetBranch, err)
	}

	// Ensure both branches are indexed and fresh (fast incremental git-tree scan)
	for _, pair := range []struct {
		br, sha string
	}{{baseBranch, baseSHA}, {targetBranch, targetSHA}} {
		h := s.GetBranchHealth(ctx, projectID, pair.br)
		if h.IndexedSHA == "" || h.IndexedSHA != pair.sha {
			if _, ierr := s.IndexBranch(ctx, projectID, pair.br, ""); ierr != nil {
				return nil, fmt.Errorf("failed indexing branch %q: %w", pair.br, ierr)
			}
		}
	}

	changes, err := DiffBranches(ctx, repo.RootPath, baseBranch, targetBranch)
	if err != nil {
		return nil, fmt.Errorf("git diff failed: %w", err)
	}

	type symKey struct {
		file, parent, name, kind string
	}
	type symInfo struct {
		sig       string
		startLine int
	}

	loadSymsForPaths := func(br string, paths []string) map[symKey]symInfo {
		out := map[symKey]symInfo{}
		if len(paths) == 0 {
			return out
		}
		pathSet := map[string]bool{}
		for _, p := range paths {
			pathSet[p] = true
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		rows, qerr := s.db.QueryContext(ctx,
			`SELECT file_path, parent_name, name, kind, signature, start_line
			 FROM symbols WHERE project_id = ? AND branch = ?`, projectID, br)
		if qerr != nil {
			return out
		}
		defer rows.Close()
		for rows.Next() {
			var fp, par, name, kind, sig string
			var sl int
			if rows.Scan(&fp, &par, &name, &kind, &sig, &sl) == nil && pathSet[fp] {
				out[symKey{file: fp, parent: par, name: name, kind: kind}] = symInfo{sig: sig, startLine: sl}
			}
		}
		return out
	}

	changedPathList := make([]string, 0, len(changes))
	changedSet := map[string]bool{}
	for _, c := range changes {
		if !changedSet[c.Path] {
			changedSet[c.Path] = true
			changedPathList = append(changedPathList, c.Path)
		}
		if c.OldPath != "" && !changedSet[c.OldPath] {
			changedSet[c.OldPath] = true
			changedPathList = append(changedPathList, c.OldPath)
		}
	}

	baseSyms := loadSymsForPaths(baseBranch, changedPathList)
	targetSyms := loadSymsForPaths(targetBranch, changedPathList)

	added := []SymbolChange{}
	removed := []SymbolChange{}
	modified := []SymbolChange{}
	const maxSymPerBucket = 80
	truncated := false

	for k, ti := range targetSyms {
		bi, ok := baseSyms[k]
		if !ok {
			if len(added) < maxSymPerBucket {
				added = append(added, SymbolChange{
					FilePath:   k.file,
					Name:       k.name,
					ParentName: k.parent,
					Kind:       k.kind,
					Change:     "added",
					TargetSig:  ti.sig,
					Citation:   fmt.Sprintf("%s:%d@%s", k.file, ti.startLine, targetSHA),
				})
			} else {
				truncated = true
			}
		} else if bi.sig != ti.sig {
			if len(modified) < maxSymPerBucket {
				modified = append(modified, SymbolChange{
					FilePath:     k.file,
					Name:         k.name,
					ParentName:   k.parent,
					Kind:         k.kind,
					Change:       "modified",
					BaseSig:      bi.sig,
					TargetSig:    ti.sig,
					BaseCitation: fmt.Sprintf("%s:%d@%s", k.file, bi.startLine, baseSHA),
					Citation:     fmt.Sprintf("%s:%d@%s", k.file, ti.startLine, targetSHA),
				})
			} else {
				truncated = true
			}
		}
	}
	for k, bi := range baseSyms {
		if _, ok := targetSyms[k]; !ok {
			if len(removed) < maxSymPerBucket {
				removed = append(removed, SymbolChange{
					FilePath:     k.file,
					Name:         k.name,
					ParentName:   k.parent,
					Kind:         k.kind,
					Change:       "removed",
					BaseSig:      bi.sig,
					BaseCitation: fmt.Sprintf("%s:%d@%s", k.file, bi.startLine, baseSHA),
				})
			} else {
				truncated = true
			}
		}
	}
	sortChanges := func(list []SymbolChange) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].FilePath != list[j].FilePath {
				return list[i].FilePath < list[j].FilePath
			}
			return list[i].Name < list[j].Name
		})
	}
	sortChanges(added)
	sortChanges(removed)
	sortChanges(modified)

	// Affected importers on targetBranch
	importersSet := map[string]bool{}
	importers := []string{}
	s.mu.Lock()
	if rows, qerr := s.db.QueryContext(ctx,
		`SELECT DISTINCT source_path, target_path FROM code_edges
		 WHERE project_id = ? AND branch = ? AND kind = 'imports'`, projectID, targetBranch); qerr == nil {
		for rows.Next() {
			var src, tgt string
			if rows.Scan(&src, &tgt) == nil && changedSet[tgt] && !changedSet[src] && !importersSet[src] {
				importersSet[src] = true
				importers = append(importers, src)
			}
		}
		rows.Close()
	}
	s.mu.Unlock()
	sort.Strings(importers)

	impact, _ := s.CheckAnchorsImpact(ctx, projectID, baseBranch, targetBranch, changedPathList)
	impactedAnchors := []ImpactedAnchor{}
	if impact != nil {
		impactedAnchors = impact.ImpactedAnchors
	}

	if len(changes) > 200 {
		changes = changes[:200]
		truncated = true
	}

	return &BranchDiffResult{
		ProjectID:         projectID,
		BaseBranch:        baseBranch,
		BaseSHA:           baseSHA,
		TargetBranch:      targetBranch,
		TargetSHA:         targetSHA,
		ChangedFiles:      changes,
		AddedSymbols:      added,
		RemovedSymbols:    removed,
		ModifiedSymbols:   modified,
		AffectedImporters: importers,
		ImpactedAnchors:   impactedAnchors,
		Truncated:         truncated,
	}, nil
}
