// Event-backbone error counters (ticket #73, ADR-0004): the relay and the
// consumer fail in different ways — relay failures are soft (retried
// in-process, the gateway keeps serving) while consumer failures are fatal
// (RunConsumer returns the error and main stops the gateway). Two counters
// make that distinction queryable in Prometheus/Grafana next to the
// kafka_consumergroup_lag panels.

package events

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// eventMeterName is the instrumentation scope of both counters; the
// collector's Prometheus exporter renders it as the otel_scope_name label.
// Kept short on purpose: the service identity already lives in the
// resource (service.name).
const eventMeterName = "events"

// Attribute values match the slog component= values the gateway already
// logs (cmd/gateway startEventBackbone), so metrics and logs share one
// spelling of the two components.
const (
	attrComponent     = "component"
	componentRelay    = "events-relay"
	componentConsumer = "events-consumer"
)

var (
	// relayErrors counts outbox relay soft failures that are retried
	// in-process (claim, publish, mark): spikes mean Kafka or the outbox
	// store is struggling, serving is not affected.
	//nolint:gochecknoglobals // instrument registry: created once, used from every error path
	relayErrors metric.Int64Counter
	// consumerErrors counts consumer failures that are fatal to the
	// gateway (fetch, commit): every increment ends the process.
	//nolint:gochecknoglobals // instrument registry: created once, used from every error path
	consumerErrors metric.Int64Counter
)

// global meter they bind to is installed later (InitOTel) and upgrades them
//
//nolint:gochecknoinits // instruments must exist before the first error path; the
func init() {
	meter := otel.Meter(eventMeterName)
	var err error

	// On creation errors the metric API still returns a working no-op
	// instrument; the error only explains why data will be dropped.
	relayErrors, err = meter.Int64Counter(
		"events.relay.errors",
		metric.WithDescription(
			"Outbox relay soft failures retried in-process (claim, publish, mark)",
		),
		metric.WithUnit("{error}"),
	)
	if err != nil {
		otel.Handle(err)
	}
	consumerErrors, err = meter.Int64Counter(
		"events.consumer.errors",
		metric.WithDescription("Consumer failures fatal to the gateway process (fetch, commit)"),
		metric.WithUnit("{error}"),
	)
	if err != nil {
		otel.Handle(err)
	}
}

// recordRelayError counts one relay soft failure (the loop keeps retrying).
func recordRelayError(ctx context.Context) {
	relayErrors.Add(ctx, 1, metric.WithAttributes(attribute.String(attrComponent, componentRelay)))
}

// recordConsumerError counts one fatal consumer failure (the gateway exits).
func recordConsumerError(ctx context.Context) {
	consumerErrors.Add(
		ctx,
		1,
		metric.WithAttributes(attribute.String(attrComponent, componentConsumer)),
	)
}
