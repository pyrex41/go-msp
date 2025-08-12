// Package static provides utilities for working with static files.
// The embedding is handled by the main package since Go's embed directive
// cannot use relative paths with .. patterns.
package static

import (
	"embed"
	"io/fs"
)

// GetStaticFS returns a sub-filesystem with the "static" prefix stripped,
// ready for use with http.FileServer.
func GetStaticFS(embeddedFS embed.FS) (fs.FS, error) {
	return fs.Sub(embeddedFS, "static")
}

// IsEmbedded returns true, indicating that static files are embedded in this build.
// This can be used to detect whether the application is running with embedded assets.
func IsEmbedded() bool {
	return true
}