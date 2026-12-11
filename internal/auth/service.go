package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

const (
	AccessCookieName  = "tenetmap_access"
	RefreshCookieName = "tenetmap_refresh"
	APIKeyPrefix      = "tm_ak_"
	RegTokenPrefix    = "tm_reg_"
	InviteTokenPrefix = "tm_inv_"
	maxFailedLogins   = 10
	lockoutDuration   = 15 * time.Minute
)

var (
	emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	slugRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$`)
)

// Service orchestrates authentication, multi-tenancy, RBAC, agent API keys, invitations, and audit logs.
type Service struct {
	cfg   Config
	store *Store
	jwt   *JWTManager
	oidc  *oidcManager
}

// NewService creates an initialized auth Service backed by stateDir/auth.sqlite3.
func NewService(stateDir string, cfg Config) (*Service, error) {
	st, err := OpenStore(stateDir, cfg.DefaultTenantName)
	if err != nil {
		return nil, err
	}
	jm, err := NewJWTManager(stateDir, cfg.Issuer, cfg.JWTSecret)
	if err != nil {
		st.Close()
		return nil, err
	}
	svc := &Service{
		cfg:   cfg,
		store: st,
		jwt:   jm,
		oidc:  newOIDCManager(nil),
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		st.Close()
		return nil, err
	}
	return svc, nil
}

// SetHTTPClient overrides the HTTP client used for OIDC/JWKS calls (primarily for tests).
func (s *Service) SetHTTPClient(client *http.Client) {
	s.oidc = newOIDCManager(client)
}

// Close closes the underlying auth database.
func (s *Service) Close() {
	if s != nil && s.store != nil {
		s.store.Close()
	}
}

// Config returns the active auth configuration.
func (s *Service) Config() Config { return s.cfg }

// Enabled reports whether authentication is active.
func (s *Service) Enabled() bool { return s != nil && s.cfg.Enabled() }

// MultiTenant reports whether multi-tenancy is enabled.
func (s *Service) MultiTenant() bool { return s != nil && s.cfg.MultiTenant }

// JWKS returns the public JSON Web Key Set for Tenetmap JWT verification.
func (s *Service) JWKS() map[string]any { return s.jwt.JWKS() }

// Bootstrap creates the initial super_admin when TENETMAP_ADMIN_EMAIL + TENETMAP_ADMIN_PASSWORD are set
// and no active super_admin exists yet.
func (s *Service) Bootstrap(ctx context.Context) error {
	if s.cfg.BootstrapEmail == "" || s.cfg.BootstrapPassword == "" {
		return nil
	}
	has, err := s.HasSuperAdmin(ctx)
	if err != nil || has {
		return err
	}
	name := s.cfg.BootstrapName
	if name == "" {
		name = "Super Admin"
	}
	_, err = s.SetupInitialAdminWithOptions(ctx, SetupOptions{
		Email:      s.cfg.BootstrapEmail,
		Password:   s.cfg.BootstrapPassword,
		Name:       name,
		SetupToken: s.cfg.SetupToken,
	}, RequestMeta{})
	return err
}

// UserCount returns the total number of registered users.
func (s *Service) UserCount(ctx context.Context) (int, error) {
	var count int
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	})
	return count, err
}

// HasSuperAdmin reports whether at least one active super_admin account exists.
func (s *Service) HasSuperAdmin(ctx context.Context) (bool, error) {
	var count int
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT COUNT(*) FROM users WHERE global_role='super_admin' AND status='active'").Scan(&count)
	})
	return count > 0, err
}

// HasBreakglassAdmin reports whether an active super_admin with a local password exists.
func (s *Service) HasBreakglassAdmin(ctx context.Context) bool {
	var count int
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT COUNT(*) FROM users WHERE global_role='super_admin' AND status='active' AND password_hash!=''").Scan(&count)
	})
	return err == nil && count > 0
}

// NeedsSetup reports whether auth is enabled and no active super_admin exists yet.
// Works across all auth modes (database, google, clerk, oidc, ldap).
func (s *Service) NeedsSetup(ctx context.Context) bool {
	if !s.Enabled() {
		return false
	}
	has, err := s.HasSuperAdmin(ctx)
	return err == nil && !has
}

// SetupStatus returns non-sensitive first-run setup status information.
func (s *Service) SetupStatus(ctx context.Context) map[string]any {
	hasSA, _ := s.HasSuperAdmin(ctx)
	modes := make([]string, 0, len(s.cfg.Modes))
	for _, m := range s.cfg.Modes {
		modes = append(modes, string(m))
	}
	return map[string]any{
		"enabled":              s.Enabled(),
		"needs_setup":          s.Enabled() && !hasSA,
		"has_super_admin":      hasSA,
		"requires_setup_token": s.cfg.SetupToken != "",
		"default_tenant_name":  s.cfg.DefaultTenantName,
		"multitenant":          s.cfg.MultiTenant,
		"modes":                modes,
	}
}

// PublicInfo returns non-sensitive auth configuration for the login screen and discovery.
func (s *Service) PublicInfo(ctx context.Context) map[string]any {
	modes := make([]string, 0, len(s.cfg.Modes))
	for _, m := range s.cfg.Modes {
		modes = append(modes, string(m))
	}
	providers := []map[string]any{}
	if s.cfg.HasMode(ModeDatabase) {
		providers = append(providers, map[string]any{"id": "database", "name": "Password", "type": "password"})
	}
	if s.cfg.HasMode(ModeLDAP) {
		providers = append(providers, map[string]any{"id": "ldap", "name": "LDAP", "type": "ldap"})
	}
	if s.cfg.HasMode(ModeGoogle) {
		providers = append(providers, map[string]any{"id": "google", "name": s.cfg.Google.DisplayName, "type": "oauth", "start_url": "/api/auth/oauth/google/start"})
	}
	if s.cfg.HasMode(ModeClerk) {
		p := map[string]any{"id": "clerk", "name": s.cfg.Clerk.DisplayName, "type": "clerk"}
		if s.cfg.Clerk.ClientID != "" {
			p["start_url"] = "/api/auth/oauth/clerk/start"
		}
		if s.cfg.Clerk.PublishableKey != "" {
			p["publishable_key"] = s.cfg.Clerk.PublishableKey
		}
		providers = append(providers, p)
	}
	if s.cfg.HasMode(ModeOIDC) {
		providers = append(providers, map[string]any{"id": "oidc", "name": s.cfg.OIDC.DisplayName, "type": "oauth", "start_url": "/api/auth/oauth/oidc/start"})
	}
	hasSA, _ := s.HasSuperAdmin(ctx)
	return map[string]any{
		"enabled":              s.Enabled(),
		"modes":                modes,
		"multitenant":          s.cfg.MultiTenant,
		"allow_self_register":  s.cfg.AllowSelfRegister,
		"needs_setup":          s.Enabled() && !hasSA,
		"has_super_admin":      hasSA,
		"requires_setup_token": s.cfg.SetupToken != "",
		"default_tenant_name":  s.cfg.DefaultTenantName,
		"has_breakglass_admin": !s.cfg.HasMode(ModeDatabase) && s.HasBreakglassAdmin(ctx),
		"providers":            providers,
		"oauth_endpoints": map[string]any{
			"token":      "/oauth/token",
			"revoke":     "/oauth/revoke",
			"introspect": "/oauth/introspect",
			"jwks":       "/.well-known/jwks.json",
		},
	}
}

// SetupOptions configures the initial first-run super_admin and workspace setup.
type SetupOptions struct {
	Email           string
	Password        string
	Name            string
	WorkspaceName   string
	WorkspaceSlug   string
	WorkspaceDomain string
	SetupToken      string
}

// SetupInitialAdmin creates the very first super_admin user when no active super_admin exists yet.
func (s *Service) SetupInitialAdmin(ctx context.Context, email, password, name string, meta RequestMeta) (*TokenPair, error) {
	return s.SetupInitialAdminWithOptions(ctx, SetupOptions{
		Email:      email,
		Password:   password,
		Name:       name,
		SetupToken: s.cfg.SetupToken,
	}, meta)
}

// SetupInitialAdminWithOptions runs the first-run wizard setup: verifies optional setup token, configures the
// initial workspace/company name (and slug/domain), creates the initial super_admin, and returns an active session.
func (s *Service) SetupInitialAdminWithOptions(ctx context.Context, opts SetupOptions, meta RequestMeta) (*TokenPair, error) {
	if s.cfg.SetupToken != "" {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(opts.SetupToken)), []byte(s.cfg.SetupToken)) != 1 {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid setup token."))
		}
	}
	email := normalizeEmail(opts.Email)
	if !emailRE.MatchString(email) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Enter a valid email address."))
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	hash, err := HashPassword(opts.Password)
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "The password must have at least 8 characters."))
	}
	wsName := strings.TrimSpace(opts.WorkspaceName)
	wsSlug := strings.ToLower(strings.TrimSpace(opts.WorkspaceSlug))
	wsDomain := strings.ToLower(strings.TrimSpace(opts.WorkspaceDomain))
	if wsSlug != "" && !slugRE.MatchString(wsSlug) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Workspace slug must use 3 to 50 lowercase letters, digits or hyphens."))
	}

	var userID string
	targetTenant := DefaultTenantID
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var saCount int
		if err := tx.QueryRow("SELECT COUNT(*) FROM users WHERE global_role='super_admin' AND status='active'").Scan(&saCount); err != nil {
			return err
		}
		if saCount > 0 {
			return apperr.Conflictf(i18n.T(ctx, "An administrator already exists."))
		}
		now := nowISO()
		if wsName != "" || wsDomain != "" {
			if wsName == "" {
				wsName = s.cfg.DefaultTenantName
			}
			if s.cfg.MultiTenant && wsSlug != "" && wsSlug != DefaultTenantID {
				// Create the company's first dedicated tenant alongside default.
				targetTenant = "ten_" + uuid.NewString()[:10]
				if _, err := tx.Exec(`INSERT INTO tenants(id,slug,name,status,domain,settings_json,created_at,updated_at)
					VALUES(?,?,?,'active',?,'{}',?,?)`,
					targetTenant, wsSlug, wsName, wsDomain, now, now); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(`UPDATE tenants SET name=?, domain=?, updated_at=? WHERE id=?`,
					wsName, wsDomain, now, DefaultTenantID); err != nil {
					return err
				}
			}
		}

		// If a user with this email already exists (e.g. from an earlier non-admin sign-in), promote them;
		// otherwise create a fresh super_admin account.
		err := tx.QueryRow("SELECT id FROM users WHERE email=?", email).Scan(&userID)
		if isNoRows(err) {
			userID = "usr_" + uuid.NewString()[:12]
			if _, err := tx.Exec(`INSERT INTO users(id,email,username,name,password_hash,provider,global_role,status,token_version,created_at,updated_at)
				VALUES(?,?,?,?,?,'database','super_admin','active',1,?,?)`,
				userID, email, email, name, hash, now, now); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			if _, err := tx.Exec(`UPDATE users SET name=?, password_hash=?, global_role='super_admin', status='active', updated_at=? WHERE id=?`,
				name, hash, now, userID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
			VALUES(?,?,'admin',0,'active',?,?)
			ON CONFLICT(tenant_id,user_id) DO UPDATE SET role='admin', project_scoped=0, status='active', updated_at=excluded.updated_at`,
			DefaultTenantID, userID, now, now); err != nil {
			return err
		}
		if targetTenant != DefaultTenantID {
			if _, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
				VALUES(?,?,'admin',0,'active',?,?)
				ON CONFLICT(tenant_id,user_id) DO UPDATE SET role='admin', project_scoped=0, status='active', updated_at=excluded.updated_at`,
				targetTenant, userID, now, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    targetTenant,
		ActorUserID: userID,
		ActorEmail:  email,
		ActorName:   name,
		ActorType:   "user",
		Action:      "auth.setup.super_admin",
		Provider:    "database",
		TargetType:  "user",
		TargetID:    userID,
		TargetLabel: email,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"workspace_name": wsName, "tenant_id": targetTenant},
	})
	return s.issueSessionForUser(ctx, userID, targetTenant, "database", meta)
}

// LoginDatabase authenticates an email/password against auth.sqlite3 and issues OAuth2-style JWT + refresh token.
// When database mode is disabled, local password sign-in is still allowed for break-glass super_admin accounts
// created during first-run setup.
func (s *Service) LoginDatabase(ctx context.Context, email, password, tenantSlug string, meta RequestMeta) (*TokenPair, error) {
	dbMode := s.cfg.HasMode(ModeDatabase)
	email = normalizeEmail(email)
	if email == "" || password == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Email and password are required."))
	}
	var (
		userID, dbEmail, name, pwHash, globalRole, status, lockedUntil string
		failedCount                                                    int
	)
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow(`SELECT id,email,name,password_hash,global_role,status,failed_login_count,locked_until
			FROM users WHERE email=? OR LOWER(username)=?`, email, email).
			Scan(&userID, &dbEmail, &name, &pwHash, &globalRole, &status, &failedCount, &lockedUntil)
	})
	if err != nil {
		if !dbMode {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Password sign-in is disabled."))
		}
		if isNoRows(err) {
			s.RecordAudit(ctx, AuditEvent{
				ActorEmail: email,
				ActorType:  "anonymous",
				Action:     "auth.login.failed",
				Provider:   "database",
				Status:     "failure",
				Reason:     "unknown_user",
				IPAddress:  meta.IPAddress,
				UserAgent:  meta.UserAgent,
			})
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid email or password."))
		}
		return nil, err
	}
	if !dbMode && globalRole != string(RoleSuperAdmin) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Password sign-in is disabled."))
	}

	if status == "blocked" {
		s.RecordAudit(ctx, AuditEvent{
			ActorUserID: userID,
			ActorEmail:  dbEmail,
			ActorName:   name,
			ActorType:   "user",
			Action:      "auth.login.failed",
			Provider:    "database",
			TargetType:  "user",
			TargetID:    userID,
			Status:      "denied",
			Reason:      "user_blocked",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "This account is blocked."))
	}

	if lockedUntil != "" {
		if until, parseErr := time.Parse(time.RFC3339Nano, lockedUntil); parseErr == nil && time.Now().UTC().Before(until) {
			s.RecordAudit(ctx, AuditEvent{
				ActorUserID: userID,
				ActorEmail:  dbEmail,
				ActorName:   name,
				ActorType:   "user",
				Action:      "auth.login.failed",
				Provider:    "database",
				Status:      "denied",
				Reason:      "account_locked",
				IPAddress:   meta.IPAddress,
				UserAgent:   meta.UserAgent,
			})
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Too many failed sign-in attempts. Try again later."))
		}
	}

	if pwHash == "" || !VerifyPassword(password, pwHash) {
		_ = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
			nextFailed := failedCount + 1
			lock := ""
			if nextFailed >= maxFailedLogins {
				lock = time.Now().UTC().Add(lockoutDuration).Format("2006-01-02T15:04:05.000Z")
				nextFailed = 0
			}
			_, e := tx.Exec("UPDATE users SET failed_login_count=?, locked_until=?, updated_at=? WHERE id=?",
				nextFailed, lock, nowISO(), userID)
			return e
		})
		s.RecordAudit(ctx, AuditEvent{
			ActorUserID: userID,
			ActorEmail:  dbEmail,
			ActorName:   name,
			ActorType:   "user",
			Action:      "auth.login.failed",
			Provider:    "database",
			TargetType:  "user",
			TargetID:    userID,
			Status:      "failure",
			Reason:      "invalid_password",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid email or password."))
	}

	tenantID, err := s.resolveUserTenant(ctx, userID, tenantSlug)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorUserID: userID,
			ActorEmail:  dbEmail,
			ActorName:   name,
			ActorType:   "user",
			Action:      "auth.login.failed",
			Provider:    "database",
			Status:      "denied",
			Reason:      err.Error(),
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
		return nil, err
	}

	return s.issueSessionForUser(ctx, userID, tenantID, "database", meta)
}

// RegisterDatabase creates a new database user (either via self-registration or invitation token).
func (s *Service) RegisterDatabase(ctx context.Context, email, password, name, inviteToken string, meta RequestMeta) (*TokenPair, error) {
	if !s.cfg.HasMode(ModeDatabase) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Password sign-in is disabled."))
	}
	if inviteToken == "" && !s.cfg.AllowSelfRegister {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Self-registration is disabled. Ask an administrator for an invitation."))
	}
	email = normalizeEmail(email)
	if !emailRE.MatchString(email) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Enter a valid email address."))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "The password must have at least 8 characters."))
	}

	var inv *Invitation
	if inviteToken != "" {
		inv, err = s.GetInvitationByToken(ctx, inviteToken)
		if err != nil {
			return nil, err
		}
		if inv.Status != "pending" {
			return nil, apperr.Invalidf(i18n.T(ctx, "This invitation is no longer valid."))
		}
		if !strings.EqualFold(inv.Email, email) {
			return nil, apperr.Invalidf(i18n.T(ctx, "This invitation was issued for a different email address."))
		}
	}

	var userID string
	targetTenant := DefaultTenantID
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var existing string
		if err := tx.QueryRow("SELECT id FROM users WHERE email=?", email).Scan(&existing); err == nil {
			return apperr.Conflictf(i18n.T(ctx, "An account with this email already exists."))
		}
		userID = "usr_" + uuid.NewString()[:12]
		now := nowISO()
		globalRole := ""
		if s.isConfiguredSuperAdmin(email) {
			globalRole = string(RoleSuperAdmin)
		}
		if _, err := tx.Exec(`INSERT INTO users(id,email,username,name,password_hash,provider,global_role,status,token_version,created_at,updated_at)
			VALUES(?,?,?,?,?,'database',?,'active',1,?,?)`,
			userID, email, email, name, hash, globalRole, now, now); err != nil {
			return err
		}
		if inv != nil {
			targetTenant = inv.TenantID
			if err := applyInvitationTx(tx, inv, userID, now); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
				VALUES(?,?,'write',0,'active',?,?)`,
				DefaultTenantID, userID, now, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.RecordAudit(ctx, AuditEvent{
		TenantID:    targetTenant,
		ActorUserID: userID,
		ActorEmail:  email,
		ActorName:   name,
		ActorType:   "user",
		Action:      "auth.register",
		Provider:    "database",
		TargetType:  "user",
		TargetID:    userID,
		TargetLabel: email,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return s.issueSessionForUser(ctx, userID, targetTenant, "database", meta)
}

// LoginLDAP authenticates against the configured LDAP v3 directory, provisions/updates the user, and issues tokens.
func (s *Service) LoginLDAP(ctx context.Context, username, password, tenantSlug string, meta RequestMeta) (*TokenPair, error) {
	if !s.cfg.HasMode(ModeLDAP) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "LDAP sign-in is disabled."))
	}
	ident, err := AuthenticateLDAP(ctx, s.cfg.LDAP, username, password)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorEmail: username,
			ActorType:  "anonymous",
			Action:     "auth.ldap.failed",
			Provider:   "ldap",
			Status:     "failure",
			Reason:     err.Error(),
			IPAddress:  meta.IPAddress,
			UserAgent:  meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid LDAP credentials."))
	}

	userID, tenantID, err := s.upsertExternalUser(ctx, "ldap", ident.DN, ident.Email, ident.Username, ident.Name, ident.Role, "", tenantSlug, "")
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorEmail: ident.Email,
			ActorName:  ident.Name,
			ActorType:  "user",
			Action:     "auth.ldap.failed",
			Provider:   "ldap",
			Status:     "denied",
			Reason:     err.Error(),
			IPAddress:  meta.IPAddress,
			UserAgent:  meta.UserAgent,
		})
		return nil, err
	}
	return s.issueSessionForUser(ctx, userID, tenantID, "ldap", meta)
}

