package auth

// Tenant represents an isolated company/organization workspace.
type Tenant struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Status       string `json:"status"` // active | suspended
	Domain       string `json:"domain"`
	SettingsJSON string `json:"settings_json,omitempty"`
	ProjectCount int    `json:"project_count,omitempty"`
	MemberCount  int    `json:"member_count,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// User represents a human account in Tenetmap.
type User struct {
	ID                string              `json:"id"`
	Email             string              `json:"email"`
	Username          string              `json:"username,omitempty"`
	Name              string              `json:"name"`
	Provider          string              `json:"provider"`
	GlobalRole        Role                `json:"global_role,omitempty"`
	Status            string              `json:"status"` // active | blocked
	BlockReason       string              `json:"block_reason,omitempty"`
	BlockedAt         string              `json:"blocked_at,omitempty"`
	BlockedBy         string              `json:"blocked_by,omitempty"`
	LastLoginAt       string              `json:"last_login_at,omitempty"`
	LastLoginIP       string              `json:"last_login_ip,omitempty"`
	LastLoginProvider string              `json:"last_login_provider,omitempty"`
	CreatedAt         string              `json:"created_at"`
	UpdatedAt         string              `json:"updated_at"`
	// Context-specific tenant membership fields (when listed within a tenant):
	TenantRole        Role                `json:"tenant_role,omitempty"`
	TenantStatus      string              `json:"tenant_status,omitempty"`
	ProjectScoped     bool                `json:"project_scoped,omitempty"`
	ProjectRoles      map[string]Role     `json:"project_roles,omitempty"`
	Tenants           []TenantMembership  `json:"tenants,omitempty"`
}

// TenantMembership links a user to a tenant with a role.
type TenantMembership struct {
	TenantID      string `json:"tenant_id"`
	TenantSlug    string `json:"tenant_slug,omitempty"`
	TenantName    string `json:"tenant_name,omitempty"`
	TenantStatus  string `json:"tenant_status,omitempty"`
	UserID        string `json:"user_id"`
	Role          Role   `json:"role"`
	ProjectScoped bool   `json:"project_scoped"`
	Status        string `json:"status"` // active | blocked
	BlockReason   string `json:"block_reason,omitempty"`
	BlockedAt     string `json:"blocked_at,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// ProjectMembership grants a user access to a specific project with a role.
type ProjectMembership struct {
	TenantID  string `json:"tenant_id"`
	ProjectID string `json:"project_id"`
	UserID    string `json:"user_id"`
	UserEmail string `json:"user_email,omitempty"`
	UserName  string `json:"user_name,omitempty"`
	Role      Role   `json:"role"`
	InvitedBy string `json:"invited_by,omitempty"`
	CreatedAt string `json:"created_at"`
}

// Invitation is a pending/accepted/revoked invite to a tenant or project.
type Invitation struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenant_id"`
	TenantName string `json:"tenant_name,omitempty"`
	ProjectID  string `json:"project_id,omitempty"`
	Email      string `json:"email"`
	Role       Role   `json:"role"`
	Status     string `json:"status"` // pending | accepted | revoked | expired
	InvitedBy  string `json:"invited_by"`
	AcceptedBy string `json:"accepted_by,omitempty"`
	ExpiresAt  string `json:"expires_at"`
	CreatedAt  string `json:"created_at"`
	AcceptedAt string `json:"accepted_at,omitempty"`
}

// APIKey represents an agent/integration API key (secret hash stored, never plaintext).
type APIKey struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	ProjectID   string   `json:"project_id,omitempty"`
	CreatedBy   string   `json:"created_by,omitempty"`
	MemberID    string   `json:"member_id,omitempty"`
	Name        string   `json:"name"`
	AgentType   string   `json:"agent_type"`
	Environment string   `json:"environment,omitempty"`
	KeyPrefix   string   `json:"key_prefix"`
	Role        Role     `json:"role"`
	Scopes      []string `json:"scopes"`
	Status      string   `json:"status"` // active | pending | revoked | blocked
	ExpiresAt   string   `json:"expires_at,omitempty"`
	LastUsedAt  string   `json:"last_used_at,omitempty"`
	LastUsedIP  string   `json:"last_used_ip,omitempty"`
	CreatedAt   string   `json:"created_at"`
	RevokedAt   string   `json:"revoked_at,omitempty"`
	RevokedBy   string   `json:"revoked_by,omitempty"`
}

// AgentRegistrationToken lets an agent self-register and receive an API key.
type AgentRegistrationToken struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	ProjectID   string   `json:"project_id,omitempty"`
	Name        string   `json:"name,omitempty"`
	Role        Role     `json:"role"`
	Scopes      []string `json:"scopes"`
	AutoApprove bool     `json:"auto_approve"`
	MaxUses     int      `json:"max_uses"`
	Uses        int      `json:"uses"`
	Status      string   `json:"status"` // active | revoked | exhausted | expired
	CreatedBy   string   `json:"created_by,omitempty"`
	ExpiresAt   string   `json:"expires_at"`
	CreatedAt   string   `json:"created_at"`
}

// SessionInfo describes an active refresh-token session of a user.
type SessionInfo struct {
	ID        string `json:"id"`
	FamilyID  string `json:"family_id"`
	TenantID  string `json:"tenant_id"`
	Provider  string `json:"provider"`
	IPAddress string `json:"ip_address"`
	UserAgent string `json:"user_agent"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	Current   bool   `json:"current,omitempty"`
}

// TokenPair is returned by OAuth2 / login / refresh endpoints.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
	TenantID     string `json:"tenant_id,omitempty"`
	Role         Role   `json:"role,omitempty"`
	User         *User  `json:"user,omitempty"`
}

// AuditEvent is a recorded security/authentication audit entry.
type AuditEvent struct {
	ID          string         `json:"id"`
	Timestamp   string         `json:"timestamp"`
	TenantID    string         `json:"tenant_id,omitempty"`
	ActorUserID string         `json:"actor_user_id,omitempty"`
	ActorEmail  string         `json:"actor_email,omitempty"`
	ActorName   string         `json:"actor_name,omitempty"`
	ActorType   string         `json:"actor_type"`
	Action      string         `json:"action"`
	Provider    string         `json:"provider,omitempty"`
	TargetType  string         `json:"target_type,omitempty"`
	TargetID    string         `json:"target_id,omitempty"`
	TargetLabel string         `json:"target_label,omitempty"`
	Status      string         `json:"status"`
	Reason      string         `json:"reason,omitempty"`
	IPAddress   string         `json:"ip_address,omitempty"`
	UserAgent   string         `json:"user_agent,omitempty"`
	Details     map[string]any `json:"details,omitempty"`
}

// AuditFilter narrows AuditLog queries.
type AuditFilter struct {
	TenantID    string
	ActorUserID string
	Actor       string
	Action      string
	Provider    string
	Status      string
	From        string
	To          string
	Query       string
	Limit       int
	Offset      int
}

// RequestMeta captures HTTP request metadata for sessions and audit logs.
type RequestMeta struct {
	IPAddress string
	UserAgent string
}
