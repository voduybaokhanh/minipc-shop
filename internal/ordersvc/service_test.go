package ordersvc

import (
	"errors"
	"testing"

	"minipc-shop/internal/platform/mq"
)

func TestNormalizeMerges(t *testing.T) {
	out, err := normalize(CreateInput{CustomerID: "c", IdempotencyKey: "k",
		Items: []LineInput{{"a", 1}, {"b", 2}, {"a", 3}}})
	if err != nil || len(out) != 2 || out[0].ProductID != "a" || out[0].Quantity != 4 {
		t.Fatalf("got %v %v", out, err)
	}
}

func TestNormalizeRejects(t *testing.T) {
	ok := []LineInput{{"a", 1}}
	cases := map[string]CreateInput{
		"no customer": {IdempotencyKey: "k", Items: ok},
		"no key":      {CustomerID: "c", Items: ok},
		"no items":    {CustomerID: "c", IdempotencyKey: "k"},
		"qty 0":       {CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{{"a", 0}}},
		"merged>max":  {CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{{"a", 60}, {"a", 60}}},
	}
	for name, in := range cases {
		if _, err := normalize(in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

func TestDecide(t *testing.T) {
	ev := func(typ, data string) mq.Event { return mq.Event{Type: typ, Data: []byte(data)} }
	tr, err := decide(ev(mq.TypePaymentSucceeded, `{"orderId":"o1","paymentId":"p"}`))
	if err != nil || tr != (transition{orderID: "o1", status: StatusConfirmed}) {
		t.Fatalf("succeeded: %v %v", tr, err)
	}
	tr, _ = decide(ev(mq.TypePaymentFailed, `{"orderId":"o2","reason":"declined"}`))
	if tr != (transition{orderID: "o2", status: StatusFailed, reason: "declined"}) {
		t.Fatalf("pay failed: %v", tr)
	}
	tr, _ = decide(ev(mq.TypeStockRejected, `{"orderId":"o3","reason":"oos"}`))
	if tr.status != StatusFailed || tr.reason != "oos" {
		t.Fatalf("stock rejected: %v", tr)
	}
	if _, err := decide(ev(mq.TypeOrderCreated, `{}`)); err == nil {
		t.Fatal("unexpected type must error")
	}
	if _, err := decide(ev(mq.TypePaymentFailed, `not json`)); err == nil {
		t.Fatal("bad payload must error")
	}
}
