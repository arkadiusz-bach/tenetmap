package atlas

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// DeleteProject removes everything Atlas keeps for a project: its repository binding and index, notes, artifacts,
// pages with their revisions and links, code anchors and search rows. File contents are shared between projects, so
// only those no file uses any more go. The map calls it when the owner deletes the project.
func (s *Store) DeleteProject(ctx context.Context, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DELETE FROM page_revisions WHERE page_id IN (SELECT id FROM pages WHERE project_id = ?)`,
		`DELETE FROM page_links WHERE project_id = ?`,
		`DELETE FROM pages WHERE project_id = ?`,
		`DELETE FROM memories WHERE project_id = ?`,
		`DELETE FROM artifacts WHERE project_id = ?`,
		`DELETE FROM code_anchors WHERE project_id = ?`,
		`DELETE FROM code_edges WHERE project_id = ?`,
		`DELETE FROM files WHERE project_id = ?`,
		`DELETE FROM branch_index WHERE project_id = ?`,
		`DELETE FROM repos WHERE project_id = ?`,
		`DELETE FROM search_fts WHERE project_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, projectID); err != nil {
			return fmt.Errorf("atlas delete project: %w", err)
		}
	}
	// The same cleanup as indexing: contents no file of any project uses.
	for _, stmt := range []string{
		`DELETE FROM blob_symbols WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`,
		`DELETE FROM blob_refs WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`,
		`DELETE FROM blobs WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("atlas delete project: %w", err)
		}
	}
	return tx.Commit()
}

// ForgetProject deletes a project from the process-wide Store. A map that never used Atlas has no database, and
// none is created just to find it empty.
func ForgetProject(ctx context.Context, projectID string) error {
	defaultMu.Lock()
	open := defaultStore != nil
	_, statErr := os.Stat(defaultDBPathLocked())
	defaultMu.Unlock()
	if !open && statErr != nil {
		return nil
	}
	st, err := Default()
	if err != nil {
		return err
	}
	return st.DeleteProject(ctx, projectID)
}
