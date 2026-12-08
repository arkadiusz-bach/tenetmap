// Package atlas adds Code Intelligence (SQLite FTS5 + Go/TS/Py/MD indexer),
// versioned Artifacts (ReactFlow, Class Diagrams, Mermaid, Markdown), and
// long/short-term contextual memories to Tenetmap, stored in a dedicated
// atlas.sqlite3 database alongside Tenetmap's map.sqlite3.
package atlas

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	_ "modernc.org/sqlite"
)

// RepoConfig links a Tenetmap project_id to a local git repository root.
type RepoConfig struct {
	ProjectID       string   `json:"projectId"`
	RootPath        string   `json:"rootPath"`
	DefaultBranch   string   `json:"defaultBranch,omitempty"`
	ActiveBranch    string   `json:"activeBranch,omitempty"`
	IndexedBranches []string `json:"indexedBranches,omitempty"`
	LastIndexedSHA  string   `json:"lastIndexedSha,omitempty"`
	LastIndexedAt   string   `json:"lastIndexedAt,omitempty"`
	FileCount       int      `json:"fileCount"`
	SymbolCount     int      `json:"symbolCount"`
	ArtifactCount   int      `json:"artifactCount"`
	MemoryCount     int      `json:"memoryCount"`
}

// CodeRef is a file/line/SHA citation.
type CodeRef struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	Symbol    string `json:"symbol,omitempty"`
	SHA       string `json:"sha,omitempty"`
}

// Artifact is a versioned diagram or report attached to a Tenetmap project.
type Artifact struct {
	ID           string          `json:"id"`
	ProjectID    string          `json:"projectId"`
	Slug         string          `json:"slug"`
	Version      int             `json:"version"`
	Kind         string          `json:"kind"` // reactflow | class_diagram | mermaid | markdown | code_report
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Content      json.RawMessage `json:"content"`
	SourceSHA    string          `json:"sourceSha,omitempty"`
	RelatedPaths []string        `json:"relatedPaths"`
	Tags         []string        `json:"tags"`
	TaskID       string          `json:"taskId,omitempty"`
	ElementID    string          `json:"elementId,omitempty"`
	CreatedBy    string          `json:"createdBy"`
	CreatedAt    string          `json:"createdAt"`
	Drift        *DriftStatus    `json:"drift,omitempty"`
}

// PublishArtifactInput is the validated input for saving a new artifact version.
type PublishArtifactInput struct {
	ProjectID    string          `json:"projectId"`
	Slug         string          `json:"slug"`
	Kind         string          `json:"kind"`
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Content      json.RawMessage `json:"content"`
	SourceSHA    string          `json:"sourceSha,omitempty"`
	RelatedPaths []string        `json:"relatedPaths"`
	Tags         []string        `json:"tags"`
	TaskID       string          `json:"taskId,omitempty"`
	ElementID    string          `json:"elementId,omitempty"`
	CreatedBy    string          `json:"createdBy,omitempty"`
}

// Memory is a long-term fact/invariant or short-term contextual note with TTL.
//
// Known categories are architecture, invariant, pitfall, decision, workflow, session_context, hypothesis and
// handoff (a note for the next agent on a task); other text is allowed. A resolved memory stays for the record but
// is no longer searched or handed to agents; a pinned one is handed to every agent of the project.
type Memory struct {
	ID           string       `json:"id"`
	ProjectID    string       `json:"projectId"`
	Scope        string       `json:"scope"` // long_term | short_term
	Category     string       `json:"category"`
	Title        string       `json:"title"`
	Content      string       `json:"content"`
	Citations    []CodeRef    `json:"citations"`
	RelatedPaths []string     `json:"relatedPaths"`
	Tags         []string     `json:"tags"`
	TaskID       string       `json:"taskId,omitempty"`
	ElementID    string       `json:"elementId,omitempty"`
	SourceSHA    string       `json:"sourceSha,omitempty"`
	TTLExpiresAt string       `json:"ttlExpiresAt,omitempty"`
	Confidence   string       `json:"confidence"`
	Status       string       `json:"status"` // active | resolved
	Pinned       bool         `json:"pinned"`
	CreatedBy    string       `json:"createdBy"`
	CreatedAt    string       `json:"createdAt"`
	UpdatedBy    string       `json:"updatedBy"`
	UpdatedAt    string       `json:"updatedAt"`
	Drift        *DriftStatus `json:"drift,omitempty"`
}

// SaveMemoryInput is the input for creating a memory entry.
type SaveMemoryInput struct {
	// ID is a caller-chosen id (empty: a new one). Saving the same id again updates that memory, so a retried
	// request does not leave two copies.
	ID           string    `json:"-"`
	ProjectID    string    `json:"projectId"`
	Scope        string    `json:"scope"`
	Category     string    `json:"category"`
	Title        string    `json:"title"`
	Content      string    `json:"content"`
	Citations    []CodeRef `json:"citations"`
	RelatedPaths []string  `json:"relatedPaths"`
	Tags         []string  `json:"tags"`
	TaskID       string    `json:"taskId,omitempty"`
	ElementID    string    `json:"elementId,omitempty"`
	SourceSHA    string    `json:"sourceSha,omitempty"`
	TTLMinutes   int       `json:"ttlMinutes,omitempty"`
	Confidence   string    `json:"confidence,omitempty"`
	Status       string    `json:"status,omitempty"`
	Pinned       bool      `json:"pinned,omitempty"`
	CreatedBy    string    `json:"createdBy,omitempty"`
}

// MemoryPatch is a change of a memory: the fields that are set replace the stored ones, nil leaves a field as it
// is. An empty TaskID or ElementID unlinks the memory.
type MemoryPatch struct {
	Title        *string   `json:"title"`
	Content      *string   `json:"content"`
	Category     *string   `json:"category"`
	Scope        *string   `json:"scope"`
	TTLMinutes   *int      `json:"ttlMinutes"`
	Tags         *[]string `json:"tags"`
	RelatedPaths *[]string `json:"relatedPaths"`
	TaskID       *string   `json:"taskId"`
	ElementID    *string   `json:"elementId"`
	Pinned       *bool     `json:"pinned"`
	Confidence   *string   `json:"confidence"`
	Status       *string   `json:"status"`
	// ExpectedUpdatedAt, when set, is the updatedAt of the note the writer read: the change is refused when someone
	// changed the note since, as a task's edit is, so the owner's form never overwrites an agent's change unseen.
	ExpectedUpdatedAt *string `json:"expectedUpdatedAt"`
}

// MemoryQuery filters a list of memories; an empty field matches every memory.
type MemoryQuery struct {
	Scope     string
	Category  string
	TaskID    string
	ElementID string
	Status    string
	// Query keeps the memories whose title, content or tags contain it, ignoring case.
	Query string
	// IncludeExpired lists short-term memories past their expiry too.
	IncludeExpired bool
	// Limit caps the list; 0 lists all.
	Limit int
}

// The statuses of a memory.
const (
	MemoryActive   = "active"
	MemoryResolved = "resolved"
)

// SearchHit is one unified FTS5 BM25 search result.
type SearchHit struct {
	EntityType string         `json:"entityType"` // artifact | memory | page | symbol | file
	EntityID   string         `json:"entityId"`
	ProjectID  string         `json:"projectId"`
	Title      string         `json:"title"`
	Subtitle   string         `json:"subtitle"`
	Snippet    string         `json:"snippet"`
	Score      float64        `json:"score"`
	Meta       map[string]any `json:"meta"`
}

