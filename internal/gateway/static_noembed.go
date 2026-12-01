//go:build !embedweb

package gateway

import (
	"io/fs"
	"os"
)

// distFS is nil without the embedweb tag: the SPA bundle is not linked in,
// so MountStatic serves a 404 stub (see static.go).
func staticFS() fs.FS {
	if dir := os.Getenv("ALKO_GOOSE_WEB_DIR"); dir != "" {
		return os.DirFS(dir)
	}

	return nil
}

// StaticFS is the exported accessor for cmd/gateway wiring.
func StaticFS() fs.FS { return staticFS() }