// StartOAuth begins an OAuth2/OIDC flow for "google", "clerk", or "oidc" and returns the authorization URL.
func (s *Service) StartOAuth(ctx context.Context, providerName, inviteToken, tenantSlug, redirectAfter string) (string, error) {
	cfg, ok := s.oauthProvider(providerName)
	if !ok {
		return "", apperr.Invalidf(i18n.T(ctx, "Unknown or disabled authentication provider."))
	}
	state, err := RandomToken(24)
	if err != nil {
		return "", err
	}
	verifier, err := RandomToken(32)
	if err != nil {
		return "", err
	}
	nonce, err := RandomToken(24)
	if err != nil {
		return "", err
	}
	if redirectAfter == "" || !strings.HasPrefix(redirectAfter, "/") || strings.HasPrefix(redirectAfter, "//") {
		redirectAfter = "/"
	}
	authURL, err := s.oidc.buildAuthURL(ctx, cfg, state, nonce, verifier)
	if err != nil {
		return "", err
	}
	now := nowISO()
	exp := time.Now().UTC().Add(10 * time.Minute).Format("2006-01-02T15:04:05.000Z")
	if err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, _ = tx.Exec("DELETE FROM oauth_states WHERE expires_at < ?", now)
		_, err := tx.Exec(`INSERT INTO oauth_states(state,provider,code_verifier,nonce,invite_token,tenant_id,redirect_after,expires_at,created_at)
			VALUES(?,?,?,?,?,?,?,?,?)`,
			state, cfg.Name, verifier, nonce, inviteToken, tenantSlug, redirectAfter, exp, now)
		return err
	}); err != nil {
		return "", err
	}
	return authURL, nil
}

