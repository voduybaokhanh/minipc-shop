package ordersvc

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrations is rooted at the migrations dir, as platform.MigrateURL expects.
var Migrations fs.FS = mustSub()

func mustSub() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic("ordersvc: embed migrations: " + err.Error())
	}
	return sub
}
