package platform

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetry(t *testing.T) {
	retryDelay = time.Millisecond
	defer func() { retryDelay = 2 * time.Second }()

	n := 0
	err := retry(context.Background(), func() error {
		if n++; n < 3 {
			return errors.New("not ready")
		}
		return nil
	})
	if err != nil || n != 3 {
		t.Fatalf("want success on 3rd try, got n=%d err=%v", n, err)
	}

	boom := errors.New("down")
	if err := retry(context.Background(), func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("want wrapped last error, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := retry(ctx, func() error { return boom }); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
