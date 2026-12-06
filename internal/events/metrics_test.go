package events

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// previousProvider keeps the provider that was active before the swap so
// TestMain can restore it.
//
//nolint:gochecknoglobals // the global OTel meter provider is process-wide state by definition
var previousProvider = otel.GetMeterProvider()

// errorCounter is the package-wide in-memory collector for the error-counter
// assertions. It is installed once (before any test runs), not per test: the
// otel global delegator re-binds the init-created package counters on the
// FIRST SetMeterProvider only, so a per-test swap would leave one test's
// increments bound to the previous provider. Safe for the parallel tests in
// this package: paused parallel tests do not execute between sequential
// tests, and after these tests finish the reader merely buffers any stray
// increments without exporting anywhere.
//
//nolint:gochecknoglobals // must be installed before any test triggers an error path
var errorCounter = func() *metric.ManualReader {
	reader := metric.NewManualReader()
	otel.SetMeterProvider(metric.NewMeterProvider(metric.WithReader(reader)))

	return reader
}()

// TestMain runs the suite against the swapped provider, then restores it.
func TestMain(m *testing.M) {
	code := m.Run()
	otel.SetMeterProvider(previousProvider)
	os.Exit(code)
}

// valueOf collects the named counter, asserting it produced exactly one
// cumulative datapoint, and returns its value and attributes.
func valueOf(t *testing.T, name string) (int64, attribute.Set) {
	t.Helper()
	var rm metricdata.ResourceMetrics
	collectErr := errorCounter.Collect(context.Background(), &rm)
	if collectErr != nil {
		t.Fatalf("collect %s: %v", name, collectErr)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("%s: got %T, want metricdata.Sum[int64]", name, m.Data)
			}
			if len(sum.DataPoints) != 1 {
				t.Fatalf("%s: %d datapoints, want 1", name, len(sum.DataPoints))
			}

			return sum.DataPoints[0].Value, sum.DataPoints[0].Attributes
		}
	}
	t.Fatalf("counter %s not collected (telemetry wiring broken)", name)

	return 0, attribute.Set{}
}

// Fake-failure sentinels (err113 forbids inline errors.New even in tests).
var (
	errTestFetchFailed  = errors.New("fetch failed")
	errTestCommitFailed = errors.New("commit failed")
	errTestInsertFailed = errors.New("audit insert failed")
)

// claimFailSource is an OutboxSource whose claims always fail: one
// relayCycle call takes exactly one recordRelayError plus a backoff pause.
type claimFailSource struct{}

func (claimFailSource) ClaimOutboxBatch(context.Context, int) ([]OutboxRecord, error) {
	return nil, errTestBrokerDown
}

func (claimFailSource) MarkOutboxPublished(context.Context, []int64) error { return nil }

// TestRelayErrorCounters covers every relay soft-fail path that feeds
// events.relay.errors: claim, publish and mark failures.
//
//nolint:paralleltest // swaps the global meter provider; concurrent tests would interleave increments under it
func TestRelayErrorCounters(t *testing.T) {
	ctx := context.Background()
	row := OutboxRecord{
		ID:        1,
		OrderID:   "123e4567-e89b-12d3-a456-426614174000",
		Event:     EventOrderCreated,
		Payload:   testPayload("123e4567-e89b-12d3-a456-426614174000", EventOrderCreated),
		CreatedAt: time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
	}

	// Claim failure: recorded, cycle backs off.
	_, _ = relayCycle(
		ctx,
		claimFailSource{},
		&fakePublisher{
			mu:    sync.Mutex{},
			evs:   nil,
			calls: 0,
			err:   nil,
		},
		testLogger(),
		relayBaseBackoff,
	)
	// Publish failure: recorded, row stays unmarked.
	_, _ = relayCycle(
		ctx,
		&fakeSource{
			mu:       sync.Mutex{},
			rows:     []OutboxRecord{row},
			marked:   nil,
			claims:   0,
			markErrs: 0,
		},
		&fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: errTestBrokerDown},
		testLogger(),
		relayBaseBackoff,
	)
	// Mark failure: recorded, batch will be republished next claim.
	_, _ = relayCycle(
		ctx,
		&fakeSource{
			mu:       sync.Mutex{},
			rows:     []OutboxRecord{row},
			marked:   nil,
			claims:   0,
			markErrs: 1,
		},
		&fakePublisher{
			mu:    sync.Mutex{},
			evs:   nil,
			calls: 0,
			err:   nil,
		},
		testLogger(),
		relayBaseBackoff,
	)

	v, attrs := valueOf(t, "events.relay.errors")
	if v != 3 {
		t.Fatalf("events.relay.errors = %d, want 3 (claim+publish+mark)", v)
	}
	component, ok := attrs.Value(attribute.Key(attrComponent))
	if !ok || component.AsString() != componentRelay {
		t.Fatalf("component attr = %q ok=%v, want %q", component.AsString(), ok, componentRelay)
	}
}

