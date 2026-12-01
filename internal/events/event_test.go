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
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("roundtrip mismatch:\n in=%+v\nout=%+v", in, out)
	}
	// occurred_at must be RFC3339 on the wire.
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(time.RFC3339, wire["occurred_at"].(string)); err != nil {
		t.Fatalf("occurred_at is not RFC3339: %v", wire["occurred_at"])
	}
}

func TestOrderEventValidate(t *testing.T) {
	valid := OrderEvent{
		Event:      EventOrderPaid,
		OrderID:    "123e4567-e89b-12d3-a456-426614174000",
		OccurredAt: time.Now().UTC(),
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	cases := []OrderEvent{
		{Event: "order.shipped", OrderID: valid.OrderID, OccurredAt: valid.OccurredAt}, // unknown event
		{Event: "", OrderID: valid.OrderID, OccurredAt: valid.OccurredAt},              // empty event
		{Event: valid.Event, OrderID: "not-a-uuid", OccurredAt: valid.OccurredAt},      // bad uuid
		{Event: valid.Event, OrderID: valid.OrderID},                                   // zero time
	}
	for i, c := range cases {
		if err := c.Validate(); err == nil {
			t.Fatalf("case %d accepted invalid event: %+v", i, c)
		}
	}
}

func TestTopicAndGroupConstants(t *testing.T) {
	if TopicOrders != "alkogoose.orders" {
		t.Fatalf("TopicOrders = %q, want alkogoose.orders", TopicOrders)
	}
	if GroupGatewayAudit != "gateway-audit" {
		t.Fatalf("GroupGatewayAudit = %q, want gateway-audit", GroupGatewayAudit)
	}
}