// CompleteOAuth finishes an OAuth2/OIDC callback and issues Tenetmap tokens + redirect destination.
func (s *Service) CompleteOAuth(ctx context.Context, providerName, state, code string, meta RequestMeta) (*TokenPair, string, error) {
	cfg, ok := s.oauthProvider(providerName)
	if !ok {
		return nil, "/", apperr.Invalidf(i18n.T(ctx, "Unknown or disabled authentication provider."))
	}
	var verifier, nonce, inviteToken, tenantSlug, redirectAfter, expiresAt string
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT code_verifier,nonce,invite_token,tenant_id,redirect_after,expires_at
			FROM oauth_states WHERE state=? AND provider=?`, state, cfg.Name).
			Scan(&verifier, &nonce, &inviteToken, &tenantSlug, &redirectAfter, &expiresAt)
		if err != nil {
			return err
		}
		_, _ = tx.Exec("DELETE FROM oauth_states WHERE state=?", state)
		return nil
	})
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorType: "anonymous",
			Action:    "auth.oauth.failed",
			Provider:  cfg.Name,
			Status:    "failure",
			Reason:    "invalid_state",
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
		})
		return nil, "/", apperr.Forbiddenf(i18n.T(ctx, "Invalid or expired sign-in state."))
	}
	if exp, err := time.Parse(time.RFC3339Nano, expiresAt); err == nil && time.Now().UTC().After(exp) {
		return nil, "/", apperr.Forbiddenf(i18n.T(ctx, "The sign-in state has expired. Try again."))
	}

	ident, err := s.oidc.exchangeCode(ctx, cfg, code, verifier, nonce)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorType: "anonymous",
			Action:    "auth.oauth.failed",
			Provider:  cfg.Name,
			Status:    "failure",
			Reason:    err.Error(),
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
		})
		return nil, "/", apperr.Forbiddenf(i18n.T(ctx, "External sign-in failed."))
	}

	role := cfg.DefaultRole
	if ident.OrgRole == "org:admin" || ident.OrgRole == "admin" {
		role = RoleAdmin
	}
	if tenantSlug == "" && ident.OrgSlug != "" && s.cfg.MultiTenant {
		tenantSlug = ident.OrgSlug
	}
	userID, tenantID, err := s.upsertExternalUser(ctx, cfg.Name, ident.Subject, ident.Email, ident.Email, ident.Name, role, inviteToken, tenantSlug, ident.OrgSlug)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorEmail: ident.Email,
			ActorName:  ident.Name,
			ActorType:  "user",
			Action:     "auth.oauth.failed",
			Provider:   cfg.Name,
			Status:     "denied",
			Reason:     err.Error(),
			IPAddress:  meta.IPAddress,
			UserAgent:  meta.UserAgent,
		})
		return nil, "/", err
	}
	pair, err := s.issueSessionForUser(ctx, userID, tenantID, cfg.Name, meta)
	if err != nil {
		return nil, "/", err
	}
	return pair, redirectAfter, nil
}

// ExchangeClerkToken verifies a Clerk session JWT via Clerk's JWKS and issues a Tenetmap session.
func (s *Service) ExchangeClerkToken(ctx context.Context, clerkToken, inviteToken, tenantSlug string, meta RequestMeta) (*TokenPair, error) {
	if !s.cfg.HasMode(ModeClerk) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Clerk sign-in is disabled."))
	}
	ident, err := s.oidc.verifyClerkJWT(ctx, s.cfg.Clerk, clerkToken)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorType: "anonymous",
			Action:    "auth.clerk.failed",
			Provider:  "clerk",
			Status:    "failure",
			Reason:    err.Error(),
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid Clerk session token."))
	}
	role := s.cfg.Clerk.DefaultRole
	if ident.OrgRole == "org:admin" || ident.OrgRole == "admin" {
		role = RoleAdmin
	}
	if tenantSlug == "" && ident.OrgSlug != "" && s.cfg.MultiTenant {
		tenantSlug = ident.OrgSlug
	}
	userID, tenantID, err := s.upsertExternalUser(ctx, "clerk", ident.Subject, ident.Email, ident.Email, ident.Name, role, inviteToken, tenantSlug, ident.OrgSlug)
	if err != nil {
		s.RecordAudit(ctx, AuditEvent{
			ActorEmail: ident.Email,
			ActorName:  ident.Name,
			ActorType:  "user",
			Action:     "auth.clerk.failed",
			Provider:   "clerk",
			Status:     "denied",
			Reason:     err.Error(),
			IPAddress:  meta.IPAddress,
			UserAgent:  meta.UserAgent,
		})
		return nil, err
	}
	return s.issueSessionForUser(ctx, userID, tenantID, "clerk", meta)
}

func (s *Service) oauthProvider(name string) (OAuthProviderConfig, bool) {
	switch strings.ToLower(name) {
	case "google":
		if s.cfg.HasMode(ModeGoogle) {
			return s.cfg.Google, true
		}
	case "clerk":
		if s.cfg.HasMode(ModeClerk) {
			return s.cfg.Clerk, true
		}
	case "oidc":
		if s.cfg.HasMode(ModeOIDC) {
			return s.cfg.OIDC, true
		}
	}
	return OAuthProviderConfig{}, false
}

// upsertExternalUser links or provisions an OAuth/Clerk/LDAP user, applying pending invitations and role mapping.
func (s *Service) upsertExternalUser(ctx context.Context, provider, sub, email, username, name string, mappedRole Role, inviteToken, tenantSlug, orgSlug string) (string, string, error) {
	email = normalizeEmail(email)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	var inv *Invitation
	if inviteToken != "" {
		var err error
		inv, err = s.GetInvitationByToken(ctx, inviteToken)
		if err != nil {
			return "", "", err
		}
		if inv.Status != "pending" {
			return "", "", apperr.Invalidf(i18n.T(ctx, "This invitation is no longer valid."))
		}
	}

	var userID, targetTenant string
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		now := nowISO()
		var status, globalRole string
		err := tx.QueryRow("SELECT id,status,global_role FROM users WHERE (provider=? AND provider_sub=? AND provider_sub!='') OR email=?",
			provider, sub, email).Scan(&userID, &status, &globalRole)
		if err != nil && !isNoRows(err) {
			return err
		}

		isFirstUser := false
		if isNoRows(err) {
			var count int
			_ = tx.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
			isFirstUser = count == 0

			if isFirstUser || s.isConfiguredSuperAdmin(email) || mappedRole == RoleSuperAdmin {
				globalRole = string(RoleSuperAdmin)
			}
			userID = "usr_" + uuid.NewString()[:12]
			if _, err := tx.Exec(`INSERT INTO users(id,email,username,name,password_hash,provider,provider_sub,global_role,status,token_version,created_at,updated_at)
				VALUES(?,?,?,?,'',?,?,?,'active',1,?,?)`,
				userID, email, username, name, provider, sub, globalRole, now, now); err != nil {
				return err
			}
		} else {
			if status == "blocked" {
				return apperr.Forbiddenf(i18n.T(ctx, "This account is blocked."))
			}
			if (s.isConfiguredSuperAdmin(email) || mappedRole == RoleSuperAdmin) && globalRole != string(RoleSuperAdmin) {
				globalRole = string(RoleSuperAdmin)
			}
			if _, err := tx.Exec(`UPDATE users SET name=?, provider_sub=CASE WHEN provider_sub='' THEN ? ELSE provider_sub END,
				global_role=?, updated_at=? WHERE id=?`,
				name, sub, globalRole, now, userID); err != nil {
				return err
			}
		}

		// Apply explicit invite if present, plus any pending email invitations.
		if inv != nil {
			targetTenant = inv.TenantID
			if err := applyInvitationTx(tx, inv, userID, now); err != nil {
				return err
			}
		}
		if autoTenant, err := applyPendingEmailInvitesTx(tx, email, userID, now); err == nil && autoTenant != "" && targetTenant == "" {
			targetTenant = autoTenant
		}

		// Check tenant by email domain in multitenant mode.
		if targetTenant == "" && s.cfg.MultiTenant {
			if _, dom, ok := strings.Cut(email, "@"); ok && dom != "" {
				var domTenant string
				if err := tx.QueryRow("SELECT id FROM tenants WHERE LOWER(domain)=? AND status='active'", strings.ToLower(dom)).Scan(&domTenant); err == nil {
					targetTenant = domTenant
				}
			}
		}

		// Check orgSlug tenant in multitenant mode.
		if targetTenant == "" && orgSlug != "" && s.cfg.MultiTenant {
			var orgTenant string
			if err := tx.QueryRow("SELECT id FROM tenants WHERE slug=? AND status='active'", strings.ToLower(orgSlug)).Scan(&orgTenant); err == nil {
				targetTenant = orgTenant
			}
		}

		if targetTenant == "" {
			targetTenant = DefaultTenantID
		}

		// Ensure user has a membership in targetTenant if they don't already have one.
		var memStatus string
		err = tx.QueryRow("SELECT status FROM tenant_memberships WHERE tenant_id=? AND user_id=?", targetTenant, userID).Scan(&memStatus)
		if isNoRows(err) {
			roleToAssign := mappedRole
			if roleToAssign == RoleSuperAdmin || globalRole == string(RoleSuperAdmin) {
				roleToAssign = RoleAdmin
			}
			if !ValidTenantRole(roleToAssign) {
				roleToAssign = RoleWrite
			}
			if _, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
				VALUES(?,?,?,0,'active',?,?)`,
				targetTenant, userID, string(roleToAssign), now, now); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if memStatus == "blocked" && globalRole != string(RoleSuperAdmin) {
			return apperr.Forbiddenf(i18n.T(ctx, "Your access to this workspace is blocked."))
		}

		return nil
	})
	if err != nil {
		return "", "", err
	}
	if tenantSlug != "" {
		if resolved, rErr := s.resolveUserTenant(ctx, userID, tenantSlug); rErr == nil {
			targetTenant = resolved
		}
	}
	return userID, targetTenant, nil
}

