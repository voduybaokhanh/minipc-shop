// Package catalog owns schema "catalog". Other modules may only use the Service interface.
package catalog

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("catalog: product not found")

type Product struct {
	ID         string            `json:"id"`
	SKU        string            `json:"sku"`
	Name       string            `json:"name"`
	PriceCents int64             `json:"priceCents"`
	Specs      map[string]string `json:"specs"` // cpu, ram, storage, ...
}

type Service interface {
	List(ctx context.Context, limit, offset int) ([]Product, error)
	Get(ctx context.Context, id string) (Product, error) // ErrNotFound if missing
}

// Constructor contract (implemented by the module author):
//   func New(pool *pgxpool.Pool) *Module           // *Module implements Service
//   func (m *Module) Register(mux *http.ServeMux)  // GET /products, GET /products/{id}
//   //go:embed migrations/*.sql  -> exported `Migrations fs.FS` (rooted at the migrations dir)
