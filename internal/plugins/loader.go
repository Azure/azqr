// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package plugins

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// getPluginDirs returns the directories to search for YAML plugins
func getPluginDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(home, ".azqr", "plugins"),
		"./plugins",
	}
}

// LoadAll discovers and registers all YAML plugins. Failures are joined and returned,
// but plugins that loaded successfully stay registered.
func LoadAll() error {
	registry := GetRegistry()

	yamlPlugins, err := discoverYamlPlugins(getPluginDirs())
	if err != nil {
		return fmt.Errorf("failed to discover YAML plugins: %w", err)
	}

	var errs []error
	for _, plugin := range yamlPlugins {
		if err := registry.Register(plugin); err != nil {
			errs = append(errs, fmt.Errorf("failed to register YAML plugin %s: %w", plugin.Metadata.Name, err))
		}
	}
	return errors.Join(errs...)
}
