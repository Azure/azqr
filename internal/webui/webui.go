// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package webui embeds the built single-page app served by `azqr ui`.
//
// The Vite build writes into the dist directory next to this file. dist only holds a .gitkeep
// in version control so `go build` works without Node; when no built index.html is present, FS
// serves a one-page placeholder that explains how to build the UI.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

//go:embed all:placeholder
var placeholderFS embed.FS

// FS returns the root of the built web app, or of the placeholder page when the app was not
// built into this binary. The returned file system always contains index.html.
func FS() fs.FS {
	if dist, err := fs.Sub(distFS, "dist"); err == nil {
		if _, err := fs.Stat(dist, "index.html"); err == nil {
			return dist
		}
	}
	placeholder, err := fs.Sub(placeholderFS, "placeholder")
	if err != nil {
		panic(err) // the embedded directory is part of the source tree
	}
	return placeholder
}

// Built reports whether the real web app is embedded in this binary.
func Built() bool {
	_, err := fs.Stat(distFS, "dist/index.html")
	return err == nil
}
