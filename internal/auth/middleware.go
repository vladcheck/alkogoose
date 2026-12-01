package auth

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// contextKey is the private key type for request-scoped claims.
type contextKey struct{}

// FromContext returns the authenticated Claims, if present.
func FromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(contextKey{}).(Claims)

	return c, ok
}

// RequireAuth is middleware that enforces a valid bearer access token.
// Expired/invalid tokens yield 401 with the JSON error envelope, never 500.
func (m *Manager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		tok, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || tok == "" {
			writeUnauthorized(w)

			return
		}
		c, err := m.ParseAccess(tok)
		if err != nil {
			writeUnauthorized(w)

			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, c)))
	})
}

// RequireRole enforces that the authenticated caller holds a role.
func (m *Manager) RequireRole(role UserRole, next http.Handler) http.Handler {
	return m.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := FromContext(r.Context())
		if slices.Contains(c.Roles, role) {
			next.ServeHTTP(w, r)

			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		// Headers already written; nothing useful can be done mid-body.
		_, _ = w.Write([]byte(`{"code":"forbidden","message":"admin role required"}`))
	}))
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	// Headers already written; nothing useful can be done mid-body.
	_, _ = w.Write([]byte(`{"code":"unauthorized","message":"invalid or expired token"}`))
}
