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
	routes := []struct {
		id, method, path, label string
		fn                      controller.Func
	}{
		{"schema", "GET", "/grid/schema", "Service account grid schema", func(c *controller.Context) error { return api.grid.ViewSchemaAction(c, grid.Table) }},
		{"query", "POST", "/grid/query", "Query service accounts", func(c *controller.Context) error { return api.grid.QueryAction(c) }},
		{"capabilities", "GET", "/capabilities", "Available actions", api.capabilities}, {"roles", "GET", "/roles", "Assignable roles", api.roles},
		{"create", "POST", "", "Create service account", api.create}, {"details", "GET", "/{id}", "Endpoint usage", api.report},
		{"edit", "PATCH", "/{id}/limits", "Edit limits", api.limits}, {"rotate", "POST", "/{id}/rotate", "Rotate key", api.rotate},
		{"delete", "DELETE", "/{id}", "Delete service account", api.remove},
		{"revoke", "POST", "/{id}/revoke", "Revoke key", api.revoke},
	}
	meta := controller.Metadata{ID: id, Title: "Service accounts", SourceLanguage: "en"}
	for _, r := range routes {
		meta.Actions = append(meta.Actions, controller.ActionMetadata{ID: r.id, Label: r.label, RouteNames: []string{id + "." + r.id}})
	}
	d, err := controller.NewDescriptor(meta)
	if err != nil {
		return nil, err
	}
	b, err := controller.NewBindings(s.Router(), d)
	if err != nil {
		return nil, err
	}
	actions := map[string]*controller.BoundAction{}
	for _, r := range routes {
		a, err := b.Bind(id, r.id, r.fn, func(o *controller.Options) error {
			o.RejectUnknownFields = true
			o.StrictResponse = true
			o.MaxBodyBytes = 32768
			return nil
		})
		if err != nil {
			return nil, err
		}
		required := store.ManagementPermissions()
		switch r.id {
		case "schema", "query", "details":
			required = []string{apikey.ReadPermission}
		case "capabilities":
			required = nil
		}
		options := router.RouteOptions{Permissions: required, Name: id + "." + r.id}
		switch r.id {
		case "schema", "query", "create", "details", "edit", "delete":
			options.Grid = id
			options.Wildcard = "/service-accounts/grid/{grid...}"
			options.Operation = r.id
		}
		switch r.id {
		case "rotate":
			options.PreviousPattern = "/service-accounts" + r.path
			r.path = "/rotate/{id}"
		case "revoke":
			options.PreviousPattern = "/service-accounts" + r.path
			r.path = "/revoke/{id}"
		}
		if err = a.Handle(group, r.method, "/service-accounts"+r.path, options); err != nil {
			return nil, err
		}
		actions[r.id] = a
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
