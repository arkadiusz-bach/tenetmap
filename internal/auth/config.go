// Package auth provides multi-mode authentication (none, database JWT/OAuth2, Google, Clerk, OIDC, LDAP),
// optional multi-tenancy, role-based access control (super_admin, admin, write, read), agent API keys &
// registration, user invitations/blocking, and login/security audit logging.
package auth

import (
	"os"
	"strings"
	"time"
)

// Mode names an enabled authentication provider/mode.
type Mode string

const (
	ModeNone     Mode = "none"
	ModeDatabase Mode = "database"
	ModeGoogle   Mode = "google"
	ModeClerk    Mode = "clerk"
	ModeOIDC     Mode = "oidc"
	ModeLDAP     Mode = "ldap"
)

// Role is the authorization level of a principal.
type Role string

const (
	RoleSuperAdmin Role = "super_admin"
	RoleAdmin      Role = "admin"
	RoleWrite      Role = "write"
	RoleRead       Role = "read"
)

// RoleRank orders roles from lowest to highest privilege.
func RoleRank(r Role) int {
	switch r {
	case RoleRead:
		return 1
	case RoleWrite:
		return 2
	case RoleAdmin:
		return 3
	case RoleSuperAdmin:
		return 4
	default:
		return 0
	}
}

// ValidRole reports whether r is one of the known roles.
func ValidRole(r Role) bool {
	return RoleRank(r) > 0
}

// ValidTenantRole reports whether r can be assigned inside a tenant (admin, write, read).
func ValidTenantRole(r Role) bool {
	return r == RoleAdmin || r == RoleWrite || r == RoleRead
}

// OAuthProviderConfig configures a third-party OAuth2/OIDC provider (Google, Clerk, generic OIDC).
type OAuthProviderConfig struct {
	Enabled        bool
	Name           string // "google", "clerk", "oidc"
	DisplayName    string
	Issuer         string
	ClientID       string
	ClientSecret   string
	RedirectURL    string
	AuthURL        string
	TokenURL       string
	UserInfoURL    string
	JWKSURL        string
	Scopes         []string
	AllowedDomains []string
	PublishableKey string // Clerk publishable key (optional, for frontend Clerk integration)
	AutoProvision  bool
	DefaultRole    Role
}

// LDAPConfig configures LDAP v3 authentication.
type LDAPConfig struct {
	Enabled            bool
	URL                string // ldap://host:389 or ldaps://host:636
	StartTLS           bool
	InsecureSkipVerify bool
	BindDN             string
	BindPassword       string
	BaseDN             string
	UserDNTemplate     string // optional direct bind e.g. uid=%s,ou=users,dc=example,dc=com
	UserFilter         string // default (&(objectClass=person)(|(uid=%s)(mail=%s)(sAMAccountName=%s)))
	AttrUsername       string // default uid
	AttrEmail          string // default mail
	AttrDisplayName    string // default cn
	AttrGroups         string // default memberOf
	GroupBaseDN        string
	GroupFilter        string // optional e.g. (|(member=%s)(uniqueMember=%s))
	SuperAdminGroup    string
	AdminGroup         string
	WriteGroup         string
	DefaultRole        Role
	Timeout            time.Duration
}

// Config holds all authentication and tenancy settings.
type Config struct {
	Modes              []Mode
	MultiTenant        bool
	AllowSelfRegister  bool
	PublicURL          string
	AllowedOrigins     []string
	Issuer             string
	JWTSecret          string // optional HS256 secret; when empty RS256 with persisted RSA keypair is used
	AccessTTL          time.Duration
	RefreshTTL         time.Duration
	InvitationTTL      time.Duration
	CookieSecure       bool
	BootstrapEmail     string
	BootstrapPassword  string
	BootstrapName      string
	SetupToken         string
	SuperAdminEmails   []string
	DefaultTenantName  string
	Google             OAuthProviderConfig
	Clerk              OAuthProviderConfig
	OIDC               OAuthProviderConfig
	LDAP               LDAPConfig
}

