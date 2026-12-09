package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func testConfig(modes ...Mode) Config {
	return Config{
		Modes:             modes,
		MultiTenant:       true,
		AllowSelfRegister: false,
		Issuer:            "http://test.local",
		AccessTTL:         15 * time.Minute,
		RefreshTTL:        24 * time.Hour,
		InvitationTTL:     24 * time.Hour,
		DefaultTenantName: "Default Workspace",
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
	h, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("correct-horse-battery-staple", h) {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword("wrong-password", h) {
		t.Fatal("expected wrong password to fail")
	}
}

func TestDatabaseJWTAndRefreshReuseDetection(t *testing.T) {
	ctx := context.Background()
	svc, err := NewService(t.TempDir(), testConfig(ModeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if !svc.NeedsSetup(ctx) {
		t.Fatal("expected NeedsSetup to be true with 0 users")
	}
	meta := RequestMeta{IPAddress: "127.0.0.1", UserAgent: "test-agent"}
	pair, err := svc.SetupInitialAdmin(ctx, "root@acme.com", "supersecret1", "Root Admin", meta)
	if err != nil {
		t.Fatal(err)
	}
	if svc.NeedsSetup(ctx) {
		t.Fatal("expected NeedsSetup to be false after setup")
	}

	// Verify JWKS exposes RSA public key
	jwks := svc.JWKS()
	keys, _ := jwks["keys"].([]any)
	if len(keys) != 1 {
		t.Fatalf("expected 1 JWK, got %d", len(keys))
	}

	// Verify access token via introspect
	info := svc.IntrospectToken(ctx, pair.AccessToken)
	if info["active"] != true || info["email"] != "root@acme.com" || info["global_role"] != "super_admin" {
		t.Fatalf("unexpected introspect: %#v", info)
	}

	// Login with password
	pair2, err := svc.LoginDatabase(ctx, "root@acme.com", "supersecret1", "", meta)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong password fails and writes audit log
	if _, err := svc.LoginDatabase(ctx, "root@acme.com", "wrong-pass", "", meta); err == nil {
		t.Fatal("expected login failure on wrong password")
	}

	// Refresh rotates token
	refreshed, err := svc.RefreshAccessToken(ctx, pair2.RefreshToken, meta)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.RefreshToken == pair2.RefreshToken {
		t.Fatal("expected rotated refresh token")
	}

	// Reusing old refresh token MUST revoke the entire family (including the newer token)
	if _, err := svc.RefreshAccessToken(ctx, pair2.RefreshToken, meta); err == nil {
		t.Fatal("expected refresh reuse to fail")
	}
	if _, err := svc.RefreshAccessToken(ctx, refreshed.RefreshToken, meta); err == nil {
		t.Fatal("expected family revocation to invalidate rotated refresh token")
	}
}

func TestMultiTenantRBACInvitationsBlockingAndAudit(t *testing.T) {
	ctx := context.Background()
	svc, err := NewService(t.TempDir(), testConfig(ModeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	meta := RequestMeta{IPAddress: "10.0.0.5", UserAgent: "test"}

	saPair, err := svc.SetupInitialAdmin(ctx, "super@tenetmap.io", "supersecret1", "Super Admin", meta)
	if err != nil {
		t.Fatal(err)
	}
	saClaims, err := svc.jwt.Verify(saPair.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	sa, err := svc.principalFromClaims(ctx, saClaims)
	if err != nil {
		t.Fatal(err)
	}

	// Create two company tenants
	acme, err := svc.CreateTenant(ctx, sa, "Acme Corp", "acme", "acme.com", meta)
	if err != nil {
		t.Fatal(err)
	}
	globex, err := svc.CreateTenant(ctx, sa, "Globex Inc", "globex", "globex.com", meta)
	if err != nil {
		t.Fatal(err)
	}

	// Bind projects to tenants
	if err := svc.EnsureProjectTenant(ctx, "proj-acme", acme.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureProjectTenant(ctx, "proj-globex", globex.ID); err != nil {
		t.Fatal(err)
	}

	// Invite an admin to Acme and a project-scoped reader to proj-acme
	_, adminInvTok, err := svc.CreateInvitation(ctx, sa, acme.ID, "", "admin@acme.com", RoleAdmin, meta)
	if err != nil {
		t.Fatal(err)
	}
	adminPair, err := svc.AcceptInvitation(ctx, nil, adminInvTok, "Acme Admin", "password123", meta)
	if err != nil {
		t.Fatal(err)
	}
	adminClaims, _ := svc.jwt.Verify(adminPair.AccessToken)
	acmeAdmin, err := svc.principalFromClaims(ctx, adminClaims)
	if err != nil {
		t.Fatal(err)
	}

	// Acme admin can access proj-acme, CANNOT access proj-globex, CANNOT create tenants
	if !svc.CanAccessProject(ctx, acmeAdmin, "proj-acme", true) {
		t.Fatal("acme admin should write proj-acme")
	}
	if svc.CanAccessProject(ctx, acmeAdmin, "proj-globex", false) {
		t.Fatal("acme admin must NOT read proj-globex")
	}
	if _, err := svc.CreateTenant(ctx, acmeAdmin, "Evil", "evil", "", meta); err == nil {
		t.Fatal("tenant admin must not create tenants")
	}

	// Acme admin invites a project-scoped read user to proj-acme
	_, readInvTok, err := svc.CreateInvitation(ctx, acmeAdmin, acme.ID, "proj-acme", "reader@acme.com", RoleRead, meta)
	if err != nil {
		t.Fatal(err)
	}
	readPair, err := svc.AcceptInvitation(ctx, nil, readInvTok, "Acme Reader", "password123", meta)
	if err != nil {
		t.Fatal(err)
	}
	readClaims, _ := svc.jwt.Verify(readPair.AccessToken)
	reader, err := svc.principalFromClaims(ctx, readClaims)
	if err != nil {
		t.Fatal(err)
	}
	if !svc.CanAccessProject(ctx, reader, "proj-acme", false) {
		t.Fatal("reader should read proj-acme")
	}
	if svc.CanAccessProject(ctx, reader, "proj-acme", true) {
		t.Fatal("reader must NOT write proj-acme")
	}
	if svc.CanAccessProject(ctx, reader, "proj-acme-other", false) {
		t.Fatal("project-scoped reader must NOT read other projects")
	}

	// Acme admin blocks the reader -> existing JWT MUST immediately become invalid!
	if err := svc.BlockUser(ctx, acmeAdmin, reader.UserID, acme.ID, "left company", false, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.principalFromClaims(ctx, readClaims); err == nil {
		t.Fatal("blocked user JWT should be immediately rejected")
	}
	if _, err := svc.LoginDatabase(ctx, "reader@acme.com", "password123", "acme", meta); err == nil {
		t.Fatal("blocked user login should be rejected")
	}

	// Unblock reader -> can log in again
	if err := svc.UnblockUser(ctx, acmeAdmin, reader.UserID, acme.ID, false, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoginDatabase(ctx, "reader@acme.com", "password123", "acme", meta); err != nil {
		t.Fatalf("unblocked user should be able to log in: %v", err)
	}

	// Cannot block the last super_admin
	if err := svc.BlockUser(ctx, sa, sa.UserID, DefaultTenantID, "self", true, meta); err == nil {
		t.Fatal("must not block self")
	}

	// Audit log contains logins, invites, block/unblock; Acme admin only sees Acme events; CSV export works
	events, total, err := svc.QueryAudit(ctx, acmeAdmin, AuditFilter{Limit: 50}, false)
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || len(events) == 0 {
		t.Fatal("expected audit events for acme")
	}
	for _, ev := range events {
		if ev.TenantID != acme.ID {
			t.Fatalf("acme admin saw audit event from tenant %q", ev.TenantID)
		}
	}
	csvBytes, err := ExportAuditCSV(events)
	if err != nil || !strings.Contains(string(csvBytes), "user.blocked") {
		t.Fatalf("expected CSV export with user.blocked, got err=%v len=%d", err, len(csvBytes))
	}
}

func TestAgentAPIKeysAndSelfRegistration(t *testing.T) {
	ctx := context.Background()
	svc, err := NewService(t.TempDir(), testConfig(ModeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	meta := RequestMeta{IPAddress: "192.168.1.10", UserAgent: "cli"}

	saPair, _ := svc.SetupInitialAdmin(ctx, "admin@acme.com", "password123", "Admin", meta)
	saClaims, _ := svc.jwt.Verify(saPair.AccessToken)
	admin, _ := svc.principalFromClaims(ctx, saClaims)

	// 1. Direct API key creation (read-only scoped to proj-1)
	keyMeta, rawKey, err := svc.CreateAPIKey(ctx, admin, CreateAPIKeyInput{
		ProjectID: "proj-1",
		Name:      "ReadOnly CI",
		AgentType: "ci",
		Role:      RoleRead,
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawKey, APIKeyPrefix) {
		t.Fatalf("expected prefix %s, got %s", APIKeyPrefix, rawKey)
	}
	agentP, err := svc.AuthenticateAPIKey(ctx, rawKey, "10.1.1.1", true)
	if err != nil || agentP == nil {
		t.Fatalf("expected API key auth to succeed: %v", err)
	}
	if !CanCallMCPTool(agentP, "get_rules", "proj-1") {
		t.Fatal("read agent should call get_rules on proj-1")
	}
	if CanCallMCPTool(agentP, "create_task", "proj-1") {
		t.Fatal("read agent must NOT call create_task")
	}
	if CanCallMCPTool(agentP, "get_rules", "proj-2") {
		t.Fatal("proj-1 scoped agent must NOT access proj-2")
	}

	// OAuth2 client_credentials exchange for JWT
	ccPair, err := svc.ExchangeAPIKeyForJWT(ctx, keyMeta.KeyPrefix, rawKey, meta)
	if err != nil || ccPair.AccessToken == "" {
		t.Fatalf("client_credentials exchange failed: %v", err)
	}
	if info := svc.IntrospectToken(ctx, ccPair.AccessToken); info["active"] != true || info["agent"] != true {
		t.Fatalf("unexpected client_credentials introspect: %#v", info)
	}

	// Rotate invalidates old key immediately
	_, rotatedKey, err := svc.RotateAPIKey(ctx, admin, keyMeta.ID, meta)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := svc.AuthenticateAPIKey(ctx, rawKey, "", false); p != nil {
		t.Fatal("old key must not authenticate after rotation")
	}
	if p, err := svc.AuthenticateAPIKey(ctx, rotatedKey, "", false); err != nil || p == nil {
		t.Fatalf("rotated key must authenticate: %v", err)
	}

	// 2. Agent self-registration with manual approval
	_, regTok, err := svc.CreateAgentRegistration(ctx, admin, DefaultTenantID, "proj-1", "Onboarding", RoleWrite, nil, false, 1, time.Hour, meta)
	if err != nil {
		t.Fatal(err)
	}
	pendingKey, pendingRaw, err := svc.RegisterAgentWithToken(ctx, regTok, "Claude · Laptop", "claude", "Linux", meta)
	if err != nil {
		t.Fatal(err)
	}
	if pendingKey.Status != "pending" {
		t.Fatalf("expected pending status, got %s", pendingKey.Status)
	}
	// Second use of single-use registration token fails
	if _, _, err := svc.RegisterAgentWithToken(ctx, regTok, "Second Agent", "codex", "", meta); err == nil {
		t.Fatal("exhausted registration token must fail")
	}
	// Pending key cannot authenticate before admin approves
	if _, err := svc.AuthenticateAPIKey(ctx, pendingRaw, "10.0.0.2", true); err == nil {
		t.Fatal("pending API key must not authenticate")
	}
	// Admin approves -> key works with write role
	if err := svc.SetAPIKeyStatus(ctx, admin, pendingKey.ID, "active", meta); err != nil {
		t.Fatal(err)
	}
	approvedP, err := svc.AuthenticateAPIKey(ctx, pendingRaw, "10.0.0.2", true)
	if err != nil || approvedP == nil || !CanCallMCPTool(approvedP, "create_task", "proj-1") {
		t.Fatalf("approved write agent should call create_task: err=%v p=%#v", err, approvedP)
	}
}

func TestOAuthGoogleAndClerkJWT(t *testing.T) {
	ctx := context.Background()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signIDToken := func(claims map[string]any) string {
		hdr, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": "test-kid-1"})
		pay, _ := json.Marshal(claims)
		inp := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
		d := sha256.Sum256([]byte(inp))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, rsaKey, crypto.SHA256, d[:])
		return inp + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	var srvURL string
	var capturedNonce string
	mockIdP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                 srvURL,
				"authorization_endpoint": srvURL + "/authorize",
				"token_endpoint":         srvURL + "/token",
				"userinfo_endpoint":      srvURL + "/userinfo",
				"jwks_uri":               srvURL + "/.well-known/jwks.json",
			})
		case "/.well-known/jwks.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []any{
					map[string]any{
						"kty": "RSA",
						"alg": "RS256",
						"use": "sig",
						"kid": "test-kid-1",
						"n":   base64.RawURLEncoding.EncodeToString(rsaKey.PublicKey.N.Bytes()),
						"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaKey.PublicKey.E)).Bytes()),
					},
				},
			})
		case "/token":
			body, _ := io.ReadAll(r.Body)
			vals, _ := url.ParseQuery(string(body))
			if vals.Get("code") != "good-code" {
				w.WriteHeader(400)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
			idTok := signIDToken(map[string]any{
				"iss":            srvURL,
				"sub":            "google-sub-123",
				"aud":            "google-client-id",
				"exp":            time.Now().Add(time.Hour).Unix(),
				"iat":            time.Now().Unix(),
				"nonce":          capturedNonce,
				"email":          "alice@example.com",
				"email_verified": true,
				"name":           "Alice Google",
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ext-at", "id_token": idTok, "token_type": "Bearer"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer mockIdP.Close()
	srvURL = mockIdP.URL

	cfg := testConfig(ModeGoogle, ModeClerk)
	cfg.Google = OAuthProviderConfig{
		Enabled:      true,
		Name:         "google",
		DisplayName:  "Google",
		Issuer:       srvURL,
		ClientID:     "google-client-id",
		ClientSecret: "google-secret",
		RedirectURL:  "http://localhost:8765/api/auth/oauth/google/callback",
		DefaultRole:  RoleWrite,
	}
	cfg.Clerk = OAuthProviderConfig{
		Enabled:     true,
		Name:        "clerk",
		DisplayName: "Clerk",
		Issuer:      srvURL,
		JWKSURL:     srvURL + "/.well-known/jwks.json",
		DefaultRole: RoleWrite,
	}

	svc, err := NewService(t.TempDir(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.SetHTTPClient(mockIdP.Client())

	// Google OAuth Start -> Callback
	authURL, err := svc.StartOAuth(ctx, "google", "", "", "/?page=board")
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(authURL)
	state := parsed.Query().Get("state")
	capturedNonce = parsed.Query().Get("nonce")
	if state == "" || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("expected PKCE S256 & state in %s", authURL)
	}

	pair, redirectAfter, err := svc.CompleteOAuth(ctx, "google", state, "good-code", RequestMeta{IPAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if redirectAfter != "/?page=board" || pair.User.Email != "alice@example.com" {
		t.Fatalf("unexpected Google callback result: redirect=%q user=%#v", redirectAfter, pair.User)
	}

	// Clerk direct JWT verification & exchange
	clerkJWT := signIDToken(map[string]any{
		"iss":      srvURL,
		"sub":      "user_clerk_99",
		"exp":      time.Now().Add(time.Hour).Unix(),
		"iat":      time.Now().Unix(),
		"email":    "bob@clerktest.io",
		"name":     "Bob Clerk",
		"org_role": "org:admin",
	})
	clerkPair, err := svc.ExchangeClerkToken(ctx, clerkJWT, "", "", RequestMeta{IPAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if clerkPair.User.Email != "bob@clerktest.io" || clerkPair.Role != RoleAdmin {
		t.Fatalf("unexpected Clerk exchange result: role=%s user=%#v", clerkPair.Role, clerkPair.User)
	}
}

func TestLDAPv3AuthenticationAndGroupRoleMapping(t *testing.T) {
	// Start an in-process mock LDAP v3 BER server over TCP!
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveMockLDAP(conn)
		}
	}()

	cfg := testConfig(ModeLDAP)
	cfg.LDAP = LDAPConfig{
		Enabled:         true,
		URL:             "ldap://" + ln.Addr().String(),
		BindDN:          "cn=readonly,dc=example,dc=com",
		BindPassword:    "svc-secret",
		BaseDN:          "ou=users,dc=example,dc=com",
		UserFilter:      "(&(objectClass=person)(uid=%s))",
		AttrUsername:    "uid",
		AttrEmail:       "mail",
		AttrDisplayName: "cn",
		AttrGroups:      "memberOf",
		AdminGroup:      "cn=admins,ou=groups,dc=example,dc=com",
		WriteGroup:      "cn=devs,ou=groups,dc=example,dc=com",
		DefaultRole:     RoleRead,
		Timeout:         5 * time.Second,
	}

	ctx := context.Background()
	svc, err := NewService(t.TempDir(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Valid LDAP user mapped to Admin via memberOf
	pair, err := svc.LoginLDAP(ctx, "jdoe", "ldap-pass", "", RequestMeta{IPAddress: "10.0.0.9"})
	if err != nil {
		t.Fatalf("LDAP login failed: %v", err)
	}
	if pair.User.Email != "jdoe@example.com" || pair.User.Name != "Jane Doe" {
		t.Fatalf("unexpected LDAP user: %#v", pair.User)
	}

	// Wrong LDAP password fails
	if _, err := svc.LoginLDAP(ctx, "jdoe", "wrong-pass", "", RequestMeta{IPAddress: "10.0.0.9"}); err == nil {
		t.Fatal("expected LDAP wrong password to fail")
	}

	// Injection character escaping check
	if escaped := EscapeLDAPFilter(`a*(b)\c`); escaped != `a\2a\28b\29\5cc` {
		t.Fatalf("unexpected LDAP filter escaping: %q", escaped)
	}
}

func TestFirstRunSetupAcrossModesSetupTokenAndBreakglass(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig(ModeLDAP) // database mode NOT enabled, only LDAP
	cfg.SetupToken = "init-secret-token"
	svc, err := NewService(t.TempDir(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// NeedsSetup must be true even for LDAP-only mode when no super_admin exists yet
	if !svc.NeedsSetup(ctx) {
		t.Fatal("expected NeedsSetup=true for LDAP-only mode with no super_admin")
	}
	st := svc.SetupStatus(ctx)
	if st["needs_setup"] != true || st["requires_setup_token"] != true || st["has_super_admin"] != false {
		t.Fatalf("unexpected SetupStatus: %#v", st)
	}

	meta := RequestMeta{IPAddress: "127.0.0.1", UserAgent: "wizard"}
	// Wrong setup token is rejected
	if _, err := svc.SetupInitialAdminWithOptions(ctx, SetupOptions{
		Email:         "founder@acme.com",
		Password:      "founderpass1",
		Name:          "Founder",
		WorkspaceName: "Acme HQ",
		WorkspaceSlug: "acme-hq",
		SetupToken:    "wrong-token",
	}, meta); err == nil {
		t.Fatal("expected wrong setup token to fail")
	}

	// Correct setup token creates workspace + super_admin
	pair, err := svc.SetupInitialAdminWithOptions(ctx, SetupOptions{
		Email:           "founder@acme.com",
		Password:        "founderpass1",
		Name:            "Founder",
		WorkspaceName:   "Acme HQ",
		WorkspaceSlug:   "acme-hq",
		WorkspaceDomain: "acme.com",
		SetupToken:      "init-secret-token",
	}, meta)
	if err != nil {
		t.Fatalf("first-run setup failed: %v", err)
	}
	if pair.TenantID == DefaultTenantID || pair.User.GlobalRole != RoleSuperAdmin {
		t.Fatalf("expected dedicated tenant & super_admin, got tenant=%q role=%q", pair.TenantID, pair.User.GlobalRole)
	}
	if svc.NeedsSetup(ctx) {
		t.Fatal("expected NeedsSetup=false after creating super_admin")
	}

	// Second setup call is rejected with conflict
	if _, err := svc.SetupInitialAdminWithOptions(ctx, SetupOptions{
		Email:      "attacker@evil.com",
		Password:   "evilpass123",
		Name:       "Attacker",
		SetupToken: "init-secret-token",
	}, meta); err == nil {
		t.Fatal("expected second setup call to be rejected once super_admin exists")
	}

	// Break-glass super_admin password sign-in works even when only LDAP mode is active
	bgPair, err := svc.LoginDatabase(ctx, "founder@acme.com", "founderpass1", "acme-hq", meta)
	if err != nil || bgPair.User.Email != "founder@acme.com" {
		t.Fatalf("expected break-glass super_admin sign-in to succeed: %v", err)
	}
	// Regular non-super-admin password sign-in must still be rejected when ModeDatabase is off
	if _, err := svc.LoginDatabase(ctx, "nobody@acme.com", "founderpass1", "", meta); err == nil {
		t.Fatal("expected non-super-admin password login to fail when database mode is disabled")
	}
}

func serveMockLDAP(conn net.Conn) {
	defer conn.Close()
	lc := &ldapConn{conn: conn}
	for {
		raw, err := lc.readMessage()
		if err != nil {
			return
		}
		msgID, opTag, opBody, err := unwrapLDAPMessage(raw)
		if err != nil {
			return
		}
		switch opTag {
		case 0x60: // BindRequest
			_, _, rest, _ := berReadElement(opBody) // version
			_, dnBytes, rest, _ := berReadElement(rest)
			_, pwBytes, _, _ := berReadElement(rest)
			dn, pw := string(dnBytes), string(pwBytes)
			code := 49 // invalidCredentials
			if (dn == "cn=readonly,dc=example,dc=com" && pw == "svc-secret") ||
				(dn == "uid=jdoe,ou=users,dc=example,dc=com" && pw == "ldap-pass") {
				code = 0
			}
			resp := berSequence(berInt(msgID), berWrap(0x61, concatBytes(berEnum(code), berOctetString(nil), berOctetString(nil))))
			_, _ = conn.Write(resp)
		case 0x63: // SearchRequest -> return jdoe entry + SearchResultDone
			attr := func(k string, vals ...string) []byte {
				var vs []byte
				for _, v := range vals {
					vs = append(vs, berOctetString([]byte(v))...)
				}
				return berSequence(berOctetString([]byte(k)), berWrap(0x31, vs))
			}
			attrs := berSequence(
				attr("uid", "jdoe"),
				attr("mail", "jdoe@example.com"),
				attr("cn", "Jane Doe"),
				attr("memberOf", "cn=admins,ou=groups,dc=example,dc=com"),
			)
			entry := berSequence(berInt(msgID), berWrap(0x64, concatBytes(berOctetString([]byte("uid=jdoe,ou=users,dc=example,dc=com")), attrs)))
			done := berSequence(berInt(msgID), berWrap(0x65, concatBytes(berEnum(0), berOctetString(nil), berOctetString(nil))))
			_, _ = conn.Write(entry)
			_, _ = conn.Write(done)
		}
	}
}
