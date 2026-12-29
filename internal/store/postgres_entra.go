// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	// postgresAuthEnvVar selects how azqr authenticates to Postgres. The only value other than
	// empty (password in the DSN) is postgresAuthEntra.
	postgresAuthEnvVar = "AZQR_POSTGRESQL_AUTH"
	postgresAuthEntra  = "entra"

	// postgresTokenScopeEnvVar overrides the token scope for sovereign clouds.
	postgresTokenScopeEnvVar = "AZQR_POSTGRESQL_TOKEN_SCOPE"

	// defaultPostgresTokenScope is the Microsoft Entra scope for Azure Database for PostgreSQL in
	// the public cloud.
	defaultPostgresTokenScope = "https://ossrdbms-aad.database.windows.net/.default"
)

// postgresEntraEnabled reports whether AZQR_POSTGRESQL_AUTH asks for Microsoft Entra authentication.
func postgresEntraEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(postgresAuthEnvVar)), postgresAuthEntra)
}

// openPostgresEntra opens a database/sql pool whose connections authenticate with a Microsoft Entra
// access token. The token is requested every time the pool opens a connection, so connections created
// after the first token expires still succeed. The credential follows the DefaultAzureCredential chain,
// so a user-assigned managed identity is selected with AZURE_CLIENT_ID. The DSN must name the Entra
// principal as its user and must not contain a password.
func openPostgresEntra(dsn string) (*sql.DB, error) {
	cred, err := az.NewAzureCredentialE()
	if err != nil {
		return nil, fmt.Errorf("create entra credential for postgres: %w", err)
	}
	return openPostgresWithTokens(dsn, cred, postgresTokenScope())
}

func postgresTokenScope() string {
	if scope := strings.TrimSpace(os.Getenv(postgresTokenScopeEnvVar)); scope != "" {
		return scope
	}
	return defaultPostgresTokenScope
}

// openPostgresWithTokens is openPostgresEntra with an injectable credential.
func openPostgresWithTokens(dsn string, cred azcore.TokenCredential, scope string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres connection string: %w", err)
	}

	beforeConnect := func(ctx context.Context, cc *pgx.ConnConfig) error {
		tok, err := cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{scope}})
		if err != nil {
			return fmt.Errorf("get entra token for postgres: %w", err)
		}
		cc.Password = tok.Token
		return nil
	}

	return stdlib.OpenDB(*cfg, stdlib.OptionBeforeConnect(beforeConnect)), nil
}
