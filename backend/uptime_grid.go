package administration

import (
	"context"
	"github.com/gomnium/gomnium/auth"
	"github.com/gomnium/gomnium/auth/rbac"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/grid"
	gridpg "github.com/gomnium/gomnium/grid/postgres"
	"github.com/gomnium/gomnium/orm"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
)

type uptimeAccess struct {
	secrets    *Secrets
	authorizer *rbac.Authorizer
	permission string
}

func mountUptimeGrid(s *server.Server, state *uptimeState, cfg server.Config, access *uptimeAccess, read, manage router.Middleware) (func() error, error) {
	const id = "uptime_checks"
	group, err := s.Router().SecureGroup("/api/settings/uptime/checks")
	if err != nil {
		return nil, err
	}
	var table *grid.Grid
	route := func(action, method, path, label string, fn controller.Func, guard router.Middleware) controller.Endpoint {
		key := access.permission
		if action == "schema" || action == "query" {
			key = ReadPermission
		}
		operation := action
		switch action {
		case "schema":
			operation = "table"
		case "details":
			operation = "edit"
		}
		opts := router.RouteOptions{Grid: id, Wildcard: "/grid/{grid...}", Operation: operation, Permissions: []string{key}, Middleware: []router.Middleware{guard}}
		return controller.Endpoint{ID: action, Label: label, Method: method, Path: path, Handler: fn, Route: opts}
	}

	routes := controller.Endpoints{
		route("schema", "GET", "/grid/schema", "Uptime schema", func(c *controller.Context) error { return table.ViewSchemaAction(c, grid.Table) }, read),
		route("query", "POST", "/grid/query", "Query checks", func(c *controller.Context) error { return table.QueryAction(c) }, read),
		route("create", "POST", "", "Add check", state.mutate, manage),
		route("details", "GET", "/{id}", "Check settings", state.detail, manage),
		route("edit", "PATCH", "/{id}", "Edit check", state.mutate, manage),
		route("delete", "DELETE", "/{id}", "Delete check", state.mutate, manage),
	}
	bindings, bound, err := routes.Mount(s.Router(), group, controller.Metadata{ID: id, Title: "Uptime", SourceLanguage: "en"}, controller.StrictJSON(65536))
	if err != nil {
		return nil, err
	}
	return func() error {
		if _, err := bindings.Finalize(); err != nil {
			return err
		}
		fields := []grid.Field{{ID: "id", Type: grid.UUID, Primary: true, Unique: true}, {ID: "name", LabelKey: "monitor.name", Type: grid.String}, {ID: "kind", LabelKey: "monitor.protocol", Type: grid.String}, {ID: "status", LabelKey: "monitor.status", Type: grid.String}, {ID: "checked", LabelKey: "monitor.checked", Type: grid.String}, {ID: "duration", LabelKey: "monitor.duration", Type: grid.String}, {ID: "folders", LabelKey: "monitor.folders", Type: grid.String}}
		grants := map[string]map[grid.Operation]string{}
		for i := range fields {
			f := &fields[i]
			f.Exposure = orm.Protected
			f.ReadOnly = true
			if f.ID == "name" || f.ID == "kind" {
				f.Sortable = true
				f.FilterOperators = []grid.Operator{grid.ContainsFold}
			}
			grants[f.ID] = map[grid.Operation]string{grid.Read: ReadPermission, grid.SortPermission: ReadPermission, grid.FilterPermission: ReadPermission}
		}
		policy, err := grid.NewRBACPolicy(access.authorizer, ReadPermission, grants, map[string]string{"create": access.permission, "edit": access.permission, "delete": access.permission})
		if err != nil {
			return err
		}
		// Live columns are filled by the grid's cell slots from the in-memory probe snapshot.
		src, err := gridpg.NewProjection(state.db, "SELECT id,name,kind,'' AS status,'' AS checked,'' AS duration,'' AS folders FROM gomnium_uptime_checks", grid.Description{Fields: fields})
		if err != nil {
			return err
		}
		var actions []grid.Action
		for _, key := range []string{"create", "edit", "delete"} {
			placement := grid.RowPlacement
			label := "actions." + key
			if key == "create" {
				placement = grid.Toolbar
				label = "monitor.add_check"
			}
			actions = append(actions, grid.Action{ID: key, Route: id + "." + key, Binding: bound[key], Enabled: true, Placement: placement, LabelKey: label, HideUnavailable: true})
		}
		table, err = grid.New(grid.Config{ID: id, TitleKey: "monitor.uptime", ExternalText: true, HideTitle: true, DisableQuickSearch: true, PageSize: cfg.Grid.PageSize, Policy: policy, Actions: actions, Columns: []string{"name", "kind", "status", "checked", "duration", "folders"}, Identity: &grid.Identity{Resolve: func(_ context.Context, _ auth.Principal, r grid.Row) (string, error) {
			id, ok := r["id"].(string)
			if !ok {
				return "", grid.ErrSource
			}
			return id, nil
		}}}, src)
		if err != nil {
			return err
		}
		s.RegisterGrid(table)
		if cfg.Scheduler.Enabled {
			return state.register(s)
		}
		return nil
	}, nil
}
