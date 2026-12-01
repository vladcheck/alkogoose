package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func newReq(t *testing.T, method, target string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	return req
}

func TestMiddlewareAllowsValidBearer(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("s")
	tok, _ := m.SignAccess("u1", []auth.UserRole{auth.BuyerRole})
	var got auth.Claims
	h := m.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := auth.FromContext(r.Context())
		if !ok {
			t.Error("claims missing in context")
		}
		got = c
		w.WriteHeader(http.StatusOK)
	}))
	req := newReq(t, http.MethodGet, "/")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	if got.UserID != "u1" {
		t.Fatalf("UserID=%q", got.UserID)
	}
}

func TestMiddlewareRejects(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("s")
	h := m.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler must not run")
	}))
	for name, hdr := range map[string]string{
		"missing": "",
		"junk":    "Bearer junk",
		"noschem": "Token abc",
	} {
		req := newReq(t, http.MethodGet, "/")
		if hdr != "" {
			req.Header.Set("Authorization", hdr)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: code=%d", name, rec.Code)
		}
	}
}

func TestRequireRole(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("s")
	ok := m.RequireRole(
		auth.AdminRole,
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)
	adminTok, _ := m.SignAccess("a", []auth.UserRole{auth.AdminRole})
	buyerTok, _ := m.SignAccess("b", []auth.UserRole{auth.BuyerRole})
	for name, tc := range map[string]struct {
		tok  string
		want int
	}{
		"admin": {adminTok, http.StatusOK},
		"buyer": {buyerTok, http.StatusForbidden},
		"none":  {"", http.StatusUnauthorized},
	} {
		req := newReq(t, http.MethodGet, "/")
		if tc.tok != "" {
			req.Header.Set("Authorization", "Bearer "+tc.tok)
		}
		rec := httptest.NewRecorder()
		ok.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s: code=%d want %d", name, rec.Code, tc.want)
		}
	}
}

func TestRefreshEdgeCases(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("s")
	_, _, err := m.RotateRefresh("nope")
	if err == nil {
		t.Fatal("unknown refresh must fail")
	}
	r, _ := m.NewRefresh("u")
	m.RevokeFamily("nonexistent-family")
	if _, ok := m.RefreshUserID(r); !ok {
		t.Fatal("unrelated family revoke must not kill token")
	}
	if _, ok := m.FamilyOf("nope"); ok {
		t.Fatal("FamilyOf unknown must be false")
	}
	if fam, ok := m.FamilyOf(r); !ok || fam == "" {
		t.Fatal("FamilyOf must return family")
	}
	m.RevokeRefresh(r)
	if _, ok := m.RefreshUserID(r); ok {
		t.Fatal("revoked must be unknown")
	}
}
