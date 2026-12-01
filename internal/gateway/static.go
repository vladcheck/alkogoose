package gateway

import (
	"io/fs"
	"net/http"
	"strings"
)

// MountStatic registers the SPA static routes on mux, with api as the
// fallback for the /v1/* namespace:
//
//	GET /assets/ — immutable hashed build assets (Cache-Control: 1 year)
//	/{rest...}   — SPA fallback: serves index.html for unknown non-/v1
//	               paths; /v1/* traffic delegates to api untouched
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
		if strings.HasPrefix(r.URL.Path, "/v1/") || r.URL.Path == "/v1" {
			api.ServeHTTP(w, r)

			return
		}
		if !hasIndex {
			writeErr(w, http.StatusNotFound, "not_found", "frontend not built")

			return
		}
		if r.URL.Path != "/" {
			info, err := fs.Stat(
				fsys,
				strings.TrimPrefix(r.URL.Path, "/"),
			)
			if err == nil &&
				!info.IsDir() {
				http.ServeFileFS(w, r, fsys, strings.TrimPrefix(r.URL.Path, "/"))

				return
			}
		}
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}
