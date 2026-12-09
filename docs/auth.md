# Authentication, Multi-Tenancy, RBAC, Agent API Keys and Audit Log

English · [Polski](auth.pl.md)

Tenetmap supports pluggable authentication modes, optional company-level multi-tenancy, role-based access control (`super_admin`, `admin`, `write`, `read`), scoped Agent API keys with self-registration, user invitations and blocking, and a complete login/security audit log.

All authentication state lives in a dedicated SQLite database (`auth.sqlite3` inside `MAP_STATE_DIR`) and is automatically included in `tenetmap-server backup`.

## Authentication Modes (`TENETMAP_AUTH_MODE`)

Set `TENETMAP_AUTH_MODE` to a single mode or a comma-separated list of modes (e.g. `database,google,clerk,ldap`). You can also pass `--auth-mode`, `--multitenant`, and `--public-url` to `tenetmap-server`.

| Mode | Description |
| --- | --- |
| `none` (default) | Local single-user mode without sign-in. Keeps full backward compatibility with local setups. |
| `database` | Local users in `auth.sqlite3` (PBKDF2-HMAC-SHA256) with OAuth2-style JWT access tokens (RS256 + JWKS or HS256) and rotating refresh tokens with reuse detection. |
| `google` | Google OAuth2 / OIDC Authorization Code + PKCE (S256) with ID token verification via Google JWKS. |
| `clerk` | Clerk OIDC Authorization Code + PKCE flow and direct Clerk session JWT verification via Clerk JWKS (`POST /api/auth/clerk/exchange` or `Authorization: Bearer <clerk-jwt>`). |
| `oidc` | Generic OpenID Connect provider via `.well-known/openid-configuration`. |
| `ldap` | LDAP v3 (`ldap://`, `ldaps://`, or `StartTLS`) with service-account search or direct DN bind and LDAP group-to-role mapping. |

### Database & OAuth2 / JWT Endpoints

- `POST /oauth/token` — supports `grant_type=password`, `grant_type=refresh_token`, and `grant_type=client_credentials` (for Agent API keys). Accepts `application/x-www-form-urlencoded` or `application/json`.
- `POST /oauth/revoke` — revokes a refresh token / session (RFC 7009).
- `POST /oauth/introspect` — checks whether a JWT or API key is active (RFC 7662).
- `GET /.well-known/jwks.json` — public RSA JSON Web Key Set (when RS256 is active).
- `GET /.well-known/oauth-authorization-server` — OAuth2 server metadata (RFC 8414).

### Key Environment Variables

```bash
# Core
TENETMAP_AUTH_MODE=database            # none | database | google | clerk | oidc | ldap (comma-separated)
TENETMAP_MULTITENANT=false             # true = isolated company workspaces (tenants)
TENETMAP_PUBLIC_URL=https://map.acme.com
TENETMAP_ALLOWED_ORIGINS=https://map.acme.com
TENETMAP_AUTH_ALLOW_REGISTER=false     # true = allow self-registration without an invite
TENETMAP_ACCESS_TTL=15m
TENETMAP_REFRESH_TTL=168h
TENETMAP_JWT_SECRET=                   # optional HS256 secret; empty = auto-persisted RS256 keypair

# Initial super admin bootstrap (optional; otherwise the first-run setup wizard opens in the browser)
TENETMAP_ADMIN_EMAIL=admin@acme.com
TENETMAP_ADMIN_PASSWORD=change-me-now
TENETMAP_ADMIN_NAME="Super Admin"
TENETMAP_SETUP_TOKEN=                  # optional one-time token required by the browser first-run setup wizard
TENETMAP_SUPER_ADMIN_EMAILS=admin@acme.com

# Google OAuth2 / OIDC
TENETMAP_GOOGLE_CLIENT_ID=...
TENETMAP_GOOGLE_CLIENT_SECRET=...
TENETMAP_GOOGLE_ALLOWED_DOMAINS=acme.com

# Clerk
TENETMAP_CLERK_ISSUER=https://your-instance.clerk.accounts.dev
TENETMAP_CLERK_CLIENT_ID=...
TENETMAP_CLERK_CLIENT_SECRET=...
TENETMAP_CLERK_PUBLISHABLE_KEY=pk_...

# LDAP v3
TENETMAP_LDAP_URL=ldaps://ldap.acme.com:636
TENETMAP_LDAP_STARTTLS=false
TENETMAP_LDAP_BIND_DN=cn=readonly,dc=acme,dc=com
TENETMAP_LDAP_BIND_PASSWORD=...
TENETMAP_LDAP_BASE_DN=ou=users,dc=acme,dc=com
TENETMAP_LDAP_USER_FILTER=(&(objectClass=person)(|(uid=%s)(mail=%s)(sAMAccountName=%s)))
TENETMAP_LDAP_SUPER_ADMIN_GROUP=cn=tenetmap-superadmins,ou=groups,dc=acme,dc=com
TENETMAP_LDAP_ADMIN_GROUP=cn=tenetmap-admins,ou=groups,dc=acme,dc=com
TENETMAP_LDAP_WRITE_GROUP=cn=developers,ou=groups,dc=acme,dc=com
TENETMAP_LDAP_DEFAULT_ROLE=read
```

