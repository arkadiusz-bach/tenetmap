package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

// --- Agent API Keys -------------------------------------------------------------------------------------------------

// CreateAPIKeyInput configures a new Agent API key.
type CreateAPIKeyInput struct {
	TenantID    string
	ProjectID   string
	Name        string
	AgentType   string
	Environment string
	Role        Role
	Scopes      []string
	ExpiresIn   time.Duration // 0 = no expiration
	MemberID    string
}

// CreateAPIKey creates an active API key for an agent or integration and returns the key metadata + one-time secret.
func (s *Service) CreateAPIKey(ctx context.Context, actor *Principal, in CreateAPIKeyInput, meta RequestMeta) (*APIKey, string, error) {
	if actor == nil || !actor.CanWrite(in.ProjectID) {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "Write or administrator access is required to create API keys."))
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "API key name is required."))
	}
	role := in.Role
	if role == "" {
		role = RoleWrite
	}
	if !ValidTenantRole(role) {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Choose a valid role."))
	}
	// A non-admin cannot mint an admin API key.
	if role == RoleAdmin && !actor.CanAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "Only an administrator can create an admin API key."))
	}
	tenantID := in.TenantID
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "You can only create API keys in your own workspace."))
	}
	scopes := in.Scopes
	if len(scopes) == 0 {
		scopes = []string{"mcp", "hooks", "api"}
	}
	agentType := strings.TrimSpace(in.AgentType)
	if agentType == "" {
		agentType = "custom"
	}

	randPart, err := RandomToken(32)
	if err != nil {
		return nil, "", err
	}
	rawKey := APIKeyPrefix + randPart
	prefix := rawKey[:14]
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")
	expStr := ""
	if in.ExpiresIn > 0 {
		expStr = now.Add(in.ExpiresIn).Format("2006-01-02T15:04:05.000Z")
	}
	scopesBytes, _ := json.Marshal(scopes)

	key := &APIKey{
		ID:          "key_" + uuid.NewString()[:12],
		TenantID:    tenantID,
		ProjectID:   strings.TrimSpace(in.ProjectID),
		CreatedBy:   actor.UserID,
		MemberID:    strings.TrimSpace(in.MemberID),
		Name:        name,
		AgentType:   agentType,
		Environment: strings.TrimSpace(in.Environment),
		KeyPrefix:   prefix,
		Role:        role,
		Scopes:      scopes,
		Status:      "active",
		ExpiresAt:   expStr,
		CreatedAt:   nowStr,
	}

	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO api_keys(id,tenant_id,project_id,created_by,member_id,name,agent_type,environment,key_prefix,key_hash,role,scopes_json,status,expires_at,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,'active',?,?)`,
			key.ID, key.TenantID, key.ProjectID, key.CreatedBy, key.MemberID, key.Name, key.AgentType, key.Environment,
			key.KeyPrefix, SHA256Hex(rawKey), string(key.Role), string(scopesBytes), key.ExpiresAt, key.CreatedAt)
		return err
	})
	if err != nil {
		return nil, "", err
	}

	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "apikey.created",
		Provider:    actor.Provider,
		TargetType:  "api_key",
		TargetID:    key.ID,
		TargetLabel: key.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"role": string(role), "project_id": key.ProjectID, "agent_type": key.AgentType, "prefix": prefix},
	})
	return key, rawKey, nil
}

// ListAPIKeys lists API keys in tenantID (admin sees all tenant keys; non-admin sees own keys).
func (s *Service) ListAPIKeys(ctx context.Context, actor *Principal, tenantID string) ([]APIKey, error) {
	if actor == nil {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "You can only view API keys in your own workspace."))
	}
	out := []APIKey{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error
		if actor.CanAdmin() {
			rows, err = tx.Query(`SELECT id,tenant_id,project_id,created_by,member_id,name,agent_type,environment,key_prefix,role,scopes_json,status,expires_at,last_used_at,last_used_ip,created_at,revoked_at,revoked_by
				FROM api_keys WHERE tenant_id=? ORDER BY created_at DESC`, tenantID)
		} else {
			rows, err = tx.Query(`SELECT id,tenant_id,project_id,created_by,member_id,name,agent_type,environment,key_prefix,role,scopes_json,status,expires_at,last_used_at,last_used_ip,created_at,revoked_at,revoked_by
				FROM api_keys WHERE tenant_id=? AND created_by=? ORDER BY created_at DESC`, tenantID, actor.UserID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k APIKey
			var scopesJSON string
			if err := rows.Scan(&k.ID, &k.TenantID, &k.ProjectID, &k.CreatedBy, &k.MemberID, &k.Name, &k.AgentType,
				&k.Environment, &k.KeyPrefix, &k.Role, &scopesJSON, &k.Status, &k.ExpiresAt, &k.LastUsedAt, &k.LastUsedIP,
				&k.CreatedAt, &k.RevokedAt, &k.RevokedBy); err != nil {
				return err
			}
			_ = json.Unmarshal([]byte(scopesJSON), &k.Scopes)
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

// AuthenticateAPIKey verifies a raw tm_ak_* key and returns its agent Principal.
func (s *Service) AuthenticateAPIKey(ctx context.Context, rawKey, ip string, touch bool) (*Principal, error) {
	if !strings.HasPrefix(rawKey, APIKeyPrefix) {
		return nil, nil
	}
	var (
		k          APIKey
		scopesJSON string
		tenantName string
		tenStatus  string
	)
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow(`SELECT k.id,k.tenant_id,t.name,t.status,k.project_id,k.member_id,k.name,k.agent_type,
			k.key_prefix,k.role,k.scopes_json,k.status,k.expires_at,k.last_used_at
			FROM api_keys k JOIN tenants t ON t.id=k.tenant_id
			WHERE k.key_hash=?`, SHA256Hex(rawKey)).
			Scan(&k.ID, &k.TenantID, &tenantName, &tenStatus, &k.ProjectID, &k.MemberID, &k.Name, &k.AgentType,
				&k.KeyPrefix, &k.Role, &scopesJSON, &k.Status, &k.ExpiresAt, &k.LastUsedAt)
	})
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	if k.Status != "active" || tenStatus == "suspended" {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    k.TenantID,
			ActorName:   k.Name,
			ActorType:   "agent",
			Action:      "apikey.used",
			Provider:    "api_key",
			TargetType:  "api_key",
			TargetID:    k.ID,
			TargetLabel: k.Name,
			Status:      "denied",
			Reason:      "key_" + k.Status,
			IPAddress:   ip,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "The API key is not active."))
	}
	if k.ExpiresAt != "" {
		if exp, err := time.Parse(time.RFC3339Nano, k.ExpiresAt); err == nil && time.Now().UTC().After(exp) {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "The API key has expired."))
		}
	}
	_ = json.Unmarshal([]byte(scopesJSON), &k.Scopes)

	if touch {
		stale := k.LastUsedAt == ""
		if !stale {
			if last, err := time.Parse(time.RFC3339Nano, k.LastUsedAt); err != nil || time.Since(last) >= time.Minute {
				stale = true
			}
		}
		if stale {
			now := nowISO()
			_ = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
				_, e := tx.Exec("UPDATE api_keys SET last_used_at=?, last_used_ip=? WHERE id=?", now, ip, k.ID)
				return e
			})
			s.RecordAudit(ctx, AuditEvent{
				TenantID:    k.TenantID,
				ActorName:   k.Name,
				ActorType:   "agent",
				Action:      "apikey.used",
				Provider:    "api_key",
				TargetType:  "api_key",
				TargetID:    k.ID,
				TargetLabel: k.Name,
				Status:      "success",
				IPAddress:   ip,
				Details:     map[string]any{"prefix": k.KeyPrefix, "agent_type": k.AgentType},
			})
		}
	}

	return &Principal{
		Name:         k.Name,
		TenantID:     k.TenantID,
		TenantName:   tenantName,
		TenantRole:   k.Role,
		ProjectScope: k.ProjectID,
		AuthType:     "api_key",
		Provider:     "api_key",
		APIKeyID:     k.ID,
		Scopes:       k.Scopes,
		IsAgent:      true,
	}, nil
}

// ExchangeAPIKeyForJWT implements OAuth2 grant_type=client_credentials using an Agent API key.
func (s *Service) ExchangeAPIKeyForJWT(ctx context.Context, clientID, clientSecret string, meta RequestMeta) (*TokenPair, error) {
	p, err := s.AuthenticateAPIKey(ctx, clientSecret, meta.IPAddress, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorName: clientID,
			ActorType: "agent",
			Action:    "auth.login.failed",
			Provider:  "api_key",
			Status:    "failure",
			Reason:    "invalid_client_credentials",
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid API key credentials."))
	}
	if clientID != "" && clientID != p.APIKeyID && !strings.HasPrefix(clientSecret, clientID) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid client_id for this API key."))
	}
	token, err := s.signAccessToken(p, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.cfg.AccessTTL.Seconds()),
		Scope:       strings.Join(p.Scopes, " "),
		TenantID:    p.TenantID,
		Role:        p.TenantRole,
	}, nil
}

// RotateAPIKey replaces the secret of an existing API key immediately.
func (s *Service) RotateAPIKey(ctx context.Context, actor *Principal, keyID string, meta RequestMeta) (*APIKey, string, error) {
	if actor == nil {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	randPart, err := RandomToken(32)
	if err != nil {
		return nil, "", err
	}
	rawKey := APIKeyPrefix + randPart
	prefix := rawKey[:14]
	var k APIKey
	var scopesJSON string
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT id,tenant_id,project_id,created_by,member_id,name,agent_type,environment,role,scopes_json,status,expires_at,created_at
			FROM api_keys WHERE id=?`, keyID).
			Scan(&k.ID, &k.TenantID, &k.ProjectID, &k.CreatedBy, &k.MemberID, &k.Name, &k.AgentType, &k.Environment,
				&k.Role, &scopesJSON, &k.Status, &k.ExpiresAt, &k.CreatedAt); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "API key not found."))
			}
			return err
		}
		if err := ensureCanManageKey(ctx, actor, k); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE api_keys SET key_prefix=?, key_hash=?, status='active', revoked_at='', revoked_by='' WHERE id=?",
			prefix, SHA256Hex(rawKey), keyID)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	k.KeyPrefix = prefix
	k.Status = "active"
	_ = json.Unmarshal([]byte(scopesJSON), &k.Scopes)
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    k.TenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "apikey.rotated",
		Provider:    actor.Provider,
		TargetType:  "api_key",
		TargetID:    k.ID,
		TargetLabel: k.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return &k, rawKey, nil
}

