// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"github.com/Azure/azqr/internal/models"
	"github.com/spf13/cobra"

	// Import registry to trigger scanner registration
	_ "github.com/Azure/azqr/internal/scanners/registry"
)

func init() {
	abbreviations := models.ScannerKeys()

	// Dynamically create a command for each registered scanner
	for _, abbr := range abbreviations {
		scanners, _ := models.ScannersFor(abbr)
		if len(scanners) == 0 {
			continue
		}

		// Get service name from the first scanner in the list
		serviceName := scanners[0].ServiceName()

		// Create command for this scanner
		cmd := &cobra.Command{
			Use:          abbr,
			Short:        "Scan " + serviceName,
			Long:         "Scan " + serviceName,
			Args:         cobra.NoArgs,
			SilenceUsage: true,
			RunE: func(cmd *cobra.Command, _ []string) error {
				// Capture the abbreviation in the closure
				scannerAbbr := abbr
				return scan(cmd, []string{scannerAbbr})
			},
		}

		scanCmd.AddCommand(cmd)
	}
}