// fetchErrReader fails the first fetch with a non-ctx error: fatal to
// RunConsumer. Afterwards it only blocks, mirroring a dead broker.
type fetchErrReader struct {
	err  error
	once sync.Once
	done chan struct{}
}

func newFetchErrReader(err error) *fetchErrReader {
	return &fetchErrReader{err: err, once: sync.Once{}, done: make(chan struct{})}
}

func (r *fetchErrReader) FetchMessage(ctx context.Context) (Message, error) {
	r.once.Do(func() { close(r.done) })

	return Message{}, r.err
}

func (r *fetchErrReader) CommitMessages(context.Context, ...Message) error { return nil }

func (r *fetchErrReader) Close() error { return nil }

// poisonCommitReader hands out one poison message, then blocks; commits fail.
type poisonCommitReader struct {
	msg  Message
	once sync.Once
	done chan struct{}
}

func newPoisonCommitReader(raw []byte) *poisonCommitReader {
	return &poisonCommitReader{
		msg:  Message{Topic: TopicOrders, Partition: 0, Offset: 3, Value: raw},
		once: sync.Once{},
		done: make(chan struct{}),
	}
}

func (r *poisonCommitReader) FetchMessage(ctx context.Context) (Message, error) {
	r.once.Do(func() { close(r.done) })
	select {
	case <-ctx.Done():

		return Message{}, ctx.Err()
	default:
	}

	return r.msg, nil
}

func (r *poisonCommitReader) CommitMessages(context.Context, ...Message) error {
	return errTestCommitFailed
}

func (r *poisonCommitReader) Close() error { return nil }

// failingAuditRepo fails every insert: feeds the consumer's soft retry path.
type failingAuditRepo struct{}

func (failingAuditRepo) InsertAudit(context.Context, AuditRecord) (bool, error) {
	return false, errTestInsertFailed
}

// TestConsumerErrorCounters covers the fatal consumer paths that feed
// events.consumer.errors, and asserts the soft insert-retry path is NOT
// counted there (it retries in-process instead of stopping the gateway).
//
//nolint:paralleltest // shares the provider swap with TestRelayErrorCounters; see there
func TestConsumerErrorCounters(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// Fetch failure: RunConsumer returns the error (gateway stops).
	err := RunConsumer(ctx, newFetchErrReader(errTestFetchFailed), newMemoryAuditRepo(), logger)
	if err == nil || !errors.Is(err, errTestFetchFailed) {
		t.Fatalf("RunConsumer fetch error: got %v, want wrapped %v", err, errTestFetchFailed)
	}

	// Poison-commit failure: fatal too.
	poison := newPoisonCommitReader([]byte("{bogus"))
	err = RunConsumer(ctx, poison, newMemoryAuditRepo(), logger)
	if err == nil {
		t.Fatal("RunConsumer poison commit error: got nil, want error")
	}
	<-poison.done

	// Insert failure is a soft retry (no commit, redelivery): RunConsumer
	// must return nil on cancellation and the counter must stay at 2.
	softCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	r := &scriptReader{mu: sync.Mutex{}, msgs: []Message{{
		Topic:     TopicOrders,
		Partition: 0,
		Offset:    1,
		Value: mustValue(t, OrderEvent{
			Event:      EventOrderPaid,
			OrderID:    "123e4567-e89b-12d3-a456-426614174000",
			OccurredAt: time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
			Data:       nil,
		}),
	}}, commits: nil}
	err = RunConsumer(softCtx, r, failingAuditRepo{}, logger)
	if err != nil {
		t.Fatalf("RunConsumer soft insert failure: got %v, want clean nil", err)
	}

	v, attrs := valueOf(t, "events.consumer.errors")
	if v != 2 {
		t.Fatalf("events.consumer.errors = %d, want 2 (fetch+poison commit)", v)
	}
	component, ok := attrs.Value(attribute.Key(attrComponent))
	if !ok || component.AsString() != componentConsumer {
		t.Fatalf("component attr = %q ok=%v, want %q", component.AsString(), ok, componentConsumer)
	}
}