// issueSessionForUser mints an access JWT + persisted refresh token and logs the login audit event.
func (s *Service) issueSessionForUser(ctx context.Context, userID, tenantID, provider string, meta RequestMeta) (*TokenPair, error) {
	p, user, err := s.loadUserPrincipal(ctx, userID, tenantID, provider)
	if err != nil {
		return nil, err
	}
	rawRefresh, err := RandomToken(36)
	if err != nil {
		return nil, err
	}
	sessionID := "ses_" + uuid.NewString()[:12]
	familyID := "fam_" + uuid.NewString()[:12]
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")
	refreshExp := now.Add(s.cfg.RefreshTTL).Format("2006-01-02T15:04:05.000Z")

	if err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO refresh_tokens(id,family_id,user_id,tenant_id,token_hash,provider,ip_address,user_agent,expires_at,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			sessionID, familyID, userID, p.TenantID, SHA256Hex(rawRefresh), provider, meta.IPAddress, meta.UserAgent, refreshExp, nowStr); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE users SET failed_login_count=0, locked_until='', last_login_at=?, last_login_ip=?, last_login_provider=?, updated_at=? WHERE id=?`,
			nowStr, meta.IPAddress, provider, nowStr, userID)
		return err
	}); err != nil {
		return nil, err
	}

	p.SessionID = sessionID
	accessToken, err := s.signAccessToken(p, now)
	if err != nil {
		return nil, err
	}

	action := "auth.login.success"
	switch provider {
	case "google", "oidc":
		action = "auth.oauth.login"
	case "clerk":
		action = "auth.clerk.login"
	case "ldap":
		action = "auth.ldap.login"
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    p.TenantID,
		ActorUserID: user.ID,
		ActorEmail:  user.Email,
		ActorName:   user.Name,
		ActorType:   "user",
		Action:      action,
		Provider:    provider,
		TargetType:  "session",
		TargetID:    sessionID,
		TargetLabel: p.TenantName,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})

	return &TokenPair{
		AccessToken:  accessToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.AccessTTL.Seconds()),
		RefreshToken: rawRefresh,
		Scope:        string(p.TenantRole),
		TenantID:     p.TenantID,
		Role:         p.TenantRole,
		User:         user,
	}, nil
}

// RefreshAccessToken rotates a refresh token and issues a new access + refresh token pair.
// Reuse of a previously rotated refresh token revokes the entire token family!
func (s *Service) RefreshAccessToken(ctx context.Context, rawRefresh string, meta RequestMeta) (*TokenPair, error) {
	if rawRefresh == "" {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Refresh token is required."))
	}
	hash := SHA256Hex(rawRefresh)
	var (
		tokID, familyID, userID, tenantID, provider, expiresAt, revokedAt, replacedBy string
	)
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow(`SELECT id,family_id,user_id,tenant_id,provider,expires_at,revoked_at,replaced_by
			FROM refresh_tokens WHERE token_hash=?`, hash).
			Scan(&tokID, &familyID, &userID, &tenantID, &provider, &expiresAt, &revokedAt, &replacedBy)
	})
	if err != nil {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Invalid refresh token."))
	}
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")

	if revokedAt != "" || replacedBy != "" {
		// Possible replay attack: revoke the entire family!
		_ = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
			_, e := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE family_id=? AND revoked_at=''", nowStr, familyID)
			return e
		})
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    tenantID,
			ActorUserID: userID,
			ActorType:   "user",
			Action:      "auth.token.refresh",
			Provider:    provider,
			TargetType:  "session",
			TargetID:    tokID,
			Status:      "denied",
			Reason:      "refresh_token_reuse_detected",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Session expired. Sign in again."))
	}
	if exp, err := time.Parse(time.RFC3339Nano, expiresAt); err == nil && now.After(exp) {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Session expired. Sign in again."))
	}

	p, user, err := s.loadUserPrincipal(ctx, userID, tenantID, provider)
	if err != nil {
		return nil, err
	}

	nextRaw, err := RandomToken(36)
	if err != nil {
		return nil, err
	}
	nextID := "ses_" + uuid.NewString()[:12]
	nextExp := now.Add(s.cfg.RefreshTTL).Format("2006-01-02T15:04:05.000Z")

	if err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=?, replaced_by=? WHERE id=?", nowStr, nextID, tokID); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO refresh_tokens(id,family_id,user_id,tenant_id,token_hash,provider,ip_address,user_agent,expires_at,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			nextID, familyID, userID, p.TenantID, SHA256Hex(nextRaw), provider, meta.IPAddress, meta.UserAgent, nextExp, nowStr)
		return err
	}); err != nil {
		return nil, err
	}

	p.SessionID = nextID
	accessToken, err := s.signAccessToken(p, now)
	if err != nil {
		return nil, err
	}

	s.RecordAudit(ctx, AuditEvent{
		TenantID:    p.TenantID,
		ActorUserID: user.ID,
		ActorEmail:  user.Email,
		ActorName:   user.Name,
		ActorType:   "user",
		Action:      "auth.token.refresh",
		Provider:    provider,
		TargetType:  "session",
		TargetID:    nextID,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})

	return &TokenPair{
		AccessToken:  accessToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.AccessTTL.Seconds()),
		RefreshToken: nextRaw,
		Scope:        string(p.TenantRole),
		TenantID:     p.TenantID,
		Role:         p.TenantRole,
		User:         user,
	}, nil
}

// RevokeRefreshToken revokes a refresh token (logout / RFC 7009).
func (s *Service) RevokeRefreshToken(ctx context.Context, rawRefresh string, p *Principal, meta RequestMeta) error {
	nowStr := nowISO()
	if rawRefresh != "" {
		_ = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
			_, e := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE token_hash=? AND revoked_at=''", nowStr, SHA256Hex(rawRefresh))
			return e
		})
	} else if p != nil && p.SessionID != "" {
		_ = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
			_, e := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE id=? AND revoked_at=''", nowStr, p.SessionID)
			return e
		})
	}
	if p != nil {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    p.TenantID,
			ActorUserID: p.UserID,
			ActorEmail:  p.Email,
			ActorName:   p.Name,
			ActorType:   "user",
			Action:      "auth.logout",
			Provider:    p.Provider,
			TargetType:  "session",
			TargetID:    p.SessionID,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
	}
	return nil
}

// IntrospectToken implements OAuth2 RFC 7662 token introspection for JWTs and API keys.
func (s *Service) IntrospectToken(ctx context.Context, token string) map[string]any {
	if token == "" {
		return map[string]any{"active": false}
	}
	if strings.HasPrefix(token, APIKeyPrefix) {
		p, err := s.AuthenticateAPIKey(ctx, token, "", false)
		if err != nil || p == nil {
			return map[string]any{"active": false}
		}
		return map[string]any{
			"active":        true,
			"token_type":    "api_key",
			"sub":           p.APIKeyID,
			"username":      p.Name,
			"tid":           p.TenantID,
			"role":          string(p.TenantRole),
			"project_scope": p.ProjectScope,
			"scope":         strings.Join(p.Scopes, " "),
			"agent":         true,
		}
	}
	claims, err := s.jwt.Verify(token)
	if err != nil {
		return map[string]any{"active": false}
	}
	p, err := s.principalFromClaims(ctx, claims)
	if err != nil || p == nil {
		return map[string]any{"active": false}
	}
	return map[string]any{
		"active":      true,
		"token_type":  "Bearer",
		"iss":         claims.Issuer,
		"sub":         claims.Subject,
		"exp":         claims.ExpiresAt,
		"iat":         claims.IssuedAt,
		"email":       p.Email,
		"username":    p.Name,
		"tid":         p.TenantID,
		"role":        string(p.TenantRole),
		"global_role": string(p.GlobalRole),
		"scope":       string(p.TenantRole),
		"agent":       p.IsAgent,
	}
}

// SwitchTenant issues a new JWT + refresh token scoped to targetTenantID (slug or id).
func (s *Service) SwitchTenant(ctx context.Context, p *Principal, targetTenant string, meta RequestMeta) (*TokenPair, error) {
	if p == nil || p.UserID == "" {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Sign in to switch workspaces."))
	}
	tenantID, err := s.resolveUserTenant(ctx, p.UserID, targetTenant)
	if err != nil {
		return nil, err
	}
	pair, err := s.issueSessionForUser(ctx, p.UserID, tenantID, p.Provider, meta)
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: p.UserID,
		ActorEmail:  p.Email,
		ActorName:   p.Name,
		ActorType:   "user",
		Action:      "auth.tenant.switched",
		Provider:    p.Provider,
		TargetType:  "tenant",
		TargetID:    tenantID,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return pair, nil
}

// ChangePassword updates a database user's password and invalidates older tokens.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, currentPassword, newPassword string, meta RequestMeta) error {
	if p == nil || p.UserID == "" {
		return apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return apperr.Invalidf(i18n.T(ctx, "The password must have at least 8 characters."))
	}
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var oldHash string
		if err := tx.QueryRow("SELECT password_hash FROM users WHERE id=?", p.UserID).Scan(&oldHash); err != nil {
			return err
		}
		if oldHash != "" && !VerifyPassword(currentPassword, oldHash) {
			return apperr.Forbiddenf(i18n.T(ctx, "The current password is incorrect."))
		}
		now := nowISO()
		if _, err := tx.Exec("UPDATE users SET password_hash=?, token_version=token_version+1, updated_at=? WHERE id=?",
			newHash, now, p.UserID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE user_id=? AND revoked_at=''", now, p.UserID)
		return err
	})
	if err != nil {
		return err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    p.TenantID,
		ActorUserID: p.UserID,
		ActorEmail:  p.Email,
		ActorName:   p.Name,
		ActorType:   "user",
		Action:      "auth.password.changed",
		Provider:    "database",
		TargetType:  "user",
		TargetID:    p.UserID,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return nil
}

// ListSessions returns active refresh-token sessions for userID.
func (s *Service) ListSessions(ctx context.Context, userID, currentSessionID string) ([]SessionInfo, error) {
	now := nowISO()
	out := []SessionInfo{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id,family_id,tenant_id,provider,ip_address,user_agent,created_at,expires_at
			FROM refresh_tokens WHERE user_id=? AND revoked_at='' AND expires_at > ? ORDER BY created_at DESC`,
			userID, now)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var si SessionInfo
			if err := rows.Scan(&si.ID, &si.FamilyID, &si.TenantID, &si.Provider, &si.IPAddress, &si.UserAgent, &si.CreatedAt, &si.ExpiresAt); err != nil {
				return err
			}
			si.Current = si.ID == currentSessionID
			out = append(out, si)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeSession revokes one active session belonging to userID (or any session if super_admin).
