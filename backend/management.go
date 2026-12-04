package administration

import (
	"errors"
	"github.com/gomnium/gomnium/application"
	nav "github.com/gomnium/gomnium/application/navigation/postgres"
	"github.com/gomnium/gomnium/auth/apikey"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/auth/rbac"
	policy "github.com/gomnium/gomnium/auth/rbac/store/orm"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/gomnium/plugin-administration/backend/fieldreview"
	"github.com/google/uuid"
	"slices"
	"strings"
)

type management struct {
	translations Translations
	server       *server.Server
	policy       *policy.Store
	nav          nav.Store
	auth         *rbac.Authorizer
}

func WithManagement(p application.Plugin, s *server.Server, store *policy.Store, n nav.Store, a *rbac.Authorizer, permission string, guard router.Middleware, translations Translations) application.Plugin {
	for _, page := range []application.Page{{MenuPosition: 40, MenuTitleKey: "admin.frontend_routes", ID: "administration.routes", Title: "Routes", Permission: permission}, {MenuPosition: 30, MenuTitleKey: "admin.roles", ID: "administration.roles", Title: "Roles", Permission: permission}, {MenuPosition: 50, MenuTitleKey: "admin.navigation", ID: "administration.navigation", Title: "Navigation", Permission: permission}, {MenuPosition: 60, MenuTitleKey: "admin.translations", ID: "administration.translations", Title: "Translations", Permission: permission}} {
		p.Pages = append(p.Pages, page)
	}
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
		s.SetFieldRequirements(fieldreview.Resolver(n.DB))
		m := management{translations, s, store, n, a}
		routes := []struct {
			id, method, path string
			fn               controller.Func
		}{
			{"translations", "GET", "/translations", m.translationView}, {"fill", "POST", "/translations/fill", m.translationFill}, {"provider", "PUT", "/translations/provider", m.translationProvider}, {"suggest", "POST", "/translations/suggest", m.translationSuggest}, {"translate", "PUT", "/translations", m.translationSave}, {"language", "POST", "/translations/languages", m.translationAdd}, {"sync", "POST", "/translations/sync", m.translationSync}, {"publish", "POST", "/translations/publish", m.translationPublish},
			{"previewreviews", "POST", "/roles/field-preview", m.previewReviews}, {"fieldreviews", "GET", "/roles/field-reviews", m.reviews}, {"fieldreview", "PUT", "/roles/{id}/field-review", m.saveReview},
			{"catalog", "GET", "/roles", m.catalog}, {"create", "POST", "/roles", m.createRole}, {"roleparent", "PUT", "/roles/{id}/parent", m.setRoleParent}, {"deleterole", "DELETE", "/roles/{id}", m.deleteRole}, {"grant", "PUT", "/roles/{id}/grant", m.grant},
			{"delete-language", "DELETE", "/translations/languages", m.translationRemove},
			{"frontendroutes", "PUT", "/frontend-routes", m.saveFrontendRoute},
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
			action, err := b.Bind("management", v.id, v.fn, func(o *controller.Options) error {
				o.RejectUnknownFields = true
				o.MaxBodyBytes = 8192
				if v.id == "fieldreview" {
					o.MaxBodyBytes = 1024 * 1024
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			opts := router.RouteOptions{Name: "management." + v.id}
			if v.id != "menu" {
				opts.Permissions = []string{permission}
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
	response := map[string]any{"roles": data.Roles, "permissions": data.Permissions, "grants": data.Grants, "mappings": m.server.GridPermissionMappings()}
	definitions, err := m.server.ApplicationPermissionDefinitions()
	if err != nil {
		return err
	}
	response["definitions"] = definitions
	declared := m.server.ApplicationPages()
	pages, err := m.nav.Pages(c.Request.Context(), declared)
	if err != nil {
		return accountError(err)
	}
	response["pages"] = pages
	response["components"] = declared
	if c.Request.URL.Query().Get("inventory") == "1" {
		return c.JSON(200, map[string]any{"components": declared, "pages": pages, "routes": m.server.Router().Routes()})
	}
	type endpoint struct {
		router.Route
		Key string
	}
	endpoints := []endpoint{}
	for _, route := range m.server.Router().Routes() {
		if key := route.EndpointPermission(); key != "" {
			endpoints = append(endpoints, endpoint{route, key})
		}
	}
	response["routes"] = endpoints
	if c.Request.URL.Query().Get("summary") == "1" {
		ctx := c.Request.Context()
		rows, err := m.nav.DB.QueryContext(ctx, "SELECT role_id, count(*) FROM public.gomnium_rbac_user_roles GROUP BY role_id")
		if err != nil {
			return accountError(err)
		}
		defer rows.Close()
		users := map[string]int{}
		for rows.Next() {
			var id string
			var count int
			if err := rows.Scan(&id, &count); err != nil {
				return accountError(err)
			}
			users[id] = count
		}
		if err := rows.Err(); err != nil {
			return accountError(err)
		}
		reviews, err := applicableReviews(ctx, m.nav.DB, m.server)
		if err != nil {
			return accountError(err)
		}
		schemas := m.server.GridReviewFields()
		pending := map[string]int{}
		for _, review := range reviews {
			pending[review.Role] += pendingFields(schemas[review.Grid], review.Rules)
		}
		response["users"], response["pending"] = users, pending
	}
	return c.JSON(200, response)
}
func (m management) createRole(c *controller.Context) error {
	var in struct {
		rbac.RoleInput
		ParentID uuid.UUID
	}
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	p, _ := authentication.From(c.Request)
	if in.Key == "" {
		id, err := uuid.NewRandom()
		if err != nil {
			return accountError(err)
		}
		in.Key = "role-" + id.String()
	}
	role, err := m.policy.CreateRoleWithParent(c.Request.Context(), p, in.RoleInput, in.ParentID)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(201, role)
}
func (m management) setRoleParent(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	var in struct{ ParentID *string }
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	if in.ParentID == nil {
		return accountError(rbac.ErrInvalid)
	}
	var parent uuid.UUID
	if *in.ParentID != "" {
		parent, err = uuid.Parse(*in.ParentID)
		if err != nil || parent == uuid.Nil {
			return accountError(rbac.ErrInvalid)
		}
	}
	err = m.policy.SetParent(c.Request.Context(), p, id, parent)
	if errors.Is(err, rbac.ErrCycle) {
		return &controller.HTTPError{Status: 409, Code: "role_parent_cycle"}
	}
	if err != nil {
		return accountError(err)
	}
	return c.NoContent(204)
}
func (m management) deleteRole(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	err = m.policy.DeleteUnusedRole(c.Request.Context(), p, id)
	if errors.Is(err, rbac.ErrConflict) {
		return &controller.HTTPError{Status: 409, Code: "role_in_use"}
	}
	if err != nil {
		return accountError(err)
	}
	return c.NoContent(204)
}
func (m management) grant(c *controller.Context) error {
	p, id, err := target(c)
	if err != nil {
		return err
	}
	var in struct {
		Permission uuid.UUID
		Enabled    *bool
		Path       string
		Methods    []string
	}
	if err = c.DecodeJSON(&in); err != nil {
		return err
	}
	if in.Methods != nil || in.Path != "" {
		if in.Methods == nil || in.Enabled != nil || in.Permission != uuid.Nil {
			return accountError(rbac.ErrInvalid)
		}
		keys := map[string]string{}
		changes := map[string]bool{}
		for _, route := range m.server.Router().Routes() {
			path, method := route.Pattern, route.Method
			if route.Wildcard != "" {
				path = route.Wildcard
				method += " " + route.Operation
			}
			if key := route.EndpointPermission(); path == in.Path && key != "" {
				keys[method] = key
				changes[key] = false
			}
		}
		if len(keys) == 0 {
			return accountError(rbac.ErrInvalid)
		}
		for _, method := range in.Methods {
			key, ok := keys[method]
			if !ok {
				return accountError(rbac.ErrInvalid)
			}
			changes[key] = true
		}
		if err := m.policy.SetDirectPermissions(c.Request.Context(), p, id, changes); err != nil {
			return accountError(err)
		}
		return c.NoContent(204)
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
	drawers, err := m.nav.Drawers(c.Request.Context())
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, map[string]any{"drawers": drawers, "entries": entries, "applicationModules": m.server.ApplicationModules()})
}
func (m management) save(c *controller.Context) error {
	var request struct {
		nav.Entry
		Settings *nav.DrawerChange `json:"settings"`
		Drawer   string            `json:"drawer"`
		Base     []nav.Entry       `json:"base"`
		Entries  []nav.Entry       `json:"entries"`
	}
	if err := c.DecodeJSON(&request); err != nil {
		return err
	}
	pages, err := m.nav.Pages(c.Request.Context(), m.server.ApplicationPages())
	if err != nil {
		return accountError(err)
	}
	if request.Drawer != "" {
		_, customErr := uuid.Parse(strings.TrimPrefix(request.Drawer, "_drawer-"))
		custom := strings.HasPrefix(request.Drawer, "_drawer-") && customErr == nil
		if _, ok := pages[request.Drawer]; !ok && request.Drawer != application.StandalonePages && !custom {
			return accountError(rbac.ErrInvalid)
		}
		if request.Base == nil || request.Entries == nil {
			return accountError(rbac.ErrInvalid)
		}
		for _, e := range request.Entries {
			if e.Target == "" {
				continue
			}
			app, id, _ := strings.Cut(e.Target, "/")
			if !slices.ContainsFunc(pages[app], func(p application.Page) bool { return p.ID == id }) {
				return accountError(rbac.ErrInvalid)
			}
		}
		var changes []nav.DrawerChange
		if request.Settings != nil {
			changes = append(changes, *request.Settings)
		} else if custom {
			drawers, e := m.nav.Drawers(c.Request.Context())
			if e != nil {
				return accountError(e)
			}
			if _, ok := drawers[request.Drawer]; !ok {
				return accountError(rbac.ErrInvalid)
			}
		}
		if err = m.nav.SaveDrawer(c.Request.Context(), request.Drawer, request.Base, request.Entries, changes...); err != nil {
			if errors.Is(err, rbac.ErrConflict) {
				return &controller.HTTPError{Status: 409, Code: "drawer_changed"}
			}
			return accountError(err)
		}
		return c.NoContent(204)
	}
	e := request.Entry
	app, id, _ := strings.Cut(e.Target, "/")
	if e.Owner == "" {
		e.Owner = app
	}
	if _, ok := pages[e.Owner]; !ok && e.Owner != application.StandalonePages {
		return accountError(rbac.ErrInvalid)
	}
	if e.Target != "" && !slices.ContainsFunc(pages[app], func(p application.Page) bool { return p.ID == id }) {
		return accountError(rbac.ErrInvalid)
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
	if p.Session().Key.Provider == apikey.Provider {
		return c.JSON(200, []nav.Entry{})
	}
	entries, err := m.nav.List(c.Request.Context())
	if err != nil {
		return accountError(err)
	}
	pages, err := m.nav.Pages(c.Request.Context(), m.server.ApplicationPages())
	if err != nil {
		return accountError(err)
	}
	drawers, err := m.nav.Drawers(c.Request.Context())
	if err != nil {
		return accountError(err)
	}
	entries = slices.DeleteFunc(entries, func(e nav.Entry) bool {
		_, installed := pages[e.Owner]
		_, custom := drawers[e.Owner]
		return !installed && e.Owner != application.StandalonePages && !(custom && strings.HasPrefix(e.Owner, "_drawer-"))
	})
	targets := map[string]application.Page{}
	for owner, list := range pages {
		for _, page := range list {
			targets[owner+"/"+page.ID] = page
		}
	}
	checks := []rbac.Check{}
	indices := []int{}
	for i, e := range entries {
		if e.Target == "" {
			continue
		}
		page, ok := targets[e.Target]
		if !ok {
			entries[i].Target = ""
			continue
		}
		keys := []string{page.Grant}
		if page.Permission != "" {
			keys = append(keys, page.Permission)
		}
		indices = append(indices, i)
		checks = append(checks, rbac.Check{Match: rbac.All, Keys: keys})
	}
	if len(checks) > 0 {
		allowed, err := m.auth.CheckMany(c.Request.Context(), p, checks)
		if err != nil {
			return accountError(err)
		}
		for i, yes := range allowed {
			if !yes {
				entries[indices[i]].Target = ""
			}
		}
	}
	entries = slices.DeleteFunc(entries, func(e nav.Entry) bool { return e.Kind == "link" && e.Target == "" })
	for i := range entries {
		if d, ok := drawers[entries[i].Owner]; ok {
			entries[i].Drawer = &d
			delete(drawers, entries[i].Owner)
		}
	}
	return c.JSON(200, entries)
}

func (m management) saveFrontendRoute(c *controller.Context) error {
	var in nav.FrontendRoute
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	if err := m.nav.SavePage(c.Request.Context(), m.server.ApplicationPages(), in); err != nil {
		if errors.Is(err, rbac.ErrConflict) {
			return &controller.HTTPError{Status: 409, Code: "route_path_in_use"}
		}
		return accountError(err)
	}
	return c.NoContent(204)
}
