// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Azure/azqr/internal/auth"
)

type headerAuth struct{}

func (headerAuth) Authenticate(r *http.Request) (auth.Principal, error) {
	switch r.Header.Get("X-Jwt") {
	case "ok":
		return auth.Principal{Key: "sub:u"}, nil
	case "norole":
		return auth.Principal{}, auth.ErrForbidden
	}
	return auth.Principal{}, auth.ErrUnauthenticated
}

func TestGuardOIDCMode(t *testing.T) {
	g := &guard{authn: headerAuth{}, hosts: newHostSet(&net.TCPAddr{IP: net.IPv4zero, Port: 8765}, []string{"azqr.example.com"})}
	h := g.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	do := func(method, path, jwt, origin string, mutate func(*http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Host = "azqr.example.com"
		if jwt != "" {
			req.Header.Set("X-Jwt", jwt)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if mutate != nil {
			mutate(req)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	if w := do(http.MethodGet, "/api/v1/info", "ok", "", nil); w.Code != http.StatusNoContent {
		t.Errorf("valid token = %d, want 204", w.Code)
	}
	if w := do(http.MethodGet, "/api/v1/info", "bad", "", nil); w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("invalid token = %d, want 401 with WWW-Authenticate", w.Code)
	}
	if w := do(http.MethodGet, "/api/v1/info", "norole", "", nil); w.Code != http.StatusForbidden {
		t.Errorf("missing claim = %d, want 403", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/scans", "ok", "https://azqr.example.com", nil); w.Code != http.StatusNoContent {
		t.Errorf("https origin on an allowed host = %d, want 204", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/scans", "ok", "https://evil.example", nil); w.Code != http.StatusForbidden {
		t.Errorf("https origin on a foreign host = %d, want 403", w.Code)
	}
	// The launch-token exchange and cookie are not part of OIDC mode.
	if w := do(http.MethodGet, "/?token=anything", "", "", nil); w.Code != http.StatusNoContent || len(w.Result().Cookies()) != 0 {
		t.Errorf("launch URL = %d cookies=%v, want a plain pass-through without cookie", w.Code, w.Result().Cookies())
	}
}

func TestGuardTokenModeRejectsHTTPSOrigin(t *testing.T) {
	g := &guard{token: "0123456789abcdef0123", hosts: newHostSet(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8765}, nil)}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/info", nil)
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Origin", "https://127.0.0.1:8765")
	req.Header.Set("Authorization", "Bearer 0123456789abcdef0123")
	w := httptest.NewRecorder()
	g.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })).ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("https origin in token mode = %d, want 403 (unchanged behavior)", w.Code)
	}
}
