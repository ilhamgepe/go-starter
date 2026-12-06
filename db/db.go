// Package db embeds the SQL migrations into the binary, so `api migrate up`
// works from the production image without goose or the source tree.
package db

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql
var files embed.FS

// Migrations returns the goose migrations, with the .sql files at its root.
func Migrations() fs.FS {
	sub, err := fs.Sub(files, "migrations")
	if err != nil {
		panic(err) // the path is a constant: unreachable
	}
	return sub
}
