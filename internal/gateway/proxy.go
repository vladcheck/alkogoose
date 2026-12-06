package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
)

// errBadUpstream wraps the thin-proxy misconfiguration error.
var errBadUpstream = errors.New("gateway: bad upstream")

// MountProxy registers a longest-prefix reverse proxy for /v1/* on the
// Server mux: the thin-gateway mode (ADR-0005). Every match is proxied to
// its upstream untouched (method, path, query, headers, body — including
// the W3C traceparent, so downstream spans join the same trace); unknown
// /v1/* paths get the JSON 404. Telemetry, static and middleware stay on
// the caller: Handler() and MountStatic wrap this mux like any other mode.
func (s *Server) MountProxy(upstreams map[string]string) error {
	type route struct {
		prefix string
		proxy  *httputil.ReverseProxy
	}
	routes := make([]route, 0, len(upstreams))
	for prefix, base := range upstreams {
		target, err := url.Parse(base)
		if err != nil || target.Host == "" {
			return fmt.Errorf("%w: prefix %q base %q", errBadUpstream, prefix, base)
		}
		routes = append(routes, route{prefix, httputil.NewSingleHostReverseProxy(target)})
	}
	slices.SortFunc(routes, func(a, b route) int { return len(b.prefix) - len(a.prefix) })
	notFound := func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "route not found")
	}
	proxyV1 := func(w http.ResponseWriter, r *http.Request) {
		for _, rt := range routes {
			if strings.HasPrefix(r.URL.Path, rt.prefix) {
				rt.proxy.ServeHTTP(w, r)

				return
			}
		}
		notFound(w, r)
	}
	// Method-qualified: a bare "/v1/" overlaps the GET /{rest...}
	// catch-all and the mux panics on registration.
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		s.mux.HandleFunc(method+" /v1/", proxyV1)
	}

	return nil
}
