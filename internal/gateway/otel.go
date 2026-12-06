// OTel SDK bootstrap for the gateway (ticket #69, ADR-0004): one OTLP/HTTP
// channel carries traces and metrics to the collector. Telemetry is
// contractually optional — exporters are lazy and every processor batches,
// so an unreachable endpoint neither blocks boot nor the request path:
// batches drop after bounded retries and export failures surface only as
// slog warns.

package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdkresource "go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

// otelMetricsInterval keeps the SDK-side push cadence aligned with the
// Prometheus scrape (15s) so dashboards update every scrape at most once.
const otelMetricsInterval = 15 * time.Second

// OTelConfig is the opt-in telemetry configuration (ADR-0004).
type OTelConfig struct {
	// Endpoint is the OTLP/HTTP base URL, e.g. http://localhost:4318 on
	// the host, http://otel-collector:4318 in compose. Empty disables
	// telemetry entirely (the SDK never loads).
	Endpoint string
	// SampleRate head-samples gateway-rooted traces the
	// parentbased_traceidratio way: remote-sampled parents (browser spans)
	// always keep their sampled flag, gateway roots sample by ratio.
	SampleRate float64
	// ServiceName becomes the service.name resource attribute — Tempo's
	// service picker and Prometheus' job label derive from it.
	ServiceName string
	// RuntimeMetrics enables go.* runtime series (heap, goroutines, GC).
	RuntimeMetrics bool
}

// clampUnitRate limits the configured sample ratio to [0, 1]: out-of-range
// env values must not panic TraceIDRatioBased (which rejects them).
func clampUnitRate(r float64) float64 {
	return math.Min(1, math.Max(0, r))
}

// InitOTel boots tracer and meter providers onto the global otel hooks and
// returns a shutdown func that flushes both pipelines (always non-nil and
// safe to call). It fails only on a malformed endpoint or an exporter
// misconfiguration — never because the endpoint is unreachable: OTLP/HTTP
// exporters dial lazily, so a dead collector costs only dropped batches.
func InitOTel(ctx context.Context, cfg OTelConfig) (func(context.Context) error, error) {
	if cfg.Endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	host, path, insecure, err := splitOTLPEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	traceExp, err := otlptracehttp.New(ctx, otlpHTTPTraceOptions(host, path, insecure)...)
	if err != nil {
		return nil, fmt.Errorf("trace exporter: %w", err)
	}
	meterExp, err := otlpmetrichttp.New(ctx, otlpHTTPMetricOptions(host, path, insecure)...)
	if err != nil {
		return nil, fmt.Errorf("metric exporter: %w", err)
	}

	res := sdkresource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(cfg.ServiceName))
	tp := sdktrace.NewTracerProvider(
		// Batching is the graceful-degradation contract: exports run in a
		// background goroutine, requests never wait on the collector.
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithSampler(
			sdktrace.ParentBased(sdktrace.TraceIDRatioBased(clampUnitRate(cfg.SampleRate))),
		),
		sdktrace.WithResource(res),
	)
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(
			sdkmetric.NewPeriodicReader(meterExp, sdkmetric.WithInterval(otelMetricsInterval)),
		),
		sdkmetric.WithResource(res),
	)
	if cfg.RuntimeMetrics {
		// Bound to this provider explicitly: runtime.Start() defaults to
		// otel.GetMeterProvider() at call time, so ordering against the
		// global hooks must not decide whether go.* series exist. Failure
		// to start only loses go.* series, never requests — warn and keep
		// serving.
		rtErr := runtime.Start(runtime.WithMeterProvider(mp))
		if rtErr != nil {
			slog.Default().Warn("runtime metrics disabled", "reason", rtErr)
		}
	}

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))
	// Exporter retries are bounded (max 1 min per batch); route the
	// remaining failures into the JSON log stream instead of raw stderr.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		slog.Default().Warn("otel export failed", "error", err)
	}))

	return func(shutdownCtx context.Context) error {
		return errors.Join(tp.Shutdown(shutdownCtx), mp.Shutdown(shutdownCtx))
	}, nil
}

// routeSpanName names each span after the matched mux route once routing
// finished ("GET /v1/cart/{shopID}" → "/v1/cart/{shopID}"), falling back to
// the operation name before routing. Low-cardinality names keep Tempo's
// service graph and span search useful; the same string feeds the
// http.route metric attribute via otelhttp's own extraction.
func routeSpanName(operation string, r *http.Request) string {
	if r.Pattern == "" {
		return operation
	}
	if i := strings.IndexByte(r.Pattern, ' '); i >= 0 {
		return r.Pattern[i+1:]
	}

	return r.Pattern
}

// errOTLPScheme marks an OTLP endpoint whose URL scheme is not http(s):
// only plain-http (insecure) and https transports are supported.
var errOTLPScheme = errors.New("OTLP endpoint scheme must be http or https")

// splitOTLPEndpoint splits an OTLP/HTTP base URL into exporter options
// parts: host:port, optional URL path, and the insecure flag (plain http).
func splitOTLPEndpoint(raw string) (string, string, bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", false, fmt.Errorf("parse OTLP endpoint %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", false, fmt.Errorf("%w: %q", errOTLPScheme, raw)
	}
	path := u.Path
	if path == "/" {
		path = ""
	}

	return u.Host, path, u.Scheme == "http", nil
}

func otlpHTTPTraceOptions(host, path string, insecure bool) []otlptracehttp.Option {
	opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(host)}
	if path != "" {
		opts = append(opts, otlptracehttp.WithURLPath(path))
	}
	if insecure {
		opts = append(opts, otlptracehttp.WithInsecure())
	}

	return opts
}

func otlpHTTPMetricOptions(host, path string, insecure bool) []otlpmetrichttp.Option {
	opts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(host)}
	if path != "" {
		opts = append(opts, otlpmetrichttp.WithURLPath(path))
	}
	if insecure {
		opts = append(opts, otlpmetrichttp.WithInsecure())
	}

	return opts
}