func (s *Service) RevokeSession(ctx context.Context, actor *Principal, sessionID string, meta RequestMeta) error {
	now := nowISO()
	return s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var ownerID string
		if err := tx.QueryRow("SELECT user_id FROM refresh_tokens WHERE id=?", sessionID).Scan(&ownerID); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "Session not found."))
			}
			return err
		}
		if ownerID != actor.UserID && !actor.IsSuperAdmin() {
			return apperr.Forbiddenf(i18n.T(ctx, "You cannot revoke another user's session."))
		}
		_, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE id=?", now, sessionID)
		return err
	})
}

// RevokeAllSessions revokes all active sessions and increments token_version for userID.
func (s *Service) RevokeAllSessions(ctx context.Context, userID string) error {
	now := nowISO()
	return s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE users SET token_version=token_version+1, updated_at=? WHERE id=?", now, userID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE user_id=? AND revoked_at=''", now, userID)
		return err
	})
}

// AuthenticateRequest resolves the Principal from Authorization header (API key, JWT, Clerk JWT) or cookies.
func (s *Service) AuthenticateRequest(ctx context.Context, r *http.Request) (*Principal, error) {
	if !s.Enabled() {
		return &Principal{
			Name:       "",
			GlobalRole: RoleSuperAdmin,
			TenantID:   DefaultTenantID,
			TenantName: s.cfg.DefaultTenantName,
			TenantRole: RoleSuperAdmin,
			AuthType:   "none",
			Provider:   "none",
		}, nil
	}

	ip := ClientIP(r)
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimSpace(authHeader[7:])
		if strings.HasPrefix(token, APIKeyPrefix) {
			return s.AuthenticateAPIKey(ctx, token, ip, true)
		}
		if claims, err := s.jwt.Verify(token); err == nil {
			p, err := s.principalFromClaims(ctx, claims)
			if err != nil {
				return nil, err
			}
			p.AuthType = "jwt"
			return s.applyTenantHeaderOverride(ctx, p, r.Header.Get("X-Tenant-ID"))
		}
		// If Clerk is enabled, also accept direct Clerk Bearer JWTs.
		if s.cfg.HasMode(ModeClerk) && strings.Count(token, ".") == 2 {
			if ident, err := s.oidc.verifyClerkJWT(ctx, s.cfg.Clerk, token); err == nil {
				role := s.cfg.Clerk.DefaultRole
				if ident.OrgRole == "org:admin" || ident.OrgRole == "admin" {
					role = RoleAdmin
				}
				uid, tid, uErr := s.upsertExternalUser(ctx, "clerk", ident.Subject, ident.Email, ident.Email, ident.Name, role, "", r.Header.Get("X-Tenant-ID"), ident.OrgSlug)
				if uErr != nil {
					return nil, uErr
				}
				p, _, lErr := s.loadUserPrincipal(ctx, uid, tid, "clerk")
				if lErr != nil {
					return nil, lErr
				}
				p.AuthType = "clerk_jwt"
				return p, nil
			}
		}
		return nil, nil
	}

	// Browser cookie authentication
	if c, err := r.Cookie(AccessCookieName); err == nil && c.Value != "" {
		if claims, err := s.jwt.Verify(c.Value); err == nil {
			p, err := s.principalFromClaims(ctx, claims)
			if err == nil && p != nil {
				p.AuthType = "cookie"
				return s.applyTenantHeaderOverride(ctx, p, r.Header.Get("X-Tenant-ID"))
			}
		}
	}
	return nil, nil
}

