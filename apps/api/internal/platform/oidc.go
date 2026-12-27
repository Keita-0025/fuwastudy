package platform

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultGoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	defaultJWKSCacheTTL  = 15 * time.Minute
	minJWKSCacheTTL      = 1 * time.Minute
	maxJWKSCacheTTL      = 1 * time.Hour
	minRefreshCooldown   = 30 * time.Second
	oidcClockSkew        = 60 * time.Second
)

type OIDCVerifier interface {
	Verify(ctx context.Context, rawToken string) error
}

type GoogleOIDCVerifier struct {
	expectedAudience       string
	expectedServiceAccount string
	jwksURL                string
	httpClient             *http.Client
	clock                  Clock

	mu            sync.RWMutex
	refreshMu     sync.Mutex
	keys          map[string]*rsa.PublicKey
	expiresAt     time.Time
	lastRefreshAt time.Time
	lastFailureAt time.Time
	lastFailure   error
	generation    uint64
}

func NewGoogleOIDCVerifier(audience, serviceAccount string, clock Clock) *GoogleOIDCVerifier {
	return NewGoogleOIDCVerifierWithOptions(audience, serviceAccount, DefaultGoogleJWKSURL, nil, clock)
}

func NewGoogleOIDCVerifierWithOptions(
	audience string,
	serviceAccount string,
	jwksURL string,
	httpClient *http.Client,
	clock Clock,
) *GoogleOIDCVerifier {
	if strings.TrimSpace(jwksURL) == "" {
		jwksURL = DefaultGoogleJWKSURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	if clock == nil {
		clock = RealClock{}
	}
	return &GoogleOIDCVerifier{
		expectedAudience:       strings.TrimSpace(audience),
		expectedServiceAccount: strings.ToLower(strings.TrimSpace(serviceAccount)),
		jwksURL:                strings.TrimSpace(jwksURL),
		httpClient:             httpClient,
		clock:                  clock,
		keys:                   make(map[string]*rsa.PublicKey),
	}
}

type oidcHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type oidcClaims struct {
	Iss           string          `json:"iss"`
	Aud           json.RawMessage `json:"aud"`
	Email         string          `json:"email"`
	EmailVerified bool            `json:"email_verified"`
	Exp           int64           `json:"exp"`
	Nbf           int64           `json:"nbf"`
	Iat           int64           `json:"iat"`
}

type jwksDocument struct {
	Keys []jwkEntry `json:"keys"`
}

type jwkEntry struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (v *GoogleOIDCVerifier) Verify(ctx context.Context, rawToken string) error {
	if v.expectedAudience == "" || v.expectedServiceAccount == "" {
		return errors.New("oidc verifier is not configured")
	}
	parts := strings.Split(strings.TrimSpace(rawToken), ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return errors.New("malformed jwt")
	}

	hdr, err := parseOIDCHeader(parts[0])
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("decode jwt signature: %w", err)
	}

	pubKey, err := v.getPublicKey(ctx, hdr.Kid)
	if err != nil {
		return err
	}

	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sig); err != nil {
		return errors.New("invalid jwt signature")
	}

	claims, err := parseOIDCClaims(parts[1])
	if err != nil {
		return err
	}
	return v.validateClaims(claims)
}

func parseOIDCHeader(encoded string) (oidcHeader, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return oidcHeader{}, fmt.Errorf("decode jwt header: %w", err)
	}
	var hdr oidcHeader
	if err := json.Unmarshal(raw, &hdr); err != nil {
		return oidcHeader{}, fmt.Errorf("unmarshal jwt header: %w", err)
	}
	if hdr.Alg != "RS256" {
		return oidcHeader{}, fmt.Errorf("unsupported jwt alg: %q", hdr.Alg)
	}
	if strings.TrimSpace(hdr.Kid) == "" {
		return oidcHeader{}, errors.New("missing jwt kid")
	}
	return hdr, nil
}

func parseOIDCClaims(encoded string) (oidcClaims, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return oidcClaims{}, fmt.Errorf("decode jwt claims: %w", err)
	}
	var claims oidcClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return oidcClaims{}, fmt.Errorf("unmarshal jwt claims: %w", err)
	}
	return claims, nil
}

func (v *GoogleOIDCVerifier) validateClaims(claims oidcClaims) error {
	if claims.Iss != "https://accounts.google.com" && claims.Iss != "accounts.google.com" {
		return errors.New("invalid jwt issuer")
	}
	if !audienceMatches(claims.Aud, v.expectedAudience) {
		return errors.New("invalid jwt audience")
	}
	if !claims.EmailVerified || strings.ToLower(strings.TrimSpace(claims.Email)) != v.expectedServiceAccount {
		return errors.New("invalid jwt service account")
	}
	if claims.Exp <= 0 {
		return errors.New("missing jwt exp")
	}
	now := v.clock.Now().UTC()
	if now.After(time.Unix(claims.Exp, 0).Add(oidcClockSkew)) {
		return errors.New("jwt expired")
	}
	if claims.Nbf != 0 && now.Add(oidcClockSkew).Before(time.Unix(claims.Nbf, 0)) {
		return errors.New("jwt not yet valid")
	}
	if claims.Iat != 0 && now.Add(oidcClockSkew).Before(time.Unix(claims.Iat, 0)) {
		return errors.New("jwt issued in the future")
	}
	return nil
}

