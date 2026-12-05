// Package fieldreview preserves the original Administration API.
// New hosts can install gomnium/grid/fieldreview/postgres independently.
package fieldreview

import (
	"database/sql"

	"github.com/gomnium/gomnium/database/migrate"
	"github.com/gomnium/gomnium/grid"
	rules "github.com/gomnium/gomnium/grid/fieldreview"
	"github.com/gomnium/gomnium/grid/fieldreview/postgres"
)

type (
	Decisions = rules.Decisions
	Field     = rules.Field
	Rules     = rules.Rules
	Access    = rules.Access
)

func Effective(field grid.ReviewField, chains [][]Rules) Access {
	return rules.Effective(field, chains)
}

func Resolver(db *sql.DB) grid.RequirementResolver   { return postgres.Resolver(db) }
func Migrations(db *sql.DB) (*migrate.Runner, error) { return postgres.Migrations(db) }
