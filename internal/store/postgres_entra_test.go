// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

type fakeTokenCredential struct {
	calls  int
	scopes []string
	err    error
}

func (f *fakeTokenCredential) GetToken(_ context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	f.calls++
	f.scopes = opts.Scopes
	if f.err != nil {
		return azcore.AccessToken{}, f.err
	}
	return azcore.AccessToken{Token: "entra-token", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func TestOpenPostgresWithTokensRequestsATokenPerConnection(t *testing.T) {
	// Port 1 refuses connections, so Ping fails after the token hook has run.
	const dsn = "postgres://principal@127.0.0.1:1/azqr?sslmode=disable&connect_timeout=1"

	tests := []struct {
		name    string
		credErr error
		wantErr string
	}{
		{name: "token is requested before dialing"},
		{name: "token failure is reported", credErr: errors.New("no identity"), wantErr: "get entra token for postgres"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cred := &fakeTokenCredential{err: tt.credErr}
			db, err := openPostgresWithTokens(dsn, cred, "scope/.default")
			if err != nil {
				t.Fatalf("openPostgresWithTokens: %v", err)
			}
			defer func() { _ = db.Close() }()

			pingErr := db.PingContext(context.Background())
			if pingErr == nil {
				t.Fatal("expected ping to fail without a server")
			}
			if cred.calls != 1 || len(cred.scopes) != 1 || cred.scopes[0] != "scope/.default" {
				t.Fatalf("credential calls=%d scopes=%v, want 1 call with scope/.default", cred.calls, cred.scopes)
			}
			if tt.wantErr != "" && !strings.Contains(pingErr.Error(), tt.wantErr) {
				t.Fatalf("ping error %q does not contain %q", pingErr, tt.wantErr)
			}
		})
	}
}

func TestPostgresEntraEnabled(t *testing.T) {
	t.Setenv(postgresAuthEnvVar, " Entra ")
	if !postgresEntraEnabled() {
		t.Fatal("expected entra auth to be enabled")
	}
	t.Setenv(postgresAuthEnvVar, "")
	if postgresEntraEnabled() {
		t.Fatal("expected entra auth to be disabled when unset")
	}
}