var (
	validSlugRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-_]{1,119}$`)
	validKinds    = map[string]bool{"reactflow": true, "class_diagram": true, "mermaid": true, "markdown": true, "code_report": true, "html": true}
	htmlStripRe   = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>|<[^>]+>`)
	validScopes   = map[string]bool{"long_term": true, "short_term": true}
	validStatuses = map[string]bool{MemoryActive: true, MemoryResolved: true}
	ftsTokenClean = regexp.MustCompile(`["'*^():\-/\\]+`)
)

// Store wraps the dedicated atlas.sqlite3 database.
type Store struct {
	mu   sync.Mutex
	path string
	db   *sql.DB
}

var (
	defaultMu    sync.Mutex
	defaultPath  string
	defaultStore *Store
)

// SetStateDir configures where atlas.sqlite3 lives (typically Tenetmap's MAP_STATE_DIR).
func SetStateDir(stateDir string) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	p := filepath.Join(stateDir, "atlas.sqlite3")
	if defaultPath != p && defaultStore != nil {
		_ = defaultStore.Close()
		defaultStore = nil
	}
	defaultPath = p
}

// Default returns the process-wide Store (lazy initialized).
func Default() (*Store, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultStore != nil {
		return defaultStore, nil
	}
	st, err := Open(defaultDBPathLocked())
	if err != nil {
		return nil, err
	}
	defaultStore = st
	return st, nil
}

// defaultDBPathLocked is where the process-wide Store lives; the caller holds defaultMu.
func defaultDBPathLocked() string {
	if defaultPath != "" {
		return defaultPath
	}
	state := os.Getenv("MAP_STATE_DIR")
	if state == "" {
		state = ".local"
	}
	return filepath.Join(state, "atlas.sqlite3")
}

// CloseDefault closes the singleton store.
func CloseDefault() {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultStore != nil {
		_ = defaultStore.Close()
		defaultStore = nil
	}
}

// Open opens or creates an atlas SQLite database (supports ":memory:").
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite single-writer discipline
	st := &Store{path: dbPath, db: db}
	if err := st.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return st, nil
}

// Close closes the underlying SQLite handle.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) hasColumn(table, col string) bool {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil && name == col {
			return true
		}
	}
	return false
}

