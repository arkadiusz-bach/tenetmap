package auth

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

// --- Tenant Management ----------------------------------------------------------------------------------------------

// ListTenants lists tenants visible to actor (all tenants for super_admin, own tenants otherwise).
func (s *Service) ListTenants(ctx context.Context, actor *Principal) ([]Tenant, error) {
	out := []Tenant{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error
		if actor != nil && actor.IsSuperAdmin() {
			rows, err = tx.Query(`SELECT t.id,t.slug,t.name,t.status,t.domain,t.created_at,t.updated_at,
				(SELECT COUNT(*) FROM tenant_projects tp WHERE tp.tenant_id=t.id),
				(SELECT COUNT(*) FROM tenant_memberships tm WHERE tm.tenant_id=t.id AND tm.status='active')
				FROM tenants t ORDER BY (t.id='default') DESC, t.created_at ASC`)
		} else if actor != nil && actor.UserID != "" {
			rows, err = tx.Query(`SELECT t.id,t.slug,t.name,t.status,t.domain,t.created_at,t.updated_at,
				(SELECT COUNT(*) FROM tenant_projects tp WHERE tp.tenant_id=t.id),
				(SELECT COUNT(*) FROM tenant_memberships tm2 WHERE tm2.tenant_id=t.id AND tm2.status='active')
				FROM tenants t
				JOIN tenant_memberships tm ON tm.tenant_id=t.id AND tm.user_id=? AND tm.status='active'
				ORDER BY (t.id='default') DESC, t.created_at ASC`, actor.UserID)
		} else {
			return nil
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t Tenant
			if err := rows.Scan(&t.ID, &t.Slug, &t.Name, &t.Status, &t.Domain, &t.CreatedAt, &t.UpdatedAt, &t.ProjectCount, &t.MemberCount); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

// CreateTenant creates a new company tenant (super_admin only).
func (s *Service) CreateTenant(ctx context.Context, actor *Principal, name, slug, domain string, meta RequestMeta) (*Tenant, error) {
	if actor == nil || !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can create workspaces."))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Workspace name is required."))
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		slug = slugify(name)
	}
	if !slugRE.MatchString(slug) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Workspace slug must use 3 to 50 lowercase letters, digits or hyphens."))
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	now := nowISO()
	t := &Tenant{
		ID:        "ten_" + uuid.NewString()[:10],
		Slug:      slug,
		Name:      name,
		Status:    "active",
		Domain:    domain,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM tenants WHERE slug=?", slug).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return apperr.Conflictf(i18n.T(ctx, "A workspace with this slug already exists."))
		}
		if _, err := tx.Exec(`INSERT INTO tenants(id,slug,name,status,domain,settings_json,created_at,updated_at)
			VALUES(?,?,?,'active',?,'{}',?,?)`,
			t.ID, t.Slug, t.Name, t.Domain, now, now); err != nil {
			return err
		}
		if actor.UserID != "" {
			_, _ = tx.Exec(`INSERT OR IGNORE INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
				VALUES(?,?,'admin',0,'active',?,?)`, t.ID, actor.UserID, now, now)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    t.ID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "tenant.created",
		Provider:    actor.Provider,
		TargetType:  "tenant",
		TargetID:    t.ID,
		TargetLabel: t.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return t, nil
}

// UpdateTenant updates a tenant's name, domain, or status (active/suspended). Super admin only.
func (s *Service) UpdateTenant(ctx context.Context, actor *Principal, tenantID, name, domain, status string, meta RequestMeta) (*Tenant, error) {
	if actor == nil || !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can manage workspaces."))
	}
	if status != "" && status != "active" && status != "suspended" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invalid workspace status."))
	}
	if tenantID == DefaultTenantID && status == "suspended" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The default workspace cannot be suspended."))
	}
	var updated Tenant
	var action string
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT id,slug,name,status,domain,created_at,updated_at FROM tenants WHERE id=?", tenantID).
			Scan(&updated.ID, &updated.Slug, &updated.Name, &updated.Status, &updated.Domain, &updated.CreatedAt, &updated.UpdatedAt); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "Workspace not found."))
			}
			return err
		}
		if strings.TrimSpace(name) != "" {
			updated.Name = strings.TrimSpace(name)
		}
		if domain != "" || name == "" {
			updated.Domain = strings.ToLower(strings.TrimSpace(domain))
		}
		action = "tenant.updated"
		if status != "" && status != updated.Status {
			updated.Status = status
			if status == "suspended" {
				action = "tenant.suspended"
			} else {
				action = "tenant.activated"
			}
		}
		updated.UpdatedAt = nowISO()
		_, err := tx.Exec("UPDATE tenants SET name=?, domain=?, status=?, updated_at=? WHERE id=?",
			updated.Name, updated.Domain, updated.Status, updated.UpdatedAt, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    updated.ID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      action,
		Provider:    actor.Provider,
		TargetType:  "tenant",
		TargetID:    updated.ID,
		TargetLabel: updated.Name,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return &updated, nil
}

