// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// fakeIssuer serves a discovery document and a mutable key set.
type fakeIssuer struct {
	srv  *httptest.Server
	mu   sync.Mutex
	keys []map[string]any
	hits int
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	f := &fakeIssuer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": f.srv.URL, "jwks_uri": f.srv.URL + "/keys"})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hits++
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": f.keys})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIssuer) addRSA(kid string, k *rsa.PublicKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, map[string]any{
		"kty": "RSA", "kid": kid, "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
	})
}

func (f *fakeIssuer) addEC(kid string, k *ecdsa.PublicKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, err := k.Bytes()
	if err != nil {
		panic(err)
	}
	f.keys = append(f.keys, map[string]any{
		"kty": "EC", "kid": kid, "crv": "P-256",
		"x": base64.RawURLEncoding.EncodeToString(raw[1:33]),
		"y": base64.RawURLEncoding.EncodeToString(raw[33:65]),
	})
}

func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func request(token string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func TestOIDCAuthenticate(t *testing.T) {
	iss := newFakeIssuer(t)
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	iss.addRSA("rsa1", &rsaKey.PublicKey)
	iss.addEC("ec1", &ecKey.PublicKey)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	v, err := NewOIDC(OIDCOptions{
		Issuer:                iss.srv.URL,
		Audiences:             []string{"api://app", "client-guid"},
		RequiredClaims:        []Claim{{Name: "roles", Value: "Mcp.Invoke"}},
		AllowInsecureLoopback: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	base := func(over jwt.MapClaims) jwt.MapClaims {
		c := jwt.MapClaims{
			"iss": iss.srv.URL, "aud": "api://app", "sub": "agent", "roles": []string{"Mcp.Invoke"},
			"exp": time.Now().Add(time.Hour).Unix(),
		}
		for k, val := range over {
			if val == nil {
				delete(c, k)
				continue
			}
			c[k] = val
		}
		return c
	}
	hmac := sign(t, jwt.SigningMethodHS256, []byte("0123456789abcdef0123456789abcdef"), "rsa1", base(nil))
	none := sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, "rsa1", base(nil))

	tests := []struct {
		name  string
		token string
		want  error
	}{
		{"valid RS256 with URI audience", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(nil)), nil},
		{"valid ES256 with GUID audience", sign(t, jwt.SigningMethodES256, ecKey, "ec1", base(jwt.MapClaims{"aud": "client-guid"})), nil},
		{"space separated claim", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"roles": "a Mcp.Invoke"})), nil},
		{"no token", "", ErrUnauthenticated},
		{"expired", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"exp": time.Now().Add(-time.Hour).Unix()})), ErrUnauthenticated},
		{"wrong audience", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"aud": "other"})), ErrUnauthenticated},
		{"wrong issuer", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"iss": "https://evil.example"})), ErrUnauthenticated},
		{"forged signature", sign(t, jwt.SigningMethodRS256, otherKey, "rsa1", base(nil)), ErrUnauthenticated},
		{"HS256 rejected", hmac, ErrUnauthenticated},
		{"alg none rejected", none, ErrUnauthenticated},
		{"missing required claim", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"roles": nil})), ErrForbidden},
		{"wrong claim value", sign(t, jwt.SigningMethodRS256, rsaKey, "rsa1", base(jwt.MapClaims{"roles": []string{"Reader"}})), ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := v.Authenticate(request(tt.token))
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("Authenticate() error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && (p.Key == "" || p.Key == tt.token) {
				t.Errorf("principal key %q must be set and never the raw token", p.Key)
			}
		})
	}
}

func TestOIDCUnknownKeyRefreshes(t *testing.T) {
	iss := newFakeIssuer(t)
	first, _ := rsa.GenerateKey(rand.Reader, 2048)
	second, _ := rsa.GenerateKey(rand.Reader, 2048)
	iss.addRSA("k1", &first.PublicKey)
	v, err := NewOIDC(OIDCOptions{
		Issuer: iss.srv.URL, Audiences: []string{"a"}, AllowInsecureLoopback: true, MinRefresh: time.Nanosecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{"iss": iss.srv.URL, "aud": "a", "exp": time.Now().Add(time.Hour).Unix()}
	if _, err := v.Authenticate(request(sign(t, jwt.SigningMethodRS256, first, "k1", claims))); err != nil {
		t.Fatalf("first key: %v", err)
	}
	// The issuer rotates: a token signed with a new key ID forces one refresh.
	iss.addRSA("k2", &second.PublicKey)
	time.Sleep(time.Millisecond)
	if _, err := v.Authenticate(request(sign(t, jwt.SigningMethodRS256, second, "k2", claims))); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	if iss.hits != 2 {
		t.Errorf("key fetches = %d, want 2", iss.hits)
	}
}

func TestOIDCTokenHeaderAndTransport(t *testing.T) {
	iss := newFakeIssuer(t)
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	iss.addRSA("k", &k.PublicKey)
	tok := sign(t, jwt.SigningMethodRS256, k, "k", jwt.MapClaims{"iss": iss.srv.URL, "aud": "a", "exp": time.Now().Add(time.Hour).Unix()})

	v, err := NewOIDC(OIDCOptions{Issuer: iss.srv.URL, Audiences: []string{"a"}, AllowInsecureLoopback: true, TokenHeader: "X-Token"})
	if err != nil {
		t.Fatal(err)
	}
	r := request("")
	r.Header.Set("X-Token", tok)
	if _, err := v.Authenticate(r); err != nil {
		t.Errorf("token from header: %v", err)
	}
	r = request("")
	r.Header.Set("X-Token", "garbage")
	if _, err := v.Authenticate(r); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("garbage header error = %v, want unauthenticated", err)
	}

	if _, err := NewOIDC(OIDCOptions{Issuer: iss.srv.URL, Audiences: []string{"a"}}); err == nil {
		t.Error("a plain http issuer must be rejected unless loopback is allowed")
	}
}

func TestParseClaim(t *testing.T) {
	if c, err := ParseClaim("roles=Mcp.Invoke"); err != nil || c != (Claim{"roles", "Mcp.Invoke"}) {
		t.Errorf("ParseClaim() = %+v, %v", c, err)
	}
	if _, err := ParseClaim("novalue"); err == nil {
		t.Error("ParseClaim() must reject a claim without a value")
	}
}
