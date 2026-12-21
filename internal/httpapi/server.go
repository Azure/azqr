// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package httpapi serves the azqr web UI and its JSON API over the service layer.
//
// The server is meant for the local user: it binds to loopback by default and every /api/
// request needs the launch token. See security.go for the access rules.
package httpapi

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/auth"
	"github.com/Azure/azqr/internal/service"
)

//go:embed openapi.yaml
var openAPISpec []byte

// APIPrefix is the base path of the JSON API.
const APIPrefix = "/api/v1"

// Config configures a Server.
type Config struct {
	Service service.Service
	Jobs    service.Jobs
	// Token is the launch token every /api/ request must present. It is ignored when
	// Authenticator is set.
	Token string
	// Authenticator replaces the launch token with another scheme such as OIDC bearer tokens.
	Authenticator auth.Authenticator
	// Version is reported by GET /api/v1/info.
	Version string
	// Unmask reports whether subscription IDs are shown unmasked (the services decide the
	// actual masking; this only tells the UI).
	Unmask bool
	// Static serves the single-page app; unknown extension-less paths fall back to index.html.
	Static fs.FS
	// AllowedHosts are extra Host header values (host:port) accepted besides the bound address.
	AllowedHosts []string
}

// Route is one API operation. Routes are the single source for registration and for the
// OpenAPI drift test.
type Route struct {
	Method  string
	Pattern string // path below APIPrefix, with {name} wildcards
	handler http.HandlerFunc
}

// Server is the HTTP front end.
type Server struct {
	cfg   Config
	http  *http.Server
	guard *guard
	done  chan struct{}
	mux   *http.ServeMux
}

// New builds a Server that will accept connections on addr's listener (see Serve). The Host
// allow-list is derived from ln, so pass the real listener.
func New(cfg Config, ln net.Listener) (*Server, error) {
	if cfg.Service == nil || cfg.Jobs == nil {
		return nil, errors.New("httpapi: service and jobs are required")
	}
	if cfg.Authenticator == nil && len(cfg.Token) < 16 {
		return nil, errors.New("httpapi: a token of at least 16 characters is required")
	}
	s := &Server{
		cfg:   cfg,
		guard: &guard{token: cfg.Token, authn: cfg.Authenticator, hosts: newHostSet(ln.Addr(), cfg.AllowedHosts)},
		done:  make(chan struct{}),
		mux:   http.NewServeMux(),
	}
	for _, r := range s.Routes() {
		s.mux.HandleFunc(r.Method+" "+APIPrefix+r.Pattern, r.handler)
	}
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, service.KindNotFound, "no such API route")
	})
	if cfg.Static != nil {
		s.mux.Handle("/", spaHandler(cfg.Static))
	}

	s.http = &http.Server{
		Handler:           s.guard.wrap(s.mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Streaming handlers lift the deadline per request with a ResponseController.
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
	}
	s.http.RegisterOnShutdown(func() { close(s.done) })
	return s, nil
}

