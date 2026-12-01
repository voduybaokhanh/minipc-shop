package main

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"minipc-shop/internal/payment"
	"minipc-shop/internal/platform/mq"
)

func TestChargeOutcome(t *testing.T) {
	typ, data, retry := chargeOutcome("o1", payment.Result{PaymentID: "p1"}, nil)
	if typ != mq.TypePaymentSucceeded || retry != nil || data.(mq.PaymentSucceeded).PaymentID != "p1" {
		t.Errorf("success: %v %v %v", typ, data, retry)
	}
	typ, data, retry = chargeOutcome("o1", payment.Result{}, fmt.Errorf("x: %w", payment.ErrDeclined))
	if typ != mq.TypePaymentFailed || retry != nil || data.(mq.PaymentFailed).OrderID != "o1" {
		t.Errorf("declined: %v %v %v", typ, data, retry)
	}
	typ, _, retry = chargeOutcome("o1", payment.Result{}, errors.New("db down"))
	if typ != "" || retry == nil {
		t.Errorf("infra: %v %v", typ, retry)
	}
}

func TestMigrationMatchesMQ(t *testing.T) {
	b, err := fs.ReadFile(payment.Migrations, "002_events.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{mq.OutboxSQL, mq.InboxSQL} {
		if !strings.Contains(string(b), strings.TrimSpace(want)) {
			t.Errorf("002_events.sql missing mq SQL:\n%s", want)
		}
	}
}
