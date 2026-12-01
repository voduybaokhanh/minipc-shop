package web

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var staticFS embed.FS

// UI returns the embedded UI rooted at static/.
func UI() (fs.FS, error) { return fs.Sub(staticFS, "static") }
