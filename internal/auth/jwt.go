package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Claims represents standard OAuth2/OIDC + Tenetmap JWT claims.
type Claims struct {
	Issuer       string   `json:"iss,omitempty"`
	Subject      string   `json:"sub,omitempty"`
	Audience     any      `json:"aud,omitempty"` // string or []string
	ExpiresAt    int64    `json:"exp,omitempty"`
	NotBefore    int64    `json:"nbf,omitempty"`
	IssuedAt     int64    `json:"iat,omitempty"`
	ID           string   `json:"jti,omitempty"`
	Email        string   `json:"email,omitempty"`
	Name         string   `json:"name,omitempty"`
	GlobalRole   string   `json:"global_role,omitempty"`
	TenantID     string   `json:"tid,omitempty"`
	TenantRole   string   `json:"role,omitempty"`
	ProjectScope string   `json:"project_scope,omitempty"`
	Provider     string   `json:"provider,omitempty"`
	SessionID    string   `json:"sid,omitempty"`
	TokenVersion int64    `json:"ver,omitempty"`
	TokenType    string   `json:"typ,omitempty"` // "access"
	IsAgent      bool     `json:"agent,omitempty"`
	APIKeyID     string   `json:"akid,omitempty"`
	Scopes       []string `json:"scp,omitempty"`
	Nonce        string   `json:"nonce,omitempty"`
	OrgID        string   `json:"org_id,omitempty"`   // Clerk org claim
	OrgRole      string   `json:"org_role,omitempty"` // Clerk org role claim
	OrgSlug      string   `json:"org_slug,omitempty"` // Clerk org slug claim
	AZP          string   `json:"azp,omitempty"`
	Picture      string   `json:"picture,omitempty"`
	EmailVerified bool    `json:"email_verified,omitempty"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ,omitempty"`
	Kid string `json:"kid,omitempty"`
}

// JWTManager signs and verifies Tenetmap JWTs (RS256 with persisted RSA keypair, or HS256 when secret is set).
type JWTManager struct {
	issuer     string
	hsSecret   []byte
	rsaPrivate *rsa.PrivateKey
	kid        string
}

