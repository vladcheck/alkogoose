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

// telemetryConfigPayload reads the env-derived telemetry settings.
// Malformed or out-of-range sample rates fall back to 1.0 (dev default),
// matching the backend otelConfig() semantics; silently, because this runs
// per request and a warn would spam the JSON log stream.
func telemetryConfigPayload(getenv func(string) string) TelemetryConfig {
	endpoint := getenv("OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC")
	if endpoint == "" {
		endpoint = defaultPublicOTLPEndpoint
	}
	sampleRate := 1.0
	if raw := getenv("OTEL_SAMPLE_RATE"); raw != "" {
		f, err := strconv.ParseFloat(raw, 64)
		if err == nil && f >= 0 && f <= 1 {
			sampleRate = f
		}
	}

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