// EnsureProjectTenant binds projectID to tenantID if it has no tenant binding yet.
func (s *Service) EnsureProjectTenant(ctx context.Context, projectID, tenantID string) error {
	if projectID == "" {
		return nil
	}
	if tenantID == "" {
		tenantID = DefaultTenantID
	}
	return s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR IGNORE INTO tenant_projects(project_id, tenant_id, created_at) VALUES(?,?,?)`,
			projectID, tenantID, nowISO())
		return err
	})
}

// AssignProjectTenant moves a project to a specific tenant (super_admin only).
func (s *Service) AssignProjectTenant(ctx context.Context, actor *Principal, projectID, tenantID string, meta RequestMeta) error {
	if actor == nil || !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can reassign projects between workspaces."))
	}
	if projectID == "" || tenantID == "" {
		return apperr.Invalidf(i18n.T(ctx, "Project and workspace are required."))
	}
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM tenants WHERE id=?", tenantID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return apperr.NotFoundf(i18n.T(ctx, "Workspace not found."))
		}
		_, err := tx.Exec(`INSERT INTO tenant_projects(project_id, tenant_id, created_at) VALUES(?,?,?)
			ON CONFLICT(project_id) DO UPDATE SET tenant_id=excluded.tenant_id`,
			projectID, tenantID, nowISO())
		return err
	})
	if err == nil {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    tenantID,
			ActorUserID: actor.UserID,
			ActorEmail:  actor.Email,
			ActorName:   actor.Name,
			ActorType:   "user",
			Action:      "tenant.project.assigned",
			Provider:    actor.Provider,
			TargetType:  "project",
			TargetID:    projectID,
			TargetLabel: tenantID,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
	}
	return err
}

// ForgetProject cleans up auth metadata when a project is deleted.
func (s *Service) ForgetProject(ctx context.Context, projectID string) error {
	if s == nil || projectID == "" {
		return nil
	}
	return s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, _ = tx.Exec("DELETE FROM tenant_projects WHERE project_id=?", projectID)
		_, _ = tx.Exec("DELETE FROM project_memberships WHERE project_id=?", projectID)
		return nil
	})
}

// ProjectTenant returns the owning tenant ID of projectID (defaulting to DefaultTenantID for legacy projects).
func (s *Service) ProjectTenant(ctx context.Context, projectID string) string {
	if s == nil || projectID == "" {
		return DefaultTenantID
	}
	var tid string
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT tenant_id FROM tenant_projects WHERE project_id=?", projectID).Scan(&tid)
	})
	if err != nil || tid == "" {
		return DefaultTenantID
	}
	return tid
}

// CanAccessProject reports whether principal p can read or write projectID, enforcing both tenant isolation and RBAC.
func (s *Service) CanAccessProject(ctx context.Context, p *Principal, projectID string, write bool) bool {
	if !s.Enabled() {
		return true
	}
	if p == nil {
		return false
	}
	if projectID != "" && s.cfg.MultiTenant {
		ownerTenant := s.ProjectTenant(ctx, projectID)
		if ownerTenant != p.TenantID && !p.IsSuperAdmin() {
			return false
		}
		// Even super_admin operating in an explicit tenant context sees/edits that tenant's projects,
		// unless accessing directly by ID (super_admin can access across tenants if needed).
	}
	if write {
		return p.CanWrite(projectID)
	}
	return p.CanRead(projectID)
}

// ProjectBelongsToActiveTenant checks whether projectID belongs to p.TenantID (used to filter listings).
func (s *Service) ProjectBelongsToActiveTenant(ctx context.Context, p *Principal, projectID string) bool {
	if !s.Enabled() {
		return true
	}
	if p == nil {
		return false
	}
	if s.cfg.MultiTenant {
		if s.ProjectTenant(ctx, projectID) != p.TenantID {
			return false
		}
	}
	return p.CanRead(projectID)
}

// AccessibleProjectsByTenant maps each tenant ID the principal can access to a predicate telling whether
// the principal can read a given project in that tenant (used for the Tenant -> Project switcher tree).
func (s *Service) AccessibleProjectsByTenant(ctx context.Context, actor *Principal) (map[string]func(projectID string) bool, error) {
	result := map[string]func(string) bool{}
	if actor == nil {
		return result, nil
	}
	if actor.IsSuperAdmin() {
		tenants, err := s.ListTenants(ctx, actor)
		if err != nil {
			return nil, err
		}
		for _, t := range tenants {
			result[t.ID] = func(string) bool { return true }
		}
		return result, nil
	}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT m.tenant_id, m.role, m.project_scoped
			FROM tenant_memberships m
			JOIN tenants t ON t.id = m.tenant_id
			WHERE m.user_id=? AND m.status='active' AND t.status='active'`, actor.UserID)
		if err != nil {
			return err
		}
		type mem struct {
			tenantID      string
			role          Role
			projectScoped bool
		}
		var mems []mem
		for rows.Next() {
			var m mem
			var ps int
			if err := rows.Scan(&m.tenantID, &m.role, &ps); err != nil {
				rows.Close()
				return err
			}
			m.projectScoped = ps == 1
			mems = append(mems, m)
		}
		rows.Close()

		projAccess := map[string]map[string]bool{}
		prows, err := tx.Query("SELECT tenant_id, project_id FROM project_memberships WHERE user_id=?", actor.UserID)
		if err != nil {
			return err
		}
		for prows.Next() {
			var tid, pid string
			if err := prows.Scan(&tid, &pid); err != nil {
				prows.Close()
				return err
			}
			if projAccess[tid] == nil {
				projAccess[tid] = map[string]bool{}
			}
			projAccess[tid][pid] = true
		}
		prows.Close()

		for _, m := range mems {
			mCopy := m
			allowedMap := projAccess[mCopy.tenantID]
			result[mCopy.tenantID] = func(pid string) bool {
				if mCopy.role == RoleAdmin || !mCopy.projectScoped {
					return RoleRank(mCopy.role) >= RoleRank(RoleRead)
				}
				return allowedMap[pid]
			}
		}
		return nil
	})
	return result, err
}

