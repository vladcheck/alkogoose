package gateway

import (
	"bytes"
	"io/fs"
	"net/http"
	"strings"
)

// MountStatic registers the SPA static routes on mux, with api as the
// fallback for the /v1/* and /telemetry-config namespaces:
//
//	GET /assets/ — immutable hashed build assets (Cache-Control: 1 year)
//	/{rest...}   — SPA fallback: serves index.html for unknown non-API
//	               paths; /v1/* and /telemetry-config delegate to api
//	               untouched
//
// The SPA bundle comes from staticFS(), which is build-tag split:
//   - embedweb tag: embedded copy of web/dist (see static_embed.go)
//   - default: nil, unless ALKO_GOOSE_WEB_DIR points at a dist dir
//     (see static_noembed.go)
//
// The /v1/* API namespace is never shadowed: unknown /v1 paths reach the
// API handler, which keeps its JSON 404 (registered in routes()).
func MountStatic(mux *http.ServeMux, fsys fs.FS, api http.Handler) {
	if fsys != nil {
		_, err := fs.Stat(fsys, "assets")
		if err == nil {
			fileServer := http.FileServer(http.FS(fsys))
			mux.Handle(
				"GET /assets/",
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					fileServer.ServeHTTP(w, r)
				}),
			)
		}
	}

	hasIndex := false
	if fsys != nil {
		_, err := fs.Stat(fsys, "index.html")
		if err == nil {
			hasIndex = true
		}
	}

	mux.HandleFunc("/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		if apiNamespace(r.URL.Path) {
			api.ServeHTTP(w, r)

			return
		}
		if !hasIndex {
			writeErr(w, http.StatusNotFound, "not_found", "frontend not built")

			return
		}
		if r.URL.Path != "/" && serveStaticFile(w, r, fsys, strings.TrimPrefix(r.URL.Path, "/")) {
			return
		}
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}

// apiNamespace reports whether the path belongs to the API namespaces the
// SPA fallback must never shadow: /v1/* (BFF handlers) and
// /telemetry-config (env-derived runtime config for the SPA, ticket #71).
func apiNamespace(path string) bool {
	return path == "/telemetry-config" ||
		strings.HasPrefix(path, "/v1/") || path == "/v1"
}

// serveStaticFile serves the file at name from fsys, reporting whether it
// did. Any failure (invalid path, stat error, directory, read error) falls
// through so the caller can serve the SPA fallback instead.
//
// fs.ValidPath rejects traversal ("..", leading "/"); io/fs names cannot
// escape the FS root, so this only serves files inside fsys.
func serveStaticFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	info, err := fs.Stat(fsys, name)
	if err != nil || info.IsDir() {
		return false
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return false
	}
	http.ServeContent(w, r, name, info.ModTime(), bytes.NewReader(data))

	return true
}
