package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<html><head><title>Алкогусь — витрина</title></head></html>"),
			Mode: 0, ModTime: time.Time{}, Sys: nil,
		},
		"assets/app.js": &fstest.MapFile{
			Data: []byte("console.log(1)"), Mode: 0, ModTime: time.Time{}, Sys: nil,
		},
	}
}

func newReq(t *testing.T, method, target string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, target, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	return req
}

func apiStub() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/catalog", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("GET /telemetry-config", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("GET /{rest...}", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "route not found")
	})

	return mux
}

// noembed behaviour (nil FS): JSON 404 with "frontend not built",
// while /v1/* still delegates to the API handler.
func TestMountStaticNoembed(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	MountStatic(mux, nil, apiStub())

	for _, path := range []string{"/", "/product/123", "/vibe"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, newReq(t, http.MethodGet, path, nil))
		res := rec.Result()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s: got %d, want 404", path, res.StatusCode)
		}
		body, _ := io.ReadAll(res.Body)
		if !strings.Contains(string(body), "frontend not built") {
			t.Fatalf("GET %s: body %q missing stub message", path, body)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/v1/nope", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(body), "route not found") {
		t.Fatalf("GET /v1/nope: body %q missing api 404", body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/v1/catalog", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/catalog: got %d", rec.Code)
	}

	// /telemetry-config belongs to the API namespace too: the SPA fallback
	// must not shadow it with index.html (ticket #71 regression).
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/telemetry-config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /telemetry-config: got %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestMountStaticSPA(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	MountStatic(mux, testFS(), apiStub())

	// / serves index.html.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET /: content-type %q", ct)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(body), "Алкогусь") {
		t.Fatalf("GET /: body %q missing title", body)
	}

	// Unknown non-/v1 path falls back to index.html (SPA routing).
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/product/whatever", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /product/whatever: got %d", rec.Code)
	}
	fb, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(fb), "Алкогусь") {
		t.Fatalf("SPA fallback body %q missing title", fb)
	}

	// /assets/* serves with immutable cache header.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /assets/app.js: got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("assets cache-control %q missing immutable", cc)
	}

	// /v1 unknown paths still JSON 404 via the API handler.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, newReq(t, http.MethodGet, "/v1/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /v1/nope: got %d", rec.Code)
	}
	vb, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(vb), "route not found") {
		t.Fatalf("GET /v1/nope: body %q", vb)
	}
}
