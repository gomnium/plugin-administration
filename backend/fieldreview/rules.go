// Package fieldreview stores role decisions against the registered field schema.
package fieldreview

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/gomnium/gomnium/auth"
	"github.com/gomnium/gomnium/grid"
)

// Resolver reads only reviews belonging to this principal and grid. Requirements
// accumulate across assigned roles and their ancestors.
func Resolver(db *sql.DB) grid.RequirementResolver {
	return func(ctx context.Context, p auth.Principal, id string, fields []grid.ReviewField) (map[string]grid.Requirement, error) {
		rows, err := db.QueryContext(ctx, `WITH RECURSIVE assigned(id) AS (
   SELECT role_id FROM public.gomnium_rbac_user_roles WHERE user_id=$1
   UNION SELECT r.parent_id FROM public.gomnium_rbac_roles r JOIN assigned a ON r.id=a.id WHERE r.parent_id IS NOT NULL
  ) SELECT rules FROM public.gomnium_field_reviews JOIN assigned ON assigned.id=role_id WHERE grid_id=$2`, p.User().ID, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		result := map[string]grid.Requirement{}
		for rows.Next() {
			var raw []byte
			var rules Rules
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(raw, &rules); err != nil {
				return nil, err
			}
			rules.addRequirements(result, fields)
		}
		return result, rows.Err()
	}
}

func (r Rules) addRequirements(out map[string]grid.Requirement, fields []grid.ReviewField) {
	for _, f := range fields {
		v, ok := r.Fields[f.ID]
		if !ok || !f.ConfigurableRequired || v.Revision != f.Revision {
			continue
		}
		prev := out[f.ID]
		prev.Create = prev.Create || f.Create && v.Required.Create
		prev.Update = prev.Update || f.Update && v.Required.Update
		if prev.Create || prev.Update {
			out[f.ID] = prev
		}
	}
}

type Decisions struct {
	View   string `json:"view"`
	Create string `json:"create"`
	Update string `json:"update"`
}
type Field struct {
	Required grid.Requirement `json:"required,omitzero"`
	Revision string           `json:"revision"`
	Decisions
}
type Rules struct {
	Defaults Decisions        `json:"defaults"`
	Fields   map[string]Field `json:"fields"`
}

func (d Decisions) valid(inherit bool) bool {
	for _, v := range []string{d.View, d.Create, d.Update} {
		if v != "allow" && v != "deny" && !(inherit && (v == "inherit" || v == "default")) {
			return false
		}
	}
	return true
}
func (r Rules) Valid(schema []grid.ReviewField) bool {
	if !r.Defaults.valid(false) {
		return false
	}
	found := 0
	for _, f := range schema {
		if decision, ok := r.Fields[f.ID]; ok {
			if decision.Revision != f.Revision || !decision.Decisions.valid(true) {
				return false
			}
			if (decision.Required.Create && !f.Create || decision.Required.Update && !f.Update) || (decision.Required != (grid.Requirement{}) && !f.ConfigurableRequired) {
				return false
			}
			found++
		}
	}
	return found == len(r.Fields)
}

type Access struct {
	View   bool `json:"view"`
	Create bool `json:"create"`
	Update bool `json:"update"`
}

// Effective resolves each directly assigned role's child-first lineage, then unions the results.
func Effective(f grid.ReviewField, chains [][]Rules) Access {
	var access Access
	for _, chain := range chains {
		var values Decisions
		for i := len(chain) - 1; i >= 0; i-- {
			r := chain[i]
			field, ok := r.Fields[f.ID]
			if !ok || field.Revision != f.Revision {
				continue
			}
			values = Decisions{
				fieldValue(field.View, values.View, r.Defaults.View),
				fieldValue(field.Create, values.Create, r.Defaults.Create),
				fieldValue(field.Update, values.Update, r.Defaults.Update),
			}
		}
		access.View = access.View || f.View && values.View == "allow"
		access.Create = access.Create || f.Create && values.Create == "allow"
		access.Update = access.Update || f.Update && values.Update == "allow"
	}
	return access
}

func fieldValue(choice, inherited, localDefault string) string {
	switch choice {
	case "inherit":
		if inherited != "" {
			return inherited
		}
		return localDefault
	case "default":
		return localDefault
	default:
		return choice
	}
}