// --- User Management (RBAC, Blocking, Project Access) ---------------------------------------------------------------

// GetUserWithTenants loads a user profile including all of their active tenant memberships.
func (s *Service) GetUserWithTenants(ctx context.Context, userID, activeTenantID string) (*User, error) {
	_, u, err := s.loadUserPrincipal(ctx, userID, activeTenantID, "")
	if err != nil {
		return nil, err
	}
	memberships := []TenantMembership{}
	err = s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error
		if u.GlobalRole == RoleSuperAdmin {
			rows, err = tx.Query(`SELECT t.id,t.slug,t.name,t.status,
				COALESCE(m.role,'admin'), COALESCE(m.project_scoped,0), COALESCE(m.status,'active'),
				COALESCE(m.block_reason,''), COALESCE(m.blocked_at,''), t.created_at
				FROM tenants t
				LEFT JOIN tenant_memberships m ON m.tenant_id=t.id AND m.user_id=?
				ORDER BY (t.id='default') DESC, t.created_at ASC`, userID)
		} else {
			rows, err = tx.Query(`SELECT t.id,t.slug,t.name,t.status,m.role,m.project_scoped,m.status,m.block_reason,m.blocked_at,m.created_at
				FROM tenant_memberships m
				JOIN tenants t ON t.id=m.tenant_id
				WHERE m.user_id=?
				ORDER BY (t.id='default') DESC, m.created_at ASC`, userID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var tm TenantMembership
			var ps int
			tm.UserID = userID
			if err := rows.Scan(&tm.TenantID, &tm.TenantSlug, &tm.TenantName, &tm.TenantStatus,
				&tm.Role, &ps, &tm.Status, &tm.BlockReason, &tm.BlockedAt, &tm.CreatedAt); err != nil {
				return err
			}
			tm.ProjectScoped = ps == 1
			if u.GlobalRole == RoleSuperAdmin {
				tm.Role = RoleSuperAdmin
			}
			memberships = append(memberships, tm)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	u.Tenants = memberships
	return u, nil
}

// ListUsers lists users in tenantID (or all users if allTenants=true and actor is super_admin).
func (s *Service) ListUsers(ctx context.Context, actor *Principal, tenantID string, allTenants bool) ([]User, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "You can only view users in your own workspace."))
	}

	out := []User{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error
		if allTenants && actor.IsSuperAdmin() {
			rows, err = tx.Query(`SELECT u.id,u.email,u.username,u.name,u.provider,u.global_role,u.status,
				u.block_reason,u.blocked_at,u.blocked_by,u.last_login_at,u.last_login_ip,u.last_login_provider,
				u.created_at,u.updated_at,
				COALESCE(m.role,''), COALESCE(m.status,'active'), COALESCE(m.project_scoped,0)
				FROM users u
				LEFT JOIN tenant_memberships m ON m.user_id=u.id AND m.tenant_id=?
				ORDER BY u.created_at ASC`, tenantID)
		} else {
			rows, err = tx.Query(`SELECT u.id,u.email,u.username,u.name,u.provider,u.global_role,u.status,
				u.block_reason,u.blocked_at,u.blocked_by,u.last_login_at,u.last_login_ip,u.last_login_provider,
				u.created_at,u.updated_at, m.role, m.status, m.project_scoped
				FROM users u
				JOIN tenant_memberships m ON m.user_id=u.id AND m.tenant_id=?
				ORDER BY u.created_at ASC`, tenantID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u User
			var ps int
			if err := rows.Scan(&u.ID, &u.Email, &u.Username, &u.Name, &u.Provider, &u.GlobalRole, &u.Status,
				&u.BlockReason, &u.BlockedAt, &u.BlockedBy, &u.LastLoginAt, &u.LastLoginIP, &u.LastLoginProvider,
				&u.CreatedAt, &u.UpdatedAt, &u.TenantRole, &u.TenantStatus, &ps); err != nil {
				return err
			}
			u.ProjectScoped = ps == 1
			out = append(out, u)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		// Attach project roles in tenantID.
		prows, err := tx.Query("SELECT user_id,project_id,role FROM project_memberships WHERE tenant_id=?", tenantID)
		if err != nil {
			return err
		}
		defer prows.Close()
		byUser := map[string]map[string]Role{}
		for prows.Next() {
			var uid, pid, r string
			if err := prows.Scan(&uid, &pid, &r); err != nil {
				return err
			}
			if byUser[uid] == nil {
				byUser[uid] = map[string]Role{}
			}
			byUser[uid][pid] = Role(r)
		}
		for i := range out {
			if pr, ok := byUser[out[i].ID]; ok {
				out[i].ProjectRoles = pr
			}
		}
		return nil
	})
	return out, err
}