func audienceMatches(raw json.RawMessage, expected string) bool {
	if len(raw) == 0 {
		return false
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return single == expected
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, aud := range list {
			if aud == expected {
				return true
			}
		}
	}
	return false
}

func (v *GoogleOIDCVerifier) getPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	now := v.clock.Now()
	v.mu.RLock()
	cacheValid := now.Before(v.expiresAt)
	if cacheValid {
		if k, ok := v.keys[kid]; ok {
			v.mu.RUnlock()
			return k, nil
		}
	}
	prevGen := v.generation
	recentlyRefreshed := cacheValid && !v.lastRefreshAt.IsZero() && now.Sub(v.lastRefreshAt) < minRefreshCooldown
	var recentFailure error
	if !v.lastFailureAt.IsZero() && now.Sub(v.lastFailureAt) < minRefreshCooldown {
		recentFailure = v.lastFailure
	}
	v.mu.RUnlock()

	if recentlyRefreshed {
		return nil, errors.New("unknown jwt kid")
	}
	if recentFailure != nil {
		return nil, recentFailure
	}

	if err := v.refreshKeys(ctx, prevGen); err != nil {
		return nil, err
	}

	v.mu.RLock()
	k, ok := v.keys[kid]
	v.mu.RUnlock()
	if !ok {
		return nil, errors.New("unknown jwt kid")
	}
	return k, nil
}

func (v *GoogleOIDCVerifier) refreshKeys(ctx context.Context, prevGen uint64) error {
	v.refreshMu.Lock()
	defer v.refreshMu.Unlock()

	now := v.clock.Now()
	v.mu.RLock()
	if v.generation != prevGen && now.Before(v.expiresAt) {
		v.mu.RUnlock()
		return nil
	}
	if now.Before(v.expiresAt) && !v.lastRefreshAt.IsZero() && now.Sub(v.lastRefreshAt) < minRefreshCooldown {
		v.mu.RUnlock()
		return nil
	}
	if !v.lastFailureAt.IsZero() && now.Sub(v.lastFailureAt) < minRefreshCooldown {
		err := v.lastFailure
		v.mu.RUnlock()
		return err
	}
	v.mu.RUnlock()

	parsed, ttl, err := v.fetchJWKS(ctx)
	if err != nil {
		if ctx.Err() == nil {
			failedAt := v.clock.Now()
			v.mu.Lock()
			v.lastFailureAt = failedAt
			v.lastFailure = err
			v.mu.Unlock()
		}
		return err
	}

	refreshedAt := v.clock.Now()
	v.mu.Lock()
	v.keys = parsed
	v.expiresAt = refreshedAt.Add(ttl)
	v.lastRefreshAt = refreshedAt
	v.lastFailureAt = time.Time{}
	v.lastFailure = nil
	v.generation++
	v.mu.Unlock()
	return nil
}

func (v *GoogleOIDCVerifier) fetchJWKS(ctx context.Context) (map[string]*rsa.PublicKey, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("create jwks request: %w", err)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch jwks: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("fetch jwks failed (%d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, 0, fmt.Errorf("read jwks body: %w", err)
	}
	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, 0, fmt.Errorf("parse jwks json: %w", err)
	}

	parsed := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, entry := range doc.Keys {
		pub, ok := parseRSAPublicKey(entry)
		if ok {
			parsed[entry.Kid] = pub
		}
	}
	if len(parsed) == 0 {
		return nil, 0, errors.New("jwks contained no usable RSA keys")
	}
	return parsed, parseCacheTTL(resp.Header.Get("Cache-Control")), nil
}

func parseRSAPublicKey(entry jwkEntry) (*rsa.PublicKey, bool) {
	if entry.Kty != "RSA" || strings.TrimSpace(entry.Kid) == "" {
		return nil, false
	}
	if entry.Use != "" && entry.Use != "sig" {
		return nil, false
	}
	if entry.Alg != "" && entry.Alg != "RS256" {
		return nil, false
	}
	nBytes, err := base64.RawURLEncoding.DecodeString(entry.N)
	if err != nil || len(nBytes) == 0 {
		return nil, false
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(entry.E)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, false
	}
	n := new(big.Int).SetBytes(nBytes)
	e := new(big.Int).SetBytes(eBytes)
	if !e.IsInt64() {
		return nil, false
	}
	exp := e.Int64()
	if exp < 3 || exp%2 == 0 || exp > math.MaxInt32 || n.BitLen() < 2048 {
		return nil, false
	}
	return &rsa.PublicKey{N: n, E: int(exp)}, true
}

func parseCacheTTL(cacheControl string) time.Duration {
	for _, part := range strings.Split(cacheControl, ",") {
		kv := strings.TrimSpace(strings.ToLower(part))
		if strings.HasPrefix(kv, "max-age=") {
			sec, err := strconv.Atoi(strings.TrimPrefix(kv, "max-age="))
			if err == nil && sec > 0 {
				d := time.Duration(sec) * time.Second
				if d < minJWKSCacheTTL {
					return minJWKSCacheTTL
				}
				if d > maxJWKSCacheTTL {
					return maxJWKSCacheTTL
				}
				return d
			}
		}
	}
	return defaultJWKSCacheTTL
}
