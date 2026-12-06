package gateway

// Request-log middleware contract (ticket #68): every request through
// Handler() emits exactly one slog JSON line with level=info, msg=request,
// method, route pattern, status, duration_ms and trace_id (empty until
// tracing exists). The logger is injected via Server.Logger so these tests
// capture the wire JSON without mutating global slog state.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
	"go.opentelemetry.io/otel/trace"
)

// newLoggedTestServer builds a memory-store Server whose logs go to buf.
func newLoggedTestServer(t *testing.T) (*Server, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	s := New(store.NewMemory(), auth.NewManager("testsecret"), "whsecret")
	s.Logger = slog.New(slog.NewJSONHandler(&buf, nil))

	return s, &buf
}

// singleLogLine fails unless buf holds exactly one JSON object line.
func singleLogLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	out := strings.TrimSpace(buf.String())
	if out == "" {
		t.Fatal("no log line emitted")
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 1 {
		t.Fatalf("want exactly one log line per request, got %d: %q", len(lines), out)
	}
	var m map[string]any
	err := json.Unmarshal([]byte(lines[0]), &m)
	if err != nil {
		t.Fatalf("log line is not JSON: %v (%q)", err, lines[0])
	}

	return m
}

func TestRequestLogOneJSONLine(t *testing.T) {
	t.Parallel()
	// Asserts trace_id == "" under the default noop tracer provider: the
	// OTel tests swap the global hooks, so this expectation must not run
	// inside their mutation window (otel_test.go's otelGlobalMu).
	otelGlobalMu.Lock()
	t.Cleanup(otelGlobalMu.Unlock)

	s, buf := newLoggedTestServer(t)

	req := newReq(t, http.MethodGet, "/v1/catalog", nil)
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)

	m := singleLogLine(t, buf)
	if m["level"] != "INFO" {
		t.Errorf("level = %v, want INFO", m["level"])
	}
	if m["msg"] != "request" {
		t.Errorf("msg = %v, want request", m["msg"])
	}
	if m["method"] != http.MethodGet {
		t.Errorf("method = %v, want GET", m["method"])
	}
	if m["route"] != "/v1/catalog" {
		t.Errorf("route = %v, want /v1/catalog", m["route"])
	}
	if m["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v, want %d", m["status"], http.StatusOK)
	}
	if _, ok := m["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms missing or not numeric: %v", m["duration_ms"])
	}
	if m["trace_id"] != "" {
		t.Errorf("trace_id = %v, want empty string without a span", m["trace_id"])
	}
}

func TestRequestLogMethodMismatch(t *testing.T) {
	t.Parallel()
	s, buf := newLoggedTestServer(t)

	// GET /v1/catalog is registered; PUT mismatches the method and the mux
	// answers 405 (converted to JSON by Handler). No pattern matches, so
	// route is empty — exactly one line still lands on the wire.
	req := newReq(t, http.MethodPut, "/v1/catalog", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	m := singleLogLine(t, buf)
	if m["status"] != float64(http.StatusMethodNotAllowed) {
		t.Errorf("status = %v, want %d", m["status"], http.StatusMethodNotAllowed)
	}
	if m["method"] != http.MethodPut {
		t.Errorf("method = %v, want PUT", m["method"])
	}
	if m["route"] != "" {
		t.Errorf("route = %v, want empty (no pattern matched a method mismatch)", m["route"])
	}
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("response code = %d, want 405", rec.Code)
	}
}

func TestRequestLogRoutePattern(t *testing.T) {
	t.Parallel()
	s, buf := newLoggedTestServer(t)

	// Unknown /v1 path falls into the JSON-404 catch-all; the log line
	// must name the routing pattern, not the concrete path.
	req := newReq(t, http.MethodGet, "/v1/definitely/not/registered", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	m := singleLogLine(t, buf)
	if m["status"] != float64(http.StatusNotFound) {
		t.Errorf("status = %v, want %d", m["status"], http.StatusNotFound)
	}
	if m["route"] != "/{rest...}" {
		t.Errorf("route = %v, want /{rest...}", m["route"])
	}
}

func TestRequestLogTraceIDFromContext(t *testing.T) {
	t.Parallel()
	s, buf := newLoggedTestServer(t)

	tid, err := trace.TraceIDFromHex("0102030405060708090a0b0c0d0e0f10")
	if err != nil {
		t.Fatal(err)
	}
	sid, err := trace.SpanIDFromHex("0102030405060708")
	if err != nil {
		t.Fatal(err)
	}
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
		TraceState: trace.TraceState{},
		Remote:     false,
	})

	req := newReq(t, http.MethodGet, "/v1/catalog", nil)
	req = req.WithContext(trace.ContextWithSpanContext(req.Context(), sc))
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)

	m := singleLogLine(t, buf)
	if m["trace_id"] != tid.String() {
		t.Errorf("trace_id = %v, want %s", m["trace_id"], tid.String())
	}
}
