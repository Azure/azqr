// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package plugins

import (
	"context"
	"sync"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

// InternalPluginScanner defines the interface for internal plugins
type InternalPluginScanner interface {
	// Scan executes the plugin and returns one or more table sheets
	Scan(ctx context.Context, cred azcore.TokenCredential, subscriptions map[string]string, params *models.ScanParams) ([]ExternalPluginOutput, error)

	// GetMetadata returns metadata about the plugin
	GetMetadata() PluginMetadata
}

var (
	internalPluginMu       sync.RWMutex
	internalPluginRegistry = make(map[string]InternalPluginScanner)
)

// RegisterInternalPlugin registers an internal plugin and creates its command. It is intended
// to be called from init functions and panics when the name is already registered.
func RegisterInternalPlugin(name string, scanner InternalPluginScanner) {
	internalPluginMu.Lock()
	if _, dup := internalPluginRegistry[name]; dup {
		internalPluginMu.Unlock()
		panic("plugins: internal plugin registered twice: " + name)
	}
	internalPluginRegistry[name] = scanner
	internalPluginMu.Unlock()

	// Create a Cobra command for this plugin
	metadata := scanner.GetMetadata()
	cmd := createPluginCommand(name, metadata.Description)

	// Allow the scanner to register its own plugin-specific flags
	if fp, ok := scanner.(FlagProvider); ok {
		fp.RegisterFlags(cmd)
	}

	// Register the plugin with the global registry immediately
	plugin := &Plugin{
		Metadata:        metadata,
		InternalScanner: scanner,
		Command:         cmd,
	}

	// Register with global registry
	if err := GetRegistry().Register(plugin); err != nil {
		log.Fatal().Err(err).Msgf("Failed to register internal plugin: %s", name)
	}
}

// GetInternalPlugin retrieves a registered internal plugin
func GetInternalPlugin(name string) (InternalPluginScanner, bool) {
	internalPluginMu.RLock()
	defer internalPluginMu.RUnlock()
	scanner, exists := internalPluginRegistry[name]
	return scanner, exists
}

// createPluginCommand creates a Cobra command for a plugin
// The actual Run function will be set by the commands package to call scan infrastructure
func createPluginCommand(name, description string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   name,
		Short: description,
		Long:  description,
		Args:  cobra.NoArgs,
	}

	// Add all the standard scan flags to the plugin command
	cmd.Flags().StringSliceP("management-group-id", "", []string{}, "Azure Management Group Id")
	cmd.Flags().StringSliceP("subscription-id", "s", []string{}, "Azure Subscription Id")
	cmd.Flags().StringSliceP("resource-group", "g", []string{}, "Azure Resource Group (Use with --subscription-id)")
	cmd.Flags().BoolP("xlsx", "", true, "Create Excel report (default) (default true)")
	cmd.Flags().BoolP("json", "", false, "Create JSON report files")
	cmd.Flags().BoolP("csv", "", false, "Create CSV report files")
	cmd.Flags().StringP("output-name", "o", "", "Output file name without extension")
	cmd.Flags().BoolP("mask", "m", true, "Mask the subscription id in the report (default) (default true)")
	cmd.Flags().StringP("filters", "e", "", "Filters file (YAML format)")

	return cmd
}