func (s *Store) migrate() error {
	baseStmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA journal_size_limit = 8388608;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS repos (
			project_id TEXT PRIMARY KEY,
			root_path TEXT NOT NULL,
			default_branch TEXT NOT NULL DEFAULT '',
			last_indexed_sha TEXT NOT NULL DEFAULT '',
			last_indexed_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS branch_index (
			project_id TEXT NOT NULL,
			branch TEXT NOT NULL,
			head_sha TEXT NOT NULL DEFAULT '',
			indexed_at TEXT NOT NULL DEFAULT '',
			file_count INTEGER NOT NULL DEFAULT 0,
			symbol_count INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (project_id, branch)
		);`,
		`CREATE TABLE IF NOT EXISTS artifacts (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			slug TEXT NOT NULL,
			version INTEGER NOT NULL,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			summary TEXT NOT NULL,
			content_json TEXT NOT NULL,
			source_sha TEXT NOT NULL DEFAULT '',
			related_paths_json TEXT NOT NULL DEFAULT '[]',
			tags_json TEXT NOT NULL DEFAULT '[]',
			task_id TEXT NOT NULL DEFAULT '',
			element_id TEXT NOT NULL DEFAULT '',
			created_by TEXT NOT NULL DEFAULT 'agent',
			created_at TEXT NOT NULL,
			UNIQUE (project_id, slug, version)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_art_proj ON artifacts(project_id, slug, version DESC);`,
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			scope TEXT NOT NULL,
			category TEXT NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			citations_json TEXT NOT NULL DEFAULT '[]',
			related_paths_json TEXT NOT NULL DEFAULT '[]',
			tags_json TEXT NOT NULL DEFAULT '[]',
			task_id TEXT NOT NULL DEFAULT '',
			source_sha TEXT NOT NULL DEFAULT '',
			ttl_expires_at TEXT NOT NULL DEFAULT '',
			confidence TEXT NOT NULL DEFAULT 'verified',
			created_by TEXT NOT NULL DEFAULT 'agent',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_mem_proj ON memories(project_id, scope);`,
	}
	for _, stmt := range baseStmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("atlas migrate base: %w", err)
		}
	}

	if !s.hasColumn("repos", "default_branch") {
		if _, err := s.db.Exec(`ALTER TABLE repos ADD COLUMN default_branch TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("atlas migrate repos.default_branch: %w", err)
		}
	}
	// Memories became maintainable: linked to a map element, resolved rather than deleted, pinned for every agent,
	// and with their last editor. Rows written before read as active, not pinned, edited by their author.
	for _, col := range []struct{ name, definition string }{
		{"element_id", `TEXT NOT NULL DEFAULT ''`},
		{"status", `TEXT NOT NULL DEFAULT 'active'`},
		{"pinned", `INTEGER NOT NULL DEFAULT 0`},
		{"updated_by", `TEXT NOT NULL DEFAULT ''`},
		// Whether the memory has a search row; rows written before count as having one until a sweep looks.
		{"in_search", `INTEGER NOT NULL DEFAULT 1`},
	} {
		if !s.hasColumn("memories", col.name) {
			if _, err := s.db.Exec(`ALTER TABLE memories ADD COLUMN ` + col.name + ` ` + col.definition); err != nil {
				return fmt.Errorf("atlas migrate memories.%s: %w", col.name, err)
			}
		}
	}
	for _, stmt := range pageSchema {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("atlas migrate pages: %w", err)
		}
	}
	// Revisions written before appends stored only their added text hold whole bodies.
	if !s.hasColumn("page_revisions", "appended") {
		if _, err := s.db.Exec(`ALTER TABLE page_revisions ADD COLUMN appended INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("atlas migrate page_revisions.appended: %w", err)
		}
	}

	// Upgrade v1 single-branch code tables -> v3 content-addressed tables.
	var filesExists int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='files'`).Scan(&filesExists)
	if filesExists > 0 && !s.hasColumn("files", "branch") {
		upgradeStmts := []string{
			`ALTER TABLE files RENAME TO files_v1;`,
			`DROP TABLE IF EXISTS symbols;`,
			`DROP TABLE IF EXISTS symbol_refs;`,
			`ALTER TABLE code_edges RENAME TO code_edges_v1;`,
			`DROP TABLE IF EXISTS search_fts;`,
		}
		for _, stmt := range upgradeStmts {
			if _, err := s.db.Exec(stmt); err != nil {
				return fmt.Errorf("atlas migrate v1 rename: %w", err)
			}
		}
	}

	// Upgrade v2 per-branch symbols/symbol_refs tables -> v3 content-addressed blob_symbols/blob_refs + views.
	var symTableType string
	_ = s.db.QueryRow(`SELECT type FROM sqlite_master WHERE name='symbols'`).Scan(&symTableType)
	if symTableType == "table" {
		for _, stmt := range []string{
			`DROP TABLE IF EXISTS symbols;`,
			`DROP TABLE IF EXISTS symbol_refs;`,
			`DELETE FROM search_fts WHERE entity_type IN ('file', 'symbol');`,
		} {
			if _, err := s.db.Exec(stmt); err != nil {
				return fmt.Errorf("atlas migrate v2->v3 drop: %w", err)
			}
		}
	}

	codeStmts := []string{
		`CREATE TABLE IF NOT EXISTS blobs (
			blob_sha TEXT PRIMARY KEY,
			content TEXT NOT NULL,
			parsed INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS files (
			project_id TEXT NOT NULL,
			branch TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL,
			language TEXT NOT NULL,
			sha256 TEXT NOT NULL,
			blob_sha TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL,
			line_count INTEGER NOT NULL,
			indexed_sha TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL,
			PRIMARY KEY (project_id, branch, path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_files_blob ON files(project_id, blob_sha);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_files_pbb ON files(project_id, branch, blob_sha);`,
		`CREATE TABLE IF NOT EXISTS blob_symbols (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			blob_sha TEXT NOT NULL,
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			parent_name TEXT NOT NULL DEFAULT '',
			signature TEXT NOT NULL,
			start_line INTEGER NOT NULL,
			end_line INTEGER NOT NULL,
			exported INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_bsym_blob ON blob_symbols(blob_sha);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_bsym_name ON blob_symbols(name);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_bsym_kind ON blob_symbols(kind);`,
		`CREATE TABLE IF NOT EXISTS blob_refs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			blob_sha TEXT NOT NULL,
			enclosing_symbol TEXT NOT NULL DEFAULT '',
			target_name TEXT NOT NULL,
			qualifier TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			line INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_bref_blob ON blob_refs(blob_sha);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_bref_target ON blob_refs(target_name);`,
		`CREATE VIEW IF NOT EXISTS symbols AS
			SELECT bs.id, f.project_id, f.branch, f.path AS file_path,
			       bs.name, bs.kind, bs.parent_name, bs.signature,
			       bs.start_line, bs.end_line, bs.exported
			FROM files f
			JOIN blob_symbols bs ON bs.blob_sha = f.blob_sha;`,
		`CREATE VIEW IF NOT EXISTS symbol_refs AS
			SELECT br.id, f.project_id, f.branch, f.path AS file_path,
			       br.enclosing_symbol, br.target_name, br.qualifier, br.kind, br.line
			FROM files f
			JOIN blob_refs br ON br.blob_sha = f.blob_sha;`,
		`CREATE TABLE IF NOT EXISTS code_edges (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id TEXT NOT NULL,
			branch TEXT NOT NULL DEFAULT '',
			source_path TEXT NOT NULL,
			target_path TEXT NOT NULL,
			source_symbol TEXT NOT NULL DEFAULT '',
			target_symbol TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_edge_src ON code_edges(project_id, branch, source_path);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_edge_tgt ON code_edges(project_id, branch, target_path);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS blobs_fts USING fts5(
			content,
			content='blobs',
			content_rowid='rowid',
			tokenize = 'unicode61'
		);`,
		`CREATE TRIGGER IF NOT EXISTS trg_blobs_ai AFTER INSERT ON blobs BEGIN
			INSERT INTO blobs_fts(rowid, content) VALUES (new.rowid, new.content);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS trg_blobs_ad AFTER DELETE ON blobs BEGIN
			INSERT INTO blobs_fts(blobs_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS trg_blobs_au AFTER UPDATE OF content ON blobs BEGIN
			INSERT INTO blobs_fts(blobs_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
			INSERT INTO blobs_fts(rowid, content) VALUES (new.rowid, new.content);
		END;`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
			entity_type UNINDEXED,
			entity_id UNINDEXED,
			project_id UNINDEXED,
			title,
			subtitle,
			body,
			meta_json UNINDEXED,
			branch UNINDEXED,
			tokenize = 'unicode61'
		);`,
		`CREATE TABLE IF NOT EXISTS code_anchors (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
			path TEXT NOT NULL,
			symbol TEXT NOT NULL DEFAULT '',
			verified_sha TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_by TEXT NOT NULL DEFAULT 'owner',
			updated_at TEXT NOT NULL,
			UNIQUE (project_id, target_type, target_id, path, symbol)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_anchor_proj ON code_anchors(project_id, target_type, target_id);`,
		`CREATE INDEX IF NOT EXISTS idx_atlas_anchor_path ON code_anchors(project_id, path);`,
	}
	for _, stmt := range codeStmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("atlas migrate code: %w", err)
		}
	}

	if !s.hasColumn("blobs", "parsed") {
		if _, err := s.db.Exec(`ALTER TABLE blobs ADD COLUMN parsed INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("atlas migrate blobs.parsed: %w", err)
		}
		// Rebuild blobs_fts from existing blobs on upgrade from v2
		_, _ = s.db.Exec(`INSERT INTO blobs_fts(blobs_fts) VALUES('rebuild')`)
	}

	// Copy migrated v1 rows if present, then drop temp tables and rebuild artifact/memory FTS entries.
	var v1Exists int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='files_v1'`).Scan(&v1Exists)
	if v1Exists > 0 {
		copyStmts := []string{
			`INSERT OR IGNORE INTO files (project_id, branch, path, language, sha256, blob_sha, size_bytes, line_count, indexed_sha, content)
			 SELECT project_id, '', path, language, sha256, '', size_bytes, line_count, indexed_sha, content FROM files_v1;`,
			`INSERT INTO code_edges (project_id, branch, source_path, target_path, source_symbol, target_symbol, kind)
			 SELECT project_id, '', source_path, target_path, source_symbol, target_symbol, kind FROM code_edges_v1;`,
			`DROP TABLE files_v1;`,
			`DROP TABLE code_edges_v1;`,
		}
		for _, stmt := range copyStmts {
			if _, err := s.db.Exec(stmt); err != nil {
				return fmt.Errorf("atlas migrate v1 copy: %w", err)
			}
		}
		s.rebuildFTSAfterMigration()
	}
	return nil
}

func (s *Store) rebuildFTSAfterMigration() {
	ctx := context.Background()
	type ftsEntry struct {
		entityType, entityID, pid, br, title, subtitle, body string
		meta                                                 map[string]any
	}
	var pending []ftsEntry

	if rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, a.project_id, a.slug, a.version, a.kind, a.title, a.summary, a.content_json, a.tags_json
		 FROM artifacts a
		 INNER JOIN (SELECT project_id, slug, MAX(version) AS mv FROM artifacts GROUP BY project_id, slug) l
		   ON a.project_id = l.project_id AND a.slug = l.slug AND a.version = l.mv`); err == nil {
		for rows.Next() {
			var id, pid, slug, kind, title, summary, contentRaw, tagsRaw string
			var ver int
			if rows.Scan(&id, &pid, &slug, &ver, &kind, &title, &summary, &contentRaw, &tagsRaw) == nil {
				var tags []string
				_ = json.Unmarshal([]byte(tagsRaw), &tags)
				body := extractArtifactSearchBody(kind, json.RawMessage(contentRaw), summary, tags)
				pending = append(pending, ftsEntry{
					entityType: "artifact", entityID: slug, pid: pid, br: "", title: title,
					subtitle: fmt.Sprintf("%s v%d · %s", kind, ver, slug), body: body,
					meta: map[string]any{"id": id, "slug": slug, "kind": kind, "version": ver},
				})
			}
		}
		rows.Close()
	}
	if rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, scope, category, title, content, tags_json FROM memories`); err == nil {
		for rows.Next() {
			var id, pid, scope, cat, title, content, tagsRaw string
			if rows.Scan(&id, &pid, &scope, &cat, &title, &content, &tagsRaw) == nil {
				var tags []string
				_ = json.Unmarshal([]byte(tagsRaw), &tags)
				pending = append(pending, ftsEntry{
					entityType: "memory", entityID: id, pid: pid, br: "", title: title,
					subtitle: fmt.Sprintf("%s · %s", scope, cat), body: content + " " + strings.Join(tags, " "),
					meta: map[string]any{"id": id, "scope": scope, "category": cat},
				})
			}
		}
		rows.Close()
	}
	for _, e := range pending {
		_ = upsertFTSBranchExec(ctx, s.db, e.entityType, e.entityID, e.pid, e.br, e.title, e.subtitle, e.body, e.meta)
	}
}

func makeID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s_%s", prefix, time.Now().UTC().Format("20060102"), hex.EncodeToString(b))
}

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

// SetRepo associates a Tenetmap project_id with a local git repository root.
func (s *Store) SetRepo(ctx context.Context, projectID, rootPath string) (*RepoConfig, error) {
	projectID = strings.TrimSpace(projectID)
	rootPath = strings.TrimSpace(rootPath)
	if projectID == "" || rootPath == "" {
		return nil, errors.New("projectId and rootPath are required")
	}
	abs, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("directory does not exist: %s", abs)
	}
	if !IsGitRepo(ctx, abs) {
		return nil, fmt.Errorf("directory is not a git repository: %s", abs)
	}
	defBranch := CurrentBranch(ctx, abs)
	s.mu.Lock()
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO repos (project_id, root_path, default_branch, updated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(project_id) DO UPDATE SET
		   root_path = excluded.root_path,
		   default_branch = CASE WHEN excluded.default_branch <> '' THEN excluded.default_branch ELSE repos.default_branch END,
		   updated_at = excluded.updated_at`,
		projectID, abs, defBranch, nowISO())
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.GetRepo(ctx, projectID)
}

// GetRepo returns the linked repository configuration and live counts for the default branch.
func (s *Store) GetRepo(ctx context.Context, projectID string) (*RepoConfig, error) {
	return s.GetRepoForBranch(ctx, projectID, "")
}

// GetRepoForBranch returns repository configuration and branch-specific counts.
func (s *Store) GetRepoForBranch(ctx context.Context, projectID, branch string) (*RepoConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getRepoForBranchLocked(ctx, projectID, branch)
}

func (s *Store) resolveBranchLocked(ctx context.Context, projectID, requested string) string {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		return requested
	}
	var def string
	_ = s.db.QueryRowContext(ctx, `SELECT default_branch FROM repos WHERE project_id = ?`, projectID).Scan(&def)
	if def != "" {
		var hasFiles int
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE project_id = ? AND branch = ?`, projectID, def).Scan(&hasFiles)
		if hasFiles > 0 {
			return def
		}
	}
	var latest string
	_ = s.db.QueryRowContext(ctx,
		`SELECT branch FROM branch_index WHERE project_id = ? ORDER BY indexed_at DESC LIMIT 1`, projectID).Scan(&latest)
	if latest != "" {
		return latest
	}
	var legacyCount int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE project_id = ? AND branch = ''`, projectID).Scan(&legacyCount)
	if legacyCount > 0 {
		return ""
	}
	return def
}

func (s *Store) getRepoLocked(ctx context.Context, projectID string) (*RepoConfig, error) {
	return s.getRepoForBranchLocked(ctx, projectID, "")
}

func (s *Store) getRepoForBranchLocked(ctx context.Context, projectID, requestedBranch string) (*RepoConfig, error) {
	cfg := &RepoConfig{ProjectID: projectID}
	err := s.db.QueryRowContext(ctx,
		`SELECT root_path, default_branch, last_indexed_sha, last_indexed_at FROM repos WHERE project_id = ?`, projectID).
		Scan(&cfg.RootPath, &cfg.DefaultBranch, &cfg.LastIndexedSHA, &cfg.LastIndexedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	activeBranch := s.resolveBranchLocked(ctx, projectID, requestedBranch)
	cfg.ActiveBranch = activeBranch

	var bSHA, bAt string
	if err := s.db.QueryRowContext(ctx,
		`SELECT head_sha, indexed_at FROM branch_index WHERE project_id = ? AND branch = ?`,
		projectID, activeBranch).Scan(&bSHA, &bAt); err == nil {
		if bSHA != "" {
			cfg.LastIndexedSHA = bSHA
		}
		if bAt != "" {
			cfg.LastIndexedAt = bAt
		}
	}

	if rows, err := s.db.QueryContext(ctx,
		`SELECT branch FROM branch_index WHERE project_id = ? ORDER BY indexed_at DESC`, projectID); err == nil {
		for rows.Next() {
			var b string
			if rows.Scan(&b) == nil && b != "" {
				cfg.IndexedBranches = append(cfg.IndexedBranches, b)
			}
		}
		rows.Close()
	}

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE project_id = ? AND branch = ?`, projectID, activeBranch).Scan(&cfg.FileCount)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM symbols WHERE project_id = ? AND branch = ?`, projectID, activeBranch).Scan(&cfg.SymbolCount)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT slug) FROM artifacts WHERE project_id = ?`, projectID).Scan(&cfg.ArtifactCount)
	_ = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM memories WHERE project_id = ? AND (ttl_expires_at = '' OR ttl_expires_at > ?)`,
		projectID, nowISO()).Scan(&cfg.MemoryCount)
	return cfg, nil
}

// ListBranches lists local git branches for projectID annotated with Atlas index status.
func (s *Store) ListBranches(ctx context.Context, projectID string) ([]BranchInfo, error) {
	s.mu.Lock()
	cfg, err := s.getRepoLocked(ctx, projectID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	indexedMap := map[string]BranchInfo{}
	if rows, qerr := s.db.QueryContext(ctx,
		`SELECT branch, head_sha, indexed_at, file_count, symbol_count FROM branch_index WHERE project_id = ?`, projectID); qerr == nil {
		for rows.Next() {
			var bi BranchInfo
			if rows.Scan(&bi.Name, &bi.IndexedSHA, &bi.IndexedAt, &bi.FileCount, &bi.SymbolCount) == nil {
				bi.Indexed = true
				indexedMap[bi.Name] = bi
			}
		}
		rows.Close()
	}
	s.mu.Unlock()

	if cfg.RootPath == "" {
		return []BranchInfo{}, nil
	}
	gitBranches, err := ListGitBranches(ctx, cfg.RootPath)
	if err != nil {
		// Return indexed-only entries if git failed
		out := make([]BranchInfo, 0, len(indexedMap))
		for _, v := range indexedMap {
			out = append(out, v)
		}
		return out, nil
	}

	seen := map[string]bool{}
	for i := range gitBranches {
		seen[gitBranches[i].Name] = true
		if idx, ok := indexedMap[gitBranches[i].Name]; ok {
			gitBranches[i].Indexed = true
			gitBranches[i].IndexedSHA = idx.IndexedSHA
			gitBranches[i].IndexedAt = idx.IndexedAt
			gitBranches[i].FileCount = idx.FileCount
			gitBranches[i].SymbolCount = idx.SymbolCount
			gitBranches[i].Stale = idx.IndexedSHA != "" && gitBranches[i].HeadSHA != "" && idx.IndexedSHA != gitBranches[i].HeadSHA
		}
	}
	// Include any indexed branch/ref that isn't in local refs/heads (e.g. remote or tag)
	for name, idx := range indexedMap {
		if name != "" && !seen[name] {
			gitBranches = append(gitBranches, idx)
		}
	}
	return gitBranches, nil
}

// --- FTS5 helpers ---

func sanitizeFTSQuery(raw string) string {
	cleaned := ftsTokenClean.ReplaceAllString(strings.TrimSpace(raw), " ")
	parts := strings.Fields(cleaned)
	tokens := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) >= 2 {
			tokens = append(tokens, `"`+p+`"*`)
		}
	}
	return strings.Join(tokens, " AND ")
}

func upsertFTSExec(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, entityType, entityID, projectID, title, subtitle, body string, meta map[string]any) error {
	return upsertFTSBranchExec(ctx, execer, entityType, entityID, projectID, "", title, subtitle, body, meta)
}

func upsertFTSBranchExec(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, entityType, entityID, projectID, branch, title, subtitle, body string, meta map[string]any) error {
	if _, err := execer.ExecContext(ctx,
		`DELETE FROM search_fts WHERE entity_type = ? AND entity_id = ? AND project_id = ? AND branch = ?`,
		entityType, entityID, projectID, branch); err != nil {
		return err
	}
	metaBytes, _ := json.Marshal(meta)
	if len(body) > 65536 {
		body = body[:65536]
	}
	_, err := execer.ExecContext(ctx,
		`INSERT INTO search_fts (entity_type, entity_id, project_id, title, subtitle, body, meta_json, branch)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		entityType, entityID, projectID, title, subtitle, body, string(metaBytes), branch)
	return err
}

