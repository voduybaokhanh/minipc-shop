package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const (
	cacheTTL = 60 * time.Second
	// Negative entries are short so a product created right after a miss shows up quickly, yet a
	// burst of requests for a nonexistent ID still hits Postgres at most once per 5s.
	negativeTTL = 5 * time.Second
	notFoundVal = "!"
)

// KV is the minimal cache surface (Redis in production, a fake in tests).
// Get returns (nil, false, nil) on a miss.
type KV interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
}

func productKey(id string) string { return "catalog:product:" + id }

func listKey(limit, offset int) string { return fmt.Sprintf("catalog:list:%d:%d", limit, offset) }

// Cached is a cache-aside Service decorator. The cache is an optimization, never a failure
// source: any cache error is logged at WARN and the call falls through to the wrapped Service,
// whose errors (including DB errors) are returned unchanged. Entries expire by TTL only; the
// catalog is read-only at runtime, so there is no invalidation path.
type Cached struct {
	next Service
	kv   KV
}

var _ Service = (*Cached)(nil)

func NewCached(next Service, kv KV) *Cached { return &Cached{next: next, kv: kv} }

func (c *Cached) Get(ctx context.Context, id string) (Product, error) {
	key := productKey(id)
	if b, ok, err := c.kv.Get(ctx, key); err != nil {
		slog.Warn("catalog.cache.get_failed", "key", key, "err", err.Error())
	} else if ok {
		if string(b) == notFoundVal {
			return Product{}, ErrNotFound
		}
		var p Product
		if err := json.Unmarshal(b, &p); err == nil {
			return p, nil
		} else {
			slog.Warn("catalog.cache.corrupt", "key", key, "err", err.Error())
		}
	}

	p, err := c.next.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		c.set(ctx, key, []byte(notFoundVal), negativeTTL)
		return Product{}, err
	}
	if err != nil {
		return Product{}, err // DB error: never cached
	}
	if b, merr := json.Marshal(p); merr == nil {
		c.set(ctx, key, b, cacheTTL)
	}
	return p, nil
}

func (c *Cached) List(ctx context.Context, limit, offset int) ([]Product, error) {
	key := listKey(limit, offset)
	if b, ok, err := c.kv.Get(ctx, key); err != nil {
		slog.Warn("catalog.cache.get_failed", "key", key, "err", err.Error())
	} else if ok {
		var ps []Product
		if err := json.Unmarshal(b, &ps); err == nil {
			return ps, nil
		} else {
			slog.Warn("catalog.cache.corrupt", "key", key, "err", err.Error())
		}
	}

	ps, err := c.next.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	if b, merr := json.Marshal(ps); merr == nil {
		c.set(ctx, key, b, cacheTTL)
	}
	return ps, nil
}

func (c *Cached) set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	if err := c.kv.Set(ctx, key, val, ttl); err != nil {
		slog.Warn("catalog.cache.set_failed", "key", key, "err", err.Error())
	}
}
