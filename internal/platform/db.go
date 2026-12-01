package platform

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// retryDelay is a var so tests can shrink it.
var retryDelay = 2 * time.Second

// retry runs op up to 30 times because Postgres may still be starting when the service
// boots. Context cancel stops it immediately; otherwise the last error is returned.
func retry(ctx context.Context, op func() error) error {
	var lastErr error
	for i := 0; i < 30; i++ {
		if lastErr = op(); lastErr == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryDelay):
		}
	}
	return fmt.Errorf("after 30 attempts: %w", lastErr)
}

func dsn(c Config, user, password, searchPath string) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   c.PGHost + ":" + c.PGPort,
		Path:   c.PGDatabase,
	}
	q := u.Query()
	q.Set("sslmode", "disable")
	if searchPath != "" {
		q.Set("search_path", searchPath)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// NewPool connects as the module's own role (<module>_app) with search_path pinned to
// the module schema. Postgres GRANTs, not code review, stop cross-schema access.
func NewPool(ctx context.Context, c Config, module string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn(c, module+"_app", c.PGAppPassword, module))
	if err != nil {
		return nil, fmt.Errorf("pool %s: %w", module, err)
	}
	if err := retry(ctx, func() error { return pool.Ping(ctx) }); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping %s: %w", module, err)
	}
	return pool, nil
}

// Migrate applies every *.sql in migrations (lexical order) as the owner role inside the
// module schema, tracking applied files in <module>.schema_migrations.
func Migrate(ctx context.Context, c Config, module string, migrations fs.FS) error {
	conn, err := connectRetry(ctx, dsn(c, c.PGOwnerUser, c.PGOwnerPassword, module))
	if err != nil {
		return fmt.Errorf("migrate connect %s: %w", module, err)
	}
	defer conn.Close(ctx)
	return applyMigrations(ctx, conn, module, migrations)
}

func connectRetry(ctx context.Context, connURL string) (*pgx.Conn, error) {
	var conn *pgx.Conn
	err := retry(ctx, func() (err error) {
		conn, err = pgx.Connect(ctx, connURL)
		return err
	})
	return conn, err
}

func applyMigrations(ctx context.Context, conn *pgx.Conn, module string, migrations fs.FS) error {
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("migrate %s bootstrap: %w", module, err)
	}
	files, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		var done bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name=$1)`, f).Scan(&done); err != nil {
			return fmt.Errorf("migrate %s check %s: %w", module, f, err)
		}
		if done {
			continue
		}
		body, err := fs.ReadFile(migrations, f)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migrate %s apply %s: %w", module, f, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, f); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

// NewPoolFromURL connects a microservice to its own database (DATABASE_URL).
func NewPoolFromURL(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("pool: %w", err)
	}
	if err := retry(ctx, func() error { return pool.Ping(ctx) }); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

// MigrateURL applies embedded migrations to a service's own database (same tracking
// table as Migrate, in that database's default schema).
func MigrateURL(ctx context.Context, url string, migrations fs.FS) error {
	conn, err := connectRetry(ctx, url)
	if err != nil {
		return fmt.Errorf("migrate connect: %w", err)
	}
	defer conn.Close(ctx)
	return applyMigrations(ctx, conn, "service", migrations)
}