// SearchAll runs unified FTS5 BM25 search on the project's default branch.
func (s *Store) SearchAll(ctx context.Context, projectID, rawQuery string, types []string, limit int) ([]SearchHit, error) {
	return s.SearchAllOnBranch(ctx, projectID, "", rawQuery, types, limit)
}

// SearchAllOnBranch runs unified FTS5 BM25 search across artifacts, memories, and branch-scoped symbols/files.
func (s *Store) SearchAllOnBranch(ctx context.Context, projectID, branch, rawQuery string, types []string, limit int) ([]SearchHit, error) {
	fts := sanitizeFTSQuery(rawQuery)
	if fts == "" {
		return []SearchHit{}, nil
	}
	if limit <= 0 {
		limit = 35
	}
	if limit > 100 {
		limit = 100
	}

	wantType := func(t string) bool {
		if len(types) == 0 {
			return true
		}
		for _, x := range types {
			if x == t {
				return true
			}
		}
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	resolvedBranch := ""
	if projectID != "" {
		resolvedBranch = s.resolveBranchLocked(ctx, projectID, branch)
	}
	if err := s.dropExpiredMemorySearchLocked(ctx, projectID); err != nil {
		return nil, err
	}

	hits := []SearchHit{}

	// 1. Artifacts & memories from lightweight search_fts
	var docTypes []string
	if wantType("artifact") {
		docTypes = append(docTypes, "artifact")
	}
	if wantType("memory") {
		docTypes = append(docTypes, "memory")
	}
	if wantType("page") {
		docTypes = append(docTypes, "page")
	}
	if len(docTypes) > 0 {
		clauses := []string{"search_fts MATCH ?"}
		args := []any{fts}
		if projectID != "" {
			clauses = append(clauses, "project_id = ?")
			args = append(args, projectID)
		}
		ph := make([]string, len(docTypes))
		for i, t := range docTypes {
			ph[i] = "?"
			args = append(args, t)
		}
		clauses = append(clauses, "entity_type IN ("+strings.Join(ph, ",")+")")
		args = append(args, limit)
		if rows, err := s.db.QueryContext(ctx,
			`SELECT entity_type, entity_id, project_id, title, subtitle,
			        snippet(search_fts, 5, '[[HL]]', '[[/HL]]', ' … ', 18),
			        bm25(search_fts, 10.0, 5.0, 1.0),
			        meta_json
			 FROM search_fts
			 WHERE `+strings.Join(clauses, " AND ")+`
			 ORDER BY 7 ASC
			 LIMIT ?`, args...); err == nil {
			for rows.Next() {
				var h SearchHit
				var metaRaw string
				if rows.Scan(&h.EntityType, &h.EntityID, &h.ProjectID, &h.Title, &h.Subtitle, &h.Snippet, &h.Score, &metaRaw) == nil {
					_ = json.Unmarshal([]byte(metaRaw), &h.Meta)
					if h.Meta == nil {
						h.Meta = map[string]any{}
					}
					hits = append(hits, h)
				}
			}
			rows.Close()
		}
	}

	// 2. Branch-scoped files via deduplicated external-content blobs_fts
	if wantType("file") {
		fClauses := []string{"blobs_fts MATCH ?"}
		fArgs := []any{fts}
		if projectID != "" {
			fClauses = append(fClauses, "f.project_id = ?", "f.branch = ?")
			fArgs = append(fArgs, projectID, resolvedBranch)
		}
		fArgs = append(fArgs, limit)
		if rows, err := s.db.QueryContext(ctx,
			`SELECT f.project_id, f.branch, f.path, f.language, f.line_count, f.indexed_sha,
			        snippet(blobs_fts, 0, '[[HL]]', '[[/HL]]', ' … ', 18),
			        bm25(blobs_fts)
			 FROM blobs_fts
			 INNER JOIN blobs b ON b.rowid = blobs_fts.rowid
			 INNER JOIN files f ON f.blob_sha = b.blob_sha
			 WHERE `+strings.Join(fClauses, " AND ")+`
			 ORDER BY 8 ASC
			 LIMIT ?`, fArgs...); err == nil {
			for rows.Next() {
				var pid, br, p, lang, sha, snip string
				var lc int
				var score float64
				if rows.Scan(&pid, &br, &p, &lang, &lc, &sha, &snip, &score) == nil {
					hits = append(hits, SearchHit{
						EntityType: "file",
						EntityID:   p,
						ProjectID:  pid,
						Title:      p,
						Subtitle:   fmt.Sprintf("%s · %d lines", lang, lc),
						Snippet:    snip,
						Score:      score,
						Meta:       map[string]any{"path": p, "branch": br, "language": lang, "lineCount": lc, "sha": sha},
					})
				}
			}
			rows.Close()
		}
	}

	// 3. Branch-scoped symbols from deduplicated blob_symbols
	if wantType("symbol") {
		qLike := "%" + strings.ToLower(strings.TrimSpace(rawQuery)) + "%"
		sClauses := []string{"(lower(bs.name) LIKE ? OR lower(bs.signature) LIKE ?)"}
		sArgs := []any{qLike, qLike}
		if projectID != "" {
			sClauses = append(sClauses, "f.project_id = ?", "f.branch = ?")
			sArgs = append(sArgs, projectID, resolvedBranch)
		}
		sArgs = append(sArgs, limit)
		if rows, err := s.db.QueryContext(ctx,
			`SELECT f.project_id, f.branch, f.path, bs.name, bs.parent_name, bs.kind, bs.signature, bs.start_line, bs.end_line
			 FROM blob_symbols bs
			 INNER JOIN files f ON f.blob_sha = bs.blob_sha
			 WHERE `+strings.Join(sClauses, " AND ")+`
			 ORDER BY CASE WHEN lower(bs.name) = lower(?) THEN 0 ELSE 1 END, f.path ASC, bs.start_line ASC
			 LIMIT ?`, append(sArgs[:len(sArgs)-1], strings.TrimSpace(rawQuery), limit)...); err == nil {
			for rows.Next() {
				var pid, br, p, name, parent, kind, sig string
				var sl, el int
				if rows.Scan(&pid, &br, &p, &name, &parent, &kind, &sig, &sl, &el) == nil {
					title := name
					if parent != "" {
						title = parent + "." + name
					}
					hits = append(hits, SearchHit{
						EntityType: "symbol",
						EntityID:   fmt.Sprintf("%s::%s:%d", p, title, sl),
						ProjectID:  pid,
						Title:      title,
						Subtitle:   fmt.Sprintf("%s · %s:%d", kind, p, sl),
						Snippet:    sig,
						Score:      -5.0,
						Meta:       map[string]any{"filePath": p, "branch": br, "kind": kind, "startLine": sl, "endLine": el},
					})
				}
			}
			rows.Close()
		}
	}

	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score < hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// --- Artifacts ---

// PublishArtifact validates and stores a new version of an artifact.
func (s *Store) PublishArtifact(ctx context.Context, in PublishArtifactInput) (*Artifact, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Slug = strings.TrimSpace(in.Slug)
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.ProjectID == "" {
		return nil, errors.New("projectId is required")
	}
	if !validSlugRe.MatchString(in.Slug) {
		return nil, fmt.Errorf("invalid slug %q (lowercase alphanumeric, hyphens, underscores, 2-120 chars)", in.Slug)
	}
	if !validKinds[in.Kind] {
		return nil, fmt.Errorf("invalid artifact kind %q", in.Kind)
	}
	if in.Title == "" || in.Summary == "" {
		return nil, errors.New("title and summary are required")
	}
	if len(in.Content) == 0 || !json.Valid(in.Content) {
		return nil, errors.New("content must be valid JSON")
	}
	if err := validateArtifactContent(in.Kind, in.Content); err != nil {
		return nil, err
	}
	if in.CreatedBy == "" {
		in.CreatedBy = "agent"
	}
	if in.RelatedPaths == nil {
		in.RelatedPaths = []string{}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if in.SourceSHA == "" {
		if cfg, err := s.getRepoLocked(ctx, in.ProjectID); err == nil {
			in.SourceSHA = cfg.LastIndexedSHA
		}
	}

	var maxVer int
	_ = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM artifacts WHERE project_id = ? AND slug = ?`,
		in.ProjectID, in.Slug).Scan(&maxVer)
	ver := maxVer + 1
	id := makeID("art")
	now := nowISO()
	relBytes, _ := json.Marshal(in.RelatedPaths)
	tagBytes, _ := json.Marshal(in.Tags)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO artifacts
		 (id, project_id, slug, version, kind, title, summary, content_json, source_sha, related_paths_json, tags_json, task_id, element_id, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.ProjectID, in.Slug, ver, in.Kind, in.Title, in.Summary, string(in.Content),
		in.SourceSHA, string(relBytes), string(tagBytes), in.TaskID, in.ElementID, in.CreatedBy, now)
	if err != nil {
		return nil, err
	}

	body := extractArtifactSearchBody(in.Kind, in.Content, in.Summary, in.Tags)
	_ = upsertFTSExec(ctx, s.db, "artifact", in.Slug, in.ProjectID, in.Title,
		fmt.Sprintf("%s v%d · %s", in.Kind, ver, in.Slug), body,
		map[string]any{"id": id, "slug": in.Slug, "kind": in.Kind, "version": ver})

	return &Artifact{
		ID:           id,
		ProjectID:    in.ProjectID,
		Slug:         in.Slug,
		Version:      ver,
		Kind:         in.Kind,
		Title:        in.Title,
		Summary:      in.Summary,
		Content:      in.Content,
		SourceSHA:    in.SourceSHA,
		RelatedPaths: in.RelatedPaths,
		Tags:         in.Tags,
		TaskID:       in.TaskID,
		ElementID:    in.ElementID,
		CreatedBy:    in.CreatedBy,
		CreatedAt:    now,
	}, nil
}

func validateArtifactContent(kind string, raw json.RawMessage) error {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return errors.New("artifact content must be a JSON object")
	}
	switch kind {
	case "reactflow", "class_diagram":
		nodes, ok := m["nodes"].([]any)
		if !ok || len(nodes) == 0 {
			return errors.New("reactflow/class_diagram content requires non-empty nodes array")
		}
	case "mermaid":
		code, _ := m["code"].(string)
		if strings.TrimSpace(code) == "" {
			return errors.New("mermaid content requires non-empty code string")
		}
	case "markdown", "code_report":
		md, _ := m["markdown"].(string)
		if strings.TrimSpace(md) == "" {
			return errors.New("markdown/code_report content requires non-empty markdown string")
		}
	case "html":
		html, _ := m["html"].(string)
		if strings.TrimSpace(html) == "" {
			return errors.New("html content requires non-empty html string")
		}
		if len(html) > 2*1024*1024 {
			return errors.New("html content exceeds 2 MiB limit")
		}
	}
	return nil
}

func extractArtifactSearchBody(kind string, raw json.RawMessage, summary string, tags []string) string {
	parts := []string{summary, strings.Join(tags, " ")}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		if s, ok := m["markdown"].(string); ok {
			parts = append(parts, s)
		}
		if s, ok := m["html"].(string); ok {
			plain := strings.TrimSpace(htmlStripRe.ReplaceAllString(s, " "))
			if len(plain) > 32768 {
				plain = plain[:32768]
			}
			parts = append(parts, plain)
		}
		if s, ok := m["code"].(string); ok {
			parts = append(parts, s)
		}
		if s, ok := m["caption"].(string); ok {
			parts = append(parts, s)
		}
		if nodes, ok := m["nodes"].([]any); ok {
			for _, n := range nodes {
				if nm, ok := n.(map[string]any); ok {
					for _, k := range []string{"label", "subtitle", "description"} {
						if v, ok := nm[k].(string); ok && v != "" {
							parts = append(parts, v)
						}
					}
				}
			}
		}
	}
	return strings.Join(parts, "\n")
}

// ListLatestArtifacts lists the latest version of every artifact slug for a project.
func (s *Store) ListLatestArtifacts(ctx context.Context, projectID, kind string) ([]Artifact, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	clauses := []string{"a.project_id = ?"}
	args := []any{projectID}
	if kind != "" {
		clauses = append(clauses, "a.kind = ?")
		args = append(args, kind)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, a.project_id, a.slug, a.version, a.kind, a.title, a.summary, a.content_json,
		        a.source_sha, a.related_paths_json, a.tags_json, a.task_id, a.element_id, a.created_by, a.created_at
		 FROM artifacts a
		 INNER JOIN (
		   SELECT project_id, slug, MAX(version) AS max_ver FROM artifacts GROUP BY project_id, slug
		 ) latest ON latest.project_id = a.project_id AND latest.slug = a.slug AND latest.max_ver = a.version
		 WHERE `+strings.Join(clauses, " AND ")+`
		 ORDER BY a.created_at DESC`, args...)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	items, err := scanArtifacts(rows)
	rows.Close()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo != nil && repo.RootPath != "" {
		for i := range items {
			d := ComputeDrift(ctx, repo.RootPath, items[i].SourceSHA, items[i].RelatedPaths)
			items[i].Drift = &d
		}
	}
	return items, nil
}

// ListArtifactVersions returns all versions of a slug newest-first.
func (s *Store) ListArtifactVersions(ctx context.Context, projectID, slug string) ([]Artifact, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, slug, version, kind, title, summary, content_json,
		        source_sha, related_paths_json, tags_json, task_id, element_id, created_by, created_at
		 FROM artifacts WHERE project_id = ? AND slug = ? ORDER BY version DESC`, projectID, slug)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	items, err := scanArtifacts(rows)
	rows.Close()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo != nil && repo.RootPath != "" {
		for i := range items {
			d := ComputeDrift(ctx, repo.RootPath, items[i].SourceSHA, items[i].RelatedPaths)
			items[i].Drift = &d
		}
	}
	return items, nil
}

func scanArtifacts(rows *sql.Rows) ([]Artifact, error) {
	out := []Artifact{}
	for rows.Next() {
		var a Artifact
		var contentStr, relStr, tagStr string
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Slug, &a.Version, &a.Kind, &a.Title, &a.Summary,
			&contentStr, &a.SourceSHA, &relStr, &tagStr, &a.TaskID, &a.ElementID, &a.CreatedBy, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Content = json.RawMessage(contentStr)
		_ = json.Unmarshal([]byte(relStr), &a.RelatedPaths)
		_ = json.Unmarshal([]byte(tagStr), &a.Tags)
		if a.RelatedPaths == nil {
			a.RelatedPaths = []string{}
		}
		if a.Tags == nil {
			a.Tags = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Memories ---

// SaveMemory inserts a long-term or short-term (TTL) memory entry.
func (s *Store) SaveMemory(ctx context.Context, in SaveMemoryInput) (*Memory, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Title = strings.TrimSpace(in.Title)
	in.Content = strings.TrimSpace(in.Content)
	var missing []string
	for _, field := range [][2]string{{"projectId", in.ProjectID}, {"title", in.Title}, {"content", in.Content}} {
		if field[1] == "" {
			missing = append(missing, field[0])
		}
	}
	if len(missing) > 0 {
		return nil, invalid(ctx, "Missing fields of the memory: {fields}.", i18n.P{"fields": strings.Join(missing, ", ")})
	}
	if !validScopes[in.Scope] {
		return nil, fmt.Errorf("invalid scope %q (expected long_term or short_term)", in.Scope)
	}
	if in.Status == "" {
		in.Status = MemoryActive
	}
	if !validStatuses[in.Status] {
		return nil, invalid(ctx, "The status of a memory is active or resolved.")
	}
	if in.Category == "" {
		in.Category = "architecture"
	}
	if in.Confidence == "" {
		in.Confidence = "verified"
	}
	if in.CreatedBy == "" {
		in.CreatedBy = "agent"
	}
	if in.Citations == nil {
		in.Citations = []CodeRef{}
	}
	if in.RelatedPaths == nil {
		in.RelatedPaths = []string{}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if in.SourceSHA == "" {
		if cfg, err := s.getRepoLocked(ctx, in.ProjectID); err == nil {
			in.SourceSHA = cfg.LastIndexedSHA
		}
	}

	ttl := ""
	if in.Scope == "short_term" {
		ttl = memoryExpiry(in.TTLMinutes)
	}

	id := in.ID
	if id == "" {
		id = makeID("mem")
	}
	now := nowISO()
	citBytes, _ := json.Marshal(in.Citations)
	relBytes, _ := json.Marshal(in.RelatedPaths)
	tagBytes, _ := json.Marshal(in.Tags)

	// A chosen id saved again replaces the content and keeps the memory's author and creation time. A new id that
	// happens to be taken fails on the key instead of replacing another memory.
	upsert := ""
	if in.ID != "" {
		upsert = ` ON CONFLICT(id) DO UPDATE SET
		   scope = excluded.scope, category = excluded.category, title = excluded.title, content = excluded.content,
		   citations_json = excluded.citations_json, related_paths_json = excluded.related_paths_json,
		   tags_json = excluded.tags_json, task_id = excluded.task_id, element_id = excluded.element_id,
		   source_sha = excluded.source_sha, ttl_expires_at = excluded.ttl_expires_at, confidence = excluded.confidence,
		   status = excluded.status, pinned = excluded.pinned, updated_by = excluded.updated_by,
		   updated_at = excluded.updated_at
		 WHERE memories.project_id = excluded.project_id`
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO memories
		 (id, project_id, scope, category, title, content, citations_json, related_paths_json, tags_json, task_id,
		  element_id, source_sha, ttl_expires_at, confidence, status, pinned, created_by, created_at, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`+upsert,
		id, in.ProjectID, in.Scope, in.Category, in.Title, in.Content,
		string(citBytes), string(relBytes), string(tagBytes), in.TaskID, in.ElementID,
		in.SourceSHA, ttl, in.Confidence, in.Status, boolInt(in.Pinned), in.CreatedBy, now, in.CreatedBy, now)
	if err != nil {
		return nil, err
	}
	m, err := s.getMemoryLocked(ctx, in.ProjectID, id)
	if err != nil {
		return nil, err
	}
	if err := s.indexMemoryLocked(ctx, *m); err != nil {
		return nil, err
	}
	return m, nil
}

// memoryExpiry is the expiry of a short-term memory saved now (24 hours unless minutes say otherwise).
func memoryExpiry(minutes int) string {
	if minutes <= 0 {
		minutes = 24 * 60
	}
	return time.Now().UTC().Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// memoryColumns are the columns scanMemory reads. A memory written before editors were kept counts as edited by
// its author.
const memoryColumns = `id, project_id, scope, category, title, content, citations_json, related_paths_json, tags_json,
	task_id, element_id, source_sha, ttl_expires_at, confidence, status, pinned, created_by, created_at,
	CASE WHEN updated_by = '' THEN created_by ELSE updated_by END, updated_at`

func scanMemory(row interface{ Scan(...any) error }) (Memory, error) {
	var m Memory
	var citStr, relStr, tagStr string
	var pinned int
	if err := row.Scan(&m.ID, &m.ProjectID, &m.Scope, &m.Category, &m.Title, &m.Content, &citStr, &relStr, &tagStr,
		&m.TaskID, &m.ElementID, &m.SourceSHA, &m.TTLExpiresAt, &m.Confidence, &m.Status, &pinned,
		&m.CreatedBy, &m.CreatedAt, &m.UpdatedBy, &m.UpdatedAt); err != nil {
		return m, err
	}
	m.Pinned = pinned != 0
	_ = json.Unmarshal([]byte(citStr), &m.Citations)
	_ = json.Unmarshal([]byte(relStr), &m.RelatedPaths)
	_ = json.Unmarshal([]byte(tagStr), &m.Tags)
	if m.Citations == nil {
		m.Citations = []CodeRef{}
	}
	if m.RelatedPaths == nil {
		m.RelatedPaths = []string{}
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	return m, nil
}

// indexMemoryLocked keeps the search row of a memory in step with it. Search is for what is true now, so an expired
// or resolved memory has none (lists still show a resolved one). The memory's in_search column records whether it
// has a row, so the expiry sweep need not look in the search table.
func (s *Store) indexMemoryLocked(ctx context.Context, m Memory) error {
	if expired(m.TTLExpiresAt, nowISO()) || m.Status == MemoryResolved {
		return s.dropMemorySearchLocked(ctx, []string{m.ID})
	}
	body := m.Content + "\n" + strings.Join(m.Tags, " ") + "\n" + strings.Join(m.RelatedPaths, " ")
	if err := upsertFTSExec(ctx, s.db, "memory", m.ID, m.ProjectID, m.Title, m.Scope+" · "+m.Category, body,
		map[string]any{"id": m.ID, "scope": m.Scope, "category": m.Category, "status": m.Status}); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE memories SET in_search = 1 WHERE id = ?`, m.ID)
	return err
}

// dropMemorySearchLocked removes the search rows of memories (ids are unique across projects) and marks them as out
// of search.
func (s *Store) dropMemorySearchLocked(ctx context.Context, ids []string) error {
	for len(ids) > 0 {
		chunk := ids[:min(len(ids), 400)]
		ids = ids[len(chunk):]
		in := `(?` + strings.Repeat(`, ?`, len(chunk)-1) + `)`
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM search_fts WHERE entity_type = 'memory' AND entity_id IN `+in,
			args...); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE memories SET in_search = 0 WHERE id IN `+in, args...); err != nil {
			return err
		}
	}
	return nil
}

func expired(ttlExpiresAt, now string) bool { return ttlExpiresAt != "" && ttlExpiresAt <= now }

// expiredInSearchLocked are the memories that still have a search row but should have none (in every project when
// projectID is empty): short-term ones past their expiry, and resolved ones, which a build from before the in_search
// column resolved without dropping their row. It reads only the memories table.
func (s *Store) expiredInSearchLocked(ctx context.Context, projectID string) ([]string, error) {
	where := `in_search = 1 AND (status = ? OR (ttl_expires_at <> '' AND ttl_expires_at <= ?))`
	args := []any{MemoryResolved, nowISO()}
	if projectID != "" {
		where += ` AND project_id = ?`
		args = append(args, projectID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM memories WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// dropExpiredMemorySearchLocked removes the search rows of short-term memories past their expiry, and of resolved
// ones that kept a row (in every project when projectID is empty), so a search never brings them back. The memories
// themselves stay for IncludeExpired and the resolved list. The search table is touched only when such a memory
// exists, once for each.
func (s *Store) dropExpiredMemorySearchLocked(ctx context.Context, projectID string) error {
	ids, err := s.expiredInSearchLocked(ctx, projectID)
	if err != nil || len(ids) == 0 {
		return err
	}
	return s.dropMemorySearchLocked(ctx, ids)
}

// ListMemories returns the memories of a project that match q, newest first, annotated with git drift. Short-term
// memories past their expiry are left out unless q.IncludeExpired.
func (s *Store) ListMemories(ctx context.Context, projectID string, q MemoryQuery) ([]Memory, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	if err := s.dropExpiredMemorySearchLocked(ctx, projectID); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	clauses := []string{"project_id = ?"}
	args := []any{projectID}
	if !q.IncludeExpired {
		clauses = append(clauses, "(ttl_expires_at = '' OR ttl_expires_at > ?)")
		args = append(args, nowISO())
	}
	for _, f := range []struct{ column, value string }{
		{"scope", q.Scope}, {"category", q.Category}, {"task_id", q.TaskID}, {"element_id", q.ElementID},
		{"status", q.Status},
	} {
		if f.value != "" {
			clauses = append(clauses, f.column+" = ?")
			args = append(args, f.value)
		}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+memoryColumns+` FROM memories WHERE `+strings.Join(clauses, " AND ")+` ORDER BY updated_at DESC`, args...)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	out := []Memory{}
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			rows.Close()
			s.mu.Unlock()
			return nil, err
		}
		if needle != "" && !strings.Contains(strings.ToLower(m.Title+" "+m.Content+" "+strings.Join(m.Tags, " ")), needle) {
			continue
		}
		out = append(out, m)
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
	}
	err = rows.Err()
	rows.Close()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo != nil && repo.RootPath != "" {
		for i := range out {
			d := ComputeDrift(ctx, repo.RootPath, out[i].SourceSHA, out[i].RelatedPaths)
			out[i].Drift = &d
		}
	}
	return out, nil
}

// GetMemory is one memory of a project, expired or not, without drift.
func (s *Store) GetMemory(ctx context.Context, projectID, id string) (*Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getMemoryLocked(ctx, projectID, id)
}

func (s *Store) getMemoryLocked(ctx context.Context, projectID, id string) (*Memory, error) {
	m, err := scanMemory(s.db.QueryRowContext(ctx,
		`SELECT `+memoryColumns+` FROM memories WHERE project_id = ? AND id = ?`, projectID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound(ctx, "Memory {id} not found.", i18n.P{"id": id})
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateMemory changes the fields p sets on a memory of the project, as by. It refreshes the memory's source SHA
// to the last indexed commit (the memory was checked now) and its search row.
func (s *Store) UpdateMemory(ctx context.Context, projectID, id string, p MemoryPatch, by string) (*Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.getMemoryLocked(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if p.ExpectedUpdatedAt != nil && *p.ExpectedUpdatedAt != m.UpdatedAt {
		return nil, conflict(ctx, "Someone changed this note in the meantime. Look at it again and repeat the change.")
	}
	wasShortTerm := m.Scope == "short_term"
	set := func(target *string, value *string) {
		if value != nil {
			*target = strings.TrimSpace(*value)
		}
	}
	set(&m.Title, p.Title)
	set(&m.Content, p.Content)
	set(&m.Category, p.Category)
	set(&m.TaskID, p.TaskID)
	set(&m.ElementID, p.ElementID)
	set(&m.Confidence, p.Confidence)
	if p.Scope != nil {
		if !validScopes[*p.Scope] {
			return nil, invalid(ctx, "The scope of a memory is long_term or short_term.")
		}
		m.Scope = *p.Scope
	}
	if p.Status != nil {
		if !validStatuses[*p.Status] {
			return nil, invalid(ctx, "The status of a memory is active or resolved.")
		}
		m.Status = *p.Status
	}
	if m.Title == "" || m.Content == "" {
		return nil, invalid(ctx, "A memory needs a title and content.")
	}
	if m.Category == "" {
		m.Category = "architecture"
	}
	if m.Confidence == "" {
		m.Confidence = "verified"
	}
	if p.Tags != nil {
		m.Tags = append([]string{}, (*p.Tags)...)
	}
	if p.RelatedPaths != nil {
		m.RelatedPaths = append([]string{}, (*p.RelatedPaths)...)
	}
	if p.Pinned != nil {
		m.Pinned = *p.Pinned
	}
	switch {
	case m.Scope == "long_term":
		m.TTLExpiresAt = ""
	case p.TTLMinutes != nil:
		m.TTLExpiresAt = memoryExpiry(*p.TTLMinutes)
	case !wasShortTerm:
		m.TTLExpiresAt = memoryExpiry(0)
	}
	if cfg, err := s.getRepoLocked(ctx, projectID); err == nil && cfg.LastIndexedSHA != "" {
		m.SourceSHA = cfg.LastIndexedSHA
	}
	if by != "" {
		m.UpdatedBy = by
	}
	m.UpdatedAt = nowISO()
	relBytes, _ := json.Marshal(m.RelatedPaths)
	tagBytes, _ := json.Marshal(m.Tags)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE memories SET scope = ?, category = ?, title = ?, content = ?, related_paths_json = ?, tags_json = ?,
		   task_id = ?, element_id = ?, source_sha = ?, ttl_expires_at = ?, confidence = ?, status = ?, pinned = ?,
		   updated_by = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		m.Scope, m.Category, m.Title, m.Content, string(relBytes), string(tagBytes), m.TaskID, m.ElementID,
		m.SourceSHA, m.TTLExpiresAt, m.Confidence, m.Status, boolInt(m.Pinned), m.UpdatedBy, m.UpdatedAt,
		projectID, id); err != nil {
		return nil, err
	}
	if err := s.indexMemoryLocked(ctx, *m); err != nil {
		return nil, err
	}
	return m, nil
}

// ResolveMemory marks a memory of the project as resolved by by: it stays for the record in lists of resolved or all
// memories, but search, lists of active knowledge and the digest leave it out. It keeps the source SHA: nobody
// checked the memory against the code now.
func (s *Store) ResolveMemory(ctx context.Context, projectID, id, by string) (*Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.getMemoryLocked(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	m.Status = MemoryResolved
	if by != "" {
		m.UpdatedBy = by
	}
	m.UpdatedAt = nowISO()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE memories SET status = ?, updated_by = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		m.Status, m.UpdatedBy, m.UpdatedAt, projectID, id); err != nil {
		return nil, err
	}
	if err := s.indexMemoryLocked(ctx, *m); err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteMemory deletes a memory of the project and its search row; false when the project has no such memory.
func (s *Store) DeleteMemory(ctx context.Context, projectID, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `DELETE FROM memories WHERE project_id = ? AND id = ?`, projectID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, nil
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM search_fts WHERE entity_type = 'memory' AND entity_id = ? AND project_id = ?`, id, projectID)
	return true, err
}
