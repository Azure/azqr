// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package auth authenticates HTTP requests for the azqr MCP server and HTTP API, either with a
// static bearer token or with JWTs from an OIDC issuer.
package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

var (
	// ErrUnauthenticated means the request has no valid credentials (HTTP 401).
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrForbidden means the credentials are valid but lack a required claim (HTTP 403).
	ErrForbidden = errors.New("forbidden")
)

// Principal identifies an authenticated caller.
type Principal struct {
	// Key is a stable identifier for rate limiting; it is never the raw credential.
	Key string
}

// Authenticator authenticates an HTTP request. Errors wrap ErrUnauthenticated or ErrForbidden.
type Authenticator interface {
	Authenticate(r *http.Request) (Principal, error)
}

// StaticToken authenticates a fixed bearer token.
type StaticToken struct {
	token string
}

// NewStaticToken returns an Authenticator that accepts only the given bearer token.
func NewStaticToken(token string) *StaticToken {
	return &StaticToken{token: token}
}

// Authenticate implements Authenticator.
func (s *StaticToken) Authenticate(r *http.Request) (Principal, error) {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
		return Principal{}, ErrUnauthenticated
	}
	return Principal{Key: got}, nil
}
