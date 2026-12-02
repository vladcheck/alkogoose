//go:build integration

package events_test

// Outbox integration: real Postgres (testcontainers) + real single-node
// KRaft Kafka (generic container, same pinned apache/kafka:3.9.0 image as
// compose). No redpanda module is used (not in the offline module cache);
// the generic container is equivalent for a single broker.
// External test package: internal package events must not import store (C2).

import (
	"context"
	"net/netip"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/store"
)

const (
	itTopic         = "alkogoose.orders.it"
	itGroup         = "gateway-audit.it"
	itBacklogTopic  = "alkogoose.orders.it.backlog"
	itBacklogGroup  = "gateway-audit.it.backlog"
	itKafkaHostPort = "19092"
	itBacklogPort   = "19094"
	itImageKafka    = "apache/kafka:3.9.0"
	itImagePG       = "postgres:16-alpine"
)

func itPostgres(t *testing.T, ctx context.Context) (*store.Postgres, string) {
	t.Helper()
	pg, err := tcpostgres.Run(ctx, itImagePG,
		tcpostgres.WithDatabase("alkogoose"),
		tcpostgres.WithUsername("alkogoose"),
		tcpostgres.WithPassword("it-secret"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("postgres container: %v", err)
	}
	t.Cleanup(func() {
		if err := pg.Terminate(context.Background()); err != nil {
			t.Logf("terminate pg: %v", err)
		}
	})
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("pg dsn: %v", err)
	}
	if err := db.MigrateUp(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := store.NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	t.Cleanup(st.Close)
	return st, dsn
}

func itKafka(t *testing.T, ctx context.Context, hostPort string) testcontainers.Container {
	t.Helper()
	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        itImageKafka,
			ExposedPorts: []string{"9092/tcp"},
			Env: map[string]string{
				"CLUSTER_ID":                                     "7d3f9a2c-4e5b-4f1a-8c6d-9e0b1a2c3d4e",
				"KAFKA_NODE_ID":                                  "1",
				"KAFKA_PROCESS_ROLES":                            "broker,controller",
				"KAFKA_LISTENERS":                                "PLAINTEXT://:9092,CONTROLLER://:9093",
				"KAFKA_ADVERTISED_LISTENERS":                     "PLAINTEXT://localhost:" + hostPort,
				"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP":           "PLAINTEXT:PLAINTEXT,CONTROLLER:PLAINTEXT",
				"KAFKA_CONTROLLER_QUORUM_VOTERS":                 "1@localhost:9093",
				"KAFKA_CONTROLLER_LISTENER_NAMES":                "CONTROLLER",
				"KAFKA_AUTO_CREATE_TOPICS_ENABLE":                "true",
				"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR":         "1",
				"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR": "1",
				"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR":            "1",
			},
			HostConfigModifier: func(hc *container.HostConfig) {
				hc.PortBindings = network.PortMap{
					network.MustParsePort("9092/tcp"): {
						{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: hostPort},
					},
				}
			},
			WaitingFor: wait.ForLog("Kafka Server started").WithStartupTimeout(180 * time.Second),
		},
		Started: true,
	}
	ctr, err := testcontainers.GenericContainer(ctx, req)
	if err != nil {
		t.Fatalf("kafka container: %v", err)
	}
	t.Cleanup(func() {
		if err := ctr.Terminate(context.Background()); err != nil {
			t.Logf("terminate kafka: %v", err)
		}
	})
	return ctr
}

func itBrokers(hostPort string) []string { return []string{"localhost:" + hostPort} }

// itDockerPause freezes/unfreezes the broker process via the docker CLI
// (testcontainers v0.44 exposes no pause API). SIGSTOP stalls all TCP I/O
// like a network partition; unpause resumes instantly with no log recovery.
func itDockerPause(t *testing.T, ctr testcontainers.Container, op string) {
	t.Helper()
	if op != "pause" && op != "unpause" {
		t.Fatalf("bad op %q", op)
	}
	cmd := exec.Command("docker", op, ctr.GetContainerID())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("docker %s: %v: %s", op, err, out)
	}
}

