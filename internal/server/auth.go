package server

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

var (
	oauthStartPath    = regexp.MustCompile(`^/api/auth/oauth/([a-z0-9_-]+)/start$`)
	oauthCallbackPath = regexp.MustCompile(`^/api/auth/oauth/([a-z0-9_-]+)/callback$`)
	tenantIDPath      = regexp.MustCompile(`^/api/auth/tenants/([A-Za-z0-9_.-]+)$`)
	userActionPath    = regexp.MustCompile(`^/api/auth/users/([A-Za-z0-9_.-]+)/(role|block|unblock)$`)
	inviteRevokePath  = regexp.MustCompile(`^/api/auth/invitations/([A-Za-z0-9_.-]+)/revoke$`)
	apiKeyActionPath  = regexp.MustCompile(`^/api/auth/api-keys/([A-Za-z0-9_.-]+)/(rotate|revoke|block|approve)$`)
	agentRegRevoke    = regexp.MustCompile(`^/api/auth/agent-registrations/([A-Za-z0-9_.-]+)/revoke$`)
	sessionRevokePath = regexp.MustCompile(`^/api/auth/sessions/([A-Za-z0-9_.-]+)/revoke$`)
)

func (s *Server) authEnabled() bool {
	return s.Auth != nil && s.Auth.Enabled()
}

func jsonAnswer(status int, v any, headers ...[2]string) (*answer, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return raw(status, b, "application/json", headers...), nil
}

func requestMeta(r *http.Request) auth.RequestMeta {
	return auth.RequestMeta{
		IPAddress: auth.ClientIP(r),
		UserAgent: r.UserAgent(),
	}
}

func (s *Server) cookieHeaders(pair *auth.TokenPair) [][2]string {
	if pair == nil || s.Auth == nil {
		return nil
	}
	cfg := s.Auth.Config()
	accessCookie := (&http.Cookie{
		Name:     auth.AccessCookieName,
		Value:    pair.AccessToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   cfg.CookieSecure,
		MaxAge:   int(cfg.AccessTTL.Seconds()),
	}).String()
	out := [][2]string{{"Set-Cookie", accessCookie}}
	if pair.RefreshToken != "" {
		refreshCookie := (&http.Cookie{
			Name:     auth.RefreshCookieName,
			Value:    pair.RefreshToken,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   cfg.CookieSecure,
			MaxAge:   int(cfg.RefreshTTL.Seconds()),
		}).String()
		out = append(out, [2]string{"Set-Cookie", refreshCookie})
	}
	return out
}

func (s *Server) clearCookieHeaders() [][2]string {
	secure := s.Auth != nil && s.Auth.Config().CookieSecure
	c1 := (&http.Cookie{
		Name:     auth.AccessCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   -1,
	}).String()
	c2 := (&http.Cookie{
		Name:     auth.RefreshCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   -1,
	}).String()
	return [][2]string{{"Set-Cookie", c1}, {"Set-Cookie", c2}}
}

