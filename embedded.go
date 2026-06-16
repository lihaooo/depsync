package main

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend/dist
var embeddedFiles embed.FS

// embeddedFS returns a fs.FS rooted at "frontend/dist" containing the built SPA.
// Files are served by their path relative to dist (e.g. "index.html",
// "assets/index-xxxx.js"). Returns nil if nothing was embedded.
func embeddedFS() fs.FS {
	sub, err := fs.Sub(embeddedFiles, "frontend/dist")
	if err != nil {
		return nil
	}
	return sub
}