// NewJWTManager initializes a JWT signer/verifier. If hsSecret is non-empty, HS256 is used;
// otherwise an RSA-2048 keypair is loaded from (or generated in) stateDir/auth_jwt.pem for RS256 + JWKS.
func NewJWTManager(stateDir, issuer, hsSecret string) (*JWTManager, error) {
	if hsSecret != "" {
		return &JWTManager{
			issuer:   issuer,
			hsSecret: []byte(hsSecret),
			kid:      "hs256-1",
		}, nil
	}
	keyPath := filepath.Join(stateDir, "auth_jwt.pem")
	priv, err := loadOrGenerateRSAKey(keyPath)
	if err != nil {
		return nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(pubDER)
	kid := base64.RawURLEncoding.EncodeToString(sum[:12])
	return &JWTManager{
		issuer:     issuer,
		rsaPrivate: priv,
		kid:        kid,
	}, nil
}

func loadOrGenerateRSAKey(path string) (*rsa.PrivateKey, error) {
	if data, err := os.ReadFile(path); err == nil {
		block, _ := pem.Decode(data)
		if block != nil {
			if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
				return k, nil
			}
			if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
				if rk, ok := k.(*rsa.PrivateKey); ok {
					return rk, nil
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pemBytes, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return priv, nil
}

// Sign issues a signed JWT string for claims.
func (m *JWTManager) Sign(claims Claims) (string, error) {
	if claims.Issuer == "" {
		claims.Issuer = m.issuer
	}
	alg := "RS256"
	if len(m.hsSecret) > 0 {
		alg = "HS256"
	}
	hdrBytes, err := json.Marshal(jwtHeader{Alg: alg, Typ: "JWT", Kid: m.kid})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	var sig []byte
	if alg == "HS256" {
		mac := hmac.New(sha256.New, m.hsSecret)
		mac.Write([]byte(signingInput))
		sig = mac.Sum(nil)
	} else {
		digest := sha256.Sum256([]byte(signingInput))
		sig, err = rsa.SignPKCS1v15(rand.Reader, m.rsaPrivate, crypto.SHA256, digest[:])
		if err != nil {
			return "", err
		}
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify validates a JWT issued by this JWTManager and returns its claims.
func (m *JWTManager) Verify(token string) (*Claims, error) {
	hdr, claims, signingInput, sig, err := parseJWTParts(token)
	if err != nil {
		return nil, err
	}
	if len(m.hsSecret) > 0 {
		if hdr.Alg != "HS256" {
			return nil, errors.New("unexpected JWT algorithm")
		}
		mac := hmac.New(sha256.New, m.hsSecret)
		mac.Write([]byte(signingInput))
		if !hmac.Equal(mac.Sum(nil), sig) {
			return nil, errors.New("invalid JWT signature")
		}
	} else {
		if hdr.Alg != "RS256" {
			return nil, errors.New("unexpected JWT algorithm")
		}
		digest := sha256.Sum256([]byte(signingInput))
		if err := rsa.VerifyPKCS1v15(&m.rsaPrivate.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
			return nil, errors.New("invalid JWT signature")
		}
	}
	now := time.Now().Unix()
	if claims.ExpiresAt > 0 && now > claims.ExpiresAt+30 {
		return nil, errors.New("token expired")
	}
	if claims.NotBefore > 0 && now+30 < claims.NotBefore {
		return nil, errors.New("token not valid yet")
	}
	if m.issuer != "" && claims.Issuer != m.issuer {
		return nil, errors.New("invalid token issuer")
	}
	return claims, nil
}

// JWKS returns the public JSON Web Key Set for RS256 mode (empty keys array for HS256).
func (m *JWTManager) JWKS() map[string]any {
	keys := []any{}
	if m.rsaPrivate != nil {
		pub := &m.rsaPrivate.PublicKey
		n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
		keys = append(keys, map[string]any{
			"kty": "RSA",
			"alg": "RS256",
			"use": "sig",
			"kid": m.kid,
			"n":   n,
			"e":   e,
		})
	}
	return map[string]any{"keys": keys}
}

func parseJWTParts(token string) (*jwtHeader, *Claims, string, []byte, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, nil, "", nil, errors.New("malformed JWT")
	}
	hdrRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, nil, "", nil, errors.New("malformed JWT header")
	}
	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, nil, "", nil, errors.New("malformed JWT payload")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, nil, "", nil, errors.New("malformed JWT signature")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil {
		return nil, nil, "", nil, errors.New("invalid JWT header JSON")
	}
	var claims Claims
	if err := json.Unmarshal(payloadRaw, &claims); err != nil {
		return nil, nil, "", nil, errors.New("invalid JWT claims JSON")
	}
	return &hdr, &claims, parts[0] + "." + parts[1], sig, nil
}

// --- Remote JWKS verification (for Google, Clerk, generic OIDC) ------------------------------------------------------

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksDoc struct {
	Keys []jwk `json:"keys"`
}

// JWKSCache fetches and caches remote JWKS endpoints (Google, Clerk, generic OIDC).
type JWKSCache struct {
	client *http.Client
	mu     sync.RWMutex
	cache  map[string]cachedJWKS
}

type cachedJWKS struct {
	keys      []jwk
	fetchedAt time.Time
}

// NewJWKSCache creates a JWKS cache using client (or a default 10s timeout client).
func NewJWKSCache(client *http.Client) *JWKSCache {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &JWKSCache{
		client: client,
		cache:  map[string]cachedJWKS{},
	}
}

func (c *JWKSCache) getKeys(ctx context.Context, jwksURL string, forceRefresh bool) ([]jwk, error) {
	if !forceRefresh {
		c.mu.RLock()
		entry, ok := c.cache[jwksURL]
		c.mu.RUnlock()
		if ok && time.Since(entry.fetchedAt) < 10*time.Minute {
			return entry.keys, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS endpoint %s returned %d", jwksURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var doc jwksDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.cache[jwksURL] = cachedJWKS{keys: doc.Keys, fetchedAt: time.Now()}
	c.mu.Unlock()
	return doc.Keys, nil
}

// VerifyRemoteJWT verifies a JWT against a remote JWKS URL, issuer, and optional audience.
func (c *JWKSCache) VerifyRemoteJWT(ctx context.Context, token, jwksURL, expectedIssuer, expectedAudience string) (*Claims, error) {
	hdr, claims, signingInput, sig, err := parseJWTParts(token)
	if err != nil {
		return nil, err
	}
	keys, err := c.getKeys(ctx, jwksURL, false)
	if err != nil {
		return nil, err
	}
	matched := findJWK(keys, hdr.Kid, hdr.Alg)
	if len(matched) == 0 {
		// Key rotation: refresh once and retry.
		keys, err = c.getKeys(ctx, jwksURL, true)
		if err != nil {
			return nil, err
		}
		matched = findJWK(keys, hdr.Kid, hdr.Alg)
	}
	if len(matched) == 0 {
		return nil, errors.New("no matching JWK found for token")
	}
	verified := false
	for _, k := range matched {
		if verifyWithJWK(k, hdr.Alg, signingInput, sig) == nil {
			verified = true
			break
		}
	}
	if !verified {
		return nil, errors.New("JWT signature verification failed")
	}
	now := time.Now().Unix()
	if claims.ExpiresAt > 0 && now > claims.ExpiresAt+60 {
		return nil, errors.New("external token expired")
	}
	if claims.NotBefore > 0 && now+60 < claims.NotBefore {
		return nil, errors.New("external token not yet valid")
	}
	if expectedIssuer != "" {
		gotIss := strings.TrimRight(claims.Issuer, "/")
		wantIss := strings.TrimRight(expectedIssuer, "/")
		if gotIss != wantIss {
			return nil, fmt.Errorf("unexpected issuer %q (expected %q)", claims.Issuer, expectedIssuer)
		}
	}
	if expectedAudience != "" && !matchesAudience(claims.Audience, expectedAudience) {
		return nil, errors.New("unexpected token audience")
	}
	return claims, nil
}

func matchesAudience(aud any, expected string) bool {
	switch v := aud.(type) {
	case string:
		return v == expected
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == expected {
				return true
			}
		}
	case []string:
		for _, s := range v {
			if s == expected {
				return true
			}
		}
	}
	return false
}

func findJWK(keys []jwk, kid, alg string) []jwk {
	var out []jwk
	for _, k := range keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		if alg != "" && k.Alg != "" && k.Alg != alg {
			continue
		}
		out = append(out, k)
	}
	return out
}

func verifyWithJWK(k jwk, alg, signingInput string, sig []byte) error {
	switch k.Kty {
	case "RSA":
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return err
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return err
		}
		pub := &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: int(new(big.Int).SetBytes(eBytes).Int64()),
		}
		h, cryptoHash, err := hashForAlg(alg)
		if err != nil {
			return err
		}
		h.Write([]byte(signingInput))
		return rsa.VerifyPKCS1v15(pub, cryptoHash, h.Sum(nil), sig)
	case "EC":
		xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return err
		}
		yBytes, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return err
		}
		var curve elliptic.Curve
		var keySize int
		switch k.Crv {
		case "P-256":
			curve, keySize = elliptic.P256(), 32
		case "P-384":
			curve, keySize = elliptic.P384(), 48
		case "P-521":
			curve, keySize = elliptic.P521(), 66
		default:
			return errors.New("unsupported EC curve")
		}
		if len(sig) != 2*keySize {
			return errors.New("invalid ECDSA signature length")
		}
		pub := &ecdsa.PublicKey{
			Curve: curve,
			X:     new(big.Int).SetBytes(xBytes),
			Y:     new(big.Int).SetBytes(yBytes),
		}
		h, _, err := hashForAlg(alg)
		if err != nil {
			return err
		}
		h.Write([]byte(signingInput))
		r := new(big.Int).SetBytes(sig[:keySize])
		s := new(big.Int).SetBytes(sig[keySize:])
		if !ecdsa.Verify(pub, h.Sum(nil), r, s) {
			return errors.New("ECDSA verification failed")
		}
		return nil
	case "OKP":
		if k.Crv != "Ed25519" {
			return errors.New("unsupported OKP curve")
		}
		xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(xBytes) != ed25519.PublicKeySize {
			return errors.New("invalid Ed25519 key")
		}
		if !ed25519.Verify(ed25519.PublicKey(xBytes), []byte(signingInput), sig) {
			return errors.New("Ed25519 verification failed")
		}
		return nil
	default:
		return errors.New("unsupported JWK key type")
	}
}

func hashForAlg(alg string) (hash.Hash, crypto.Hash, error) {
	switch alg {
	case "RS256", "ES256":
		return sha256.New(), crypto.SHA256, nil
	case "RS384", "ES384":
		return sha512.New384(), crypto.SHA384, nil
	case "RS512", "ES512":
		return sha512.New(), crypto.SHA512, nil
	default:
		return nil, 0, fmt.Errorf("unsupported JWT algorithm %q", alg)
	}
}
