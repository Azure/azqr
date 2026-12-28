// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package embedded exposes the files embedded in the azqr binary.
package embedded

import (
	"embed"
)

//go:embed *.png
var embeddedFiles embed.FS

// GetTemplates - Returns the template for the given name
func GetTemplates(templateName string) []byte {
	data, err := embeddedFiles.ReadFile(templateName)
	if err != nil {
		return nil
	}
	return data
}
