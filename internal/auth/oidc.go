// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	defaultKeyTTL     = time.Hour
	defaultMinRefresh = 30 * time.Second
	defaultSkew       = time.Minute
	maxDocBytes       = 1 << 20
)

// Claim is a required claim: the token claim Name must contain Value.
type Claim struct {
	Name  string
	Value string
}

// ParseClaim parses a "name=value" required claim.
func ParseClaim(s string) (Claim, error) {
	name, value, ok := strings.Cut(s, "=")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	if !ok || name == "" || value == "" {
		return Claim{}, fmt.Errorf("invalid required claim %q: use name=value", s)
	}
	return Claim{Name: name, Value: value}, nil
}

// OIDCOptions configure an OIDC bearer-token authenticator.
type OIDCOptions struct {
	// Issuer is the pinned issuer URL; the token iss claim must equal it exactly.
	Issuer string
	// Audiences lists accepted aud values; a token needs to match any one of them.
	Audiences []string
	// RequiredClaims must all be present with the given value.
	RequiredClaims []Claim
	// TokenHeader optionally names a header that carries a raw JWT (for example one injected by
	// a platform authentication layer) in addition to Authorization: Bearer.
	TokenHeader string
	// AllowInsecureLoopback permits an http issuer on a loopback address; intended for tests.
	AllowInsecureLoopback bool
	// HTTPClient fetches discovery and signing keys. Defaults to a client with a 10s timeout.
	HTTPClient *http.Client
	// KeyTTL is how long fetched keys are trusted. Defaults to one hour.
	KeyTTL time.Duration
	// MinRefresh bounds how often keys are fetched again after an unknown key ID. Defaults to 30s.
	MinRefresh time.Duration
	// ClockSkew is the leeway for exp and nbf. Defaults to one minute.
	ClockSkew time.Duration
}

// OIDC validates RS256/ES256 JWTs from a single OIDC issuer.
type OIDC struct {
	opts   OIDCOptions
	parser *jwt.Parser

	mu        sync.Mutex
	keys      map[string]crypto.PublicKey
	jwksURI   string
	fetched   time.Time
	attempted time.Time
	lastErr   error
}

// NewOIDC validates the options and returns an authenticator. It does no network I/O; keys are
// fetched on first use.
func NewOIDC(o OIDCOptions) (*OIDC, error) {
	if o.Issuer == "" {
		return nil, errors.New("an OIDC issuer is required")
	}
	if len(o.Audiences) == 0 {
		return nil, errors.New("at least one OIDC audience is required")
	}
	if err := checkURL(o.Issuer, o.AllowInsecureLoopback); err != nil {
		return nil, fmt.Errorf("invalid OIDC issuer: %w", err)
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	if o.KeyTTL <= 0 {
		o.KeyTTL = defaultKeyTTL
	}
	if o.MinRefresh <= 0 {
		o.MinRefresh = defaultMinRefresh
	}
	if o.ClockSkew <= 0 {
		o.ClockSkew = defaultSkew
	}
	return &OIDC{
		opts: o,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256", "ES256"}),
			jwt.WithIssuer(o.Issuer),
			jwt.WithLeeway(o.ClockSkew),
			jwt.WithExpirationRequired(),
		),
	}, nil
}

// checkURL requires an absolute https URL; plain http is accepted only for loopback when allowed.
func checkURL(raw string, allowLoopback bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%q is not an absolute URL", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if allowLoopback && isLoopbackHost(u.Hostname()) {
			return nil
		}
	}
	return fmt.Errorf("%q must use https", raw)
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Authenticate implements Authenticator.
func (o *OIDC) Authenticate(r *http.Request) (Principal, error) {
	raw := o.extract(r)
	if raw == "" {
		return Principal{}, ErrUnauthenticated
	}
	claims := jwt.MapClaims{}
	_, err := o.parser.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return o.keyFor(r.Context(), kid)
	})
	if err != nil {
		return Principal{}, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	if !o.audienceOK(claims) {
		return Principal{}, fmt.Errorf("%w: audience not accepted", ErrUnauthenticated)
	}
	for _, c := range o.opts.RequiredClaims {
		if !claimHas(claims[c.Name], c.Value) {
			return Principal{}, fmt.Errorf("%w: missing required claim %q", ErrForbidden, c.Name)
		}
	}
	return Principal{Key: principalKey(claims, raw)}, nil
}

func (o *OIDC) extract(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && t != "" {
		return strings.TrimSpace(t)
	}
	if o.opts.TokenHeader != "" {
		return strings.TrimSpace(r.Header.Get(o.opts.TokenHeader))
	}
	return ""
}