// AdminCreateUser directly creates a database user inside tenantID with the specified role.
func (s *Service) AdminCreateUser(ctx context.Context, actor *Principal, email, password, name, tenantID string, role Role, meta RequestMeta) (*User, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	email = normalizeEmail(email)
	if !emailRE.MatchString(email) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Enter a valid email address."))
	}
	if !ValidRole(role) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Choose a valid role."))
	}
	if role == RoleSuperAdmin && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can grant the super admin role."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "You can only create users in your own workspace."))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "The password must have at least 8 characters."))
	}

	var userID string
	now := nowISO()
	globalRole := ""
	tenantRole := role
	if role == RoleSuperAdmin {
		globalRole = string(RoleSuperAdmin)
		tenantRole = RoleAdmin
	}
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var existing string
		if err := tx.QueryRow("SELECT id FROM users WHERE email=?", email).Scan(&existing); err == nil {
			return apperr.Conflictf(i18n.T(ctx, "An account with this email already exists."))
		}
		userID = "usr_" + uuid.NewString()[:12]
		if _, err := tx.Exec(`INSERT INTO users(id,email,username,name,password_hash,provider,global_role,status,token_version,created_at,updated_at)
			VALUES(?,?,?,?,?,'database',?,'active',1,?,?)`,
			userID, email, email, name, hash, globalRole, now, now); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,invited_by,created_at,updated_at)
			VALUES(?,?,?,0,'active',?,?,?)`,
			tenantID, userID, string(tenantRole), actor.UserID, now, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "user.created",
		Provider:    actor.Provider,
		TargetType:  "user",
		TargetID:    userID,
		TargetLabel: email,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"role": string(role)},
	})
	_, u, err := s.loadUserPrincipal(ctx, userID, tenantID, "database")
	return u, err
}

// UpdateUserRole changes a user's global or tenant role.
func (s *Service) UpdateUserRole(ctx context.Context, actor *Principal, targetUserID, tenantID string, newRole Role, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if !ValidRole(newRole) {
		return apperr.Invalidf(i18n.T(ctx, "Choose a valid role."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only manage roles in your own workspace."))
	}
	if newRole == RoleSuperAdmin && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can grant the super admin role."))
	}

	var targetEmail string
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var curGlobal string
		if err := tx.QueryRow("SELECT email,global_role FROM users WHERE id=?", targetUserID).Scan(&targetEmail, &curGlobal); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "User not found."))
			}
			return err
		}
		if curGlobal == string(RoleSuperAdmin) && !actor.IsSuperAdmin() {
			return apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can change a super admin's role."))
		}
		now := nowISO()
		if curGlobal == string(RoleSuperAdmin) && newRole != RoleSuperAdmin {
			var saCount int
			if err := tx.QueryRow("SELECT COUNT(*) FROM users WHERE global_role='super_admin' AND status='active'").Scan(&saCount); err != nil {
				return err
			}
			if saCount <= 1 {
				return apperr.Invalidf(i18n.T(ctx, "Cannot demote the last active super administrator."))
			}
			if _, err := tx.Exec("UPDATE users SET global_role='', token_version=token_version+1, updated_at=? WHERE id=?", now, targetUserID); err != nil {
				return err
			}
		}
		if newRole == RoleSuperAdmin {
			if _, err := tx.Exec("UPDATE users SET global_role='super_admin', updated_at=? WHERE id=?", now, targetUserID); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
				VALUES(?,?,'admin',0,'active',?,?)
				ON CONFLICT(tenant_id,user_id) DO UPDATE SET role='admin', project_scoped=0, updated_at=excluded.updated_at`,
				tenantID, targetUserID, now, now)
			return err
		}
		_, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,created_at,updated_at)
			VALUES(?,?,?,0,'active',?,?)
			ON CONFLICT(tenant_id,user_id) DO UPDATE SET role=excluded.role, project_scoped=0, updated_at=excluded.updated_at`,
			tenantID, targetUserID, string(newRole), now, now)
		return err
	})
	if err != nil {
		return err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "user.role.changed",
		Provider:    actor.Provider,
		TargetType:  "user",
		TargetID:    targetUserID,
		TargetLabel: targetEmail,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"role": string(newRole)},
	})
	return nil
}

// BlockUser blocks a user (globally for super_admin or single-tenant; tenant-scoped for tenant admin in multitenant mode)
// and immediately invalidates their active JWTs and refresh tokens.
func (s *Service) BlockUser(ctx context.Context, actor *Principal, targetUserID, tenantID, reason string, globalBlock bool, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if targetUserID == actor.UserID {
		return apperr.Invalidf(i18n.T(ctx, "You cannot block your own account."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only block users in your own workspace."))
	}
	if !s.cfg.MultiTenant {
		globalBlock = true
	}
	if globalBlock && !actor.IsSuperAdmin() && s.cfg.MultiTenant {
		globalBlock = false
	}

	var targetEmail string
	now := nowISO()
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		var curGlobal string
		if err := tx.QueryRow("SELECT email,global_role FROM users WHERE id=?", targetUserID).Scan(&targetEmail, &curGlobal); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "User not found."))
			}
			return err
		}
		if curGlobal == string(RoleSuperAdmin) {
			if !actor.IsSuperAdmin() {
				return apperr.Forbiddenf(i18n.T(ctx, "Only a super administrator can block a super admin."))
			}
			var saCount int
			if err := tx.QueryRow("SELECT COUNT(*) FROM users WHERE global_role='super_admin' AND status='active'").Scan(&saCount); err != nil {
				return err
			}
			if saCount <= 1 {
				return apperr.Invalidf(i18n.T(ctx, "Cannot block the last active super administrator."))
			}
		}
		if globalBlock {
			if _, err := tx.Exec(`UPDATE users SET status='blocked', block_reason=?, blocked_at=?, blocked_by=?,
				token_version=token_version+1, updated_at=? WHERE id=?`,
				reason, now, actor.UserID, now, targetUserID); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE user_id=? AND revoked_at=''", now, targetUserID)
			return err
		}
		if _, err := tx.Exec(`UPDATE tenant_memberships SET status='blocked', block_reason=?, blocked_at=?, blocked_by=?, updated_at=?
			WHERE tenant_id=? AND user_id=?`,
			reason, now, actor.UserID, now, tenantID, targetUserID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE users SET token_version=token_version+1, updated_at=? WHERE id=?", now, targetUserID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE refresh_tokens SET revoked_at=? WHERE user_id=? AND tenant_id=? AND revoked_at=''",
			now, targetUserID, tenantID)
		return err
	})
	if err != nil {
		return err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "user.blocked",
		Provider:    actor.Provider,
		TargetType:  "user",
		TargetID:    targetUserID,
		TargetLabel: targetEmail,
		Status:      "success",
		Reason:      reason,
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"global": globalBlock},
	})
	return nil
}

// UnblockUser restores a blocked user globally or in tenantID.
func (s *Service) UnblockUser(ctx context.Context, actor *Principal, targetUserID, tenantID string, globalUnblock bool, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only unblock users in your own workspace."))
	}
	if !s.cfg.MultiTenant {
		globalUnblock = true
	}
	if globalUnblock && !actor.IsSuperAdmin() && s.cfg.MultiTenant {
		globalUnblock = false
	}

	var targetEmail string
	now := nowISO()
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT email FROM users WHERE id=?", targetUserID).Scan(&targetEmail); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "User not found."))
			}
			return err
		}
		if globalUnblock {
			if _, err := tx.Exec(`UPDATE users SET status='active', block_reason='', blocked_at='', blocked_by='',
				failed_login_count=0, locked_until='', updated_at=? WHERE id=?`, now, targetUserID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE tenant_memberships SET status='active', block_reason='', blocked_at='', blocked_by='', updated_at=?
			WHERE tenant_id=? AND user_id=?`, now, tenantID, targetUserID)
		return err
	})
	if err != nil {
		return err
	}
	s.RecordAudit(ctx, AuditEvent{
		TenantID:    tenantID,
		ActorUserID: actor.UserID,
		ActorEmail:  actor.Email,
		ActorName:   actor.Name,
		ActorType:   "user",
		Action:      "user.unblocked",
		Provider:    actor.Provider,
		TargetType:  "user",
		TargetID:    targetUserID,
		TargetLabel: targetEmail,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
	})
	return nil
}

