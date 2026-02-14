//go:build !embed

package web

import "io/fs"

// getEmbeddedFS returns nil in dev mode — the server uses Vite proxy instead.
func getEmbeddedFS() fs.FS {
	return nil
}