// readJSONMap reads a JSON body into map[string]any, or returns an empty map on empty body.
func readJSONMap(r *http.Request, limit int64) (map[string]any, error) {
	if r.ContentLength == 0 {
		return map[string]any{}, nil
	}
	if r.ContentLength > limit {
		return nil, apperr.Invalidf("Invalid size of the data.")
	}
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, limit))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(rawBytes))) == 0 {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(rawBytes, &out); err != nil {
		return nil, apperr.Invalidf("Expected a JSON object.")
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

// readFormOrJSON reads either application/x-www-form-urlencoded (OAuth2 standard) or application/json.
func readFormOrJSON(r *http.Request) (map[string]string, error) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if mediaType == "application/x-www-form-urlencoded" {
		vals, err := url.ParseQuery(string(rawBytes))
		if err != nil {
			return nil, apperr.Invalidf("Invalid form data.")
		}
		for k, v := range vals {
			if len(v) > 0 {
				out[k] = v[0]
			}
		}
		return out, nil
	}
	if len(strings.TrimSpace(string(rawBytes))) == 0 {
		return out, nil
	}
	var m map[string]any
	if err := json.Unmarshal(rawBytes, &m); err != nil {
		return nil, apperr.Invalidf("Expected a JSON object or form body.")
	}
	for k, v := range m {
		if str, ok := v.(string); ok {
			out[k] = str
		}
	}
	return out, nil
}

func strField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolField(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func intField(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(v)
		return n
	default:
		return 0
	}
}

func strSliceField(m map[string]any, key string) []string {
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// routeAuth handles /.well-known/* (when auth enabled), /oauth/*, and /api/auth/*.
// Returns (nil, nil) if the path is not an auth route.
func (s *Server) routeAuth(ctx context.Context, r *http.Request, path string, q query) (*answer, error) {
	if s.Auth == nil {
		return nil, nil
	}

	// OAuth2 / OIDC discovery endpoints when auth is enabled.
	if s.authEnabled() {
		if path == "/.well-known/jwks.json" && r.Method == http.MethodGet {
			return jsonAnswer(200, s.Auth.JWKS())
		}
		if path == "/.well-known/oauth-authorization-server" && r.Method == http.MethodGet {
			base := s.Auth.Config().PublicURL
			if base == "" {
				base = s.Origin
			}
			return jsonAnswer(200, map[string]any{
				"issuer":                                s.Auth.Config().Issuer,
				"token_endpoint":                        base + "/oauth/token",
				"revocation_endpoint":                   base + "/oauth/revoke",
				"introspection_endpoint":                base + "/oauth/introspect",
				"jwks_uri":                              base + "/.well-known/jwks.json",
				"grant_types_supported":                 []string{"password", "refresh_token", "client_credentials"},
				"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic", "none"},
				"response_types_supported":              []string{"token"},
			})
		}
	}

	// OAuth2 standard endpoints: /oauth/token, /oauth/revoke, /oauth/introspect
	switch path {
	case "/oauth/token":
		if r.Method != http.MethodPost {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "POST"}), nil
		}
		return s.handleOAuthToken(ctx, r)
	case "/oauth/revoke":
		if r.Method != http.MethodPost {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "POST"}), nil
		}
		return s.handleOAuthRevoke(ctx, r)
	case "/oauth/introspect":
		if r.Method != http.MethodPost {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "POST"}), nil
		}
		return s.handleOAuthIntrospect(ctx, r)
	}

	if !strings.HasPrefix(path, "/api/auth/") {
		return nil, nil
	}

	// --- Public / unauthenticated /api/auth/* routes ---
	if path == "/api/auth/config" && r.Method == http.MethodGet {
		return jsonAnswer(200, s.Auth.PublicInfo(ctx))
	}
	if path == "/api/auth/setup/status" && r.Method == http.MethodGet {
		return jsonAnswer(200, s.Auth.SetupStatus(ctx))
	}
	if path == "/api/auth/setup" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		pair, err := s.Auth.SetupInitialAdminWithOptions(ctx, auth.SetupOptions{
			Email:           strField(m, "email"),
			Password:        strField(m, "password"),
			Name:            strField(m, "name"),
			WorkspaceName:   strField(m, "workspace_name"),
			WorkspaceSlug:   strField(m, "workspace_slug"),
			WorkspaceDomain: strField(m, "workspace_domain"),
			SetupToken:      strField(m, "setup_token"),
		}, requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if path == "/api/auth/login" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		provider := strings.ToLower(strings.TrimSpace(strField(m, "provider")))
		tenant := strField(m, "tenant")
		var pair *auth.TokenPair
		if provider == "ldap" {
			user := strField(m, "username")
			if user == "" {
				user = strField(m, "email")
			}
			pair, err = s.Auth.LoginLDAP(ctx, user, strField(m, "password"), tenant, requestMeta(r))
		} else {
			email := strField(m, "email")
			if email == "" {
				email = strField(m, "username")
			}
			pair, err = s.Auth.LoginDatabase(ctx, email, strField(m, "password"), tenant, requestMeta(r))
		}
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if path == "/api/auth/ldap/login" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		user := strField(m, "username")
		if user == "" {
			user = strField(m, "email")
		}
		pair, err := s.Auth.LoginLDAP(ctx, user, strField(m, "password"), strField(m, "tenant"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if path == "/api/auth/register" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		pair, err := s.Auth.RegisterDatabase(ctx, strField(m, "email"), strField(m, "password"), strField(m, "name"), strField(m, "invite_token"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if path == "/api/auth/clerk/exchange" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		tok := strField(m, "token")
		if tok == "" {
			if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
				tok = strings.TrimSpace(hdr[7:])
			}
		}
		pair, err := s.Auth.ExchangeClerkToken(ctx, tok, strField(m, "invite_token"), strField(m, "tenant"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if m := oauthStartPath.FindStringSubmatch(path); m != nil && r.Method == http.MethodGet {
		invite, _ := q.get("invite")
		tenant, _ := q.get("tenant")
		redirectAfter, _ := q.get("redirect")
		authURL, err := s.Auth.StartOAuth(ctx, m[1], invite, tenant, redirectAfter)
		if err != nil {
			return nil, err
		}
		return raw(302, nil, "text/plain", [2]string{"Location", authURL}), nil
	}
	if m := oauthCallbackPath.FindStringSubmatch(path); m != nil && r.Method == http.MethodGet {
		if errParam, ok := q.get("error"); ok && errParam != "" {
			dest := "/?auth_error=" + url.QueryEscape(errParam)
			return raw(302, nil, "text/plain", [2]string{"Location", dest}), nil
		}
		state, _ := q.get("state")
		code, _ := q.get("code")
		pair, dest, err := s.Auth.CompleteOAuth(ctx, m[1], state, code, requestMeta(r))
		if err != nil {
			errDest := "/?auth_error=" + url.QueryEscape(err.Error())
			return raw(302, nil, "text/plain", [2]string{"Location", errDest}), nil
		}
		headers := append(s.cookieHeaders(pair), [2]string{"Location", dest})
		return raw(302, nil, "text/plain", headers...), nil
	}
	if path == "/api/auth/invitations/preview" && r.Method == http.MethodGet {
		tok, _ := q.get("token")
		inv, err := s.Auth.GetInvitationByToken(ctx, tok)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, inv)
	}
	if path == "/api/auth/invitations/accept" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		p, _ := s.Auth.AuthenticateRequest(ctx, r)
		pair, err := s.Auth.AcceptInvitation(ctx, p, strField(m, "token"), strField(m, "name"), strField(m, "password"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)
	}
	if path == "/api/auth/agents/register" && r.Method == http.MethodPost {
		m, err := readJSONMap(r, 64<<10)
		if err != nil {
			return nil, err
		}
		key, rawKey, err := s.Auth.RegisterAgentWithToken(ctx,
			strField(m, "registration_token"),
			strField(m, "name"),
			strField(m, "agent_type"),
			strField(m, "environment"),
			requestMeta(r),
		)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(201, map[string]any{
			"api_key": rawKey,
			"key":     key,
		})
	}

	// --- Authenticated /api/auth/* routes ---
	principal, err := s.Auth.AuthenticateRequest(ctx, r)
	if err != nil {
		return nil, err
	}
	if principal == nil {
		return failure(401, i18n.T(ctx, "Authentication is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
	}

	// CSRF check for browser cookie writes on /api/auth/*.
	if r.Method == http.MethodPost && principal.AuthType == "cookie" {
		if !s.validOrigin(r) {
			return nil, denied{i18n.T(ctx, "Invalid request origin.")}
		}
	}

	switch {
	case path == "/api/auth/me" && r.Method == http.MethodGet:
		var user *auth.User
		if principal.UserID != "" {
			user, _ = s.Auth.GetUserWithTenants(ctx, principal.UserID, principal.TenantID)
		}
		return jsonAnswer(200, map[string]any{
			"authenticated": true,
			"enabled":       s.authEnabled(),
			"multitenant":   s.Auth.MultiTenant(),
			"principal": map[string]any{
				"user_id":       principal.UserID,
				"email":         principal.Email,
				"name":          principal.Name,
				"global_role":   principal.GlobalRole,
				"tenant_id":     principal.TenantID,
				"tenant_name":   principal.TenantName,
				"tenant_role":   principal.TenantRole,
				"project_scope": principal.ProjectScope,
				"project_roles": principal.ProjectRoles,
				"provider":      principal.Provider,
				"auth_type":     principal.AuthType,
				"is_agent":      principal.IsAgent,
				"can_admin":     principal.CanAdmin(),
				"is_super_admin": principal.IsSuperAdmin(),
				"can_write":     principal.CanWrite(""),
			},
			"user": user,
		})

	case path == "/api/auth/logout" && r.Method == http.MethodPost:
		rawRefresh := ""
		if c, err := r.Cookie(auth.RefreshCookieName); err == nil {
			rawRefresh = c.Value
		}
		if rawRefresh == "" {
			if m, err := readJSONMap(r, 16<<10); err == nil {
				rawRefresh = strField(m, "refresh_token")
			}
		}
		_ = s.Auth.RevokeRefreshToken(ctx, rawRefresh, principal, requestMeta(r))
		return jsonAnswer(200, map[string]any{"ok": true}, s.clearCookieHeaders()...)

	case path == "/api/auth/switch-tenant" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 16<<10)
		if err != nil {
			return nil, err
		}
		target := strField(m, "tenant_id")
		if target == "" {
			target = strField(m, "tenant")
		}
		pair, err := s.Auth.SwitchTenant(ctx, principal, target, requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)

	case path == "/api/auth/password" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 16<<10)
		if err != nil {
			return nil, err
		}
		if err := s.Auth.ChangePassword(ctx, principal, strField(m, "current_password"), strField(m, "new_password"), requestMeta(r)); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	case path == "/api/auth/sessions" && r.Method == http.MethodGet:
		if principal.UserID == "" {
			return jsonAnswer(200, map[string]any{"sessions": []any{}})
		}
		sessions, err := s.Auth.ListSessions(ctx, principal.UserID, principal.SessionID)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"sessions": sessions})

	case path == "/api/auth/sessions/revoke-all" && r.Method == http.MethodPost:
		if principal.UserID == "" {
			return jsonAnswer(200, map[string]any{"ok": true})
		}
		if err := s.Auth.RevokeAllSessions(ctx, principal.UserID); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true}, s.clearCookieHeaders()...)

	case sessionRevokePath.MatchString(path) && r.Method == http.MethodPost:
		m := sessionRevokePath.FindStringSubmatch(path)
		if err := s.Auth.RevokeSession(ctx, principal, m[1], requestMeta(r)); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Tenants ---
	case path == "/api/auth/tenants" && r.Method == http.MethodGet:
		tenants, err := s.Auth.ListTenants(ctx, principal)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"tenants": tenants})

	case path == "/api/auth/tenants" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		t, err := s.Auth.CreateTenant(ctx, principal, strField(m, "name"), strField(m, "slug"), strField(m, "domain"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(201, map[string]any{"tenant": t})

	case tenantIDPath.MatchString(path) && r.Method == http.MethodPost:
		id := tenantIDPath.FindStringSubmatch(path)[1]
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		t, err := s.Auth.UpdateTenant(ctx, principal, id, strField(m, "name"), strField(m, "domain"), strField(m, "status"), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"tenant": t})

	case path == "/api/auth/switcher-tree" && r.Method == http.MethodGet:
		tenants, err := s.Auth.ListTenants(ctx, principal)
		if err != nil {
			return nil, err
		}
		accessMap, err := s.Auth.AccessibleProjectsByTenant(ctx, principal)
		if err != nil {
			return nil, err
		}
		allProjects, err := store.Projects(ctx)
		if err != nil {
			return nil, err
		}
		byTenant := map[string][]map[string]any{}
		for _, proj := range allProjects {
			pid := jsonval.Str(proj.Value("id"))
			tid := s.Auth.ProjectTenant(ctx, pid)
			canRead, ok := accessMap[tid]
			if !ok || !canRead(pid) {
				continue
			}
			byTenant[tid] = append(byTenant[tid], map[string]any{
				"id":       pid,
				"name":     jsonval.Str(proj.Value("name")),
				"revision": proj.Value("revision"),
			})
		}
		tree := make([]map[string]any, 0, len(tenants))
		for _, t := range tenants {
			if t.Status != "active" && !principal.IsSuperAdmin() {
				continue
			}
			projs := byTenant[t.ID]
			if projs == nil {
				projs = []map[string]any{}
			}
			tree = append(tree, map[string]any{
				"id":       t.ID,
				"slug":     t.Slug,
				"name":     t.Name,
				"status":   t.Status,
				"projects": projs,
			})
		}
		return jsonAnswer(200, map[string]any{"tenants": tree})

	case path == "/api/auth/tenants/projects" && r.Method == http.MethodGet:
		if !principal.IsSuperAdmin() {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can manage workspaces."))
		}
		allProjects, err := store.Projects(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(allProjects))
		for _, proj := range allProjects {
			pid := jsonval.Str(proj.Value("id"))
			items = append(items, map[string]any{
				"id":        pid,
				"name":      jsonval.Str(proj.Value("name")),
				"revision":  proj.Value("revision"),
				"tenant_id": s.Auth.ProjectTenant(ctx, pid),
			})
		}
		return jsonAnswer(200, map[string]any{"projects": items})

	case path == "/api/auth/tenants/assign-project" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 16<<10)
		if err != nil {
			return nil, err
		}
		if err := s.Auth.AssignProjectTenant(ctx, principal, strField(m, "project_id"), strField(m, "tenant_id"), requestMeta(r)); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Users & RBAC & Blocking ---
	case path == "/api/auth/users" && r.Method == http.MethodGet:
		tid, _ := q.get("tenant_id")
		allStr, _ := q.get("all")
		users, err := s.Auth.ListUsers(ctx, principal, tid, allStr == "1" || allStr == "true")
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"users": users})

	case path == "/api/auth/users" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		u, err := s.Auth.AdminCreateUser(ctx, principal, strField(m, "email"), strField(m, "password"),
			strField(m, "name"), strField(m, "tenant_id"), auth.Role(strField(m, "role")), requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(201, map[string]any{"user": u})

	case userActionPath.MatchString(path) && r.Method == http.MethodPost:
		parts := userActionPath.FindStringSubmatch(path)
		uid, act := parts[1], parts[2]
		m, err := readJSONMap(r, 16<<10)
		if err != nil {
			return nil, err
		}
		tid := strField(m, "tenant_id")
		switch act {
		case "role":
			err = s.Auth.UpdateUserRole(ctx, principal, uid, tid, auth.Role(strField(m, "role")), requestMeta(r))
		case "block":
			err = s.Auth.BlockUser(ctx, principal, uid, tid, strField(m, "reason"), boolField(m, "global"), requestMeta(r))
		case "unblock":
			err = s.Auth.UnblockUser(ctx, principal, uid, tid, boolField(m, "global"), requestMeta(r))
		}
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Project Memberships ---
	case path == "/api/auth/project-members" && r.Method == http.MethodGet:
		pid := q.must("project")
		members, err := s.Auth.ListProjectMembers(ctx, principal, pid)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"members": members})

	case path == "/api/auth/project-members" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 16<<10)
		if err != nil {
			return nil, err
		}
		if strField(m, "action") == "remove" {
			err = s.Auth.RemoveProjectMember(ctx, principal, strField(m, "tenant_id"), strField(m, "project_id"), strField(m, "user_id"), requestMeta(r))
		} else {
			err = s.Auth.SetProjectMember(ctx, principal, strField(m, "tenant_id"), strField(m, "project_id"), strField(m, "user_id"), auth.Role(strField(m, "role")), requestMeta(r))
		}
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Invitations ---
	case path == "/api/auth/invitations" && r.Method == http.MethodGet:
		tid, _ := q.get("tenant_id")
		invs, err := s.Auth.ListInvitations(ctx, principal, tid)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"invitations": invs})

	case path == "/api/auth/invitations" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		inv, tok, err := s.Auth.CreateInvitation(ctx, principal, strField(m, "tenant_id"), strField(m, "project_id"),
			strField(m, "email"), auth.Role(strField(m, "role")), requestMeta(r))
		if err != nil {
			return nil, err
		}
		base := s.Auth.Config().PublicURL
		if base == "" {
			base = s.Origin
		}
		return jsonAnswer(201, map[string]any{
			"invitation": inv,
			"token":      tok,
			"invite_url": base + "/?invite=" + url.QueryEscape(tok),
		})

	case inviteRevokePath.MatchString(path) && r.Method == http.MethodPost:
		id := inviteRevokePath.FindStringSubmatch(path)[1]
		if err := s.Auth.RevokeInvitation(ctx, principal, id, requestMeta(r)); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Agent API Keys ---
	case path == "/api/auth/api-keys" && r.Method == http.MethodGet:
		tid, _ := q.get("tenant_id")
		keys, err := s.Auth.ListAPIKeys(ctx, principal, tid)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"api_keys": keys})

	case path == "/api/auth/api-keys" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		var expDur time.Duration
		if days := intField(m, "expires_days"); days > 0 {
			expDur = time.Duration(days) * 24 * time.Hour
		}
		key, rawKey, err := s.Auth.CreateAPIKey(ctx, principal, auth.CreateAPIKeyInput{
			TenantID:    strField(m, "tenant_id"),
			ProjectID:   strField(m, "project_id"),
			Name:        strField(m, "name"),
			AgentType:   strField(m, "agent_type"),
			Environment: strField(m, "environment"),
			Role:        auth.Role(strField(m, "role")),
			Scopes:      strSliceField(m, "scopes"),
			ExpiresIn:   expDur,
			MemberID:    strField(m, "member_id"),
		}, requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(201, map[string]any{
			"api_key": rawKey,
			"key":     key,
		})

	case apiKeyActionPath.MatchString(path) && r.Method == http.MethodPost:
		parts := apiKeyActionPath.FindStringSubmatch(path)
		kid, act := parts[1], parts[2]
		switch act {
		case "rotate":
			key, rawKey, err := s.Auth.RotateAPIKey(ctx, principal, kid, requestMeta(r))
			if err != nil {
				return nil, err
			}
			return jsonAnswer(200, map[string]any{"api_key": rawKey, "key": key})
		case "revoke":
			if err := s.Auth.SetAPIKeyStatus(ctx, principal, kid, "revoked", requestMeta(r)); err != nil {
				return nil, err
			}
		case "block":
			if err := s.Auth.SetAPIKeyStatus(ctx, principal, kid, "blocked", requestMeta(r)); err != nil {
				return nil, err
			}
		case "approve":
			if err := s.Auth.SetAPIKeyStatus(ctx, principal, kid, "active", requestMeta(r)); err != nil {
				return nil, err
			}
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Agent Self-Registration Tokens ---
	case path == "/api/auth/agent-registrations" && r.Method == http.MethodGet:
		tid, _ := q.get("tenant_id")
		regs, err := s.Auth.ListAgentRegistrations(ctx, principal, tid)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"registrations": regs})

	case path == "/api/auth/agent-registrations" && r.Method == http.MethodPost:
		m, err := readJSONMap(r, 32<<10)
		if err != nil {
			return nil, err
		}
		ttlHours := intField(m, "expires_hours")
		if ttlHours <= 0 {
			ttlHours = 24
		}
		maxUses := intField(m, "max_uses")
		if maxUses <= 0 {
			maxUses = 1
		}
		autoApprove := true
		if _, exists := m["auto_approve"]; exists {
			autoApprove = boolField(m, "auto_approve")
		}
		reg, rawTok, err := s.Auth.CreateAgentRegistration(ctx, principal,
			strField(m, "tenant_id"), strField(m, "project_id"), strField(m, "name"),
			auth.Role(strField(m, "role")), strSliceField(m, "scopes"),
			autoApprove, maxUses, time.Duration(ttlHours)*time.Hour, requestMeta(r))
		if err != nil {
			return nil, err
		}
		return jsonAnswer(201, map[string]any{
			"registration": reg,
			"token":        rawTok,
		})

	case agentRegRevoke.MatchString(path) && r.Method == http.MethodPost:
		id := agentRegRevoke.FindStringSubmatch(path)[1]
		if err := s.Auth.RevokeAgentRegistration(ctx, principal, id, requestMeta(r)); err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"ok": true})

	// --- Audit Log ---
	case path == "/api/auth/audit" && r.Method == http.MethodGet:
		filter := parseAuditFilter(q)
		events, total, err := s.Auth.QueryAudit(ctx, principal, filter, false)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"events": events, "total": total})

	case path == "/api/auth/audit/me" && r.Method == http.MethodGet:
		filter := parseAuditFilter(q)
		events, total, err := s.Auth.QueryAudit(ctx, principal, filter, true)
		if err != nil {
			return nil, err
		}
		return jsonAnswer(200, map[string]any{"events": events, "total": total})

	case path == "/api/auth/audit/export" && r.Method == http.MethodGet:
		filter := parseAuditFilter(q)
		if filter.Limit <= 0 {
			filter.Limit = 1000
		}
		events, _, err := s.Auth.QueryAudit(ctx, principal, filter, false)
		if err != nil {
			return nil, err
		}
		format, _ := q.get("format")
		if strings.EqualFold(format, "csv") {
			csvBytes, err := auth.ExportAuditCSV(events)
			if err != nil {
				return nil, err
			}
			return raw(200, csvBytes, "text/csv; charset=utf-8",
				[2]string{"Content-Disposition", `attachment; filename="tenetmap-audit.csv"`}), nil
		}
		return jsonAnswer(200, map[string]any{"events": events},
			[2]string{"Content-Disposition", `attachment; filename="tenetmap-audit.json"`})
	}

	return failure(404, i18n.T(ctx, "Operation not found.")), nil
}

