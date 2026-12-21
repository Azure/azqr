// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"errors"
	"fmt"

	"github.com/Azure/azqr/internal/auth"
	"github.com/spf13/pflag"
)

const (
	authModeToken = "token"
	authModeOIDC  = "oidc"
)

// addAuthFlags registers the authentication flags shared by the HTTP-serving commands.
func addAuthFlags(f *pflag.FlagSet) {
	f.String("auth", authModeToken, "HTTP authentication: token (static bearer token) or oidc (JWTs from an OIDC issuer)")
	f.String("oidc-issuer", "", "OIDC issuer URL; tokens must carry exactly this iss (--auth oidc)")
	f.StringArray("oidc-audience", nil, "Accepted aud value; repeat to accept several, e.g. an Entra client ID and its api:// URI (--auth oidc)")
	f.StringArray("oidc-required-claim", nil, "Required claim as name=value, e.g. roles=Mcp.Invoke; repeatable (--auth oidc)")
	f.String("oidc-token-header", "", "Also read the JWT from this header, e.g. one injected by Container Apps authentication (--auth oidc)")
}

// oidcFromFlags returns the OIDC authenticator when --auth oidc is set, or nil for token mode.
func oidcFromFlags(f *pflag.FlagSet) (auth.Authenticator, error) {
	mode, _ := f.GetString("auth")
	switch mode {
	case authModeToken:
		return nil, nil
	case authModeOIDC:
	default:
		return nil, fmt.Errorf("unknown --auth %q: use %s or %s", mode, authModeToken, authModeOIDC)
	}
	issuer, _ := f.GetString("oidc-issuer")
	audiences, _ := f.GetStringArray("oidc-audience")
	rawClaims, _ := f.GetStringArray("oidc-required-claim")
	header, _ := f.GetString("oidc-token-header")
	if issuer == "" || len(audiences) == 0 {
		return nil, errors.New("--auth oidc requires --oidc-issuer and at least one --oidc-audience")
	}
	claims := make([]auth.Claim, 0, len(rawClaims))
	for _, c := range rawClaims {
		claim, err := auth.ParseClaim(c)
		if err != nil {
			return nil, err
		}
		claims = append(claims, claim)
	}
	v, err := auth.NewOIDC(auth.OIDCOptions{
		Issuer: issuer, Audiences: audiences, RequiredClaims: claims, TokenHeader: header,
	})
	if err != nil {
		return nil, fmt.Errorf("configure OIDC: %w", err)
	}
	return v, nil
}
