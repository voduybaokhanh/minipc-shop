package notification

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrations is rooted at the migrations dir so platform.Migrate globs "*.sql".
var Migrations = func() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err) // embed pattern guarantees the dir exists
	}
	return sub
}()
