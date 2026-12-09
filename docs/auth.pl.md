# Autoryzacja, tryb multi-tenant, role, klucze API agentów i audyt

[English](auth.md) · Polski

Tenetmap obsługuje wiele trybów autoryzacji, opcjonalny tryb multi-tenant (osobna przestrzeń robocza dla każdej firmy), kontrolę dostępu opartą na rolach (`super_admin`, `admin`, `write`, `read`), klucze API dla agentów z samorejestracją, zapraszanie i blokowanie użytkowników oraz pełny dziennik audytu logowań i zdarzeń bezpieczeństwa.

Wszystkie dane autoryzacji są przechowywane w osobnej bazie SQLite (`auth.sqlite3` w katalogu `MAP_STATE_DIR`) i są automatycznie uwzględniane w `tenetmap-server backup`.

## Tryby autoryzacji (`TENETMAP_AUTH_MODE`)

Ustaw zmienną `TENETMAP_AUTH_MODE` na jeden tryb lub listę rozdzieloną przecinkami (np. `database,google,clerk,ldap`). Możesz też przekazać flagi `--auth-mode`, `--multitenant` oraz `--public-url` do `tenetmap-server`.

| Tryb | Opis |
| --- | --- |
| `none` (domyślny) | Lokalny tryb bez logowania. Zachowuje pełną zgodność wsteczną. |
| `database` | Użytkownicy w bazie `auth.sqlite3` (PBKDF2-HMAC-SHA256) z tokenami dostępowymi JWT w stylu OAuth2 (RS256 + JWKS lub HS256) oraz rotacją tokenów odświeżania z wykrywaniem ponownego użycia. |
| `google` | Logowanie Google OAuth2 / OIDC (Authorization Code + PKCE S256) z weryfikacją `id_token` przez Google JWKS. |
| `clerk` | Logowanie Clerk OIDC (Authorization Code + PKCE) oraz bezpośrednia weryfikacja JWT sesji Clerk przez JWKS (`POST /api/auth/clerk/exchange` lub `Authorization: Bearer <clerk-jwt>`). |
| `oidc` | Dowolny dostawca OpenID Connect z automatycznym odkrywaniem `.well-known/openid-configuration`. |
| `ldap` | LDAP v3 (`ldap://`, `ldaps://` lub `StartTLS`) z kontem serwisowym i wyszukiwaniem albo bezpośrednim bindem DN oraz mapowaniem grup LDAP na role. |

### Punkty końcowe OAuth2 / JWT

- `POST /oauth/token` — obsługuje `grant_type=password`, `grant_type=refresh_token` oraz `grant_type=client_credentials` (dla kluczy API agentów). Akceptuje `application/x-www-form-urlencoded` i `application/json`.
- `POST /oauth/revoke` — unieważnia token odświeżania / sesję (RFC 7009).
- `POST /oauth/introspect` — sprawdza aktywność tokenu JWT lub klucza API (RFC 7662).
- `GET /.well-known/jwks.json` — publiczny zestaw kluczy RSA JWKS (dla trybu RS256).
- `GET /.well-known/oauth-authorization-server` — metadane serwera OAuth2 (RFC 8414).

### Główne zmienne środowiskowe

```bash
# Podstawowe
TENETMAP_AUTH_MODE=database            # none | database | google | clerk | oidc | ldap (lista po przecinku)
TENETMAP_MULTITENANT=false             # true = osobne izolowane przestrzenie dla firm (tenanty)
TENETMAP_PUBLIC_URL=https://map.firma.pl
TENETMAP_ALLOWED_ORIGINS=https://map.firma.pl
TENETMAP_AUTH_ALLOW_REGISTER=false     # true = zezwól na rejestrację bez zaproszenia
TENETMAP_ACCESS_TTL=15m
TENETMAP_REFRESH_TTL=168h
TENETMAP_JWT_SECRET=                   # opcjonalny sekret HS256; puste = trwała para kluczy RS256

# Inicjalizacja pierwszego superadministratora (opcjonalnie; inaczej przy starcie uruchamia się kreator pierwszego uruchomienia)
TENETMAP_ADMIN_EMAIL=admin@firma.pl
TENETMAP_ADMIN_PASSWORD=zmien-mnie-teraz
TENETMAP_ADMIN_NAME="Super Admin"
TENETMAP_SETUP_TOKEN=                  # opcjonalny token wymagany w kreatorze pierwszego uruchomienia w przeglądarce
TENETMAP_SUPER_ADMIN_EMAILS=admin@firma.pl

# Google OAuth2 / OIDC
TENETMAP_GOOGLE_CLIENT_ID=...
TENETMAP_GOOGLE_CLIENT_SECRET=...
TENETMAP_GOOGLE_ALLOWED_DOMAINS=firma.pl

# Clerk
TENETMAP_CLERK_ISSUER=https://twoja-instancja.clerk.accounts.dev
TENETMAP_CLERK_CLIENT_ID=...
TENETMAP_CLERK_CLIENT_SECRET=...
TENETMAP_CLERK_PUBLISHABLE_KEY=pk_...

# LDAP v3
TENETMAP_LDAP_URL=ldaps://ldap.firma.pl:636
TENETMAP_LDAP_STARTTLS=false
TENETMAP_LDAP_BIND_DN=cn=readonly,dc=firma,dc=pl
TENETMAP_LDAP_BIND_PASSWORD=...
TENETMAP_LDAP_BASE_DN=ou=users,dc=firma,dc=pl
TENETMAP_LDAP_USER_FILTER=(&(objectClass=person)(|(uid=%s)(mail=%s)(sAMAccountName=%s)))
TENETMAP_LDAP_SUPER_ADMIN_GROUP=cn=tenetmap-superadmins,ou=groups,dc=firma,dc=pl
TENETMAP_LDAP_ADMIN_GROUP=cn=tenetmap-admins,ou=groups,dc=firma,dc=pl
TENETMAP_LDAP_WRITE_GROUP=cn=developers,ou=groups,dc=firma,dc=pl
TENETMAP_LDAP_DEFAULT_ROLE=read
```

