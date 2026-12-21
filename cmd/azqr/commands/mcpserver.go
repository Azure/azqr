// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Azure/azqr/internal/httpapi"
	"github.com/Azure/azqr/internal/mcpserver"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
	"github.com/spf13/cobra"
)

// mcpTokenEnv names the environment variable that supplies the HTTP bearer token.
const mcpTokenEnv = "AZQR_MCP_TOKEN" //nolint:gosec // G101: names an environment variable, not a credential

func init() {
	f := mcpCmd.Flags()
	f.String("mode", "stdio", "Server mode: stdio (default) or http")
	f.String("addr", "127.0.0.1:8080", "Address to listen on (HTTP mode; loopback by default)")
	f.Bool("unmask", false, "Show subscription IDs unmasked")
	f.Bool("allow-destructive", false, "Register azqr_delete_session (asks for confirmation before deleting)")
	f.Bool("allow-export", false, "Register azqr_export_session in HTTP mode (writes files on this machine); always on in stdio mode")
	f.Bool("allow-remote", false, "Allow binding to a non-loopback address (HTTP mode)")
	f.StringSlice("allowed-host", nil, "Extra Host header value (host:port) to accept; use with --allow-remote")
	f.String("token", "", "Bearer token for HTTP mode (default: $"+mcpTokenEnv+", else a random token is printed to stderr)")
	f.Int("rate-limit", 600, "Maximum HTTP requests per minute per client and token; 0 disables the limit")
	addAuthFlags(f)
	rootCmd.AddCommand(mcpCmd)
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start the MCP server",
	Long: `Start the MCP server over stdio (default) or Streamable HTTP.

Scans run in the background and are stored in the session store; agents start a scan, wait for
it and query the stored findings. HTTP mode requires a bearer token and listens on loopback
unless --allow-remote is set. With --auth oidc, HTTP callers present a JWT from an OIDC issuer
(for example Microsoft Entra ID) instead of the static token. Subscription IDs are masked unless
--unmask is set.`,
	Example: `  # stdio
  azqr mcp

  # HTTP on loopback with a generated token
  azqr mcp --mode http

  # HTTP protected by Microsoft Entra ID
  azqr mcp --mode http --addr 0.0.0.0:8080 --allow-remote --allowed-host mcp.example.com \
    --auth oidc --oidc-issuer https://login.microsoftonline.com/<tenant>/v2.0 \
    --oidc-audience <client-id> --oidc-audience api://<client-id> --oidc-required-claim roles=Mcp.Invoke

  # HTTP for remote clients (terminate TLS in a reverse proxy)
  azqr mcp --mode http --addr 0.0.0.0:8080 --allow-remote --allowed-host mcp.example.com`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		fl := cmd.Flags()
		mode, _ := fl.GetString("mode")
		addr, _ := fl.GetString("addr")
		unmask, _ := fl.GetBool("unmask")
		allowDestructive, _ := fl.GetBool("allow-destructive")
		allowExport, _ := fl.GetBool("allow-export")
		allowRemote, _ := fl.GetBool("allow-remote")
		allowedHosts, _ := fl.GetStringSlice("allowed-host")
		token, _ := fl.GetString("token")
		rate, _ := fl.GetInt("rate-limit")
		storePath, _ := fl.GetString("store-path")

		if mode != "stdio" && mode != "http" {
			return fmt.Errorf("unknown --mode %q: use stdio or http", mode)
		}
		if mode == "http" && !httpapi.IsLoopbackAddr(addr) {
			if !allowRemote {
				return fmt.Errorf("refusing to listen on non-loopback address %q: pass --allow-remote to expose the MCP server beyond this machine", addr)
			}
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: the MCP server is reachable from the network over plain HTTP; the bearer token is sent unencrypted. Put it behind a TLS-terminating proxy.")
		}
		authn, err := oidcFromFlags(fl)
		if err != nil {
			return err
		}
		if authn != nil && mode != "http" {
			return errors.New("--auth oidc requires --mode http")
		}
		if authn != nil {
			if token != "" || os.Getenv(mcpTokenEnv) != "" {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: --auth oidc ignores --token and $"+mcpTokenEnv+".")
			}
			token = ""
		}
		if mode == "http" && authn == nil && token == "" {
			token = os.Getenv(mcpTokenEnv)
		}
		generated := false
		if mode == "http" && authn == nil && token == "" {
			t, err := httpapi.NewToken()
			if err != nil {
				return fmt.Errorf("generate token: %w", err)
			}
			token, generated = t, true
		}

		// The MCP server cannot work without the session store (scans are persisted and then
		// queried through it), so failing to open it must abort startup. Do not fall back to an
		// unpersisted mode here; that fallback only applies to the CLI scan.
		st, err := store.Open(storePath)
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer func() { _ = st.Close() }()
		svc := service.New(st, service.Options{Unmask: unmask})
		jobs := service.NewJobs(st, service.JobOptions{Unmask: unmask, Version: version, Trigger: store.SessionTriggerMCP})
		defer jobs.Close()

		s := mcpserver.New(mcpserver.Config{
			Service: svc, Jobs: jobs, Version: version, Unmask: unmask,
			AllowDestructive: allowDestructive,
			AllowExport:      mode == "stdio" || allowExport,
		})

		if mode == "stdio" {
			return mcpserver.ServeStdio(s)
		}

		srv, err := mcpserver.NewHTTPServer(s, mcpserver.HTTPOptions{
			Addr: addr, Token: token, Authenticator: authn, AllowedHosts: allowedHosts, RatePerMinute: rate,
		})
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "azqr MCP server listening on http://%s/mcp\n", addr)
		if generated {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Bearer token (shown once): %s\n", token)
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return mcpserver.Serve(ctx, srv)
	},
}
