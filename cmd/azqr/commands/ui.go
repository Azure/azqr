// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/Azure/azqr/internal/httpapi"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
	"github.com/Azure/azqr/internal/webui"
	"github.com/spf13/cobra"
)

func init() {
	uiCmd.Flags().String("addr", "127.0.0.1:8765", "Address to listen on (loopback by default)")
	uiCmd.Flags().Bool("open", false, "Open the UI in the default browser")
	uiCmd.Flags().Bool("unmask", false, "Show subscription IDs unmasked")
	uiCmd.Flags().Bool("allow-remote", false, "Allow binding to a non-loopback address (anyone with the URL token can run scans)")
	uiCmd.Flags().StringSlice("allowed-host", nil, "Extra Host header value (host:port) to accept; use with --allow-remote")
	rootCmd.AddCommand(uiCmd)
}

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start the local web UI",
	Long: `Start the local web UI: browse recorded scan sessions, compare them, export reports, and
start scans from the browser.

The server listens on loopback only unless --allow-remote is set. Open the printed URL: it
contains a one-time launch token that is exchanged for a cookie. The token changes on every start.`,
	Example: `  azqr ui
  azqr ui --open --addr 127.0.0.1:9000
  azqr ui --store-path ./sessions.db`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		addr, _ := cmd.Flags().GetString("addr")
		open, _ := cmd.Flags().GetBool("open")
		unmask, _ := cmd.Flags().GetBool("unmask")
		allowRemote, _ := cmd.Flags().GetBool("allow-remote")
		allowedHosts, _ := cmd.Flags().GetStringSlice("allowed-host")
		storePath, _ := cmd.Flags().GetString("store-path")

		if !httpapi.IsLoopbackAddr(addr) {
			if !allowRemote {
				return fmt.Errorf("refusing to listen on non-loopback address %q: pass --allow-remote to expose the UI beyond this machine", addr)
			}
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: the UI is reachable from the network over plain HTTP; the token is the only protection.")
		}

		token, err := httpapi.NewToken()
		if err != nil {
			return fmt.Errorf("generate token: %w", err)
		}
		st, err := store.Open(storePath)
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer func() { _ = st.Close() }()

		svc := service.New(st, service.Options{Unmask: unmask})
		jobs := service.NewJobs(st, service.JobOptions{Unmask: unmask, Version: version})
		defer jobs.Close()

		ln, err := httpapi.Listen(addr)
		if err != nil {
			return err
		}
		srv, err := httpapi.New(httpapi.Config{
			Service: svc, Jobs: jobs, Token: token, Version: version, Unmask: unmask,
			Static: webui.FS(), AllowedHosts: allowedHosts,
		}, ln)
		if err != nil {
			_ = ln.Close()
			return err
		}

		launchURL := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), token)
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "azqr UI listening on %s\nOpen: %s\n", ln.Addr(), launchURL)
		if !webui.Built() {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Note: this build has no web app embedded; only the API at /api/v1 is available.")
		}
		if open {
			if err := openBrowser(launchURL); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Could not open the browser: %v\n", err)
			}
		}

		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		serveErr := make(chan error, 1)
		go func() { serveErr <- srv.Serve(ln) }()

		select {
		case err := <-serveErr:
			return err
		case <-ctx.Done():
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return nil
	},
}

func openBrowser(target string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", target) //nolint:gosec // fixed binary; target is the local server URL
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", target) //nolint:gosec // fixed binary; target is the local server URL
	default:
		c = exec.Command("xdg-open", target) //nolint:gosec // fixed binary; target is the local server URL
	}
	return c.Start()
}