## Tryb multi-tenant (`TENETMAP_MULTITENANT=true`)

W trybie multi-tenant każda firma ma własną izolowaną przestrzeń roboczą (**Tenant**):
- Projekty, użytkownicy, zaproszenia, klucze API agentów i logi audytu są izolowane w ramach tenanta.
- `super_admin` widzi i zarządza wszystkimi tenantami, może je tworzyć, zawieszać, przypisywać projekty oraz przełączać aktywną przestrzeń z menu użytkownika lub w widoku **Dostęp i audyt**.
- Opcjonalna domena e-mail tenanta pozwala automatycznie przypisywać użytkowników logujących się przez OAuth/Clerk/LDAP do przestrzeni ich firmy.

## Role (RBAC)

- **`super_admin`**: Globalny administrator wszystkich tenantów. Tworzy i zawiesza przestrzenie firm, zarządza wszystkimi użytkownikami i rolami (w tym `super_admin`), blokuje konta globalnie oraz ma dostęp do globalnego audytu.
- **`admin`**: Administrator konkretnego tenanta. Zaprasza użytkowników do przestrzeni lub wybranego projektu, nadaje role `admin`/`write`/`read`, blokuje i odblokowuje użytkowników w swoim tenancie, zarządza kluczami API agentów i tokenami rejestracji oraz przegląda audyt swojego tenanta.
- **`write`**: Odczyt i zapis w projektach tenanta (lub przypisanych projektach): zadania, szkice, System, wiki, pamięć i artefakty Atlas oraz własne klucze API agentów (do roli `write`).
- **`read`**: Tylko odczyt w projektach oraz narzędziach MCP tylko do odczytu. Każda operacja zapisu zwraca `403 Forbidden`.

## Klucze API i rejestracja agentów

Agenci łączą się z `/mcp`, `/api/hook/*`, `/api/connection` oraz `/oauth/token` (`grant_type=client_credentials`) za pomocą kluczy API (`tm_ak_...`):

1. **Bezpośrednie wydanie klucza**: Utwórz klucz w **Dostęp i audyt → Klucze API agentów** (lub `POST /api/auth/api-keys`) z rolą (`read`, `write`, `admin`), opcjonalnym zakresem projektu i datą wygaśnięcia. W bazie przechowywany jest wyłącznie skrót SHA-256.
2. **Samorejestracja agenta**: Administrator generuje token rejestracji (`tm_reg_...`) z automatycznym lub ręcznym zatwierdzaniem. Agent rejestruje się przez `POST /api/auth/agents/register` albo CLI:
   ```bash
   tenetmap register --project moj-projekt --server https://map.firma.pl --token tm_reg_... --yes
   ```
   Albo konfiguruje już wydany klucz API:
   ```bash
   tenetmap register --project moj-projekt --server https://map.firma.pl --api-key tm_ak_... --yes
   ```

## Zaproszenia, blokowanie i audyt

- **Zaproszenia**: Administrator może zaprosić użytkownika do całej przestrzeni lub do konkretnego projektu z wybraną rolą. Zaproszenie można podejrzeć, zaakceptować (rejestracja hasłem albo logowanie OAuth/Clerk) lub cofnąć.
- **Blokowanie**: Zablokowanie użytkownika natychmiast podbija `token_version` i unieważnia wszystkie aktywne tokeny odświeżania — aktywne JWT przestają działać od razu.
- **Audyt**: Każde logowanie (udane i nieudane), wylogowanie, odświeżenie tokenu, wykrycie ponownego użycia, logowanie OAuth/Clerk/LDAP, użycie/utworzenie/rotacja/unieważnienie klucza API, rejestracja agenta, zaproszenie, zmiana roli oraz zablokowanie/odblokowanie są zapisywane ze znacznikiem czasu, aktorem, dostawcą, statusem, powodem, adresem IP i User-Agent. Administrator może filtrować i eksportować dziennik do CSV lub JSON (`GET /api/auth/audit/export?format=csv`), a każdy użytkownik ma wgląd we własną historię logowań (`GET /api/auth/audit/me`).
