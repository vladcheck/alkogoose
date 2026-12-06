// OTel wiring contract (ticket #69, ADR-0004): telemetry is contractually
// optional — with the OTLP endpoint pointing at a closed port the gateway
// still boots and serves 200s without timeouts, spans stay sampled (their
// export drops in the background), and an incoming W3C traceparent joins
// the browser trace so the request-log trace_id matches it.

package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
	"go.opentelemetry.io/otel"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// deadEndpoint is a closed localhost port: instant connection refusal, the
// same failure mode an absent collector produces (never a blackhole hang).
const deadEndpoint = "http://127.0.0.1:1"

// otelGlobalMu serializes tests that swap or depend on the package-global
// otel hooks (tracer/meter providers, propagator): t.Parallel() starts
// them together, but the hooks are process-wide state, so a noop-reset
// cleanup racing a sibling's real provider turns trace_id expectations
// into coin flips.
var otelGlobalMu sync.Mutex //nolint:gochecknoglobals // guards the process-wide otel hooks across tests

// resetOTelGlobals puts the package-global otel hooks back to the noop
// default so later tests in this binary keep their no-telemetry
// expectations (trace_id empty without an injected span).
func resetOTelGlobals() {
	otel.SetTracerProvider(tracenoop.NewTracerProvider())
	otel.SetMeterProvider(metricnoop.NewMeterProvider())
}

func TestGatewayServesWithCollectorDown(t *testing.T) {
	t.Parallel()
	otelGlobalMu.Lock()
	t.Cleanup(otelGlobalMu.Unlock)

	shutdown, err := InitOTel(context.Background(), OTelConfig{
		Endpoint:       deadEndpoint,
		SampleRate:     1,
		ServiceName:    "spo-alkogoose-gateway-test",
		RuntimeMetrics: true,
	})
	if err != nil {
		t.Fatalf("InitOTel with unreachable endpoint: %v", err)
	}
	t.Cleanup(func() {
		// Flush against the dead port fails by design; bound it so the
		// exporter's retry loop cannot stall the test binary.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = shutdown(shutdownCtx)
		resetOTelGlobals()
	})

	var logs bytes.Buffer
	s := New(store.NewMemory(), auth.NewManager("testsecret"), "whsecret")
	s.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	// The server's own client (plus a hard timeout) turns "exporter blocked
	// the request path" into a failing request instead of a hung test.
	client := ts.Client()
	client.Timeout = 5 * time.Second
	for i := range 5 {
		req, reqErr := http.NewRequestWithContext(
			t.Context(), http.MethodGet, ts.URL+"/v1/catalog", nil)
		if reqErr != nil {
			t.Fatalf("request %d: build request: %v", i, reqErr)
		}
		start := time.Now()
		resp, reqErr := client.Do(req)
		if reqErr != nil {
			t.Fatalf("request %d: gateway must serve with collector down: %v", i, reqErr)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: status = %d, want %d", i, resp.StatusCode, http.StatusOK)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("request %d took %s: exporter must never block the request path", i, elapsed)
		}
	}

	// Telemetry itself stays alive: spans are sampled locally (the request
	// log carries a real trace id) even though their export fails silently.
	line := strings.TrimSpace(logs.String())
	if line == "" {
		t.Fatal("no request log line emitted")
	}
	var m map[string]any
	err = json.Unmarshal([]byte(strings.Split(line, "\n")[0]), &m)
	if err != nil {
		t.Fatalf("log line is not JSON: %v (%q)", err, line)
	}
	if m["trace_id"] == "" || m["trace_id"] == nil {
		t.Fatalf(
			"trace_id = %v, want a sampled trace id while OTel middleware is active",
			m["trace_id"],
		)
	}
}

func TestIncomingTraceparentJoinsGatewayTrace(t *testing.T) {
	t.Parallel()
	otelGlobalMu.Lock()
	t.Cleanup(func() {
		resetOTelGlobals()
		otelGlobalMu.Unlock()
	})

	// The future browser path (ADR-0004): the SPA propagates W3C
	// traceparent and the gateway's span must join that trace — the
	// request-log trace_id equals the incoming one even with the noop
	// provider (extraction is middleware behavior, not SDK behavior).
	// The W3C propagator is installed here so the test does not depend on
	// which parallel sibling last touched the global otel hooks.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))

	var logs bytes.Buffer
	s := New(store.NewMemory(), auth.NewManager("testsecret"), "whsecret")
	s.Logger = slog.New(slog.NewJSONHandler(&logs, nil))

	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/v1/catalog", nil)
	req.Header.Set("Traceparent", "00-0102030405060708090a0b0c0d0e0f10-0102030405060708-01")
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)

	line := strings.TrimSpace(logs.String())
	if line == "" {
		t.Fatal("no request log line emitted")
	}
	var m map[string]any
	err := json.Unmarshal([]byte(line), &m)
	if err != nil {
		t.Fatalf("log line is not JSON: %v (%q)", err, line)
	}
	if m["trace_id"] != "0102030405060708090a0b0c0d0e0f10" {
		t.Fatalf("trace_id = %v, want the incoming traceparent's trace id", m["trace_id"])
	}
}

func TestInitOTelDisabledAndInvalid(t *testing.T) {
	t.Parallel()

	shutdown, err := InitOTel(context.Background(), OTelConfig{
		Endpoint:       "",
		SampleRate:     0,
		ServiceName:    "",
		RuntimeMetrics: false,
	})
	if err != nil {
		t.Fatalf("empty endpoint must disable telemetry, got error: %v", err)
	}
	shutdownErr := shutdown(context.Background())
	if shutdownErr != nil {
		t.Fatalf("disabled shutdown must be a no-op, got %v", shutdownErr)
	}

	_, err = InitOTel(context.Background(), OTelConfig{
		Endpoint:       "not-a-url",
		SampleRate:     0,
		ServiceName:    "",
		RuntimeMetrics: false,
	})
	if err == nil {
		t.Fatal("malformed endpoint must return an error")
	}
	_, err = InitOTel(context.Background(), OTelConfig{
		Endpoint:       "ftp://localhost:4318",
		SampleRate:     0,
		ServiceName:    "",
		RuntimeMetrics: false,
	})
	if err == nil {
		t.Fatal("non-http scheme must return an error")
	}
}

func TestRouteSpanName(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/v1/cart/42", nil)
	r.Pattern = "GET /v1/cart/{shopID}"
	if got := routeSpanName("gateway", r); got != "/v1/cart/{shopID}" {
		t.Errorf("routeSpanName with pattern = %q, want route only", got)
	}
	r.Pattern = ""
	if got := routeSpanName("gateway", r); got != "gateway" {
		t.Errorf("routeSpanName without pattern = %q, want operation", got)
	}
}