func parseAuditFilter(q query) auth.AuditFilter {
	f := auth.AuditFilter{}
	f.TenantID, _ = q.get("tenant_id")
	f.ActorUserID, _ = q.get("user_id")
	f.Actor, _ = q.get("actor")
	f.Action, _ = q.get("action")
	f.Provider, _ = q.get("provider")
	f.Status, _ = q.get("status")
	f.From, _ = q.get("from")
	f.To, _ = q.get("to")
	f.Query, _ = q.get("q")
	if v, ok := q.get("limit"); ok {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v, ok := q.get("offset"); ok {
		f.Offset, _ = strconv.Atoi(v)
	}
	return f
}

func (s *Server) handleOAuthToken(ctx context.Context, r *http.Request) (*answer, error) {
	params, err := readFormOrJSON(r)
	if err != nil {
		return nil, err
	}
	grantType := params["grant_type"]
	meta := requestMeta(r)
	switch grantType {
	case "password":
		email := params["username"]
		if email == "" {
			email = params["email"]
		}
		pair, err := s.Auth.LoginDatabase(ctx, email, params["password"], params["tenant"], meta)
		if err != nil {
			return jsonAnswer(400, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)

	case "refresh_token":
		tok := params["refresh_token"]
		if tok == "" {
			if c, err := r.Cookie(auth.RefreshCookieName); err == nil {
				tok = c.Value
			}
		}
		pair, err := s.Auth.RefreshAccessToken(ctx, tok, meta)
		if err != nil {
			return jsonAnswer(401, map[string]any{"error": "invalid_grant", "error_description": err.Error()}, s.clearCookieHeaders()...)
		}
		return jsonAnswer(200, pair, s.cookieHeaders(pair)...)

	case "client_credentials":
		clientID := params["client_id"]
		clientSecret := params["client_secret"]
		if clientSecret == "" {
			if u, p, ok := r.BasicAuth(); ok {
				clientID = u
				clientSecret = p
			}
		}
		pair, err := s.Auth.ExchangeAPIKeyForJWT(ctx, clientID, clientSecret, meta)
		if err != nil {
			return jsonAnswer(401, map[string]any{"error": "invalid_client", "error_description": err.Error()})
		}
		return jsonAnswer(200, pair)

	default:
		return jsonAnswer(400, map[string]any{
			"error":             "unsupported_grant_type",
			"error_description": "Supported grant types: password, refresh_token, client_credentials",
		})
	}
}

func (s *Server) handleOAuthRevoke(ctx context.Context, r *http.Request) (*answer, error) {
	params, err := readFormOrJSON(r)
	if err != nil {
		return nil, err
	}
	tok := params["token"]
	if tok == "" {
		if c, err := r.Cookie(auth.RefreshCookieName); err == nil {
			tok = c.Value
		}
	}
	p, _ := s.Auth.AuthenticateRequest(ctx, r)
	_ = s.Auth.RevokeRefreshToken(ctx, tok, p, requestMeta(r))
	return jsonAnswer(200, map[string]any{"revoked": true}, s.clearCookieHeaders()...)
}

func (s *Server) handleOAuthIntrospect(ctx context.Context, r *http.Request) (*answer, error) {
	params, err := readFormOrJSON(r)
	if err != nil {
		return nil, err
	}
	tok := params["token"]
	if tok == "" {
		if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
			tok = strings.TrimSpace(hdr[7:])
		}
	}
	return jsonAnswer(200, s.Auth.IntrospectToken(ctx, tok))
}

func (s *Server) validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if origin == "http://"+r.Host || origin == "https://"+r.Host {
		return true
	}
	if s.Auth != nil {
		cfg := s.Auth.Config()
		if cfg.PublicURL != "" && strings.EqualFold(strings.TrimRight(origin, "/"), strings.TrimRight(cfg.PublicURL, "/")) {
			return true
		}
		for _, allowed := range cfg.AllowedOrigins {
			if strings.EqualFold(strings.TrimRight(origin, "/"), strings.TrimRight(allowed, "/")) {
				return true
			}
		}
	}
	return false
}