// ConfigFromEnv builds Config from TENETMAP_* environment variables.
// When TENETMAP_AUTH_MODE is unset or "none", authentication is disabled (legacy local mode).
func ConfigFromEnv(origin string) Config {
	rawModes := strings.TrimSpace(os.Getenv("TENETMAP_AUTH_MODE"))
	if rawModes == "" {
		rawModes = string(ModeNone)
	}
	var modes []Mode
	seen := map[Mode]bool{}
	for _, part := range strings.Split(rawModes, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		var m Mode
		switch p {
		case "", "none", "off", "disabled":
			m = ModeNone
		case "database", "db", "jwt", "oauth", "local":
			m = ModeDatabase
		case "google":
			m = ModeGoogle
		case "clerk":
			m = ModeClerk
		case "oidc", "oauth2":
			m = ModeOIDC
		case "ldap", "ad":
			m = ModeLDAP
		default:
			continue
		}
		if !seen[m] {
			seen[m] = true
			modes = append(modes, m)
		}
	}
	if len(modes) == 0 {
		modes = []Mode{ModeNone}
	}
	// If "none" is combined with other modes, remove "none".
	if len(modes) > 1 && seen[ModeNone] {
		filtered := modes[:0]
		for _, m := range modes {
			if m != ModeNone {
				filtered = append(filtered, m)
			}
		}
		modes = filtered
	}

	publicURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TENETMAP_PUBLIC_URL")), "/")
	if publicURL == "" {
		publicURL = strings.TrimRight(origin, "/")
	}

	issuer := strings.TrimSpace(os.Getenv("TENETMAP_JWT_ISSUER"))
	if issuer == "" {
		issuer = publicURL
	}
	if issuer == "" {
		issuer = "tenetmap"
	}

	accessTTL := parseDurationEnv("TENETMAP_ACCESS_TTL", 15*time.Minute)
	refreshTTL := parseDurationEnv("TENETMAP_REFRESH_TTL", 7*24*time.Hour)
	inviteTTL := parseDurationEnv("TENETMAP_INVITATION_TTL", 7*24*time.Hour)

	defaultTenantName := strings.TrimSpace(os.Getenv("TENETMAP_DEFAULT_TENANT_NAME"))
	if defaultTenantName == "" {
		defaultTenantName = "Default Workspace"
	}

	clerkIssuer := strings.TrimRight(strings.TrimSpace(os.Getenv("TENETMAP_CLERK_ISSUER")), "/")
	clerkJWKS := strings.TrimSpace(os.Getenv("TENETMAP_CLERK_JWKS_URL"))
	if clerkJWKS == "" && clerkIssuer != "" {
		clerkJWKS = clerkIssuer + "/.well-known/jwks.json"
	}

	oidcIssuer := strings.TrimRight(strings.TrimSpace(os.Getenv("TENETMAP_OIDC_ISSUER")), "/")
	oidcDisplay := strings.TrimSpace(os.Getenv("TENETMAP_OIDC_NAME"))
	if oidcDisplay == "" {
		oidcDisplay = "SSO / OIDC"
	}

	cfg := Config{
		Modes:             modes,
		MultiTenant:       parseBoolEnv("TENETMAP_MULTITENANT", false),
		AllowSelfRegister: parseBoolEnv("TENETMAP_AUTH_ALLOW_REGISTER", false),
		PublicURL:         publicURL,
		AllowedOrigins:    splitCSV(os.Getenv("TENETMAP_ALLOWED_ORIGINS")),
		Issuer:            issuer,
		JWTSecret:         os.Getenv("TENETMAP_JWT_SECRET"),
		AccessTTL:         accessTTL,
		RefreshTTL:        refreshTTL,
		InvitationTTL:     inviteTTL,
		CookieSecure:      parseBoolEnv("TENETMAP_COOKIE_SECURE", strings.HasPrefix(publicURL, "https://")),
		BootstrapEmail:    strings.TrimSpace(os.Getenv("TENETMAP_ADMIN_EMAIL")),
		BootstrapPassword: os.Getenv("TENETMAP_ADMIN_PASSWORD"),
		BootstrapName:     strings.TrimSpace(os.Getenv("TENETMAP_ADMIN_NAME")),
		SetupToken:        strings.TrimSpace(os.Getenv("TENETMAP_SETUP_TOKEN")),
		SuperAdminEmails:  splitCSVLower(os.Getenv("TENETMAP_SUPER_ADMIN_EMAILS")),
		DefaultTenantName: defaultTenantName,
		Google: OAuthProviderConfig{
			Enabled:        hasMode(modes, ModeGoogle) || strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_CLIENT_ID")) != "",
			Name:           "google",
			DisplayName:    "Google",
			Issuer:         "https://accounts.google.com",
			ClientID:       strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_CLIENT_ID")),
			ClientSecret:   strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_CLIENT_SECRET")),
			RedirectURL:    fallback(strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_REDIRECT_URL")), publicURL+"/api/auth/oauth/google/callback"),
			AuthURL:        fallback(strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_AUTH_URL")), "https://accounts.google.com/o/oauth2/v2/auth"),
			TokenURL:       fallback(strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_TOKEN_URL")), "https://oauth2.googleapis.com/token"),
			UserInfoURL:    fallback(strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_USERINFO_URL")), "https://openidconnect.googleapis.com/v1/userinfo"),
			JWKSURL:        fallback(strings.TrimSpace(os.Getenv("TENETMAP_GOOGLE_JWKS_URL")), "https://www.googleapis.com/oauth2/v3/certs"),
			Scopes:         []string{"openid", "email", "profile"},
			AllowedDomains: splitCSVLower(os.Getenv("TENETMAP_GOOGLE_ALLOWED_DOMAINS")),
			AutoProvision:  parseBoolEnv("TENETMAP_GOOGLE_AUTO_PROVISION", true),
			DefaultRole:    parseRoleEnv("TENETMAP_GOOGLE_DEFAULT_ROLE", RoleWrite),
		},
		Clerk: OAuthProviderConfig{
			Enabled:        hasMode(modes, ModeClerk) || clerkIssuer != "" || strings.TrimSpace(os.Getenv("TENETMAP_CLERK_CLIENT_ID")) != "",
			Name:           "clerk",
			DisplayName:    "Clerk",
			Issuer:         clerkIssuer,
			ClientID:       strings.TrimSpace(os.Getenv("TENETMAP_CLERK_CLIENT_ID")),
			ClientSecret:   strings.TrimSpace(os.Getenv("TENETMAP_CLERK_CLIENT_SECRET")),
			RedirectURL:    fallback(strings.TrimSpace(os.Getenv("TENETMAP_CLERK_REDIRECT_URL")), publicURL+"/api/auth/oauth/clerk/callback"),
			AuthURL:        strings.TrimSpace(os.Getenv("TENETMAP_CLERK_AUTH_URL")),
			TokenURL:       strings.TrimSpace(os.Getenv("TENETMAP_CLERK_TOKEN_URL")),
			UserInfoURL:    strings.TrimSpace(os.Getenv("TENETMAP_CLERK_USERINFO_URL")),
			JWKSURL:        clerkJWKS,
			Scopes:         []string{"openid", "email", "profile"},
			AllowedDomains: splitCSVLower(os.Getenv("TENETMAP_CLERK_ALLOWED_DOMAINS")),
			PublishableKey: strings.TrimSpace(os.Getenv("TENETMAP_CLERK_PUBLISHABLE_KEY")),
			AutoProvision:  parseBoolEnv("TENETMAP_CLERK_AUTO_PROVISION", true),
			DefaultRole:    parseRoleEnv("TENETMAP_CLERK_DEFAULT_ROLE", RoleWrite),
		},
		OIDC: OAuthProviderConfig{
			Enabled:        hasMode(modes, ModeOIDC) || oidcIssuer != "",
			Name:           "oidc",
			DisplayName:    oidcDisplay,
			Issuer:         oidcIssuer,
			ClientID:       strings.TrimSpace(os.Getenv("TENETMAP_OIDC_CLIENT_ID")),
			ClientSecret:   strings.TrimSpace(os.Getenv("TENETMAP_OIDC_CLIENT_SECRET")),
			RedirectURL:    fallback(strings.TrimSpace(os.Getenv("TENETMAP_OIDC_REDIRECT_URL")), publicURL+"/api/auth/oauth/oidc/callback"),
			AuthURL:        strings.TrimSpace(os.Getenv("TENETMAP_OIDC_AUTH_URL")),
			TokenURL:       strings.TrimSpace(os.Getenv("TENETMAP_OIDC_TOKEN_URL")),
			UserInfoURL:    strings.TrimSpace(os.Getenv("TENETMAP_OIDC_USERINFO_URL")),
			JWKSURL:        strings.TrimSpace(os.Getenv("TENETMAP_OIDC_JWKS_URL")),
			Scopes:         splitSpacesOrDefault(os.Getenv("TENETMAP_OIDC_SCOPES"), []string{"openid", "email", "profile"}),
			AllowedDomains: splitCSVLower(os.Getenv("TENETMAP_OIDC_ALLOWED_DOMAINS")),
			AutoProvision:  parseBoolEnv("TENETMAP_OIDC_AUTO_PROVISION", true),
			DefaultRole:    parseRoleEnv("TENETMAP_OIDC_DEFAULT_ROLE", RoleWrite),
		},
		LDAP: LDAPConfig{
			Enabled:            hasMode(modes, ModeLDAP) || strings.TrimSpace(os.Getenv("TENETMAP_LDAP_URL")) != "",
			URL:                strings.TrimSpace(os.Getenv("TENETMAP_LDAP_URL")),
			StartTLS:           parseBoolEnv("TENETMAP_LDAP_STARTTLS", false),
			InsecureSkipVerify: parseBoolEnv("TENETMAP_LDAP_INSECURE_SKIP_VERIFY", false),
			BindDN:             strings.TrimSpace(os.Getenv("TENETMAP_LDAP_BIND_DN")),
			BindPassword:       os.Getenv("TENETMAP_LDAP_BIND_PASSWORD"),
			BaseDN:             strings.TrimSpace(os.Getenv("TENETMAP_LDAP_BASE_DN")),
			UserDNTemplate:     strings.TrimSpace(os.Getenv("TENETMAP_LDAP_USER_DN_TEMPLATE")),
			UserFilter:         fallback(strings.TrimSpace(os.Getenv("TENETMAP_LDAP_USER_FILTER")), "(&(objectClass=person)(|(uid=%s)(mail=%s)(sAMAccountName=%s)))"),
			AttrUsername:       fallback(strings.TrimSpace(os.Getenv("TENETMAP_LDAP_ATTR_USERNAME")), "uid"),
			AttrEmail:          fallback(strings.TrimSpace(os.Getenv("TENETMAP_LDAP_ATTR_EMAIL")), "mail"),
			AttrDisplayName:    fallback(strings.TrimSpace(os.Getenv("TENETMAP_LDAP_ATTR_NAME")), "cn"),
			AttrGroups:         fallback(strings.TrimSpace(os.Getenv("TENETMAP_LDAP_ATTR_GROUPS")), "memberOf"),
			GroupBaseDN:        strings.TrimSpace(os.Getenv("TENETMAP_LDAP_GROUP_BASE_DN")),
			GroupFilter:        strings.TrimSpace(os.Getenv("TENETMAP_LDAP_GROUP_FILTER")),
			SuperAdminGroup:    strings.TrimSpace(os.Getenv("TENETMAP_LDAP_SUPER_ADMIN_GROUP")),
			AdminGroup:         strings.TrimSpace(os.Getenv("TENETMAP_LDAP_ADMIN_GROUP")),
			WriteGroup:         strings.TrimSpace(os.Getenv("TENETMAP_LDAP_WRITE_GROUP")),
			DefaultRole:        parseRoleEnv("TENETMAP_LDAP_DEFAULT_ROLE", RoleRead),
			Timeout:            parseDurationEnv("TENETMAP_LDAP_TIMEOUT", 10*time.Second),
		},
	}

	// Only enable providers when auth itself is enabled.
	if !cfg.Enabled() {
		cfg.Google.Enabled = false
		cfg.Clerk.Enabled = false
		cfg.OIDC.Enabled = false
		cfg.LDAP.Enabled = false
	}

	return cfg
}

// Enabled reports whether authentication is active (i.e. mode is not "none").
func (c Config) Enabled() bool {
	if len(c.Modes) == 0 {
		return false
	}
	for _, m := range c.Modes {
		if m != ModeNone {
			return true
		}
	}
	return false
}

// HasMode reports whether a specific mode is enabled.
func (c Config) HasMode(m Mode) bool {
	if !c.Enabled() {
		return m == ModeNone
	}
	if hasMode(c.Modes, m) {
		return true
	}
	switch m {
	case ModeGoogle:
		return c.Google.Enabled && c.Google.ClientID != ""
	case ModeClerk:
		return c.Clerk.Enabled && (c.Clerk.Issuer != "" || c.Clerk.ClientID != "")
	case ModeOIDC:
		return c.OIDC.Enabled && c.OIDC.Issuer != ""
	case ModeLDAP:
		return c.LDAP.Enabled && c.LDAP.URL != ""
	}
	return false
}

func hasMode(modes []Mode, target Mode) bool {
	for _, m := range modes {
		if m == target {
			return true
		}
	}
	return false
}

func parseBoolEnv(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func parseDurationEnv(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	return def
}

func parseRoleEnv(key string, def Role) Role {
	v := Role(strings.ToLower(strings.TrimSpace(os.Getenv(key))))
	if ValidTenantRole(v) {
		return v
	}
	return def
}

func fallback(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func splitCSVLower(v string) []string {
	parts := splitCSV(v)
	for i := range parts {
		parts[i] = strings.ToLower(parts[i])
	}
	return parts
}

func splitSpacesOrDefault(v string, def []string) []string {
	fields := strings.Fields(v)
	if len(fields) == 0 {
		return def
	}
	return fields
}
