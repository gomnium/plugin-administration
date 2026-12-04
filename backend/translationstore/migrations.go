package translationstore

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
	return migrate.New(db, dir, "gomnium_translation_provider_revisions", "gomnium_translation_provider")
}
