package administration

import (
	"net/http"

	"github.com/gomnium/gomnium/auth/apikey"
	keys "github.com/gomnium/gomnium/auth/apikey/postgres"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/grid"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
)

type keyAPI struct {
	keys *keys.Store
	grid *grid.Grid
}

func mountServiceAccounts(s *server.Server, group *router.Group, store *keys.Store, size int) (func() error, error) {
	api := &keyAPI{keys: store}
	const id = "service_accounts"
	route := func(action, method, path, label string, fn controller.Func) controller.Endpoint {
		opts := router.RouteOptions{Permissions: store.ManagementPermissions()}
		switch action {
		case "schema", "query", "details":
			opts.Permissions = []string{apikey.ReadPermission}
		case "capabilities":
			opts.Permissions = nil
		}
		switch action {
		case "schema", "query", "create", "details", "edit", "delete":
			opts.Grid, opts.Wildcard, opts.Operation = id, "/service-accounts/grid/{grid...}", action
		case "rotate", "revoke":
			opts.PreviousPattern = "/service-accounts" + path
			path = "/" + action + "/{id}"
		}
		return controller.Endpoint{ID: action, Label: label, Method: method, Path: "/service-accounts" + path, Handler: fn, Route: opts}
	}

	routes := controller.Endpoints{
		route("schema", "GET", "/grid/schema", "Service account grid schema", func(c *controller.Context) error { return api.grid.ViewSchemaAction(c, grid.Table) }),
		route("query", "POST", "/grid/query", "Query service accounts", func(c *controller.Context) error { return api.grid.QueryAction(c) }),
		route("capabilities", "GET", "/capabilities", "Available actions", api.capabilities),
		route("roles", "GET", "/roles", "Assignable roles", api.roles),
		route("create", "POST", "", "Create service account", api.create),
		route("details", "GET", "/{id}", "Endpoint usage", api.report),
		route("edit", "PATCH", "/{id}/limits", "Edit limits", api.limits),
		route("rotate", "POST", "/{id}/rotate", "Rotate key", api.rotate),
		route("delete", "DELETE", "/{id}", "Delete service account", api.remove),
		route("revoke", "POST", "/{id}/revoke", "Revoke key", api.revoke),
	}
	b, actions, err := routes.Mount(s.Router(), group, controller.Metadata{ID: id, Title: "Service accounts", SourceLanguage: "en"}, controller.StrictJSON(32768))
	if err != nil {
		return nil, err
	}
	return func() error {
		if _, err := b.Finalize(); err != nil {
			return err
		}
		var err error
		api.grid, err = store.Grid(size, actions["details"], actions["edit"], actions["create"], actions["delete"])
		if err == nil {
			s.RegisterGrid(api.grid)
		}
		return err
	}, nil
}

func (a keyAPI) capabilities(c *controller.Context) error {
	p, _ := authentication.From(c.Request)
	valid, err := a.keys.CanManage(c.Request.Context(), p)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, map[string]bool{"manage": valid})
}
func (a keyAPI) roles(c *controller.Context) error {
	p, _ := authentication.From(c.Request)
	v, err := a.keys.Roles(c.Request.Context(), p)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, v)
}
func (a keyAPI) report(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	v, err := a.keys.Report(c.Request.Context(), p, id)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, v)
}
func (a keyAPI) create(c *controller.Context) error {
	p, _ := authentication.From(c.Request)
	var in apikey.Create
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	v, err := a.keys.Create(c.Request.Context(), p, in)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusCreated, v)
}
func (a keyAPI) limits(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	var in apikey.Limits
	if err = c.DecodeJSON(&in); err != nil {
		return err
	}
	if err = a.keys.Limits(c.Request.Context(), p, id, in); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
func (a keyAPI) rotate(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	var in struct {
		NeverExpires bool `json:"neverExpires"`
		LifetimeDays int  `json:"lifetimeDays"`
	}
	if err = c.DecodeJSON(&in); err != nil {
		return err
	}
	v, err := a.keys.RotateWithExpiry(c.Request.Context(), p, id, in.LifetimeDays, in.NeverExpires)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, v)
}
func (a keyAPI) remove(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	if err := a.keys.Delete(c.Request.Context(), p, id); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
func (a keyAPI) revoke(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	if err = a.keys.Revoke(c.Request.Context(), p, id); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