func (o *OIDC) audienceOK(claims jwt.MapClaims) bool {
	aud, err := claims.GetAudience()
	if err != nil {
		return false
	}
	for _, got := range aud {
		if slices.Contains(o.opts.Audiences, got) {
			return true
		}
	}
	return false
}

// principalKey identifies the caller without exposing the token.
func principalKey(claims jwt.MapClaims, raw string) string {
	for _, k := range []string{"oid", "sub"} {
		if v, ok := claims[k].(string); ok && v != "" {
			return k + ":" + v
		}
	}
	sum := sha256.Sum256([]byte(raw))
	return "tok:" + hex.EncodeToString(sum[:8])
}

// claimHas reports whether a claim value equals want, contains it as an array element, or
// contains it as a space-separated word (for example the scp claim).
func claimHas(v any, want string) bool {
	switch t := v.(type) {
	case string:
		return slices.Contains(strings.Fields(t), want)
	case []any:
		return slices.Contains(t, any(want))
	case bool:
		return fmt.Sprint(t) == want
	}
	return false
}

func (o *OIDC) keyFor(ctx context.Context, kid string) (crypto.PublicKey, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	fresh := o.keys != nil && now.Sub(o.fetched) < o.opts.KeyTTL
	if fresh {
		if k, ok := o.keys[kid]; ok {
			return k, nil
		}
	}
	// Refetch on expiry or an unknown key ID, but not more often than MinRefresh.
	if !o.attempted.IsZero() && now.Sub(o.attempted) < o.opts.MinRefresh {
		if o.lastErr != nil {
			return nil, o.lastErr
		}
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	o.attempted = now
	keys, err := o.fetchKeys(ctx)
	if err != nil {
		o.lastErr = err
		return nil, err
	}
	o.lastErr = nil
	o.keys, o.fetched = keys, now
	k, ok := keys[kid]
	if !ok {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	return k, nil
}

func (o *OIDC) fetchKeys(ctx context.Context) (map[string]crypto.PublicKey, error) {
	if o.jwksURI == "" {
		var doc struct {
			Issuer  string `json:"issuer"`
			JWKSURI string `json:"jwks_uri"`
		}
		disc := strings.TrimSuffix(o.opts.Issuer, "/") + "/.well-known/openid-configuration"
		if err := o.getJSON(ctx, disc, &doc); err != nil {
			return nil, fmt.Errorf("fetch OIDC discovery document: %w", err)
		}
		if doc.Issuer != o.opts.Issuer {
			return nil, fmt.Errorf("discovery document issuer %q does not match the configured issuer", doc.Issuer)
		}
		if err := checkURL(doc.JWKSURI, o.opts.AllowInsecureLoopback); err != nil {
			return nil, fmt.Errorf("invalid jwks_uri: %w", err)
		}
		o.jwksURI = doc.JWKSURI
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := o.getJSON(ctx, o.jwksURI, &set); err != nil {
		return nil, fmt.Errorf("fetch signing keys: %w", err)
	}
	keys := map[string]crypto.PublicKey{}
	for _, k := range set.Keys {
		if pub, ok := k.publicKey(); ok {
			keys[k.Kid] = pub
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("the issuer published no usable signing keys")
	}
	return keys, nil
}

func (o *OIDC) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := o.opts.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxDocBytes)).Decode(v)
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Crv string `json:"crv"`
	N   string `json:"n"`
	E   string `json:"e"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (k jwk) publicKey() (crypto.PublicKey, bool) {
	if k.Use != "" && k.Use != "sig" {
		return nil, false
	}
	switch k.Kty {
	case "RSA":
		if k.Alg != "" && k.Alg != "RS256" {
			return nil, false
		}
		n, e := b64Int(k.N), b64Int(k.E)
		if n == nil || e == nil || !e.IsInt64() || e.Int64() <= 0 || e.Int64() > 1<<31-1 {
			return nil, false
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, true
	case "EC":
		if k.Crv != "P-256" || (k.Alg != "" && k.Alg != "ES256") {
			return nil, false
		}
		x, y := b64Bytes(k.X), b64Bytes(k.Y)
		if len(x) == 0 || len(y) == 0 || len(x) > 32 || len(y) > 32 {
			return nil, false
		}
		point := make([]byte, 65)
		point[0] = 4
		copy(point[33-len(x):33], x)
		copy(point[65-len(y):], y)
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
		if err != nil {
			return nil, false
		}
		return pub, true
	}
	return nil, false
}

func b64Bytes(s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil
	}
	return b
}

func b64Int(s string) *big.Int {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil || len(b) == 0 {
		return nil
	}
	return new(big.Int).SetBytes(b)
}
