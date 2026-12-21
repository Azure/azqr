// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"os"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	azlog "github.com/Azure/azure-sdk-for-go/sdk/azcore/log"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
)

var rootCmd = &cobra.Command{
	Use:     "azqr",
	Short:   "Azure Quick Review (azqr) goal is to produce a high level assessment of an Azure Subscription or Resource Group",
	Long:    `Azure Quick Review (azqr) goal is to produce a high level assessment of an Azure Subscription or Resource Group`,
	Args:    cobra.NoArgs,
	Version: version,
	PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		// Initialize log level based on --debug flag
		// This runs before any command executes, making debug logging available globally
		debug, _ := cmd.Flags().GetBool("debug")
		InitializeLogLevel(debug)
	},
	Run: func(cmd *cobra.Command, _ []string) {
		_ = cmd.Usage()
	},
}

func init() {
	// Add global --debug flag to root command (available to all subcommands)
	rootCmd.PersistentFlags().BoolP("debug", "", false, "Enable debug logging")
	// Add global --store-path flag so every scan (including plugin-only commands, which are
	// registered as top-level commands rather than children of scanCmd) can configure where the
	// SQLite session store lives. Empty resolves to store.DefaultPath() (~/.azqr/azqr.db).
	rootCmd.PersistentFlags().StringP("store-path", "", "", "Path to the azqr SQLite session store (default: ~/.azqr/azqr.db)")
}

// InitializeLogLevel sets the global log level based on debug flag
// This is exported so it can be called from the root command to set logging early
func InitializeLogLevel(debug bool) {
	if debug {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
		azlog.SetListener(func(event azlog.Event, msg string) {
			log.Debug().
				Str("event", string(event)).
				Msg(msg)
		})
		log.Debug().Msg("Debug logging enabled")
		return
	}
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
}

// Execute configures logging, loads the YAML plugins and runs the root command.
func Execute() {
	output := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339}

	log.Logger = zerolog.New(output).With().Timestamp().Logger()

	// Load all YAML plugins after logger is configured
	if err := plugins.LoadAll(); err != nil {
		log.Warn().Err(err).Msg("Failed to load some plugins")
	}

	// Attach plugin commands as top-level commands and set their Run functions
	registry := plugins.GetRegistry()
	for _, plugin := range registry.List() {
		if plugin.Command != nil {
			pluginName := plugin.Metadata.Name
			// Capture pluginName in closure properly
			pName := pluginName
			// Set the Run function to enable only this plugin
			plugin.Command.Run = nil
			plugin.Command.RunE = func(cmd *cobra.Command, _ []string) error {
				// Enable only this specific plugin
				// Note: We can't use Set() for StringArray flags, so we pass it directly to scan
				scannerKeys, _ := models.GetScanners()
				// Create a custom scan with this plugin enabled
				return scanWithPlugin(cmd, scannerKeys, pName)
			}
			rootCmd.AddCommand(plugin.Command)
		}
	}

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
