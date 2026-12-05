package administration

import (
	"errors"
	"slices"
	"strings"

	"github.com/gomnium/gomnium/application"
	nav "github.com/gomnium/gomnium/application/navigation/postgres"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	authz "github.com/gomnium/gomnium/auth/middleware/rbac"
	"github.com/gomnium/gomnium/auth/rbac"
	policy "github.com/gomnium/gomnium/auth/rbac/store/orm"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/google/uuid"
)

const (
	NavigationPointsPermission  = "navigation:edit-points"
	NavigationDrawersPermission = "navigation:manage-drawers"
)

type management struct {
	translations Translations
	server       *server.Server
	policy       *policy.Store
	nav          nav.Store
	auth         *rbac.Authorizer
}

func WithManagement(p application.Plugin, s *server.Server, store *policy.Store, n nav.Store, a *rbac.Authorizer, permission string, guard router.Middleware, translations Translations) application.Plugin {
	for _, page := range []application.Page{{MenuPosition: 40, MenuTitleKey: "admin.frontend_routes", ID: "administration.routes", Title: "Routes", Permission: permission}, {MenuPosition: 30, MenuTitleKey: "admin.roles", ID: "administration.roles", Title: "Roles", Permission: permission}, {MenuPosition: 50, MenuTitleKey: "admin.navigation", ID: "administration.navigation", Title: "Navigation", InitialPermission: permission}, {MenuPosition: 60, MenuTitleKey: "admin.translations", ID: "administration.translations", Title: "Translations", Permission: permission}} {
		p.Pages = append(p.Pages, page)
	}
	if p.Permissions == nil {
		p.Permissions = map[string]string{}
	}
	p.Permissions[NavigationPointsPermission] = "Edit links, groups, headings and dividers in navigation drawers."
	p.Permissions[NavigationDrawersPermission] = "Create, configure, delete and restore drawers in the navigation editor."
	p.ActionPermissions = append(p.ActionPermissions, NavigationDrawersPermission)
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
		adapter, err := authz.New(a)
		if err != nil {
			return nil, err
		}
		m := management{translations, s, store, n, a}
		endpoints := controller.Endpoints{
			{ID: "translations", Method: "GET", Path: "/translations", Handler: m.translationView},
			{ID: "fill", Method: "POST", Path: "/translations/fill", Handler: m.translationFill},
			{ID: "provider", Method: "PUT", Path: "/translations/provider", Handler: m.translationProvider},
			{ID: "suggest", Method: "POST", Path: "/translations/suggest", Handler: m.translationSuggest},
			{ID: "translate", Method: "PUT", Path: "/translations", Handler: m.translationSave},
			{ID: "language", Method: "POST", Path: "/translations/languages", Handler: m.translationAdd},
			{ID: "sync", Method: "POST", Path: "/translations/sync", Handler: m.translationSync},
			{ID: "publish", Method: "POST", Path: "/translations/publish", Handler: m.translationPublish},
			{ID: "previewreviews", Method: "POST", Path: "/roles/field-preview", Handler: m.previewReviews},
			{ID: "fieldreviews", Method: "GET", Path: "/roles/field-reviews", Handler: m.reviews},
			{ID: "fieldreview", Method: "PUT", Path: "/roles/{id}/field-review", Handler: m.saveReview},
			{ID: "catalog", Method: "GET", Path: "/roles", Handler: m.catalog},
			{ID: "create", Method: "POST", Path: "/roles", Handler: m.createRole},
			{ID: "roleparent", Method: "PUT", Path: "/roles/{id}/parent", Handler: m.setRoleParent},
			{ID: "deleterole", Method: "DELETE", Path: "/roles/{id}", Handler: m.deleteRole},
			{ID: "grant", Method: "PUT", Path: "/roles/{id}/grant", Handler: m.grant},
			{ID: "delete-language", Method: "DELETE", Path: "/translations/languages", Handler: m.translationRemove},
			{ID: "frontendroutes", Method: "PUT", Path: "/frontend-routes", Handler: m.saveFrontendRoute},
			{ID: "navigation", Method: "GET", Path: "/navigation", Handler: m.navigation},
			{ID: "save", Method: "POST", Path: "/navigation", Handler: m.save},
			{ID: "remove", Method: "DELETE", Path: "/navigation/{id}", Handler: m.remove},
		}
		// A host may install the read-only route without enabling this editor.
		// Keep compatibility with hosts that relied on the plugin registration.
		if mounted, err := r.RouteByPattern("GET", "/api/administration/menu"); errors.Is(err, router.ErrNotFound) {
			endpoints = append(endpoints, controller.Endpoint{ID: "menu", Method: "GET", Path: "/menu", Handler: m.menu})
		} else if err != nil || mounted.Access != router.Secure {
			return nil, errors.New("administration requires a secure menu endpoint")
		}
		for i := range endpoints {
			e := &endpoints[i]
			e.Label = e.ID
			switch e.ID {
			case "navigation", "save":
				e.Route.InitialPermission = permission
			case "remove":
				e.Route = adapter.Protect(e.Route, NavigationPointsPermission)
			case "menu":
				// Read-only role projection for authenticated browser accounts.
			default:
				e.Route.Permissions = []string{permission}
				e.Route.Middleware = []router.Middleware{guard}
			}
			if e.ID == "fieldreview" || e.ID == "save" {
				// Full review schemas and two drawer snapshots can exceed 8 KiB.
				e.Options = []controller.Option{func(o *controller.Options) error {
					o.MaxBodyBytes = 1 << 20
					return nil
				}}
			}
		}
		meta := controller.Metadata{ID: "management", Title: "Administration", SourceLanguage: "en"}
		b, _, err := endpoints.Mount(r, g, meta, func(o *controller.Options) error {
			o.RejectUnknownFields = true
			o.MaxBodyBytes = 8192
			return nil
		})
		if err != nil {
			return nil, err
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
	mappings := m.server.GridPermissionMappings()
	response := map[string]any{"roles": data.Roles, "permissions": data.Permissions, "grants": data.Grants, "mappings": mappings}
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
		reviews, err := applicableReviews(ctx, m.nav.DB, mappings)
		if err != nil {
			return accountError(err)
		}
		schemas := m.server.GridReviewFields()
		pending := map[string]int{}
		for _, review := range reviews {
			if review.Inactive {
				continue
			}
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
	pages, err := m.nav.Pages(c.Request.Context(), m.server.ApplicationPages())
	if err != nil {
		return accountError(err)
	}
	return c.JSON(200, map[string]any{"pages": pages, "drawers": drawers, "entries": entries, "applicationModules": m.server.ApplicationModules()})
}
func (m management) save(c *controller.Context) error {
	var request struct {
		nav.Entry
		Reset    bool                `json:"reset"`
		Before   *nav.DrawerSettings `json:"before"`
		Settings *nav.DrawerChange   `json:"settings"`
		Drawer   string              `json:"drawer"`
		Base     []nav.Entry         `json:"base"`
		Entries  []nav.Entry         `json:"entries"`
	}
	if err := c.DecodeJSON(&request); err != nil {
		return err
	}
	required := []string{NavigationPointsPermission}
	if request.Drawer != "" && (request.Reset || request.Settings != nil) {
		required = []string{NavigationDrawersPermission}
		if request.Settings != nil && !request.Settings.Delete && request.Entries != nil {
			// Older clients can send metadata and a replacement tree together.
			required = append(required, NavigationPointsPermission)
		}
	}
	principal, ok := authentication.From(c.Request)
	if !ok {
		return accountError(rbac.ErrUnauthenticated)
	}
	allowed, err := m.auth.CheckAll(c.Request.Context(), principal, required...)
	if err != nil {
		return accountError(err)
	}
	if !allowed {
		return accountError(rbac.ErrDenied)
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
		if request.Settings != nil && !request.Settings.Delete && !request.Reset && request.Entries == nil {
			err := m.nav.SaveDrawerSettings(c.Request.Context(), request.Drawer, *request.Settings)
			if errors.Is(err, rbac.ErrConflict) {
				return &controller.HTTPError{Status: 409, Code: "drawer_changed"}
			}
			if err != nil {
				return accountError(err)
			}
			return c.NoContent(204)
		}
		if request.Base == nil || request.Entries == nil {
			return accountError(rbac.ErrInvalid)
		}
		if request.Reset {
			declared := m.server.ApplicationPages()[request.Drawer]
			if custom || request.Drawer == application.StandalonePages || slices.Contains(m.server.ApplicationModules(), request.Drawer) || len(declared) == 0 || len(request.Entries) != 0 || request.Settings != nil {
				return accountError(rbac.ErrInvalid)
			}
			if err := m.nav.ResetPluginDrawer(c.Request.Context(), request.Drawer, request.Base, request.Before, declared); err != nil {
				if errors.Is(err, rbac.ErrConflict) {
					return &controller.HTTPError{Status: 409, Code: "drawer_changed"}
				}
				return accountError(err)
			}
			return c.NoContent(204)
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
	entries, err := m.nav.Menu(c.Request.Context(), p, m.auth, m.server.ApplicationPages())
	if err != nil {
		return accountError(err)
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