// filterProjectsDictList filters a slice of project dicts (each having "id") to those visible to principal.
func (s *Server) filterProjectsList(ctx context.Context, p *auth.Principal, items []any) []any {
	if !s.authEnabled() || p == nil {
		return items
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		d, ok := item.(jsonval.Dict)
		if !ok {
			continue
		}
		pid := jsonval.Str(d.Value("id"))
		if pid == "" {
			pid = jsonval.Str(d.Value("project_id"))
		}
		if s.Auth.ProjectBelongsToActiveTenant(ctx, p, pid) {
			out = append(out, item)
		}
	}
	return out
}

// checkProjectAccess enforces tenant isolation and read/write role for projectID when auth is enabled.
func (s *Server) checkProjectAccess(ctx context.Context, projectID string, write bool) error {
	if !s.authEnabled() {
		return nil
	}
	p := auth.FromContext(ctx)
	if p == nil {
		return apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
	}
	if !s.Auth.CanAccessProject(ctx, p, projectID, write) {
		if write {
			return apperr.Forbiddenf(i18n.T(ctx, "You do not have write access to this project."))
		}
		return apperr.Forbiddenf(i18n.T(ctx, "You do not have access to this project."))
	}
	return nil
}

// checkAdminAccess enforces tenant admin or super_admin when auth is enabled.
func (s *Server) checkAdminAccess(ctx context.Context) error {
	if !s.authEnabled() {
		return nil
	}
	p := auth.FromContext(ctx)
	if p == nil || !p.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	return nil
}

