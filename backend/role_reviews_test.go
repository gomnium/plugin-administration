package administration

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gomnium/gomnium/grid"
)

func TestReviewCountsExcludeRevokedAccessButPreserveInheritedRules(t *testing.T) {
	db, mock, err := sqlmock.New()
	must(t, err)
	defer db.Close()
	mock.ExpectQuery("SELECT role_id, grid_id, revision, rules").WillReturnRows(
		sqlmock.NewRows([]string{"role_id", "grid_id", "revision", "rules"}).
			AddRow("revoked", "books", 3, `{"fields":{"name":{"revision":"v1"}}}`).
			AddRow("active", "books", 2, `{}`))
	mock.ExpectQuery("WITH RECURSIVE lineage").WillReturnRows(
		sqlmock.NewRows([]string{"role_id", "key"}).
			AddRow("revoked", "books.name:read").
			AddRow("active", "books:read").
			AddRow("child", "books:read"))
	rows, err := applicableReviews(t.Context(), db, []grid.PermissionMapping{
		{Grid: "books", Operation: grid.Read, Permission: "books:read"},
		{Grid: "books", Field: "name", Operation: grid.Read, Permission: "books.name:read"},
	})
	must(t, err)
	if len(rows) != 3 || !rows[0].Inactive || rows[0].Rules.Fields["name"].Revision != "v1" ||
		rows[1].Inactive || rows[1].Revision != 2 || rows[2].Inactive || rows[2].Revision != 0 {
		t.Fatalf("unexpected role reviews: %+v", rows)
	}
	must(t, mock.ExpectationsWereMet())
}
