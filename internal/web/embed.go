//go:build embed

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// getEmbeddedFS returns the embedded web/dist filesystem for production builds.
func getEmbeddedFS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic("embedded dist FS: " + err.Error())
	}
	return sub
}