// SetAPIKeyStatus approves ("active"), blocks ("blocked"), or revokes ("revoked") an API key.
func (s *Service) SetAPIKeyStatus(ctx context.Context, actor *Principal, keyID, nextStatus string, meta RequestMeta) error {
	if actor == nil {
		return apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	if nextStatus != "active" && nextStatus != "blocked" && nextStatus != "revoked" {
		return apperr.Invalidf(i18n.T(ctx, "Invalid API key status."))
	}
	var k APIKey
	now := nowISO()
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT id,tenant_id,created_by,name,status FROM api_keys WHERE id=?", keyID).
			Scan(&k.ID, &k.TenantID, &k.CreatedBy, &k.Name, &k.Status); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "API key not found."))
			}
			return err
		}
		if err := ensureCanManageKey(ctx, actor, k); err != nil {
			return err
		}
		if nextStatus == "active" {
			if !actor.CanAdmin() {
				return apperr.Forbiddenf(i18n.T(ctx, "Only an administrator can approve or reactivate an API key."))
			}
			_, err := tx.Exec("UPDATE api_keys SET status='active', revoked_at='', revoked_by='' WHERE id=?", keyID)
			return err
		}
		_, err := tx.Exec("UPDATE api_keys SET status=?, revoked_at=?, revoked_by=? WHERE id=?",
			nextStatus, now, actor.UserID, keyID)
		return err
	})
	if err != nil {
		return err
	}
	action := "apikey.revoked"
	if nextStatus == "blocked" {
		action = "apikey.blocked"
	} else if nextStatus == "active" {
		action = "apikey.approved"
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    k.TenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      action,
		Provider:    actor.Provider,
		TargetType:  "api_key",
		TargetID:    k.ID,
		TargetLabel: k.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return nil
}

