package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"minipc-shop/internal/inventory"
	"minipc-shop/internal/platform/mq"
)

func TestReserveDecision(t *testing.T) {
	infra := errors.New("conn reset")
	cases := []struct {
		name     string
		err      error
		rejected bool
		retry    bool
	}{
		{"ok", nil, false, false},
		{"insufficient", inventory.ErrInsufficientStock, true, false},
		{"wrapped invalid", fmt.Errorf("%w: empty", inventory.ErrInvalidItems), true, false},
		{"unknown product", inventory.ErrUnknownProduct, true, false},
		{"infra", infra, false, true},
	}
	for _, c := range cases {
		rej, reason, retry := reserveDecision(c.err)
		if rej != c.rejected || (retry != nil) != c.retry || (rej && reason == "") {
			t.Errorf("%s: got rejected=%v reason=%q retry=%v", c.name, rej, reason, retry)
		}
	}
}

// The 002 migration is a copy of mq's SQL; fail if they drift.
func TestMigrationMatchesMQ(t *testing.T) {
	b, err := fs.ReadFile(inventory.Migrations, "002_events.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{mq.OutboxSQL, mq.InboxSQL} {
		if !strings.Contains(string(b), strings.TrimSpace(want)) {
			t.Errorf("002_events.sql missing mq SQL:\n%s", want)
		}
	}
}

// Compensation events must be routed to the release path (no DB here: a malformed payload
// fails at decode, which proves the type is accepted rather than "unexpected").
func TestHandleRoutesCompensationEvents(t *testing.T) {
	h := handle(nil)
	for _, typ := range []string{mq.TypePaymentFailed, mq.TypeOrderFailed} {
		err := h(context.Background(), nil, mq.Event{Type: typ, Data: json.RawMessage(`{`)})
		if err == nil || !strings.Contains(err.Error(), "decode "+typ) {
			t.Errorf("%s: want decode error, got %v", typ, err)
		}
	}
	err := h(context.Background(), nil, mq.Event{Type: "Nope"})
	if err == nil || !strings.Contains(err.Error(), "unexpected event type") {
		t.Errorf("unknown type: got %v", err)
	}
}
