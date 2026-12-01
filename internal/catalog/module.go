package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ pool *pgxpool.Pool }

var _ Service = (*Module)(nil)

func New(pool *pgxpool.Pool) *Module { return &Module{pool: pool} }

const productCols = `id, sku, name, price_cents, specs`

func (m *Module) List(ctx context.Context, limit, offset int) ([]Product, error) {
	rows, err := m.pool.Query(ctx, `SELECT `+productCols+` FROM products ORDER BY id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("catalog list: %w", err)
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.PriceCents, &p.Specs); err != nil {
			return nil, fmt.Errorf("catalog list scan: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog list rows: %w", err)
	}
	return out, nil
}

func (m *Module) Get(ctx context.Context, id string) (Product, error) {
	var p Product
	err := m.pool.QueryRow(ctx, `SELECT `+productCols+` FROM products WHERE id = $1`, id).
		Scan(&p.ID, &p.SKU, &p.Name, &p.PriceCents, &p.Specs)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("catalog get %q: %w", id, err)
	}
	return p, nil
}
