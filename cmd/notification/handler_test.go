package main

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"minipc-shop/internal/notification"
	"minipc-shop/internal/platform/mq"
)

func TestOrderIDAndKind(t *testing.T) {
	conf, _ := json.Marshal(mq.OrderConfirmed{OrderID: "o1", CustomerID: "c"})
	fail, _ := json.Marshal(mq.OrderFailed{OrderID: "o2", CustomerID: "c", Reason: "r"})
	cases := []struct {
		ev       mq.Event
		id, kind string
		bad      bool
	}{
		{mq.Event{Type: mq.TypeOrderConfirmed, Data: conf}, "o1", "order_confirmed", false},
		{mq.Event{Type: mq.TypeOrderFailed, Data: fail}, "o2", "order_failed", false},
		{mq.Event{Type: mq.TypeOrderFailed, Data: []byte("{")}, "", "", true},
		{mq.Event{Type: mq.TypeStockReserved, Data: conf}, "", "", true},
	}
	for _, c := range cases {
		id, kind, err := orderIDAndKind(c.ev)
		if id != c.id || kind != c.kind || (err != nil) != c.bad {
			t.Errorf("%s: got %q %q %v", c.ev.Type, id, kind, err)
		}
	}
}

func TestMigrationMatchesMQ(t *testing.T) {
	b, err := fs.ReadFile(notification.Migrations, "002_events.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), strings.TrimSpace(mq.InboxSQL)) {
		t.Error("002_events.sql missing mq.InboxSQL")
	}
}
