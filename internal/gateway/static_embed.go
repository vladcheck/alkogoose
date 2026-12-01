//go:build embedweb

package gateway

import (
	"embed"
	"io/fs"
)

// distFS is the production SPA bundle. web/dist is copied into this
// package at Docker build time (see Dockerfile webbuild stage).
//
//go:embed all:dist
var distFS embed.FS

// staticFS returns the embedded SPA bundle as an fs.FS rooted at dist/.
func staticFS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return distFS
	}
	return sub
}

// StaticFS is the exported accessor for cmd/gateway wiring.
func StaticFS() fs.FS {
	return staticFS()
}
