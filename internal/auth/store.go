package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const DefaultTenantID = "default"

// Store manages the dedicated auth.sqlite3 database in MAP_STATE_DIR.
type Store struct {
	path  string
	mu    sync.Mutex
	read  *sql.DB
	write *sql.DB
}

// OpenStore opens or creates auth.sqlite3 in stateDir and ensures its schema and default tenant exist.
func OpenStore(stateDir, defaultTenantName string) (*Store, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(stateDir, "auth.sqlite3")
	dsn := "file:" + path + "?_pragma=busy_timeout(15000)&_pragma=foreign_keys(ON)"
	readDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	writeDB, err := sql.Open("sqlite", dsn+"&_txlock=immediate")
	if err != nil {
		readDB.Close()
		return nil, err
	}
	writeDB.SetMaxOpenConns(1)
	s := &Store{path: path, read: readDB, write: writeDB}
	if err := s.init(defaultTenantName); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database handles.
func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.read != nil {
		s.read.Close()
		s.read = nil
	}
	if s.write != nil {
		s.write.Close()
		s.write = nil
	}
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func (s *Store) init(defaultTenantName string) error {
	if _, err := s.write.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	if defaultTenantName == "" {
		defaultTenantName = "Default Workspace"
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS tenants (
			id TEXT PRIMARY KEY,
			slug TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			domain TEXT NOT NULL DEFAULT '',
			settings_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			username TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			password_hash TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT 'database',
			provider_sub TEXT NOT NULL DEFAULT '',
			global_role TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'active',
			block_reason TEXT NOT NULL DEFAULT '',
			blocked_at TEXT NOT NULL DEFAULT '',
			blocked_by TEXT NOT NULL DEFAULT '',
			token_version INTEGER NOT NULL DEFAULT 1,
			failed_login_count INTEGER NOT NULL DEFAULT 0,
			locked_until TEXT NOT NULL DEFAULT '',
			last_login_at TEXT NOT NULL DEFAULT '',
			last_login_ip TEXT NOT NULL DEFAULT '',
			last_login_provider TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_users_provider_sub ON users(provider, provider_sub)`,
		`CREATE TABLE IF NOT EXISTS tenant_memberships (
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			role TEXT NOT NULL DEFAULT 'read',
			project_scoped INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'active',
			block_reason TEXT NOT NULL DEFAULT '',
			blocked_at TEXT NOT NULL DEFAULT '',
			blocked_by TEXT NOT NULL DEFAULT '',
			invited_by TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS project_memberships (
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			role TEXT NOT NULL DEFAULT 'read',
			invited_by TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (project_id, user_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_memberships_tenant ON project_memberships(tenant_id, user_id)`,
		`CREATE TABLE IF NOT EXISTS tenant_projects (
			project_id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tenant_projects_tenant ON tenant_projects(tenant_id)`,
		`CREATE TABLE IF NOT EXISTS invitations (
			id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL DEFAULT '',
			email TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'write',
			token_hash TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL DEFAULT 'pending',
			invited_by TEXT NOT NULL DEFAULT '',
			accepted_by TEXT NOT NULL DEFAULT '',
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			accepted_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_invitations_email ON invitations(email, status)`,
		`CREATE TABLE IF NOT EXISTS refresh_tokens (
			id TEXT PRIMARY KEY,
			family_id TEXT NOT NULL,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			token_hash TEXT NOT NULL UNIQUE,
			provider TEXT NOT NULL DEFAULT 'database',
			ip_address TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT '',
			expires_at TEXT NOT NULL,
			revoked_at TEXT NOT NULL DEFAULT '',
			replaced_by TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id, revoked_at)`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family ON refresh_tokens(family_id)`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL DEFAULT '',
			created_by TEXT NOT NULL DEFAULT '',
			member_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			agent_type TEXT NOT NULL DEFAULT 'custom',
			environment TEXT NOT NULL DEFAULT '',
			key_prefix TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL DEFAULT 'write',
			scopes_json TEXT NOT NULL DEFAULT '["mcp","hooks","api"]',
			status TEXT NOT NULL DEFAULT 'active',
			expires_at TEXT NOT NULL DEFAULT '',
			last_used_at TEXT NOT NULL DEFAULT '',
			last_used_ip TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			revoked_at TEXT NOT NULL DEFAULT '',
			revoked_by TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_tenant ON api_keys(tenant_id, status)`,
		`CREATE TABLE IF NOT EXISTS agent_registrations (
			id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'write',
			scopes_json TEXT NOT NULL DEFAULT '["mcp","hooks","api"]',
			token_hash TEXT NOT NULL UNIQUE,
			auto_approve INTEGER NOT NULL DEFAULT 1,
			max_uses INTEGER NOT NULL DEFAULT 1,
			uses INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'active',
			created_by TEXT NOT NULL DEFAULT '',
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS oauth_states (
			state TEXT PRIMARY KEY,
			provider TEXT NOT NULL,
			code_verifier TEXT NOT NULL,
			nonce TEXT NOT NULL,
			invite_token TEXT NOT NULL DEFAULT '',
			tenant_id TEXT NOT NULL DEFAULT '',
			redirect_after TEXT NOT NULL DEFAULT '/',
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id TEXT PRIMARY KEY,
			timestamp TEXT NOT NULL,
			tenant_id TEXT NOT NULL DEFAULT '',
			actor_user_id TEXT NOT NULL DEFAULT '',
			actor_email TEXT NOT NULL DEFAULT '',
			actor_name TEXT NOT NULL DEFAULT '',
			actor_type TEXT NOT NULL DEFAULT 'user',
			action TEXT NOT NULL,
			provider TEXT NOT NULL DEFAULT '',
			target_type TEXT NOT NULL DEFAULT '',
			target_id TEXT NOT NULL DEFAULT '',
			target_label TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'success',
			reason TEXT NOT NULL DEFAULT '',
			ip_address TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT '',
			details_json TEXT NOT NULL DEFAULT '{}'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit_logs(timestamp DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_tenant_ts ON audit_logs(tenant_id, timestamp DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_actor_ts ON audit_logs(actor_user_id, timestamp DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_action_ts ON audit_logs(action, timestamp DESC)`,
	}

	tx, err := s.write.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("auth schema init: %w", err)
		}
	}
	now := nowISO()
	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO tenants(id, slug, name, status, domain, settings_json, created_at, updated_at)
		 VALUES(?, ?, ?, 'active', '', '{}', ?, ?)`,
		DefaultTenantID, DefaultTenantID, defaultTenantName, now, now,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) withTx(ctx context.Context, write bool, fn func(*sql.Tx) error) error {
	db := s.read
	if write {
		db = s.write
	}
	var tx *sql.Tx
	var err error
	for attempt := 0; ; attempt++ {
		tx, err = db.BeginTx(ctx, nil)
		if err == nil || attempt > 50 || !isBusy(err) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func isBusy(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "database is locked"))
}

// isNotFound reports whether err is sql.ErrNoRows.
func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
