package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// OAuthIdentity is the verified identity returned by Google, Clerk, or generic OIDC.
type OAuthIdentity struct {
	Provider      string
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	OrgID         string
	OrgSlug       string
	OrgRole       string
}

type oidcManager struct {
	client *http.Client
	jwks   *JWKSCache
	mu     sync.RWMutex
	disc   map[string]oidcDiscovery
}

func newOIDCManager(client *http.Client) *oidcManager {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &oidcManager{
		client: client,
		jwks:   NewJWKSCache(client),
		disc:   map[string]oidcDiscovery{},
	}
}

func (o *oidcManager) resolveEndpoints(ctx context.Context, cfg OAuthProviderConfig) (OAuthProviderConfig, error) {
	resolved := cfg
	if resolved.AuthURL != "" && resolved.TokenURL != "" && resolved.JWKSURL != "" {
		return resolved, nil
	}
	if resolved.Issuer == "" {
		return resolved, fmt.Errorf("provider %s has no issuer or endpoints configured", cfg.Name)
	}
	o.mu.RLock()
	d, ok := o.disc[resolved.Issuer]
	o.mu.RUnlock()
	if !ok {
		discURL := strings.TrimRight(resolved.Issuer, "/") + "/.well-known/openid-configuration"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, discURL, nil)
		if err != nil {
			return resolved, err
		}
		resp, err := o.client.Do(req)
		if err != nil {
			return resolved, fmt.Errorf("OIDC discovery for %s failed: %w", cfg.Name, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return resolved, fmt.Errorf("OIDC discovery for %s returned %d", cfg.Name, resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return resolved, err
		}
		if err := json.Unmarshal(body, &d); err != nil {
			return resolved, err
		}
		o.mu.Lock()
		o.disc[resolved.Issuer] = d
		o.mu.Unlock()
	}
	if resolved.AuthURL == "" {
		resolved.AuthURL = d.AuthorizationEndpoint
	}
	if resolved.TokenURL == "" {
		resolved.TokenURL = d.TokenEndpoint
	}
	if resolved.UserInfoURL == "" {
		resolved.UserInfoURL = d.UserInfoEndpoint
	}
	if resolved.JWKSURL == "" {
		resolved.JWKSURL = d.JWKSURI
	}
	return resolved, nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (o *oidcManager) buildAuthURL(ctx context.Context, cfg OAuthProviderConfig, state, nonce, codeVerifier string) (string, error) {
	resolved, err := o.resolveEndpoints(ctx, cfg)
	if err != nil {
		return "", err
	}
	if resolved.AuthURL == "" || resolved.ClientID == "" {
		return "", fmt.Errorf("OAuth provider %s is missing authorization endpoint or client_id", cfg.Name)
	}
	u, err := url.Parse(resolved.AuthURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", resolved.ClientID)
	q.Set("redirect_uri", resolved.RedirectURL)
	scopes := resolved.Scopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "email", "profile"}
	}
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", pkceChallenge(codeVerifier))
	q.Set("code_challenge_method", "S256")
	if cfg.Name == "google" {
		q.Set("prompt", "select_account")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type oauthTokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

func (o *oidcManager) exchangeCode(ctx context.Context, cfg OAuthProviderConfig, code, codeVerifier, expectedNonce string) (*OAuthIdentity, error) {
	resolved, err := o.resolveEndpoints(ctx, cfg)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", resolved.RedirectURL)
	form.Set("client_id", resolved.ClientID)
	if resolved.ClientSecret != "" {
		form.Set("client_secret", resolved.ClientSecret)
	}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resolved.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var tok oauthTokenResponse
	if err := json.Unmarshal(rawBody, &tok); err != nil {
		return nil, fmt.Errorf("invalid token response: %w", err)
	}
	if resp.StatusCode >= 400 || tok.Error != "" {
		msg := tok.ErrorDesc
		if msg == "" {
			msg = tok.Error
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("OAuth token error: %s", msg)
	}

	ident := &OAuthIdentity{Provider: cfg.Name}
	if tok.IDToken != "" && resolved.JWKSURL != "" {
		claims, err := o.jwks.VerifyRemoteJWT(ctx, tok.IDToken, resolved.JWKSURL, resolved.Issuer, resolved.ClientID)
		if err != nil {
			return nil, fmt.Errorf("ID token verification failed: %w", err)
		}
		if expectedNonce != "" && claims.Nonce != "" && claims.Nonce != expectedNonce {
			return nil, errors.New("OIDC nonce mismatch")
		}
		ident.Subject = claims.Subject
		ident.Email = strings.ToLower(strings.TrimSpace(claims.Email))
		ident.EmailVerified = claims.EmailVerified
		ident.Name = strings.TrimSpace(claims.Name)
		ident.OrgID = claims.OrgID
		ident.OrgSlug = claims.OrgSlug
		ident.OrgRole = claims.OrgRole
	}

	// Fetch UserInfo if email or name is missing and UserInfo endpoint is available.
	if (ident.Email == "" || ident.Name == "" || ident.Subject == "") && tok.AccessToken != "" && resolved.UserInfoURL != "" {
		ui, err := o.fetchUserInfo(ctx, resolved.UserInfoURL, tok.AccessToken)
		if err == nil {
			if ident.Subject == "" {
				ident.Subject = ui.Subject
			}
			if ident.Email == "" {
				ident.Email = strings.ToLower(strings.TrimSpace(ui.Email))
			}
			if !ident.EmailVerified {
				ident.EmailVerified = ui.EmailVerified
			}
			if ident.Name == "" {
				ident.Name = strings.TrimSpace(ui.Name)
			}
		} else if ident.Subject == "" {
			return nil, err
		}
	}

	if ident.Email == "" {
		return nil, errors.New("OAuth provider did not return an email address")
	}
	if ident.Name == "" {
		ident.Name = strings.Split(ident.Email, "@")[0]
	}
	if err := checkAllowedDomain(ident.Email, cfg.AllowedDomains); err != nil {
		return nil, err
	}
	return ident, nil
}

type userInfoDoc struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
}

func (o *oidcManager) fetchUserInfo(ctx context.Context, endpoint, accessToken string) (*userInfoDoc, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo endpoint returned %d", resp.StatusCode)
	}
	var doc userInfoDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, err
	}
	if doc.Name == "" && (doc.GivenName != "" || doc.FamilyName != "") {
		doc.Name = strings.TrimSpace(doc.GivenName + " " + doc.FamilyName)
	}
	return &doc, nil
}

// verifyClerkJWT verifies a Clerk session JWT directly against Clerk's JWKS endpoint.
func (o *oidcManager) verifyClerkJWT(ctx context.Context, cfg OAuthProviderConfig, token string) (*OAuthIdentity, error) {
	jwksURL := cfg.JWKSURL
	if jwksURL == "" && cfg.Issuer != "" {
		jwksURL = strings.TrimRight(cfg.Issuer, "/") + "/.well-known/jwks.json"
	}
	if jwksURL == "" {
		return nil, errors.New("Clerk JWKS URL is not configured")
	}
	// Clerk session tokens often omit aud (using azp instead), so audience check is optional.
	claims, err := o.jwks.VerifyRemoteJWT(ctx, token, jwksURL, cfg.Issuer, "")
	if err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" && claims.Subject != "" {
		email = claims.Subject + "@clerk.local"
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if err := checkAllowedDomain(email, cfg.AllowedDomains); err != nil {
		return nil, err
	}
	return &OAuthIdentity{
		Provider:      "clerk",
		Subject:       claims.Subject,
		Email:         email,
		EmailVerified: true,
		Name:          name,
		OrgID:         claims.OrgID,
		OrgSlug:       claims.OrgSlug,
		OrgRole:       claims.OrgRole,
	}, nil
}

func checkAllowedDomain(email string, allowed []string) error {
	if len(allowed) == 0 {
		return nil
	}
	_, domain, ok := strings.Cut(strings.ToLower(email), "@")
	if !ok {
		return errors.New("invalid email address")
	}
	for _, a := range allowed {
		if domain == strings.ToLower(strings.TrimSpace(a)) {
			return nil
		}
	}
	return fmt.Errorf("email domain %q is not allowed", domain)
}
