package catalog

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeKV struct {
	m       map[string][]byte
	ttl     map[string]time.Duration
	failGet bool
	failSet bool
}

func newFakeKV() *fakeKV { return &fakeKV{m: map[string][]byte{}, ttl: map[string]time.Duration{}} }

func (f *fakeKV) Get(_ context.Context, k string) ([]byte, bool, error) {
	if f.failGet {
		return nil, false, errors.New("redis down")
	}
	b, ok := f.m[k]
	return b, ok, nil
}

func (f *fakeKV) Set(_ context.Context, k string, v []byte, ttl time.Duration) error {
	if f.failSet {
		return errors.New("redis down")
	}
	f.m[k], f.ttl[k] = v, ttl
	return nil
}

type fakeSvc struct {
	calls int
	err   error
}

func (f *fakeSvc) List(context.Context, int, int) ([]Product, error) {
	f.calls++
	return []Product{{ID: "a"}}, f.err
}

func (f *fakeSvc) Get(_ context.Context, id string) (Product, error) {
	f.calls++
	if f.err != nil {
		return Product{}, f.err
	}
	return Product{ID: id}, nil
}

func TestKeys(t *testing.T) {
	if got := productKey("mp-001"); got != "catalog:product:mp-001" {
		t.Error(got)
	}
	if got := listKey(20, 40); got != "catalog:list:20:40" {
		t.Error(got)
	}
}

func TestGetCachesHit(t *testing.T) {
	kv, s := newFakeKV(), &fakeSvc{}
	c := NewCached(s, kv)
	for i := 0; i < 3; i++ {
		if p, err := c.Get(context.Background(), "x"); err != nil || p.ID != "x" {
			t.Fatal(p, err)
		}
	}
	if s.calls != 1 || kv.ttl["catalog:product:x"] != cacheTTL {
		t.Errorf("calls=%d ttl=%v", s.calls, kv.ttl)
	}
}

func TestNotFoundNegativeCached(t *testing.T) {
	kv, s := newFakeKV(), &fakeSvc{err: ErrNotFound}
	c := NewCached(s, kv)
	for i := 0; i < 2; i++ {
		if _, err := c.Get(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if s.calls != 1 || kv.ttl["catalog:product:nope"] != negativeTTL {
		t.Errorf("calls=%d ttl=%v", s.calls, kv.ttl)
	}
}

func TestDBErrorNotCached(t *testing.T) {
	kv, s := newFakeKV(), &fakeSvc{err: errors.New("db down")}
	c := NewCached(s, kv)
	if _, err := c.Get(context.Background(), "x"); err == nil {
		t.Fatal("want db error")
	}
	if _, err := c.List(context.Background(), 20, 0); err == nil {
		t.Fatal("want db error")
	}
	if len(kv.m) != 0 {
		t.Errorf("cached on error: %v", kv.m)
	}
}

func TestCacheFailuresFallThrough(t *testing.T) {
	kv, s := newFakeKV(), &fakeSvc{}
	kv.failGet, kv.failSet = true, true
	c := NewCached(s, kv)
	if p, err := c.Get(context.Background(), "x"); err != nil || p.ID != "x" {
		t.Fatal(p, err)
	}
	if ps, err := c.List(context.Background(), 20, 0); err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
}

func TestCorruptEntryFallsThrough(t *testing.T) {
	kv, s := newFakeKV(), &fakeSvc{}
	kv.m["catalog:list:20:0"] = []byte("{not json")
	if ps, err := NewCached(s, kv).List(context.Background(), 20, 0); err != nil || len(ps) != 1 || s.calls != 1 {
		t.Fatal(ps, err, s.calls)
	}
}