// --- Project Memberships --------------------------------------------------------------------------------------------

// ListProjectMembers lists explicit project-level memberships for projectID.
func (s *Service) ListProjectMembers(ctx context.Context, actor *Principal, projectID string) ([]ProjectMembership, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	out := []ProjectMembership{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT pm.tenant_id,pm.project_id,pm.user_id,u.email,u.name,pm.role,pm.invited_by,pm.created_at
			FROM project_memberships pm
			JOIN users u ON u.id = pm.user_id
			WHERE pm.project_id=? AND pm.tenant_id=? ORDER BY pm.created_at ASC`,
			projectID, actor.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pm ProjectMembership
			if err := rows.Scan(&pm.TenantID, &pm.ProjectID, &pm.UserID, &pm.UserEmail, &pm.UserName, &pm.Role, &pm.InvitedBy, &pm.CreatedAt); err != nil {
				return err
			}
			out = append(out, pm)
		}
		return rows.Err()
	})
	return out, err
}

// SetProjectMember assigns or updates a user's role on a specific project.
func (s *Service) SetProjectMember(ctx context.Context, actor *Principal, tenantID, projectID, userID string, role Role, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if !ValidTenantRole(role) {
		return apperr.Invalidf(i18n.T(ctx, "Choose a valid project role."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only manage project access in your own workspace."))
	}
	now := nowISO()
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		// Ensure user has at least a project-scoped tenant membership so they can enter the tenant.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,invited_by,created_at,updated_at)
			VALUES(?,?,'read',1,'active',?,?,?)`, tenantID, userID, actor.UserID, now, now); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO project_memberships(tenant_id,project_id,user_id,role,invited_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(project_id,user_id) DO UPDATE SET role=excluded.role, updated_at=excluded.updated_at`,
			tenantID, projectID, userID, string(role), actor.UserID, now, now)
		return err
	})
	if err == nil {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    tenantID,
			ActorUserID: actor.UserID,
			ActorEmail:  actor.Email,
			ActorName:   actor.Name,
			ActorType:   "user",
			Action:      "project.member.updated",
			Provider:    actor.Provider,
			TargetType:  "project",
			TargetID:    projectID,
			TargetLabel: userID,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
			Details:     map[string]any{"user_id": userID, "role": string(role)},
		})
	}
	return err
}

// RemoveProjectMember revokes a user's explicit project membership.
func (s *Service) RemoveProjectMember(ctx context.Context, actor *Principal, tenantID, projectID, userID string, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "You can only manage project access in your own workspace."))
	}
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM project_memberships WHERE tenant_id=? AND project_id=? AND user_id=?",
			tenantID, projectID, userID)
		return err
	})
	if err == nil {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    tenantID,
			ActorUserID: actor.UserID,
			ActorEmail:  actor.Email,
			ActorName:   actor.Name,
			ActorType:   "user",
			Action:      "project.member.removed",
			Provider:    actor.Provider,
			TargetType:  "project",
			TargetID:    projectID,
			TargetLabel: userID,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
	}
	return err
}

// --- Invitations ----------------------------------------------------------------------------------------------------

// CreateInvitation creates a tenant-wide or project-specific invitation and returns the invite record + raw token.
func (s *Service) CreateInvitation(ctx context.Context, actor *Principal, tenantID, projectID, email string, role Role, meta RequestMeta) (*Invitation, string, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	email = normalizeEmail(email)
	if !emailRE.MatchString(email) {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Enter a valid email address."))
	}
	if !ValidTenantRole(role) {
		return nil, "", apperr.Invalidf(i18n.T(ctx, "Choose a valid role."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, "", apperr.Forbiddenf(i18n.T(ctx, "You can only invite users to your own workspace."))
	}
	randPart, err := RandomToken(24)
	if err != nil {
		return nil, "", err
	}
	rawToken := InviteTokenPrefix + randPart
	now := time.Now().UTC()
	nowStr := now.Format("2006-01-02T15:04:05.000Z")
	expStr := now.Add(s.cfg.InvitationTTL).Format("2006-01-02T15:04:05.000Z")
	inv := &Invitation{
		ID:        "inv_" + uuid.NewString()[:12],
		TenantID:  tenantID,
		ProjectID: strings.TrimSpace(projectID),
		Email:     email,
		Role:      role,
		Status:    "pending",
		InvitedBy: actor.UserID,
		ExpiresAt: expStr,
		CreatedAt: nowStr,
	}
	err = s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT name FROM tenants WHERE id=?", tenantID).Scan(&inv.TenantName); err != nil {
			return apperr.NotFoundf(i18n.T(ctx, "Workspace not found."))
		}
		_, err := tx.Exec(`INSERT INTO invitations(id,tenant_id,project_id,email,role,token_hash,status,invited_by,expires_at,created_at)
			VALUES(?,?,?,?,?,?,'pending',?,?,?)`,
			inv.ID, inv.TenantID, inv.ProjectID, inv.Email, string(inv.Role), SHA256Hex(rawToken), inv.InvitedBy, inv.ExpiresAt, inv.CreatedAt)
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
		Action:      "user.invited",
		Provider:    actor.Provider,
		TargetType:  "invitation",
		TargetID:    inv.ID,
		TargetLabel: email,
		Status:      "success",
		IPAddress:   meta.IPAddress,
		UserAgent:   meta.UserAgent,
		Details:     map[string]any{"role": string(role), "project_id": inv.ProjectID},
	})
	return inv, rawToken, nil
}

// ListInvitations lists invitations for tenantID (or all tenants for super_admin).
func (s *Service) ListInvitations(ctx context.Context, actor *Principal, tenantID string) ([]Invitation, error) {
	if actor == nil || !actor.CanAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
		return nil, apperr.Forbiddenf(i18n.T(ctx, "You can only view invitations for your own workspace."))
	}
	now := nowISO()
	out := []Invitation{}
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT i.id,i.tenant_id,t.name,i.project_id,i.email,i.role,i.status,i.invited_by,i.accepted_by,i.expires_at,i.created_at,i.accepted_at
			FROM invitations i JOIN tenants t ON t.id=i.tenant_id
			WHERE i.tenant_id=? ORDER BY i.created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var inv Invitation
			if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.TenantName, &inv.ProjectID, &inv.Email, &inv.Role,
				&inv.Status, &inv.InvitedBy, &inv.AcceptedBy, &inv.ExpiresAt, &inv.CreatedAt, &inv.AcceptedAt); err != nil {
				return err
			}
			if inv.Status == "pending" && inv.ExpiresAt < now {
				inv.Status = "expired"
			}
			out = append(out, inv)
		}
		return rows.Err()
	})
	return out, err
}

// GetInvitationByToken looks up an invitation by raw token.
func (s *Service) GetInvitationByToken(ctx context.Context, rawToken string) (*Invitation, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invitation token is required."))
	}
	var inv Invitation
	err := s.store.withTx(ctx, false, func(tx *sql.Tx) error {
		return tx.QueryRow(`SELECT i.id,i.tenant_id,t.name,i.project_id,i.email,i.role,i.status,i.invited_by,i.accepted_by,i.expires_at,i.created_at,i.accepted_at
			FROM invitations i JOIN tenants t ON t.id=i.tenant_id WHERE i.token_hash=?`, SHA256Hex(rawToken)).
			Scan(&inv.ID, &inv.TenantID, &inv.TenantName, &inv.ProjectID, &inv.Email, &inv.Role,
				&inv.Status, &inv.InvitedBy, &inv.AcceptedBy, &inv.ExpiresAt, &inv.CreatedAt, &inv.AcceptedAt)
	})
	if err != nil {
		if isNoRows(err) {
			return nil, apperr.NotFoundf(i18n.T(ctx, "Invitation not found."))
		}
		return nil, err
	}
	if inv.Status == "pending" {
		if exp, err := time.Parse(time.RFC3339Nano, inv.ExpiresAt); err == nil && time.Now().UTC().After(exp) {
			inv.Status = "expired"
		}
	}
	return &inv, nil
}

// AcceptInvitation accepts a pending invitation for an already-authenticated user or creates a new DB account.
func (s *Service) AcceptInvitation(ctx context.Context, actor *Principal, rawToken, name, password string, meta RequestMeta) (*TokenPair, error) {
	inv, err := s.GetInvitationByToken(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	if inv.Status != "pending" {
		return nil, apperr.Invalidf(i18n.T(ctx, "This invitation is no longer valid."))
	}
	// If already signed in, attach the invitation directly to the signed-in user.
	if actor != nil && actor.UserID != "" {
		if !strings.EqualFold(actor.Email, inv.Email) && !actor.IsSuperAdmin() {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "This invitation was issued for a different email address."))
		}
		now := nowISO()
		if err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
			return applyInvitationTx(tx, inv, actor.UserID, now)
		}); err != nil {
			return nil, err
		}
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    inv.TenantID,
			ActorUserID: actor.UserID,
			ActorEmail:  actor.Email,
			ActorName:   actor.Name,
			ActorType:   "user",
			Action:      "user.invite.accepted",
			Provider:    actor.Provider,
			TargetType:  "invitation",
			TargetID:    inv.ID,
			TargetLabel: inv.Email,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
		return s.issueSessionForUser(ctx, actor.UserID, inv.TenantID, actor.Provider, meta)
	}
	// Otherwise register a new database user with this invite.
	return s.RegisterDatabase(ctx, inv.Email, password, name, rawToken, meta)
}

// RevokeInvitation cancels a pending invitation.
func (s *Service) RevokeInvitation(ctx context.Context, actor *Principal, inviteID string, meta RequestMeta) error {
	if actor == nil || !actor.CanAdmin() {
		return apperr.Forbiddenf(i18n.T(ctx, "Administrator access is required."))
	}
	var tenantID, email string
	err := s.store.withTx(ctx, true, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT tenant_id,email FROM invitations WHERE id=?", inviteID).Scan(&tenantID, &email); err != nil {
			if isNoRows(err) {
				return apperr.NotFoundf(i18n.T(ctx, "Invitation not found."))
			}
			return err
		}
		if tenantID != actor.TenantID && !actor.IsSuperAdmin() {
			return apperr.Forbiddenf(i18n.T(ctx, "You can only revoke invitations for your own workspace."))
		}
		_, err := tx.Exec("UPDATE invitations SET status='revoked' WHERE id=? AND status='pending'", inviteID)
		return err
	})
	if err == nil {
		s.RecordAudit(ctx, AuditEvent{
			TenantID:    tenantID,
			ActorUserID: actor.UserID,
			ActorEmail:  actor.Email,
			ActorName:   actor.Name,
			ActorType:   "user",
			Action:      "user.invite.revoked",
			Provider:    actor.Provider,
			TargetType:  "invitation",
			TargetID:    inviteID,
			TargetLabel: email,
			Status:      "success",
			IPAddress:   meta.IPAddress,
			UserAgent:   meta.UserAgent,
		})
	}
	return err
}

func applyInvitationTx(tx *sql.Tx, inv *Invitation, userID, now string) error {
	if inv.ProjectID != "" {
		// Project-specific invite: ensure tenant membership (project-scoped if none exists yet) + project membership.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,invited_by,created_at,updated_at)
			VALUES(?,?,'read',1,'active',?,?,?)`, inv.TenantID, userID, inv.InvitedBy, now, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO project_memberships(tenant_id,project_id,user_id,role,invited_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(project_id,user_id) DO UPDATE SET role=excluded.role, updated_at=excluded.updated_at`,
			inv.TenantID, inv.ProjectID, userID, string(inv.Role), inv.InvitedBy, now, now); err != nil {
			return err
		}
	} else {
		// Tenant-wide invite.
		if _, err := tx.Exec(`INSERT INTO tenant_memberships(tenant_id,user_id,role,project_scoped,status,invited_by,created_at,updated_at)
			VALUES(?,?,?,0,'active',?,?,?)
			ON CONFLICT(tenant_id,user_id) DO UPDATE SET role=excluded.role, project_scoped=0, status='active', updated_at=excluded.updated_at`,
			inv.TenantID, userID, string(inv.Role), inv.InvitedBy, now, now); err != nil {
			return err
		}
	}
	_, err := tx.Exec("UPDATE invitations SET status='accepted', accepted_by=?, accepted_at=? WHERE id=?",
		userID, now, inv.ID)
	return err
}

func applyPendingEmailInvitesTx(tx *sql.Tx, email, userID, now string) (string, error) {
	rows, err := tx.Query(`SELECT id,tenant_id,project_id,email,role,invited_by,expires_at
		FROM invitations WHERE email=? AND status='pending' AND expires_at > ?`, email, now)
	if err != nil {
		return "", err
	}
	var list []Invitation
	for rows.Next() {
		var inv Invitation
		if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.ProjectID, &inv.Email, &inv.Role, &inv.InvitedBy, &inv.ExpiresAt); err != nil {
			rows.Close()
			return "", err
		}
		list = append(list, inv)
	}
	rows.Close()
	firstTenant := ""
	for i := range list {
		if firstTenant == "" {
			firstTenant = list[i].TenantID
		}
		if err := applyInvitationTx(tx, &list[i], userID, now); err != nil {
			return "", err
		}
	}
	return firstTenant, nil
}

func slugify(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	if len(s) < 3 {
		s = fmt.Sprintf("org-%s", uuid.NewString()[:6])
	}
	return s
}