func itSeedOrder(t *testing.T, st *store.Postgres, email string) (userID, orderID string) {
	t.Helper()
	st.SeedShops()
	shops := st.ListShops()
	if len(shops) == 0 {
		t.Fatal("no shops")
	}
	pr, err := st.CreateProduct(store.Product{
		SKU: "IT-" + email, Name: "IT prod", Kind: "wine",
		PriceMinor: 1000, Currency: "RUB", InStock: true,
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	u, err := st.CreateUser(email, "hash", auth.BuyerRole)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := st.SetCartShop(u.ID, shops[0].ID); err != nil {
		t.Fatalf("SetCartShop: %v", err)
	}
	if err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}}); err != nil {
		t.Fatalf("ReplaceCart: %v", err)
	}
	o, err := st.CreateOrderFromCart(u.ID, "")
	if err != nil {
		t.Fatalf("CreateOrderFromCart: %v", err)
	}
	return u.ID, o.ID
}

type itAuditRow struct {
	event   string
	orderID string
}

func itAuditRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []itAuditRow {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT event, order_id::text FROM event_audit ORDER BY id`)
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	defer rows.Close()
	var out []itAuditRow
	for rows.Next() {
		var r itAuditRow
		if err := rows.Scan(&r.event, &r.orderID); err != nil {
			t.Fatalf("audit scan: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("audit rows: %v", err)
	}
	return out
}

func itWaitAuditCount(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	want int,
	timeout time.Duration,
) []itAuditRow {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if rows := itAuditRows(t, ctx, pool); len(rows) >= want {
			return rows
		}
		select {
		case <-ctx.Done():
			t.Fatalf("ctx done waiting audit: %v", ctx.Err())
		case <-time.After(time.Second):
		}
	}
	return itAuditRows(t, ctx, pool)
}

// itConsumer runs the audit consumer with a supervisor: after a broker
// outage RunConsumer returns an error, so the loop rejoins the group until
// ctx ends.
func itConsumer(
	t *testing.T,
	ctx context.Context,
	brokers []string,
	topic, group string,
	pool *pgxpool.Pool,
) {
	t.Helper()
	go func() {
		for ctx.Err() == nil {
			r := events.NewKafkaReader(brokers, topic, group)
			err := events.RunConsumer(ctx, r, events.NewPostgresAuditRepo(pool), nil)
			_ = r.Close()
			if err == nil || ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

// itJoinGrace waits out the group join before the first publish. Since the
// reader starts from FirstOffset, backlog is read even without it; the grace
// remains as harmless redundancy that shortens the join on a live broker.
func itJoinGrace(t *testing.T, ctx context.Context) {
	t.Helper()
	select {
	case <-ctx.Done():
		t.Fatalf("ctx done in join grace: %v", ctx.Err())
	case <-time.After(10 * time.Second):
	}
}

// itRelay runs the outbox relay until ctx ends.
func itRelay(
	t *testing.T,
	ctx context.Context,
	st *store.Postgres,
	brokers []string,
	topic string,
) {
	t.Helper()
	pub := events.NewKafkaPublisher(brokers, topic)
	t.Cleanup(func() { _ = pub.Close() })
	go func() {
		_ = events.RunRelay(ctx, st, pub, nil)
	}()
}

func TestOutboxE2E_OrderToAudit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	st, dsn := itPostgres(t, ctx)
	itKafka(t, ctx, itKafkaHostPort)
	brokers := itBrokers(itKafkaHostPort)
	if err := events.EnsureTopic(ctx, brokers, itTopic, 1, 1); err != nil {
		t.Fatalf("ensure topic: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("audit pool: %v", err)
	}
	defer pool.Close()
	itConsumer(t, ctx, brokers, itTopic, itGroup, pool)
	itJoinGrace(t, ctx)
	itRelay(t, ctx, st, brokers, itTopic)

	_, orderA := itSeedOrder(t, st, "it-a@x.t")
	o, err := st.OrderByID(orderA)
	if err != nil {
		t.Fatal(err)
	}
	pay, err := st.CreatePayment(orderA, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MarkPaymentSucceeded(pay.ID, "stub:"+pay.ID); err != nil {
		t.Fatal(err)
	}
	uidB, orderB := itSeedOrder(t, st, "it-b@x.t")
	if _, err := st.CancelOrder(uidB, orderB); err != nil {
		t.Fatal(err)
	}

	rows := itWaitAuditCount(t, ctx, pool, 4, 120*time.Second)
	if len(rows) != 4 {
		t.Fatalf("audit rows=%d, want 4: %+v", len(rows), rows)
	}
	got := map[string]int{}
	for _, r := range rows {
		got[r.event+"|"+r.orderID]++
	}
	for _, want := range []string{
		events.EventOrderCreated + "|" + orderA,
		events.EventOrderPaid + "|" + orderA,
		events.EventOrderCreated + "|" + orderB,
		events.EventOrderCancelled + "|" + orderB,
	} {
		if got[want] != 1 {
			t.Fatalf("audit missing %q: %+v", want, rows)
		}
	}
	if left, err := st.ClaimOutboxBatch(ctx, 100); err != nil || len(left) != 0 {
		t.Fatalf("outbox not drained: %d rows err=%v", len(left), err)
	}
}

func TestBrokerDownThenUp_NoLoss(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	st, dsn := itPostgres(t, ctx)
	kafkaCtr := itKafka(t, ctx, "19093")
	brokers := itBrokers("19093")
	if err := events.EnsureTopic(ctx, brokers, itTopic, 1, 1); err != nil {
		t.Fatalf("ensure topic: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("audit pool: %v", err)
	}
	defer pool.Close()
	itConsumer(t, ctx, brokers, itTopic, itGroup, pool)
	itJoinGrace(t, ctx)
	itRelay(t, ctx, st, brokers, itTopic)

	_, order1 := itSeedOrder(t, st, "it-down-1@x.t")
	rows := itWaitAuditCount(t, ctx, pool, 1, 90*time.Second)
	found := false
	for _, r := range rows {
		if r.orderID == order1 && r.event == events.EventOrderCreated {
			found = true
		}
	}
	if !found {
		t.Fatalf("pipeline not live before broker stop: %+v", rows)
	}

	// Freeze the broker process instead of stopping the container: a KRaft
	// single node does not reliably resume after stop/start in every
	// environment, while SIGSTOP freezes all TCP I/O exactly like a network
	// partition and resumes instantly. docker CLI is guaranteed wherever
	// testcontainers runs.
	itDockerPause(t, kafkaCtr, "pause")
	_, order2 := itSeedOrder(t, st, "it-down-2@x.t")
	deadline := time.Now().Add(20 * time.Second)
	var unpublished int
	for time.Now().Before(deadline) {
		left, err := st.ClaimOutboxBatch(ctx, 100)
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		unpublished = len(left)
		if unpublished >= 1 {
			break
		}
		time.Sleep(time.Second)
	}
	if unpublished < 1 {
		t.Fatalf("outbox did not grow while broker down")
	}

	itDockerPause(t, kafkaCtr, "unpause")
	rows = itWaitAuditCount(t, ctx, pool, 2, 120*time.Second)
	found = false
	for _, r := range rows {
		if r.orderID == order2 && r.event == events.EventOrderCreated {
			found = true
		}
	}
	if !found {
		t.Fatalf("order2 event lost across broker outage: %+v", rows)
	}
	if left, err := st.ClaimOutboxBatch(ctx, 100); err != nil || len(left) != 0 {
		t.Fatalf("outbox not drained after unpause: %d rows err=%v", len(left), err)
	}
}

// TestFirstJoinReadsBacklog proves a fresh consumer group reads messages
// published before its first join. With StartOffset=LastOffset the pre-join
// message is skipped and this test fails with zero audit rows.
func TestFirstJoinReadsBacklog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	_, dsn := itPostgres(t, ctx)
	itKafka(t, ctx, itBacklogPort)
	brokers := itBrokers(itBacklogPort)
	if err := events.EnsureTopic(ctx, brokers, itBacklogTopic, 1, 1); err != nil {
		t.Fatalf("ensure topic: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("audit pool: %v", err)
	}
	defer pool.Close()

	// Publish BEFORE the consumer ever joins the group.
	orderID := uuid.NewString()
	pub := events.NewKafkaPublisher(brokers, itBacklogTopic)
	ev := events.OrderEvent{
		Event:      events.EventOrderCreated,
		OrderID:    orderID,
		OccurredAt: time.Now().UTC(),
		Data:       map[string]string{"v": "1"},
	}
	if err := pub.Publish(ctx, ev); err != nil {
		t.Fatalf("publish: %v", err)
	}
	_ = pub.Close()
	itConsumer(t, ctx, brokers, itBacklogTopic, itBacklogGroup, pool)
	rows := itWaitAuditCount(t, ctx, pool, 1, 60*time.Second)
	found := false
	for _, r := range rows {
		if r.orderID == orderID && r.event == events.EventOrderCreated {
			found = true
		}
	}
	if !found {
		t.Fatalf("pre-join message lost: audit=%+v, want order.created for %s", rows, orderID)
	}
}
