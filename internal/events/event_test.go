package events

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Event JSON contract: {"event": "...", "order_id": "<uuid>", "occurred_at": "<rfc3339>"}.

func TestOrderEventJSONRoundtrip(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	in := OrderEvent{
		Event:      EventOrderCreated,
		OrderID:    "123e4567-e89b-12d3-a456-426614174000",
		OccurredAt: ts,
		Data:       map[string]string{"total_minor": "129900"},
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"event"`, `"order_id"`, `"occurred_at"`, `"data"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("marshalled event missing key %s: %s", want, raw)
		}
	}
	var out OrderEvent
	err = json.Unmarshal(raw, &out)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("roundtrip mismatch:\n in=%+v\nout=%+v", in, out)
	}
	// occurred_at must be RFC3339 on the wire.
	var wire map[string]any
	err = json.Unmarshal(raw, &wire)
	if err != nil {
		t.Fatal(err)
	}
	occurredAt, ok := wire["occurred_at"].(string)
	if !ok {
		t.Fatalf("occurred_at missing or not a string: %v", wire["occurred_at"])
	}
	_, err = time.Parse(time.RFC3339, occurredAt)
	if err != nil {
		t.Fatalf("occurred_at is not RFC3339: %v", wire["occurred_at"])
	}
}

func TestOrderEventValidate(t *testing.T) {
	t.Parallel()
	valid := OrderEvent{
		Event:      EventOrderPaid,
		OrderID:    "123e4567-e89b-12d3-a456-426614174000",
		OccurredAt: time.Now().UTC(),
		Data:       nil,
	}
	err := valid.Validate()
	if err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	cases := []OrderEvent{
		{
			Event:      "order.shipped",
			OrderID:    valid.OrderID,
			Data:       nil,
			OccurredAt: valid.OccurredAt,
		}, // unknown event
		{
			Event:      "",
			OrderID:    valid.OrderID,
			Data:       nil,
			OccurredAt: valid.OccurredAt,
		}, // empty event
		{Event: valid.Event, OrderID: "not-a-uuid", Data: nil, OccurredAt: valid.OccurredAt},
		{
			Event:      valid.Event,
			OrderID:    valid.OrderID,
			Data:       nil,
			OccurredAt: time.Time{},
		}, // zero time
	}
	for i, c := range cases {
		err := c.Validate()
		if err == nil {
			t.Fatalf("case %d accepted invalid event: %+v", i, c)
		}
	}
}

func TestTopicAndGroupConstants(t *testing.T) {
	t.Parallel()
	if TopicOrders != "alkogoose.orders" {
		t.Fatalf("TopicOrders = %q, want alkogoose.orders", TopicOrders)
	}
	if GroupGatewayAudit != "gateway-audit" {
		t.Fatalf("GroupGatewayAudit = %q, want gateway-audit", GroupGatewayAudit)
	}
}