## Multi-Tenancy (`TENETMAP_MULTITENANT=true`)

When multi-tenancy is enabled, each company has its own isolated workspace (**Tenant**):
- Projects, users, invitations, Agent API keys, and audit logs are scoped to their tenant.
- `super_admin` users manage all tenants, create or suspend company workspaces, assign projects to workspaces, and switch between workspaces in the user menu or **Access & audit**.
- Optional company email domains allow OAuth/Clerk/LDAP users with matching email domains to join their company workspace automatically.

## Roles (RBAC)

- **`super_admin`**: Global administrator across all workspaces (tenants). Creates/suspends tenants, assigns roles including `super_admin`, blocks users globally, and inspects global audit logs.
- **`admin`**: Administrator of a single workspace (tenant). Invites users to the workspace or specific projects, assigns `admin`/`write`/`read` roles, blocks/unblocks users in the workspace, manages Agent API keys and registration tokens, and views workspace audit logs.
- **`write`**: Read and write access to projects in the workspace (or assigned projects): tasks, drafts, System edits, wiki, Atlas memory/artifacts, and personal Agent API keys (up to `write` role).
- **`read`**: Read-only access to projects and MCP read tools. All write requests receive `403 Forbidden`.

## Agent API Keys & Self-Registration

Agents connect to `/mcp`, `/api/hook/*`, `/api/connection`, and `/oauth/token` (`grant_type=client_credentials`) using scoped API keys (`tm_ak_...`):

1. **Direct issuance**: Create a key in **Access & audit → Agent API keys** (or `POST /api/auth/api-keys`) with a role (`read`, `write`, or `admin`), optional project scope, and optional expiration. Only the SHA-256 hash is stored.
2. **Self-registration**: An administrator creates a short-lived registration token (`tm_reg_...`) with `auto_approve` or manual approval. The agent registers via `POST /api/auth/agents/register` or the CLI:
   ```bash
   tenetmap register --project my-project --server https://map.acme.com --token tm_reg_... --yes
   ```
   Or configure a pre-issued API key:
   ```bash
   tenetmap register --project my-project --server https://map.acme.com --api-key tm_ak_... --yes
   ```

## Invitations, Blocking and Audit Log

- **Invitations**: Administrators invite users to an entire workspace or a specific project with a chosen role. Pending invitations can be previewed, accepted (via password registration or OAuth/Clerk sign-in), or revoked.
- **Blocking**: Blocking a user immediately increments their `token_version` and revokes all active refresh tokens, cutting off existing JWTs immediately.
- **Audit log**: Every login attempt (success and failure), logout, token refresh/reuse detection, OAuth/Clerk/LDAP login, API key creation/use/rotation/revocation, agent registration, invitation, role change, and user block/unblock is recorded with timestamp, actor, provider, status, reason, IP address, and user-agent. Administrators can filter and export the log as CSV or JSON (`GET /api/auth/audit/export?format=csv`), and every user can inspect their own sign-in history (`GET /api/auth/audit/me`).