// checkWriteAccess enforces write (or higher) role when auth is enabled.
func (s *Server) checkWriteAccess(ctx context.Context, projectID string) error {
	return s.checkProjectAccess(ctx, projectID, true)
}

// checkMCPToolAccess inspects an incoming MCP JSON-RPC message and verifies the principal's RBAC & tenant access.
func (s *Server) checkMCPToolAccess(ctx context.Context, p *auth.Principal, message any) error {
	if !s.authEnabled() || p == nil {
		return nil
	}
	d, ok := message.(jsonval.Dict)
	if !ok {
		return nil
	}
	method, _ := d.Value("method").(string)
	if method != "tools/call" {
		return nil
	}
	params, ok := d.Value("params").(jsonval.Dict)
	if !ok {
		return nil
	}
	toolName, _ := params.Value("name").(string)
	var projectID string
	if args, ok := params.Value("arguments").(jsonval.Dict); ok {
		projectID, _ = args.Value("project_id").(string)
	}
	if !auth.CanCallMCPTool(p, toolName, projectID) {
		return apperr.Forbiddenf(i18n.T(ctx, "Your API key or role does not allow calling this MCP tool."))
	}
	if projectID != "" {
		write := !auth.IsReadOnlyMCPTool(toolName)
		if !s.Auth.CanAccessProject(ctx, p, projectID, write) {
			return apperr.Forbiddenf(i18n.T(ctx, "You do not have access to this project."))
		}
	}
	return nil
}
