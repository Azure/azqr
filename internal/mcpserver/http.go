// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/server"
)

// HTTPOptions configure the Streamable HTTP transport.
type HTTPOptions struct {
	Addr string
	// Token is the required bearer token.
	Token string
	// AllowedHosts are extra Host header values (host:port) accepted besides the bind address.
	AllowedHosts []string
	// RatePerMinute limits requests per remote address and token; 0 disables the limit.
	RatePerMinute int
}

const maxRequestBody = 4 << 20

// NewHTTPServer builds the http.Server for the MCP endpoint at /mcp. Requests need the bearer
// token, a same-host Origin when an Origin header is present, and an allowed Host.
func NewHTTPServer(s *server.MCPServer, o HTTPOptions) (*http.Server, error) {
	if len(o.Token) < 16 {
		return nil, errors.New("the MCP HTTP token must be at least 16 characters")
	}
	hosts := hostAllowList(o.Addr, o.AllowedHosts)
	opts := []server.StreamableHTTPOption{
		server.WithHeartbeatInterval(15 * time.Second),
		server.WithMaxRequestBodyBytes(maxRequestBody),
		server.WithAllowedHosts(hosts...),
	}
	mcpHTTP := server.NewStreamableHTTPServer(s, opts...)

	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Keep proxies from buffering the event stream.
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("Cache-Control", "no-cache")
		mcpHTTP.ServeHTTP(w, r)
	})
	h = protect(h, o.Token, hosts, newLimiter(o.RatePerMinute))
	mux := http.NewServeMux()
	mux.Handle("/mcp", h)
	return &http.Server{
		Addr:              o.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // long-lived event streams
		IdleTimeout:       120 * time.Second,
	}, nil
}

func hostAllowList(addr string, extra []string) []string {
	hosts := append([]string{}, extra...)
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return hosts
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		return append(hosts, "localhost:"+port, "127.0.0.1:"+port, "[::1]:"+port)
	}
	if host == "127.0.0.1" || host == "::1" || host == "localhost" {
		return append(hosts, "localhost:"+port, "127.0.0.1:"+port, "[::1]:"+port)
	}
	return append(hosts, net.JoinHostPort(host, port))
}

// protect enforces the bearer token, the Origin check and the rate limit, in that order.
func protect(next http.Handler, token string, hosts []string, lim *limiter) http.Handler {
	allowedHost := map[string]bool{}
	for _, h := range hosts {
		allowedHost[strings.ToLower(h)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="azqr"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !originAllowed(origin, allowedHost) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if !lim.allow(remoteIP(r) + "|" + got) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func originAllowed(origin string, hosts map[string]bool) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return hosts[strings.ToLower(u.Host)]
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limiter is a fixed-window request counter per key.
type limiter struct {
	mu     sync.Mutex
	perMin int
	window time.Time
	counts map[string]int
	now    func() time.Time
}

func newLimiter(perMin int) *limiter {
	return &limiter{perMin: perMin, counts: map[string]int{}, now: time.Now}
}

func (l *limiter) allow(key string) bool {
	if l == nil || l.perMin <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.now(); t.Sub(l.window) >= time.Minute {
		l.window = t
		l.counts = map[string]int{}
	}
	l.counts[key]++
	return l.counts[key] <= l.perMin
}

// Serve runs srv until ctx ends, then shuts it down.
// With tlsCert and tlsKey set it serves HTTPS.
func Serve(ctx context.Context, srv *http.Server, tlsCert, tlsKey string) error {
	errc := make(chan error, 1)
	go func() {
		if tlsCert != "" && tlsKey != "" {
			errc <- srv.ListenAndServeTLS(tlsCert, tlsKey)
			return
		}
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}
