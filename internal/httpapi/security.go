// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/Azure/azqr/internal/auth"
)

const (
	// TokenCookie carries the launch token for browsers. It is HttpOnly and SameSite=Strict, so
	// pages on other sites cannot make the browser send it.
	TokenCookie = "azqr_token"
	// TokenHeader is an alternative to the Authorization bearer header for scripts.
	TokenHeader = "X-Azqr-Token" //nolint:gosec // G101: header name, not a credential

	// maxBodyBytes caps request bodies; the largest request is a scan definition.
	maxBodyBytes = 1 << 20

	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; " +
		"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

// NewToken returns a random launch token.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type authSource int

const (
	authNone authSource = iota
	authHeader
	authCookie
)

// hostSet is the set of Host header values the server answers to.
type hostSet struct {
	exact map[string]bool
	// anyIPOnPort accepts IP literals on the port when the server is bound to a non-loopback
	// address. IP literals cannot be used for DNS rebinding.
	anyIPOnPort bool
	port        string
}

// newHostSet derives the accepted Host values from the bound address. Loopback binds accept
// localhost and the loopback IPs only; other binds also accept IP literals, the machine's host
// name, and extra.
func newHostSet(bound net.Addr, extra []string) hostSet {
	host, port, err := net.SplitHostPort(bound.String())
	if err != nil {
		host, port = bound.String(), ""
	}
	hs := hostSet{exact: map[string]bool{}, port: port}
	add := func(h string) { hs.exact[strings.ToLower(joinHostPort(h, port))] = true }

	ip, _ := netip.ParseAddr(host)
	if ip.IsLoopback() || host == "localhost" {
		add("localhost")
		add("127.0.0.1")
		add("::1")
	} else {
		hs.anyIPOnPort = true
		if !ip.IsUnspecified() {
			add(host)
		}
		if name, err := os.Hostname(); err == nil {
			add(name)
		}
		add("localhost")
	}
	// Extras are matched as given: host:port, or a bare host for a proxy on the default port.
	for _, h := range extra {
		hs.exact[strings.ToLower(h)] = true
	}
	return hs
}

func joinHostPort(host, port string) string {
	if port == "" {
		return host
	}
	return net.JoinHostPort(host, port)
}

func (hs hostSet) allows(hostport string) bool {
	hostport = strings.ToLower(hostport)
	if hs.exact[hostport] {
		return true
	}
	if !hs.anyIPOnPort {
		return false
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	_, perr := netip.ParseAddr(host)
	return perr == nil && port == hs.port
}

// guard enforces the loopback server's access rules and sets the security headers.
type guard struct {
	token string
	hosts hostSet
	// authn replaces the launch token when set (OIDC mode); cookies and the launch URL are then unused.
	authn auth.Authenticator
}

// wrap applies, in order: security headers, Host check (DNS rebinding), Origin check (CSRF),
// token exchange for the SPA entry URL, and token check for /api/.
func (g *guard) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Cross-Origin-Resource-Policy", "same-origin")

		if !g.hosts.allows(r.Host) {
			writeError(w, http.StatusForbidden, "forbidden", "host not allowed")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !g.originAllowed(origin) {
			writeError(w, http.StatusForbidden, "forbidden", "origin not allowed")
			return
		}

		isAPI := r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/")
		if isAPI {
			src, err := g.authenticate(r)
			if !g.checkAPIRequest(w, r, src, err) {
				return
			}
		} else if g.authn == nil && g.exchangeLaunchToken(w, r) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *guard) originAllowed(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	// Behind a TLS-terminating proxy browsers send https origins; the loopback UI is http only.
	if u.Scheme != "http" && (g.authn == nil || u.Scheme != "https") {
		return false
	}
	return g.hosts.allows(u.Host)
}

func (g *guard) tokenMatches(candidate string) bool {
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(g.token)) == 1
}

func (g *guard) authenticate(r *http.Request) (authSource, error) {
	if g.authn != nil {
		if _, err := g.authn.Authenticate(r); err != nil {
			return authNone, err
		}
		return authHeader, nil
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") && g.tokenMatches(strings.TrimPrefix(auth, "Bearer ")) {
		return authHeader, nil
	}
	if t := r.Header.Get(TokenHeader); t != "" && g.tokenMatches(t) {
		return authHeader, nil
	}
	if c, err := r.Cookie(TokenCookie); err == nil && g.tokenMatches(c.Value) {
		return authCookie, nil
	}
	return authNone, auth.ErrUnauthenticated
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// exchangeLaunchToken trades the one-time launch URL token for a cookie and redirects to the
// URL without it. It reports whether the request was handled.
func (g *guard) exchangeLaunchToken(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	qt := r.URL.Query().Get("token")
	if qt == "" || !g.tokenMatches(qt) {
		return false
	}
	// Secure is omitted on purpose: the UI is served over plain HTTP on loopback.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: loopback HTTP server, SameSite=Strict and HttpOnly are set
		Name: TokenCookie, Value: qt, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	q := r.URL.Query()
	q.Del("token")
	dest := url.URL{Path: r.URL.Path, RawQuery: q.Encode()}
	if dest.Path == "" {
		dest.Path = "/"
	}
	http.Redirect(w, r, dest.String(), http.StatusSeeOther)
	return true
}

// checkAPIRequest enforces authentication and the cookie origin rule on API requests. It
// writes the error response and returns false when the request must not proceed.
func (g *guard) checkAPIRequest(w http.ResponseWriter, r *http.Request, src authSource, authErr error) bool {
	w.Header().Set("Cache-Control", "no-store")
	if src == authNone {
		if errors.Is(authErr, auth.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden", "token lacks a required claim")
			return false
		}
		if g.authn != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="azqr"`)
		}
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid token")
		return false
	}
	// A cookie is attached by the browser on its own, so state changes authenticated that
	// way must also prove they come from this origin.
	if src == authCookie && !safeMethod(r.Method) && r.Header.Get("Origin") == "" {
		writeError(w, http.StatusForbidden, "forbidden", "origin header required")
		return false
	}
	if !safeMethod(r.Method) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	}
	return true
}
