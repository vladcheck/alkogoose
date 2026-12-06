package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTelemetryConfigDefaults(t *testing.T) {
	t.Parallel()
	payload := telemetryConfigPayload(func(string) string { return "" })
	if payload.SentryDsn != "" {
		t.Errorf("SentryDsn = %q, want empty", payload.SentryDsn)
	}
	if payload.OtlpEndpoint != "http://localhost:4318" {
		t.Errorf("OtlpEndpoint = %q, want default http://localhost:4318", payload.OtlpEndpoint)
	}
	if payload.SampleRate != 1.0 {
		t.Errorf("SampleRate = %v, want 1.0", payload.SampleRate)
	}
}

func TestTelemetryConfigFromEnv(t *testing.T) {
	t.Parallel()
	payload := telemetryConfigPayload(func(key string) string {
		switch key {
		case "SENTRY_DSN":
			return "https://key@sentry.example/1"
		case "OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC":
			return "http://collector.lan:4318"
		case "OTEL_SAMPLE_RATE":
			return "0.25"

		default:
			return ""
		}
	})
	if payload.SentryDsn != "https://key@sentry.example/1" {
		t.Errorf("SentryDsn = %q", payload.SentryDsn)
	}
	if payload.OtlpEndpoint != "http://collector.lan:4318" {
		t.Errorf("OtlpEndpoint = %q", payload.OtlpEndpoint)
	}
	if payload.SampleRate != 0.25 {
		t.Errorf("SampleRate = %v, want 0.25", payload.SampleRate)
	}
}

func TestTelemetryConfigSampleRateFallbacks(t *testing.T) {
	t.Parallel()
	cases := map[string]float64{
		"":     1.0,
		"nope": 1.0,
		"-1":   1.0,
		"1.5":  1.0,
		"0":    0,
		"1":    1,
	}
	for raw, want := range cases {
		payload := telemetryConfigPayload(func(string) string { return raw })
		if payload.SampleRate != want {
			t.Errorf("OTEL_SAMPLE_RATE %q: SampleRate = %v, want %v", raw, payload.SampleRate, want)
		}
	}
}

func TestTelemetryConfigRouteDefaults(t *testing.T) {
	t.Setenv("SENTRY_DSN", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC", "")
	t.Setenv("OTEL_SAMPLE_RATE", "")
	rec := doReq(t, newTestServer(), http.MethodGet, "/telemetry-config", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /telemetry-config code=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	err := json.Unmarshal(rec.Body.Bytes(), &payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) != 3 {
		t.Fatalf("payload keys = %v, want exactly sentryDsn/otlpEndpoint/sampleRate", payload)
	}
	if payload["sentryDsn"] != "" {
		t.Errorf("sentryDsn = %v, want empty string tolerated", payload["sentryDsn"])
	}
	if payload["otlpEndpoint"] != "http://localhost:4318" {
		t.Errorf("otlpEndpoint = %v", payload["otlpEndpoint"])
	}
	if payload["sampleRate"] != 1.0 {
		t.Errorf("sampleRate = %v, want 1.0", payload["sampleRate"])
	}
}

func TestTelemetryConfigRouteEnvDerived(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC", "http://collector.lan:4318")
	t.Setenv("OTEL_SAMPLE_RATE", "0.5")
	rec := doReq(t, newTestServer(), http.MethodGet, "/telemetry-config", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /telemetry-config code=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload TelemetryConfig
	err := json.Unmarshal(rec.Body.Bytes(), &payload)
	if err != nil {
		t.Fatal(err)
	}
	if payload.OtlpEndpoint != "http://collector.lan:4318" {
		t.Errorf("OtlpEndpoint = %q", payload.OtlpEndpoint)
	}
	if payload.SampleRate != 0.5 {
		t.Errorf("SampleRate = %v, want 0.5", payload.SampleRate)
	}
}

func TestParseSampleRate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want float64
		ok   bool
	}{
		{"", 1.0, false},
		{"0.5", 0.5, true},
		{"1", 1.0, true},
		{"0", 0.0, true},
		{"abc", 1.0, false},
		{"-0.1", 1.0, false},
		{"1.5", 1.0, false},
	}
	for _, tc := range cases {
		got, ok := ParseSampleRate(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf(
				"ParseSampleRate(%q) = (%v, %v), want (%v, %v)",
				tc.raw,
				got,
				ok,
				tc.want,
				tc.ok,
			)
		}
	}
}
