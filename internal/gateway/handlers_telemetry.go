// Runtime telemetry config for the SPA (ticket #71, ADR-0004): the gateway
// serves {sentryDsn, otlpEndpoint, sampleRate} from env so the browser
// bundle needs no build-time coordinates — one image, no rebuild per
// environment. An empty DSN is a valid payload: Sentry init stays a no-op
// (#72 owns it); the same graceful reading applies to every field.

package gateway

import (
	"net/http"
	"os"
	"strconv"
)

// TelemetryConfig is the JSON contract the SPA consumes (see the #71/#72
// telemetry-config JSON contract): three fields, exact casing.
type TelemetryConfig struct {
	SentryDsn    string  `json:"sentryDsn"`
	OtlpEndpoint string  `json:"otlpEndpoint"`
	SampleRate   float64 `json:"sampleRate"`
}

// defaultPublicOTLPEndpoint is the browser-reachable collector URL used
// when OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC is unset: the compose obs
// profile exposes the collector on host port 4318.
const defaultPublicOTLPEndpoint = "http://localhost:4318"

// ParseSampleRate parses the OTEL_SAMPLE_RATE env value into the [0, 1]
// head-sampling ratio, falling back to the 1.0 dev default when unset,
// malformed or out of range (ok=false). Callers decide how loudly the
// fallback surfaces: boot-time config warns, the per-request telemetry
// payload stays silent to keep the JSON log stream clean.
func ParseSampleRate(raw string) (float64, bool) {
	if raw == "" {
		return 1.0, false
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f < 0 || f > 1 {
		return 1.0, false
	}

	return f, true
}

// telemetryConfigPayload reads the env-derived telemetry settings.
// Malformed or out-of-range sample rates fall back to 1.0 (dev default),
// matching the backend otelConfig() semantics; silently, because this runs
// per request and a warn would spam the JSON log stream.
func telemetryConfigPayload(getenv func(string) string) TelemetryConfig {
	endpoint := getenv("OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC")
	if endpoint == "" {
		endpoint = defaultPublicOTLPEndpoint
	}
	sampleRate, _ := ParseSampleRate(getenv("OTEL_SAMPLE_RATE"))

	return TelemetryConfig{
		SentryDsn:    getenv("SENTRY_DSN"),
		OtlpEndpoint: endpoint,
		SampleRate:   sampleRate,
	}
}

// handleTelemetryConfig serves GET /telemetry-config.
func (s *Server) handleTelemetryConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, telemetryConfigPayload(os.Getenv))
}
