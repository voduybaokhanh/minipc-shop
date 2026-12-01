// Command catalog is the catalog microservice: Postgres + Redis cache-aside in front of reads.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"minipc-shop/internal/catalog"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/svcrun"
)

func main() { svcrun.Exec("catalog", run) }

// redisKV adapts go-redis to catalog.KV.
type redisKV struct{ c *redis.Client }

func (r redisKV) Get(ctx context.Context, key string) ([]byte, bool, error) {
	b, err := r.c.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

func (r redisKV) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return r.c.Set(ctx, key, val, ttl).Err()
}

func run(ctx context.Context) error {
	env, err := svcrun.Require("DATABASE_URL", "REDIS_ADDR")
	if err != nil {
		return err
	}
	addr := svcrun.Getenv("HTTP_ADDR", ":8080")

	if err := platform.MigrateURL(ctx, env["DATABASE_URL"], catalog.Migrations); err != nil {
		return err
	}
	pool, err := platform.NewPoolFromURL(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()

	// Short timeouts and no retries: a dead Redis must cost a request at most ~100ms before it
	// falls through to Postgres. Redis being down at boot is not fatal (cache is optional).
	rdb := redis.NewClient(&redis.Options{
		Addr: env["REDIS_ADDR"], DialTimeout: 100 * time.Millisecond,
		ReadTimeout: 100 * time.Millisecond, WriteTimeout: 100 * time.Millisecond, MaxRetries: -1,
	})
	defer rdb.Close()

	svc := catalog.NewCached(catalog.New(pool), redisKV{rdb})
	mux := http.NewServeMux()
	catalog.RegisterHTTP(mux, svc)
	if err := svcrun.Serve(ctx, addr, mux); err != nil {
		return fmt.Errorf("catalog http: %w", err)
	}
	return nil
}