// Serve accepts connections until Shutdown. It returns nil after a graceful shutdown.
func (s *Server) Serve(ln net.Listener) error {
	if err := s.http.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown stops accepting requests, ends event streams, and waits for in-flight requests.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

// Handler exposes the full handler (guards included) for tests.
func (s *Server) Handler() http.Handler { return s.http.Handler }

// Routes lists every API operation.
func (s *Server) Routes() []Route {
	return []Route{
		{http.MethodGet, "/info", s.handleInfo},
		{http.MethodGet, "/sessions", s.handleListSessions},
		{http.MethodGet, "/sessions/{id}", s.handleGetSession},
		{http.MethodDelete, "/sessions/{id}", s.handleDeleteSession},
		{http.MethodGet, "/sessions/{id}/overview", s.handleOverview},
		{http.MethodGet, "/sessions/{id}/resources", s.handleResources},
		{http.MethodGet, "/sessions/{id}/recommendations", s.handleRecommendations},
		{http.MethodGet, "/sessions/{id}/recommendations/grouped", s.handleGroupedRecommendations},
		{http.MethodGet, "/sessions/{id}/resource-recommendations", s.handleResourceRecommendations},
		{http.MethodGet, "/sessions/{id}/resource", s.handleResourceDetail},
		{http.MethodGet, "/sessions/{id}/filters", s.handleFilters},
		{http.MethodGet, "/sessions/{id}/source-filters", s.handleSourceFilters},
		{http.MethodGet, "/sessions/{id}/advisor", s.handleAdvisor},
		{http.MethodGet, "/sessions/{id}/defender/plans", s.handleDefenderPlans},
		{http.MethodGet, "/sessions/{id}/defender/recommendations", s.handleDefenderRecommendations},
		{http.MethodGet, "/sessions/{id}/policy", s.handlePolicy},
		{http.MethodGet, "/sessions/{id}/arc-sql", s.handleArcSQL},
		{http.MethodGet, "/plugins", s.handleListPlugins},
		{http.MethodGet, "/sessions/{id}/plugins", s.handleSessionPlugins},
		{http.MethodGet, "/sessions/{id}/plugins/{plugin}/sheets/{sheet}", s.handlePluginTable},
		{http.MethodGet, "/sessions/{id}/costs", s.handleCosts},
		{http.MethodGet, "/sessions/{id}/costs/summary", s.handleCostSummary},
		{http.MethodGet, "/sessions/{id}/export", s.handleExport},
		{http.MethodGet, "/compare", s.handleCompare},
		{http.MethodGet, "/compare/findings", s.handleCompareFindings},
		{http.MethodGet, "/trends", s.handleTrends},
		{http.MethodGet, "/scans", s.handleListScans},
		{http.MethodPost, "/scans", s.handleStartScan},
		{http.MethodGet, "/scans/{id}", s.handleGetScan},
		{http.MethodPost, "/scans/{id}/cancel", s.handleCancelScan},
		{http.MethodGet, "/scans/{id}/events", s.handleScanEvents},
		{http.MethodGet, "/scopes", s.handleScopes},
		{http.MethodGet, "/openapi.yaml", s.handleOpenAPI},
	}
}

// spaHandler serves static files and falls back to index.html for client-side routes.
func spaHandler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" {
			if _, err := fs.Stat(root, p); err != nil && path.Ext(p) == "" {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				w.Header().Set("Cache-Control", "no-cache")
				files.ServeHTTP(w, r2)
				return
			}
		}
		if p == "" || p == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		// Vite emits content-hashed file names under assets/, so they never change in place.
		if strings.HasPrefix(p, "assets/") {
			if st, err := fs.Stat(root, p); err == nil && !st.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				w.Header().Add("Vary", "Accept-Encoding")
				if servePrecompressed(w, r, root, p) {
					return
				}
			}
		}
		files.ServeHTTP(w, r)
	})
}

// precompressed lists the encodings the web build emits next to each asset, in order of preference.
var precompressed = []struct{ encoding, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// servePrecompressed writes the brotli or gzip sibling of p when the client accepts it and the
// build produced one. It reports whether it handled the request.
func servePrecompressed(w http.ResponseWriter, r *http.Request, root fs.FS, p string) bool {
	if r.Header.Get("Range") != "" {
		return false
	}
	accept := r.Header.Get("Accept-Encoding")
	for _, c := range precompressed {
		if !acceptsEncoding(accept, c.encoding) {
			continue
		}
		f, err := root.Open(p + c.ext)
		if err != nil {
			continue
		}
		rs, ok := f.(io.ReadSeeker)
		if !ok {
			_ = f.Close()
			continue
		}
		ctype := mime.TypeByExtension(path.Ext(p))
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Encoding", c.encoding)
		http.ServeContent(w, r, p, time.Time{}, rs)
		_ = f.Close()
		return true
	}
	return false
}

// acceptsEncoding reports whether an Accept-Encoding header allows enc. A q-value of zero
// rejects the encoding.
func acceptsEncoding(header, enc string) bool {
	for _, part := range strings.Split(header, ",") {
		token, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(token), enc) {
			continue
		}
		for _, param := range strings.Split(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && q <= 0 {
					return false
				}
			}
		}
		return true
	}
	return false
}

// Listen opens the TCP listener for addr.
func Listen(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addr, err)
	}
	return ln, nil
}

// IsLoopbackAddr reports whether addr (host:port) binds only to a loopback interface.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
