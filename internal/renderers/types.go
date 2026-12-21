// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package renderers

import (
	"fmt"
	"strings"

	"github.com/Azure/azqr/internal/models"
)

// SupportedTypes lists the supported Azure resource types.
type SupportedTypes struct{}

// GetAll returns a Markdown table of the resource type abbreviations and names.
func (t SupportedTypes) GetAll() string {
	output := fmt.Sprintln("Abbreviation  | Resource Type ")
	output += fmt.Sprintln("---|---")
	for _, key := range models.ScannerKeys() {
		list, _ := models.ScannersFor(key)
		for _, t := range list {
			var outputSb25 strings.Builder
			for _, rt := range t.ResourceTypes() {
				fmt.Fprintf(&outputSb25, "%s | %s\n", key, rt)
			}
			output += outputSb25.String()
		}
	}
	return output
}