func ensureCanManageKey(ctx context.Context, actor *Principal, k APIKey) error {
	if actor.IsSuperAdmin() {
		return nil
	}
	if k.TenantID != actor.TenantID {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only manage API keys in your own workspace."))
	}
	if actor.CanAdmin() || (actor.UserID != "" && k.CreatedBy == actor.UserID) {
		return nil
	}
	return apperr.Forbiddenf(i18n.T(ctx, "You do not have permission to manage this API key."))
}

// --- Agent Self-Registration Tokens ---------------------------------------------------------------------------------

// CreateAgentRegistration creates a registration token that allows coding agents to self-register for an API key.
func (s *Service) CreateAgentRegistration(ctx context.Context, actor *Principal, tenantID, projectID, name string, role Role, scopes []string, autoApprove bool, maxUses int, ttl time.Duration, meta RequestMeta) (*AgentRegistrationToken, string, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if role == "" {
		role = RoleWrite
	}
	if !ValidTenantRole(role) {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Choose a valid role."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "You can only create registration tokens in your own workspace."))
	}
	if len(scopes) == 0 {
		scopes = []string{"mcp", "hooks", "api"}
	}
	if maxUses <= 0 {
		maxUses = 1
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	randPart, err := RandomToken(24)
	if err != nil {
		return nil, "", err
	}
	rawToken := RegTokenPrefix + randPart
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")
	expStr := now.Add(ttl).Format("2006-01-02T15:04:05.000Z")
	scopesBytes, _ := json.Marshal(scopes)

	reg := &AgentRegistrationToken{
		ID:          "reg_" + uuid.NewString()[:12],
		TenantID:    tenantID,
		ProjectID:   strings.TrimSpace(projectID),
		Name:        strings.TrimSpace(name),
		Role:        role,
		Scopes:      scopes,
		AutoApprove: autoApprove,
		MaxUses:     maxUses,
		Uses:        0,
		Status:      "active",
		CreatedBy:   actor.UserID,
		ExpiresAt:   expStr,
		CreatedAt:   nowStr,
	}
	aa := 0
	if autoApprove {
		aa = 1
	}
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO agent_registrations(id,tenant_id,project_id,name,role,scopes_json,token_hash,auto_approve,max_uses,uses,status,created_by,expires_at,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,0,'active',?,?,?)`,
			reg.ID, reg.TenantID, reg.ProjectID, reg.Name, string(reg.Role), string(scopesBytes), SHA256Hex(rawToken),
			aa, reg.MaxUses, reg.CreatedBy, reg.ExpiresAt, reg.CreatedAt)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "agent.registration_token.created",
		Provider:    actor.Provider,
		TargetType:  "agent_registration",
		TargetID:    reg.ID,
		TargetLabel: reg.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"role": string(role), "project_id": reg.ProjectID, "auto_approve": autoApprove, "max_uses": maxUses},
	})
	return reg, rawToken, nil
}

// ListAgentRegistrations lists agent registration tokens for tenantID.
func (s *Service) ListAgentRegistrations(ctx context.Context, actor *Principal, tenantID string) ([]AgentRegistrationToken, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "You can only view registration tokens in your own workspace."))
	}
	now := nowISO()
	out := []AgentRegistrationToken{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id,tenant_id,project_id,name,role,scopes_json,auto_approve,max_uses,uses,status,created_by,expires_at,created_at
			FROM agent_registrations WHERE tenant_id=? ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r AgentRegistrationToken
			var scopesJSON string
			var aa int
			if err := rows.Scan(&r.ID, &r.TenantID, &r.ProjectID, &r.Name, &r.Role, &scopesJSON, &aa,
				&r.MaxUses, &r.Uses, &r.Status, &r.CreatedBy, &r.ExpiresAt, &r.CreatedAt); err != nil {
				return err
			}
			r.AutoApprove = aa == 1
			_ = json.Unmarshal([]byte(scopesJSON), &r.Scopes)
			if r.Status == "active" && r.ExpiresAt < now {
				r.Status = "expired"
			} else if r.Status == "active" && r.Uses >= r.MaxUses {
				r.Status = "exhausted"
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeAgentRegistration disables an agent registration token.
func (s *Service) RevokeAgentRegistration(ctx context.Context, actor *Principal, regID string, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	return s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var tenantID string
		if err := tx.QueryRow("SELECT tenant_id FROM agent_registrations WHERE id=?", regID).Scan(&tenantID); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "Registration token not found."))
			}
			return err
		}
		if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
			return apperr.Forbiddenf(i18n.T(ctx, "You can only revoke registration tokens in your own workspace."))
		}
		_, err := tx.Exec("UPDATE agent_registrations SET status='revoked' WHERE id=?", regID)
		return err
	})
}

// RegisterAgentWithToken allows an external coding agent (e.g. Claude Code, Codex, CI) to register itself
// using an admin-issued registration token and obtain its own API key.
func (s *Service) RegisterAgentWithToken(ctx context.Context, regToken, agentName, agentType, environment string, meta RequestMeta) (*APIKey, string, error) {
	regToken = strings.TrimSpace(regToken)
	agentName = strings.TrimSpace(agentName)
	if regToken == "" {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Registration token is required."))
	}
	if agentName == "" {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Agent name is required."))
	}
	if agentType == "" {
		agentType = "custom"
	}

	randPart, err := RandomToken(32)
	if err != nil {
		return nil, "", err
	}
	rawKey := APIKeyPrefix + randPart
	prefix := rawKey[:14]
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")

	var key APIKey
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var (
			regID, tenantID, projectID, roleStr, scopesJSON, status, expiresAt, createdBy string
			autoApprove, maxUses, uses                                                    int
		)
		if err := tx.QueryRow(`SELECT id,tenant_id,project_id,role,scopes_json,auto_approve,max_uses,uses,status,expires_at,created_by
			FROM agent_registrations WHERE token_hash=?`, SHA256Hex(regToken)).
			Scan(&regID, &tenantID, &projectID, &roleStr, &scopesJSON, &autoApprove, &maxUses, &uses, &status, &expiresAt, &createdBy); err != nil {
			if isNoRows(err) {
				return apperr.Forbiddenf(i18n.T(ctx, "Invalid registration token."))
			}
			return err
		}
		if status != "active" {
			return apperr.Forbiddenf(i18n.T(ctx, "This registration token is no longer active."))
		}
		if exp, err := time.Parse(time.RFC3339Nano, expiresAt); err == nil && now.After(exp) {
			return apperr.Forbiddenf(i18n.T(ctx, "This registration token has expired."))
		}
		if uses >= maxUses {
			return apperr.Forbiddenf(i18n.T(ctx, "This registration token has reached its usage limit."))
		}

		nextUses := uses + 1
		nextRegStatus := "active"
		if nextUses >= maxUses {
			nextRegStatus = "exhausted"
		}
		if _, err := tx.Exec("UPDATE agent_registrations SET uses=?, status=? WHERE id=?", nextUses, nextRegStatus, regID); err != nil {
			return err
		}

		keyStatus := "active"
		if autoApprove == 0 {
			keyStatus = "pending"
		}
		key = APIKey{
			ID:          "key_" + uuid.NewString()[:12],
			TenantID:    tenantID,
			ProjectID:   projectID,
			CreatedBy:   createdBy,
			Name:        agentName,
			AgentType:   agentType,
			Environment: strings.TrimSpace(environment),
			KeyPrefix:   prefix,
			Role:        Role(roleStr),
			Status:      keyStatus,
			CreatedAt:   nowStr,
		}
		_ = json.Unmarshal([]byte(scopesJSON), &key.Scopes)
		_, err := tx.Exec(`INSERT INTO api_keys(id,tenant_id,project_id,created_by,member_id,name,agent_type,environment,key_prefix,key_hash,role,scopes_json,status,expires_at,created_at)
			VALUES(?,?,?,?,'',?,?,?,?,?,?,?,?,'',?)`,
			key.ID, key.TenantID, key.ProjectID, key.CreatedBy, key.Name, key.AgentType, key.Environment,
			key.KeyPrefix, SHA256Hex(rawKey), string(key.Role), scopesJSON, key.Status, key.CreatedAt)
		return err
	})
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorName: agentName,
			ActorType: "agent",
			Action:    "agent.registered",
			Provider:  "api_key",
			Status:    "failure",
			Reason:    err.Error(),
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
		})
		return nil, "", err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    key.TenantID,
		ActorName:   key.Name,
		ActorType:   "agent",
		Action:      "agent.registered",
		Provider:    "api_key",
		TargetType:  "api_key",
		TargetID:    key.ID,
		TargetLabel: key.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"status": key.Status, "role": string(key.Role), "project_id": key.ProjectID, "agent_type": key.AgentType},
	})
	return &key, rawKey, nil
}

// --- Audit Logging --------------------------------------------------------------------------------------------------

// RecordAudit writes an immutable audit event to auth.sqlite3.
func (s *Service) RecordAudit(ctx context.Context, ev AuditEvent) {
	if s == nil || s.store == nil {
		return
	}
	if ev.ID == "" {
		ev.ID = "aud_" + uuid.NewString()[:12]
	}
	if ev.Timestamp == "" {
		ev.Timestamp = nowISO()
	}
	if ev.ActorType == "" {
		ev.ActorType = "user"
	}
	if ev.Status == "" {
		ev.Status = "success"
	}
	details := "{}"
	if len(ev.Details) > 0 {
		if b, err := json.Marshal(ev.Details); err == nil {
			details = string(b)
		}
	}
	_ = s.store.withTx(context.Background(), true, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO audit_logs(id,timestamp,tenant_id,actor_user_id,actor_email,actor_name,actor_type,action,provider,target_type,target_id,target_label,status,reason,ip_address,user_agent,details_json)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			ev.ID, ev.Timestamp, ev.TenantID, ev.ActorUserID, ev.ActorEmail, ev.ActorName, ev.ActorType,
			ev.Action, ev.Provider, ev.TargetType, ev.TargetID, ev.TargetLabel, ev.Status, ev.Reason,
			ev.IPAddress, ev.UserAgent, details)
		return err
	})
}

// QueryAudit retrieves filtered audit events with total count.
func (s *Service) QueryAudit(ctx context.Context, actor *Principal, f AuditFilter, selfOnly bool) ([]AuditEvent, int, error) {
	if actor == nil {
		return nil, 0, apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	if !selfOnly && !actor.CanAdmin() {
		return nil, 0, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required to view the audit log."))
	}
	where := []string{"1=1"}
	args := []any{}

	if selfOnly {
		where = append(where, "actor_user_id=?")
		args = append(args, actor.UserID)
	} else if !actor.IsSuperAdmin() {
		where = append(where, "tenant_id=?")
		args = append(args, actor.TenantID)
	} else if f.TenantID != "" {
		where = append(where, "tenant_id=?")
		args = append(args, f.TenantID)
	}

	if f.ActorUserID != "" {
		where = append(where, "actor_user_id=?")
		args = append(args, f.ActorUserID)
	}
	if f.Actor != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(f.Actor)) + "%"
		where = append(where, "(LOWER(actor_email) LIKE ? OR LOWER(actor_name) LIKE ?)")
		args = append(args, like, like)
	}
	if f.Action != "" {
		if strings.HasSuffix(f.Action, "*") {
			where = append(where, "action LIKE ?")
			args = append(args, strings.TrimSuffix(f.Action, "*")+"%")
		} else {
			where = append(where, "action=?")
			args = append(args, f.Action)
		}
	}
	if f.Provider != "" {
		where = append(where, "provider=?")
		args = append(args, f.Provider)
	}
	if f.Status != "" {
		where = append(where, "status=?")
		args = append(args, f.Status)
	}
	if f.From != "" {
		where = append(where, "timestamp >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "timestamp <= ?")
		args = append(args, f.To)
	}
	if f.Query != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(f.Query)) + "%"
		where = append(where, "(LOWER(actor_email) LIKE ? OR LOWER(actor_name) LIKE ? OR LOWER(action) LIKE ? OR LOWER(target_label) LIKE ? OR LOWER(reason) LIKE ? OR LOWER(ip_address) LIKE ?)")
		args = append(args, like, like, like, like, like, like)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	cond := strings.Join(where, " AND ")
	var total int
	events := []AuditEvent{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE "+cond, args...).Scan(&total); err != nil {
			return err
		}
		qArgs := append(append([]any{}, args...), limit, offset)
		rows, err := tx.Query(`SELECT id,timestamp,tenant_id,actor_user_id,actor_email,actor_name,actor_type,action,provider,target_type,target_id,target_label,status,reason,ip_address,user_agent,details_json
			FROM audit_logs WHERE `+cond+` ORDER BY timestamp DESC LIMIT ? OFFSET ?`, qArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev AuditEvent
			var detailsJSON string
			if err := rows.Scan(&ev.ID, &ev.Timestamp, &ev.TenantID, &ev.ActorUserID, &ev.ActorEmail, &ev.ActorName,
				&ev.ActorType, &ev.Action, &ev.Provider, &ev.TargetType, &ev.TargetID, &ev.TargetLabel, &ev.Status,
				&ev.Reason, &ev.IPAddress, &ev.UserAgent, &detailsJSON); err != nil {
				return err
			}
			if detailsJSON != "" && detailsJSON != "{}" {
				_ = json.Unmarshal([]byte(detailsJSON), &ev.Details)
			}
			events = append(events, ev)
		}
		return rows.Err()
	})
	return events, total, err
}

// ExportAuditCSV formats audit events as RFC 4180 CSV.
func ExportAuditCSV(events []AuditEvent) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{
		"timestamp", "tenant_id", "actor_type", "actor_email", "actor_name",
		"action", "provider", "status", "reason", "target_type", "target_id", "target_label",
		"ip_address", "user_agent",
	}); err != nil {
		return nil, err
	}
	for _, ev := range events {
		if err := w.Write([]string{
			ev.Timestamp, ev.TenantID, ev.ActorType, ev.ActorEmail, ev.ActorName,
			ev.Action, ev.Provider, ev.Status, ev.Reason, ev.TargetType, ev.TargetID, ev.TargetLabel,
			ev.IPAddress, ev.UserAgent,
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
