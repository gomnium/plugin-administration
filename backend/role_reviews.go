package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	nav "github.com/gomnium/gomnium/application/navigation/postgres"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/grid"
	"github.com/gomnium/gomnium/server"
	"github.com/gomnium/plugin-administration/backend/fieldreview"
)

type roleReview struct {
	Inactive bool              `json:"inactive,omitempty"`
	Role     string            `json:"role"`
	Grid     string            `json:"grid"`
	Revision int64             `json:"revision"`
	Rules    fieldreview.Rules `json:"rules"`
}

func reviewRows(ctx context.Context, db *sql.DB) ([]roleReview, error) {
	rows, err := db.QueryContext(ctx, "SELECT role_id, grid_id, revision, rules FROM public.gomnium_field_reviews")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []roleReview{}
	for rows.Next() {
		var r roleReview
		var raw []byte
		if err := rows.Scan(&r.Role, &r.Grid, &r.Revision, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &r.Rules); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// Include roles with inherited grid access, even before an administrator opens Roles.
func applicableReviews(ctx context.Context, db *sql.DB, mappings []grid.PermissionMapping) ([]roleReview, error) {
	existing, err := reviewRows(ctx, db)
	if err != nil {
		return nil, err
	}
	type pair struct{ role, grid string }
	indices := map[pair]int{}
	for i, r := range existing {
		indices[pair{r.Role, r.Grid}] = i
		// Keep older rules for inherited previews but exclude them from
		// outstanding review counts if access to the grid was revoked.
		existing[i].Inactive = true
	}
	grids := map[string][]string{}
	for _, m := range mappings {
		if m.Field == "" && m.Action == "" && m.Operation == grid.Read {
			grids[m.Permission] = append(grids[m.Permission], m.Grid)
		}
	}
	rows, err := db.QueryContext(ctx, `WITH RECURSIVE lineage(role_id, ancestor_id) AS (
 SELECT id, id FROM public.gomnium_rbac_roles UNION
 SELECT l.role_id, r.parent_id FROM lineage l JOIN public.gomnium_rbac_roles r ON r.id=l.ancestor_id WHERE r.parent_id IS NOT NULL)
 SELECT DISTINCT l.role_id, p.key FROM lineage l JOIN public.gomnium_rbac_role_permissions g ON g.role_id=l.ancestor_id
 JOIN public.gomnium_rbac_permissions p ON p.id=g.permission_id ORDER BY l.role_id,p.key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var role, key string
		if err := rows.Scan(&role, &key); err != nil {
			return nil, err
		}
		for _, id := range grids[key] {
			k := pair{role, id}
			if i, ok := indices[k]; ok {
				existing[i].Inactive = false
			} else {
				indices[k] = len(existing)
				existing = append(existing, roleReview{Role: role, Grid: id})
			}
		}
	}
	return existing, rows.Err()
}
func (m management) reviews(c *controller.Context) error {
	rows, err := applicableReviews(c.Request.Context(), m.nav.DB, m.server.GridPermissionMappings())
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, map[string]any{"schemas": m.server.GridReviewFields(), "reviews": rows})
}
func (m management) saveReview(c *controller.Context) error {
	_, role, err := target(c)
	if err != nil {
		return err
	}
	var input roleReview
	if err = c.DecodeJSON(&input); err != nil {
		return err
	}
	schema, exists := m.server.GridReviewFields()[input.Grid]
	if !exists || input.Revision < 0 || !input.Rules.Valid(schema) {
		return &controller.HTTPError{Status: 400, Code: "invalid_field_review"}
	}
	raw, err := json.Marshal(input.Rules)
	if err != nil {
		return err
	}
	var result sql.Result
	if input.Revision == 0 {
		result, err = m.nav.DB.ExecContext(c.Request.Context(), `INSERT INTO public.gomnium_field_reviews(role_id,grid_id,revision,rules)
  VALUES ($1,$2,1,$3) ON CONFLICT DO NOTHING`, role, input.Grid, string(raw))
	} else {
		result, err = m.nav.DB.ExecContext(c.Request.Context(), `UPDATE public.gomnium_field_reviews SET revision=revision+1,rules=$3
  WHERE role_id=$1 AND grid_id=$2 AND revision=$4`, role, input.Grid, string(raw), input.Revision)
	}
	if err != nil {
		return accountError(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return &controller.HTTPError{Status: 409, Code: "field_review_changed"}
	}
	return c.NoContent(204)
}

func pendingFields(fields []grid.ReviewField, r fieldreview.Rules) int {
	count := 0
	for _, f := range fields {
		if r.Fields[f.ID].Revision != f.Revision {
			count++
		}
	}
	return count
}

// FieldReviewAttention summarizes outstanding reviews across applicable roles.
func FieldReviewAttention(s *server.Server, db *sql.DB) AttentionCheck {
	return AttentionCheck{ID: "role-field-reviews", Evaluate: func(ctx context.Context) (*Finding, error) {
		rows, err := applicableReviews(ctx, db, s.GridPermissionMappings())
		if err != nil {
			return nil, err
		}
		schema := s.GridReviewFields()
		pending := 0
		for _, row := range rows {
			if row.Inactive {
				continue
			}
			pending += pendingFields(schema[row.Grid], row.Rules)
		}
		if pending == 0 {
			return nil, nil
		}
		finding := &Finding{TitleKey: "monitor.role_reviews", Detail: fmt.Sprint(pending)}
		// A renamed or unavailable frontend route must not hide the count.
		if pages, err := (nav.Store{DB: db}).Pages(ctx, s.ApplicationPages()); err == nil {
			for _, page := range pages["administration"] {
				if page.ID == "administration.roles" {
					finding.Path = page.Path
					break
				}
			}
		}
		return finding, nil
	}}
}

func (m management) previewReviews(c *controller.Context) error {
	var input struct {
		Grid  string
		Roles []string
	}
	if err := c.DecodeJSON(&input); err != nil {
		return err
	}
	fields, ok := m.server.GridReviewFields()[input.Grid]
	if !ok || len(input.Roles) > 100 {
		return &controller.HTTPError{Status: 400, Code: "invalid_field_review"}
	}
	actor, _ := authentication.From(c.Request)
	catalog, err := m.policy.Catalog(c.Request.Context(), actor)
	if err != nil {
		return accountError(err)
	}
	parents := map[string]string{}
	for _, r := range catalog.Roles {
		parent := ""
		if r.ParentID != nil {
			parent = r.ParentID.String()
		}
		parents[r.ID.String()] = parent
	}
	rows, err := reviewRows(c.Request.Context(), m.nav.DB)
	if err != nil {
		return accountError(err)
	}
	rules := map[string]fieldreview.Rules{}
	for _, row := range rows {
		if row.Grid == input.Grid {
			rules[row.Role] = row.Rules
		}
	}
	var chains [][]fieldreview.Rules
	for _, id := range input.Roles {
		var chain []fieldreview.Rules
		seen := map[string]bool{}
		for id != "" {
			parent, ok := parents[id]
			if !ok || seen[id] {
				return &controller.HTTPError{Status: 400, Code: "invalid_role_hierarchy"}
			}
			seen[id] = true
			chain = append(chain, rules[id])
			id = parent
		}
		chains = append(chains, chain)
	}
	out := map[string]fieldreview.Access{}
	for _, field := range fields {
		out[field.ID] = fieldreview.Effective(field, chains)
	}
	return c.JSON(200, out)
}
