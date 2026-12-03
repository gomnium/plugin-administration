package administration

import (
	"github.com/gomnium/gomnium/application"
	nav "github.com/gomnium/gomnium/application/navigation/postgres"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/auth/rbac"
	policy "github.com/gomnium/gomnium/auth/rbac/store/orm"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/google/uuid"
)

type management struct {
	translations Translations
	server       *server.Server
	policy       *policy.Store
	nav          nav.Store
	auth         *rbac.Authorizer
}

func WithManagement(p application.Plugin, s *server.Server, store *policy.Store, n nav.Store, a *rbac.Authorizer, permission string, guard router.Middleware, translations Translations) application.Plugin {
	r := s.Router()
	base := p.Mount
	p.AnyPermission = append(p.AnyPermission, permission)
	p.Mount = func() (func() error, error) {
		finish, err := base()
		if err != nil {
			return nil, err
		}
		g, err := r.SecureGroup("/api/administration")
		if err != nil {
			return nil, err
		}
		m := management{translations, s, store, n, a}
		routes := []struct {
			id, method, path string
			fn               controller.Func
		}{
			{"translations", "GET", "/translations", m.translationView}, {"translate", "PUT", "/translations", m.translationSave}, {"language", "POST", "/translations/languages", m.translationAdd}, {"sync", "POST", "/translations/sync", m.translationSync}, {"publish", "POST", "/translations/publish", m.translationPublish},
			{"catalog", "GET", "/roles", m.catalog}, {"create", "POST", "/roles", m.createRole}, {"grant", "PUT", "/roles/{id}/grant", m.grant},
			{"navigation", "GET", "/navigation", m.navigation}, {"save", "POST", "/navigation", m.save}, {"remove", "DELETE", "/navigation/{id}", m.remove}, {"menu", "GET", "/menu", m.menu},
		}
		meta := controller.Metadata{ID: "management", Title: "Administration", SourceLanguage: "en"}
		for _, v := range routes {
			meta.Actions = append(meta.Actions, controller.ActionMetadata{ID: v.id, Label: v.id, RouteNames: []string{"management." + v.id}})
		}
		d, err := controller.NewDescriptor(meta)
		if err != nil {
			return nil, err
		}
		b, err := controller.NewBindings(r, d)
		if err != nil {
			return nil, err
		}
		for _, v := range routes {
			action, err := b.Bind("management", v.id, v.fn, func(o *controller.Options) error { o.RejectUnknownFields = true; o.MaxBodyBytes = 8192; return nil })
			if err != nil {
				return nil, err
			}
			opts := router.RouteOptions{Name: "management." + v.id}
			if v.id != "menu" {
				opts.Middleware = []router.Middleware{guard}
			}
			if err = action.Handle(g, v.method, v.path, opts); err != nil {
				return nil, err
			}
		}
		return func() error {
			if finish != nil {
				if err := finish(); err != nil {
					return err
				}
			}
			_, err := b.Finalize()
			return err
		}, nil
	}
	return p
}
func (m management) catalog(c *controller.Context) error {
	p, _ := authentication.From(c.Request)
	data, err := m.policy.Catalog(c.Request.Context(), p)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, map[string]any{"roles": data.Roles, "permissions": data.Permissions, "grants": data.Grants, "mappings": m.server.GridPermissionMappings()})
}
func (m management) createRole(c *controller.Context) error {
	var in rbac.RoleInput
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	p, _ := authentication.From(c.Request)
	role, err := m.policy.CreateRole(c.Request.Context(), p, in)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(201, role)
}
func (m management) grant(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	var in struct {
		Permission uuid.UUID
		Enabled    *bool
	}
	if err = c.DecodeJSON(&in); err != nil {
		return err
	}
	if in.Enabled == nil {
		return accountError(rbac.ErrInvalid)
	}
	change := m.policy.GrantPermission
	if !*in.Enabled {
		change = m.policy.RevokePermission
	}
	if err = change(c.Request.Context(), p, id, in.Permission); err != nil {
		return accountError(err)
	}
	return c.NoContent(204)
}
func (m management) navigation(c *controller.Context) error {
	entries, err := m.nav.List(c.Request.Context())
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, map[string]any{"entries": entries, "routes": m.server.Router().Routes()})
}
func (m management) save(c *controller.Context) error {
	var e nav.Entry
	if err := c.DecodeJSON(&e); err != nil {
		return err
	}
	if err := m.nav.Save(c.Request.Context(), e); err != nil {
		return accountError(err)
	}
	return c.NoContent(204)
}
func (m management) remove(c *controller.Context) error {
	_, id, err := target(c)
	if err != nil {
		return err
	}
	if err = m.nav.Remove(c.Request.Context(), id); err != nil {
		return accountError(err)
	}
	return c.NoContent(204)
}
func (m management) menu(c *controller.Context) error {
	p, ok := authentication.From(c.Request)
	if !ok {
		return accountError(rbac.ErrUnauthenticated)
	}
	entries, err := m.nav.Visible(c.Request.Context(), p, m.auth)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, entries)
}
