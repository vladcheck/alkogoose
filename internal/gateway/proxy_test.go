package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func TestMountProxy(t *testing.T) {
	t.Parallel()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream-Path", r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(upstream.Close)

	s := NewWithGroups(nil, auth.NewManager(""), "", 0)
	err := s.MountProxy(map[string]string{"/v1/auth": upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()

	proxied := httptest.NewRecorder()
	h.ServeHTTP(
		proxied,
		httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/login", nil),
	)
	if proxied.Code != http.StatusTeapot {
		t.Fatalf("proxied status = %d, want 418", proxied.Code)
	}
	if got := proxied.Header().Get("X-Upstream-Path"); got != "/v1/auth/login" {
		t.Fatalf("upstream path = %q, want /v1/auth/login", got)
	}

	miss := httptest.NewRecorder()
	h.ServeHTTP(miss, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/nope", nil))
	if miss.Code != http.StatusNotFound {
		t.Fatalf("unknown status = %d, want 404", miss.Code)
	}
	var body map[string]string
	err = json.Unmarshal(miss.Body.Bytes(), &body)
	if err != nil || body["code"] != "not_found" {
		t.Fatalf("unknown body = %q, want JSON not_found", miss.Body.String())
	}
}

func TestMountProxyBadUpstream(t *testing.T) {
	t.Parallel()
	s := NewWithGroups(nil, auth.NewManager(""), "", 0)
	err := s.MountProxy(map[string]string{"/v1/auth": "://bad"})
	if err == nil {
		t.Fatal("expected error for bad upstream URL")
	}
}
