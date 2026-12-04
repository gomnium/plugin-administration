package fieldreview

import (
	"database/sql"
	"embed"
	"github.com/gomnium/gomnium/database/migrate"
	"io/fs"
)

//go:embed migrations/*
var files embed.FS

func Migrations(db *sql.DB) (*migrate.Runner, error) {
	dir, err := fs.Sub(files, "migrations")
	if err != nil {
		return nil, err
	}
	return migrate.New(db, dir, "gomnium_field_reviews_revisions", "gomnium_field_reviews")
}