func (s *Service) applyTenantHeaderOverride(ctx context.Context, p *Principal, headerTenant string) (*Principal, error) {
	headerTenant = strings.TrimSpace(headerTenant)
	if headerTenant == "" || p == nil || p.IsAgent || headerTenant == p.TenantID {
		return p, nil
	}
	tid, err := s.resolveUserTenant(ctx, p.UserID, headerTenant)
	if err != nil {
		return nil, err
	}
	reloaded, _, err := s.loadUserPrincipal(ctx, p.UserID, tid, p.Provider)
	if err != nil {
		return nil, err
	}
	reloaded.AuthType = p.AuthType
	reloaded.SessionID = p.SessionID
	return reloaded, nil
}

func (s *Service) principalFromClaims(ctx context.Context, claims *Claims) (*Principal, error) {
	if claims.IsAgent && claims.APIKeyID != "" {
		// JWT minted via OAuth2 client_credentials from an API key: verify key is still active!
		var tenantID, projectID, name, roleStr, scopesJSON, status, expiresAt string
		err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
			return tx.QueryRow(`SELECT tenant_id,project_id,name,role,scopes_json,status,expires_at FROM api_keys WHERE id=?`,
				claims.APIKeyID).Scan(&tenantID, &projectID, &name, &roleStr, &scopesJSON, &status, &expiresAt)
		})
		if err != nil || status != "active" {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "The API key is no longer active."))
		}
		if expiresAt != "" {
			if exp, err := time.Parse(time.RFC3339Nano, expiresAt); err == nil && time.Now().UTC().After(exp) {
				return nil, apperr.Forbiddenf(i18n.T(ctx, "The API key has expired."))
			}
		}
		var scopes []string
		_ = json.Unmarshal([]byte(scopesJSON), &scopes)
		return &Principal{
			Name:         name,
			TenantID:     tenantID,
			TenantRole:   Role(roleStr),
			ProjectScope: projectID,
			AuthType:     "jwt",
			Provider:     "api_key",
			APIKeyID:     claims.APIKeyID,
			Scopes:       scopes,
			IsAgent:      true,
		}, nil
	}

	p, _, err := s.loadUserPrincipal(ctx, claims.Subject, claims.TenantID, claims.Provider)
	if err != nil {
		return nil, err
	}
	if claims.TokenVersion > 0 && p.TokenVersion != claims.TokenVersion {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Your session was invalidated. Sign in again."))
	}
	p.SessionID = claims.SessionID
	return p, nil
}

