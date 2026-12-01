package order

import (
	"errors"
	"testing"
)

func TestNormalize(t *testing.T) {
	ok := CreateInput{CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{
		{"mp-001", 2}, {"mp-002", 1}, {"mp-001", 3},
	}}
	got, err := normalize(ok)
	if err != nil || len(got) != 2 || got[0] != (LineInput{"mp-001", 5}) || got[1].ProductID != "mp-002" {
		t.Fatalf("merge: got %v err %v", got, err)
	}

	bad := map[string]CreateInput{
		"no customer": {IdempotencyKey: "k", Items: ok.Items},
		"no key":      {CustomerID: "c", Items: ok.Items},
		"no items":    {CustomerID: "c", IdempotencyKey: "k"},
		"qty 0":       {CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{{"a", 0}}},
		"qty 101":     {CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{{"a", 101}}},
		"merged>100":  {CustomerID: "c", IdempotencyKey: "k", Items: []LineInput{{"a", 60}, {"a", 60}}},
	}
	for name, in := range bad {
		if _, err := normalize(in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
