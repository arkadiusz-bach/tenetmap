package auth

import (
	"context"
	"net"
	"net/http"
	"strings"
)

// Principal describes the authenticated identity for the current request.
type Principal struct {
	UserID       string // empty for pure API key / legacy agent token
	Email        string
	Name         string
	GlobalRole   Role   // super_admin or ""
	TenantID     string // active tenant ID ("default" in single-tenant mode)
	TenantName   string
	TenantRole   Role   // effective tenant role (super_admin, admin, write, read)
	ProjectScope string // non-empty when scoped to a single project (e.g. API key or project-only user)
	ProjectRoles map[string]Role
	AuthType     string // "none", "jwt", "cookie", "api_key", "clerk_jwt", "legacy_agent"
	Provider     string // "none", "database", "google", "clerk", "oidc", "ldap", "api_key"
	APIKeyID     string
	Scopes       []string
	IsAgent      bool
	SessionID    string
	TokenVersion int64
}

// EffectiveRoleForProject returns the principal's effective role on a given project.
// Returns "" if the principal has no access to the project.
func (p *Principal) EffectiveRoleForProject(projectID string) Role {
	if p == nil {
		return ""
	}
	if p.GlobalRole == RoleSuperAdmin || p.TenantRole == RoleSuperAdmin {
		return RoleSuperAdmin
	}
	if p.ProjectScope != "" && projectID != "" && p.ProjectScope != projectID {
		return ""
	}
	if p.TenantRole == RoleAdmin {
		return RoleAdmin
	}
	if projectID != "" && p.ProjectRoles != nil {
		if pr, ok := p.ProjectRoles[projectID]; ok {
			if RoleRank(pr) >= RoleRank(p.TenantRole) {
				return pr
			}
			// If user has explicit project role and no tenant-wide role, return project role.
			if p.TenantRole == "" {
				return pr
			}
		}
	}
	return p.TenantRole
}

// CanRead reports whether the principal has at least read permission.
func (p *Principal) CanRead(projectID string) bool {
	return RoleRank(p.EffectiveRoleForProject(projectID)) >= RoleRank(RoleRead)
}

// CanWrite reports whether the principal has at least write permission.
func (p *Principal) CanWrite(projectID string) bool {
	return RoleRank(p.EffectiveRoleForProject(projectID)) >= RoleRank(RoleWrite)
}

// CanAdmin reports whether the principal is an admin of the active tenant (or super_admin).
func (p *Principal) CanAdmin() bool {
	if p == nil {
		return false
	}
	return p.GlobalRole == RoleSuperAdmin || p.TenantRole == RoleSuperAdmin || p.TenantRole == RoleAdmin
}

// IsSuperAdmin reports whether the principal has global super_admin privileges.
func (p *Principal) IsSuperAdmin() bool {
	return p != nil && p.GlobalRole == RoleSuperAdmin
}

// HasScope reports whether an API key (or user) carries the named scope.
// Human sessions always return true for standard scopes.
func (p *Principal) HasScope(scope string) bool {
	if p == nil {
		return false
	}
	if !p.IsAgent || len(p.Scopes) == 0 {
		return true
	}
	for _, s := range p.Scopes {
		if s == "*" || s == scope {
			return true
		}
	}
	return false
}

type ctxKey struct{}

// WithPrincipal attaches a Principal to ctx.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext retrieves the Principal from ctx, or nil if unauthenticated.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// ClientIP extracts the best-effort client IP from an HTTP request.
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if first, _, _ := strings.Cut(xff, ","); strings.TrimSpace(first) != "" {
			return strings.TrimSpace(first)
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