func (s *Service) loadUserPrincipal(ctx context.Context, userID, tenantID, provider string) (*Principal, *User, error) {
	if tenantID == "" {
		tenantID = DefaultTenantID
	}
	var (
		u            User
		tokenVersion int64
		tenantName   string
		tenantStatus string
		memRole      string
		memStatus    string
		projScoped   int
		projRoles    = map[string]Role{}
	)
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT id,email,username,name,provider,global_role,status,block_reason,blocked_at,blocked_by,
			token_version,last_login_at,last_login_ip,last_login_provider,created_at,updated_at
			FROM users WHERE id=?`, userID).
			Scan(&u.ID, &u.Email, &u.Username, &u.Name, &u.Provider, &u.GlobalRole, &u.Status, &u.BlockReason,
				&u.BlockedAt, &u.BlockedBy, &tokenVersion, &u.LastLoginAt, &u.LastLoginIP, &u.LastLoginProvider,
				&u.CreatedAt, &u.UpdatedAt)
		if err != nil {
			return err
		}
		if u.Status == "blocked" {
			return apperr.Forbiddenf(i18n.T(ctx, "This account is blocked."))
		}
		if err := tx.QueryRow("SELECT name,status FROM tenants WHERE id=?", tenantID).Scan(&tenantName, &tenantStatus); err != nil {
			return apperr.Forbiddenf(i18n.T(ctx, "Workspace not found."))
		}
		if tenantStatus == "suspended" && u.GlobalRole != RoleSuperAdmin {
			return apperr.Forbiddenf(i18n.T(ctx, "This workspace is suspended."))
		}

		err = tx.QueryRow("SELECT role,project_scoped,status FROM tenant_memberships WHERE tenant_id=? AND user_id=?",
			tenantID, userID).Scan(&memRole, &projScoped, &memStatus)
		if isNoRows(err) {
			if u.GlobalRole == RoleSuperAdmin {
				memRole = string(RoleSuperAdmin)
				memStatus = "active"
			} else {
				return apperr.Forbiddenf(i18n.T(ctx, "You do not have access to this workspace."))
			}
		} else if err != nil {
			return err
		} else if memStatus == "blocked" && u.GlobalRole != RoleSuperAdmin {
			return apperr.Forbiddenf(i18n.T(ctx, "Your access to this workspace is blocked."))
		}

		rows, err := tx.Query("SELECT project_id,role FROM project_memberships WHERE tenant_id=? AND user_id=?", tenantID, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pid, prole string
			if err := rows.Scan(&pid, &prole); err != nil {
				return err
			}
			projRoles[pid] = Role(prole)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, nil, err
	}

	effectiveTenantRole := Role(memRole)
	if u.GlobalRole == RoleSuperAdmin {
		effectiveTenantRole = RoleSuperAdmin
	} else if projScoped == 1 {
		effectiveTenantRole = ""
	}

	u.TenantRole = Role(memRole)
	u.TenantStatus = memStatus
	u.ProjectScoped = projScoped == 1
	if len(projRoles) > 0 {
		u.ProjectRoles = projRoles
	}

	p := &Principal{
		UserID:       u.ID,
		Email:        u.Email,
		Name:         u.Name,
		GlobalRole:   u.GlobalRole,
		TenantID:     tenantID,
		TenantName:   tenantName,
		TenantRole:   effectiveTenantRole,
		ProjectRoles: projRoles,
		Provider:     provider,
		TokenVersion: tokenVersion,
	}
	if p.Provider == "" {
		p.Provider = u.Provider
	}
	return p, &u, nil
}

func (s *Service) resolveUserTenant(ctx context.Context, userID, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	var out string
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		var globalRole string
		if err := tx.QueryRow("SELECT global_role FROM users WHERE id=?", userID).Scan(&globalRole); err != nil {
			return err
		}
		if requested != "" {
			var tid, status string
			if err := tx.QueryRow("SELECT id,status FROM tenants WHERE id=? OR slug=?", requested, strings.ToLower(requested)).Scan(&tid, &status); err != nil {
				return apperr.NotFoundf(i18n.T(ctx, "Workspace not found."))
			}
			if globalRole == string(RoleSuperAdmin) {
				out = tid
				return nil
			}
			if status == "suspended" {
				return apperr.Forbiddenf(i18n.T(ctx, "This workspace is suspended."))
			}
			var mStatus string
			if err := tx.QueryRow("SELECT status FROM tenant_memberships WHERE tenant_id=? AND user_id=?", tid, userID).Scan(&mStatus); err != nil {
				return apperr.Forbiddenf(i18n.T(ctx, "You do not have access to this workspace."))
			}
			if mStatus == "blocked" {
				return apperr.Forbiddenf(i18n.T(ctx, "Your access to this workspace is blocked."))
			}
			out = tid
			return nil
		}
		// Pick first active membership (preferring default if active).
		err := tx.QueryRow(`SELECT m.tenant_id FROM tenant_memberships m
			JOIN tenants t ON t.id = m.tenant_id
			WHERE m.user_id=? AND m.status='active' AND t.status='active'
			ORDER BY (m.tenant_id='default') DESC, m.created_at ASC LIMIT 1`, userID).Scan(&out)
		if isNoRows(err) {
			if globalRole == string(RoleSuperAdmin) {
				out = DefaultTenantID
				return nil
			}
			return apperr.Forbiddenf(i18n.T(ctx, "You do not have an active workspace membership."))
		}
		return err
	})
	return out, err
}

func (s *Service) signAccessToken(p *Principal, now time.Time) (string, error) {
	claims := Claims{
		Issuer:       s.cfg.Issuer,
		Subject:      p.UserID,
		Audience:     s.cfg.Issuer,
		IssuedAt:     now.Unix(),
		NotBefore:    now.Unix(),
		ExpiresAt:    now.Add(s.cfg.AccessTTL).Unix(),
		ID:           uuid.NewString(),
		Email:        p.Email,
		Name:         p.Name,
		GlobalRole:   string(p.GlobalRole),
		TenantID:     p.TenantID,
		TenantRole:   string(p.TenantRole),
		ProjectScope: p.ProjectScope,
		Provider:     p.Provider,
		SessionID:    p.SessionID,
		TokenVersion: p.TokenVersion,
		TokenType:    "access",
		IsAgent:      p.IsAgent,
		APIKeyID:     p.APIKeyID,
		Scopes:       p.Scopes,
	}
	if claims.Subject == "" && p.APIKeyID != "" {
		claims.Subject = p.APIKeyID
	}
	return s.jwt.Sign(claims)
}

func (s *Service) isConfiguredSuperAdmin(email string) bool {
	email = normalizeEmail(email)
	for _, sa := range s.cfg.SuperAdminEmails {
		if email == strings.ToLower(strings.TrimSpace(sa)) {
			return true
		}
	}
	return false
}

func normalizeEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}

// --- MCP Tool RBAC --------------------------------------------------------------------------------------------------

var readOnlyMCPTools = map[string]bool{
	"list_projects":         true,
	"list_project_diagrams": true,
	"get_submap":            true,
	"get_project_level":     true,
	"get_rules":             true,
	"check_change":          true,
	"get_element_context":   true,
	"get_units":             true,
	"list_units":            true,
	"get_unit":              true,
	"list_work":             true,
	"get_task":              true,
	"list_attachments":      true,
	"get_attachment":        true,
	"get_inbox":             true,
	"list_proposals":        true,
	"get_proposal":          true,
	"get_project_plan":      true,
	"get_iteration_report":  true,
	"list_wiki_pages":       true,
	"get_wiki_page":         true,
	"get_wiki_history":      true,
	"search_knowledge":      true,
	"atlas_search_code":     true,
	"atlas_find_symbols":    true,
	"atlas_get_outline":     true,
	"atlas_get_slice":       true,
	"atlas_list_files":      true,
	"atlas_list_artifacts":  true,
	"atlas_get_artifact":    true,
	"atlas_list_memories":   true,
	"atlas_search_memories": true,
	"atlas_list_commits":    true,
	"atlas_list_anchors":    true,
	"atlas_code_graph":      true,
}

// IsReadOnlyMCPTool reports whether toolName is a read-only MCP tool.
func IsReadOnlyMCPTool(toolName string) bool {
	return readOnlyMCPTools[toolName]
}

// CanCallMCPTool checks whether principal p is allowed to call toolName on projectID.
func CanCallMCPTool(p *Principal, toolName, projectID string) bool {
	if p == nil {
		return false
	}
	if !p.HasScope("mcp") {
		return false
	}
	if IsReadOnlyMCPTool(toolName) {
		return p.CanRead(projectID)
	}
	return p.CanWrite(projectID)
}
