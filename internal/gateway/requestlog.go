package gateway

// Request-log middleware (ticket #68, ADR-0004): one single-line slog
// record per request with method, route pattern, status, duration_ms and
// trace_id. trace_id comes from the otel trace API request context: filled
// once the OTel middleware is active (ticket #69), empty with telemetry
// off — no OTel SDK lives in this file.

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"
)

// requestLog wraps next so every request emits exactly one log line
// (level=info, msg=request) after the response completes. It reads
// r.Pattern after routing, so the line names the matched route even
// though the mux runs inside the wrapped handler.
func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &requestStatus{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger().Info("request",
			"method", r.Method,
			"route", routePattern(r),
			"status", rec.status,
			"duration_ms", time.Since(start).Seconds()*1000,
			"trace_id", traceID(r.Context()),
		)
	})
}

// requestStatus passes writes through while capturing the final status
// code for the request-log line.
type requestStatus struct {
	http.ResponseWriter

	status int
}

func (r *requestStatus) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// routePattern reports the mux pattern that routed the request with the
// method prefix stripped, so the route attribute stays a pure path
// template (OTel-friendly: method is logged separately). Empty when no
// pattern matched — 404 fallback paths and method mismatches route via
// pattern-less handlers.
func routePattern(r *http.Request) string {
	pat := r.Pattern
	if i := strings.IndexByte(pat, ' '); i >= 0 {
		pat = pat[i+1:]
	}

	return pat
}

// traceID extracts the trace id of the span in ctx via the otel trace
// API; empty when there is no valid span (tracing not wired yet).
func traceID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return ""
	}

	return sc.TraceID().String()
}
