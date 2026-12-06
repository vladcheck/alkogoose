package events

// Relay tests use a scriptable fake OutboxSource; no broker involved.

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Fake-failure sentinels (err113 forbids errors.New even in tests).
var (
	errTestMarkFailed = errors.New("mark failed")
	errTestBrokerDown = errors.New("broker down")
)

// fakeSource replays rows until marked; claims are served in ID order.
type fakeSource struct {
	mu       sync.Mutex
	rows     []OutboxRecord
	marked   []int64
	claims   int
	markErrs int // leading Mark calls that fail
}

func (f *fakeSource) ClaimOutboxBatch(_ context.Context, limit int) ([]OutboxRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claims++
	var out []OutboxRecord
	for _, r := range f.rows {
		if slices.Contains(f.marked, r.ID) {
			continue
		}
		out = append(out, r)
		if len(out) >= limit {
			break
		}
	}

	return out, nil
}

func (f *fakeSource) MarkOutboxPublished(_ context.Context, ids []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.markErrs > 0 {
		f.markErrs--

		return errTestMarkFailed
	}
	f.marked = append(f.marked, ids...)

	return nil
}

func (f *fakeSource) markedIDs() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]int64(nil), f.marked...)
}

func (f *fakeSource) claimCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.claims
}

// fakePublisher records published events or fails on demand.
type fakePublisher struct {
	mu    sync.Mutex
	evs   []OrderEvent
	calls int
	err   error
}

func (p *fakePublisher) Publish(_ context.Context, ev OrderEvent) error {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.evs = append(p.evs, ev)

	return nil
}

func (p *fakePublisher) Close() error { return nil }

// attempts counts every Publish call, including failed ones.
func (p *fakePublisher) attempts() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.calls
}

func (p *fakePublisher) published() []OrderEvent {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]OrderEvent(nil), p.evs...)
}

func testPayload(orderID, event string) []byte {
	return []byte(
		`{"event":"` + event + `","order_id":"` + orderID + `","occurred_at":"2026-12-01T10:30:00Z","data":{"v":"1"}}`,
	)
}

// testLogger keeps diagnostic relay output visible in test stderr without
// asserting on its format.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, nil))
}

func runRelayFor(d time.Duration, src OutboxSource, pub Publisher) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()

	return RunRelay(ctx, src, pub, testLogger())
}

func TestRelayPublishesAndMarks(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.NewString(), uuid.NewString()
	src := &fakeSource{mu: sync.Mutex{}, marked: nil, claims: 0, markErrs: 0, rows: []OutboxRecord{
		{
			ID:        1,
			OrderID:   id1,
			Event:     EventOrderCreated,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id1, EventOrderCreated),
		},
		{
			ID:        2,
			OrderID:   id2,
			Event:     EventOrderPaid,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id2, EventOrderPaid),
		},
	}}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: nil}
	err := runRelayFor(2*time.Second, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := len(pub.published()); got != 2 {
		t.Fatalf("published %d events, want 2", got)
	}
	marked := src.markedIDs()
	if len(marked) != 2 || marked[0] != 1 || marked[1] != 2 {
		t.Fatalf("marked = %v, want [1 2]", marked)
	}
}

func TestRelayKeepsFailedUnpublished(t *testing.T) {
	t.Parallel()
	id1 := uuid.NewString()
	src := &fakeSource{mu: sync.Mutex{}, marked: nil, claims: 0, markErrs: 0, rows: []OutboxRecord{
		{
			ID:        1,
			OrderID:   id1,
			Event:     EventOrderCreated,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id1, EventOrderCreated),
		},
	}}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: errTestBrokerDown}
	err := runRelayFor(500*time.Millisecond, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := len(src.markedIDs()); got != 0 {
		t.Fatalf("marked %d rows, want 0 (publish kept failing)", got)
	}
}

func TestRelaySkipsInvalidPayload(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.NewString(), uuid.NewString()
	src := &fakeSource{mu: sync.Mutex{}, marked: nil, claims: 0, markErrs: 0, rows: []OutboxRecord{
		{
			ID:        1,
			OrderID:   id1,
			Event:     EventOrderCreated,
			CreatedAt: time.Now().UTC(),
			Payload:   []byte(`{bogus`),
		},
		{
			ID:        2,
			OrderID:   id2,
			Event:     EventOrderPaid,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id2, EventOrderPaid),
		},
	}}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: nil}
	err := runRelayFor(2*time.Second, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := len(pub.published()); got != 1 {
		t.Fatalf("published %d events, want 1 (poison skipped)", got)
	}
	marked := src.markedIDs()
	if len(marked) != 2 {
		t.Fatalf("marked = %v, want both rows (poison marked to avoid the loop)", marked)
	}
}

func TestRelayRepublishesUnmarkedAfterRestart(t *testing.T) {
	t.Parallel()
	id1 := uuid.NewString()
	src := &fakeSource{
		mu: sync.Mutex{}, marked: nil, claims: 0,
		rows: []OutboxRecord{
			{
				ID:        1,
				OrderID:   id1,
				Event:     EventOrderCreated,
				CreatedAt: time.Now().UTC(),
				Payload:   testPayload(id1, EventOrderCreated),
			},
		},
		markErrs: 1, // crash between publish and mark on the first pass
	}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: nil}
	err := runRelayFor(2*time.Second, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := len(pub.published()); got != 2 {
		t.Fatalf("published %d events, want 2 (first attempt + retry after lost mark)", got)
	}
	marked := src.markedIDs()
	if len(marked) != 1 || marked[0] != 1 {
		t.Fatalf("marked = %v, want [1]", marked)
	}
}

func TestRelayBacksOffOnEmpty(t *testing.T) {
	t.Parallel()
	src := &fakeSource{mu: sync.Mutex{}, rows: nil, marked: nil, claims: 0, markErrs: 0}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: nil}
	err := runRelayFor(300*time.Millisecond, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := src.claimCount(); got > 20 {
		t.Fatalf("claimed %d times in 300ms, want <= 20 (idle backoff, no hot-spin)", got)
	}
}

// A dead broker must not turn the relay into a hot spin: publish failures
// back off (200ms, 400ms, … + jitter), so ~2 attempts fit in 300ms while an
// unthrottled loop would attempt thousands.
func TestRelayBacksOffOnPublishFailure(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.NewString(), uuid.NewString()
	src := &fakeSource{mu: sync.Mutex{}, marked: nil, claims: 0, markErrs: 0, rows: []OutboxRecord{
		{
			ID:        1,
			OrderID:   id1,
			Event:     EventOrderCreated,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id1, EventOrderCreated),
		},
		{
			ID:        2,
			OrderID:   id2,
			Event:     EventOrderCreated,
			CreatedAt: time.Now().UTC(),
			Payload:   testPayload(id2, EventOrderCreated),
		},
	}}
	pub := &fakePublisher{mu: sync.Mutex{}, evs: nil, calls: 0, err: errTestBrokerDown}
	err := runRelayFor(300*time.Millisecond, src, pub)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	if got := pub.attempts(); got > 3 {
		t.Fatalf("publish attempted %d times in 300ms, want <= 3 (backoff, no hot-spin)", got)
	}
	if got := len(src.markedIDs()); got != 0 {
		t.Fatalf("marked %d rows while publish kept failing, want 0", got)
	}
}
