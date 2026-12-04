package administration

import (
	"errors"
	"github.com/gomnium/gomnium/grid"
	"github.com/gomnium/gomnium/scheduler"
	"net/http"
	"time"

	"github.com/gomnium/gomnium/application"
	"github.com/gomnium/gomnium/auth"
	"github.com/gomnium/gomnium/auth/admin"
	"github.com/gomnium/gomnium/auth/apikey"
	keys "github.com/gomnium/gomnium/auth/apikey/postgres"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/auth/rbac"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/google/uuid"
)

// Administration extends the existing settings installation with independently
// authorized account administration. Plugin remains the monitoring-only install.
func Administration(s *server.Server, cfg server.Config, monitorRead router.Middleware, accounts *admin.Service, buildGrid func(int, *controller.BoundAction, *controller.BoundAction, *controller.BoundAction) (*grid.Grid, error), keys *keys.Store, checks ...AttentionCheck) application.Plugin {
	return administrationWithMonitor(Plugin(s, cfg, monitorRead, checks...), s, cfg, accounts, buildGrid, keys)
}

// AdministrationWithUptimeSettings uses a separate permission guard for configuring probes.
func AdministrationWithUptimeSettings(s *server.Server, cfg server.Config, monitorRead, manage router.Middleware, accounts *admin.Service, buildGrid func(int, *controller.BoundAction, *controller.BoundAction, *controller.BoundAction) (*grid.Grid, error), keys *keys.Store, checks ...AttentionCheck) application.Plugin {
	return administrationWithMonitor(monitoringPlugin(s, cfg, monitorRead, manage, checks...), s, cfg, accounts, buildGrid, keys)
}

// AdministrationWithDatabaseUptime mounts the persistent uptime grid and its scheduler.
func AdministrationWithDatabaseUptime(s *server.Server, cfg server.Config, authorizer *rbac.Authorizer, permission string, monitorRead, manage router.Middleware, accounts *admin.Service, buildGrid func(int, *controller.BoundAction, *controller.BoundAction, *controller.BoundAction) (*grid.Grid, error), keys *keys.Store, checks ...AttentionCheck) application.Plugin {
	monitor := monitoringWithStorage(s, cfg, monitorRead, manage, &uptimeAccess{authorizer, permission}, checks...)
	return administrationWithMonitor(monitor, s, cfg, accounts, buildGrid, keys)
}
func administrationWithMonitor(p application.Plugin, s *server.Server, cfg server.Config, accounts *admin.Service, buildGrid func(int, *controller.BoundAction, *controller.BoundAction, *controller.BoundAction) (*grid.Grid, error), keys *keys.Store) application.Plugin {
	p.ID = "administration"
	p.Permissions = map[string]string{
		admin.StatusPermission:     "Enable or disable sign-in for an account.",
		admin.InactivityPermission: "Read and change the inactivity policy used to disable dormant accounts.",
		admin.PasswordPermission:   "Reset an account’s local password.",
		admin.RevokePermission:     "Sign the account out of its active sessions.",
		admin.ProfilePermission:    "Change an account’s contact profile.",
	}
	p.Pages = []application.Page{
		{MenuPosition: 10, MenuTitleKey: "admin.users", ID: "administration.accounts", Title: "Users & sessions", Permission: admin.ReadPermission, Grid: "accounts"},
		{MenuPosition: 20, MenuTitleKey: "keys.title", ID: "administration.service-accounts", Title: "Service accounts", Permission: apikey.ReadPermission, Grid: "service_accounts"},
		{MenuPosition: 100, MenuTitleKey: "monitor.dashboard", MenuSection: "Monitoring", MenuSectionKey: "admin.monitoring", ID: "settings.dashboard", Title: "Dashboard", Permission: ReadPermission},
		{MenuPosition: 110, MenuTitleKey: "monitor.scheduler", ID: "settings.scheduler", Title: "Scheduler", Permission: ReadPermission},
		{MenuPosition: 120, MenuTitleKey: "monitor.uptime", ID: "settings.uptime", Title: "Uptime", Permission: ReadPermission, Grid: "uptime_checks"},
	}
	monitorMount := p.Mount
	p.AnyPermission = append(p.AnyPermission, admin.ReadPermission, apikey.ReadPermission)
	p.ActionPermissions = []string{apikey.ManagePermission, admin.CreatePermission, admin.RevokePermission, admin.StatusPermission, admin.ProfilePermission, admin.PasswordPermission, admin.InactivityPermission}
	p.Mount = func() (func() error, error) {
		if accounts == nil || buildGrid == nil || keys == nil {
			return nil, auth.ErrConfiguration
		}
		finish, err := monitorMount()
		if err != nil {
			return nil, err
		}
		group, err := s.Router().SecureGroup("/api/administration")
		if err != nil {
			return nil, err
		}
		finishKeys, err := mountServiceAccounts(s, group, keys, cfg.Grid.PageSize)
		if err != nil {
			return nil, err
		}
		api := &accountAPI{accounts: accounts, scheduled: cfg.Scheduler.Enabled}
		routes := []struct {
			id, method, path, label string
			handler                 controller.Func
		}{
			{"create", "POST", "/accounts", "Add user", api.create},
			{"summary", "GET", "/accounts/summary", "Account totals", api.summary},
			{"schema", "GET", "/accounts/grid/schema", "Grid schema", func(c *controller.Context) error { return api.grid.ViewSchemaAction(c, grid.Table) }},
			{"query", "POST", "/accounts/grid/query", "Grid query", func(c *controller.Context) error { return api.grid.QueryAction(c) }},
			{"details", "GET", "/accounts/{id}", "View account", api.detail},
			{"edit", "PATCH", "/accounts/{id}/profile", "Edit profile", api.profile},
			{"revoke", "POST", "/accounts/{id}/revoke-sessions", "Sign out everywhere", api.revoke},
			{"status", "PATCH", "/accounts/{id}/status", "Change status", api.status},
			{"reset_password", "POST", "/accounts/{id}/password", "Reset local password", api.password},
			{"inactivity", "GET", "/accounts/inactivity", "Inactivity policy", api.inactivity},
			{"set_inactivity", "PUT", "/accounts/inactivity", "Update inactivity policy", api.setInactivity},
		}
		meta := controller.Metadata{ID: "accounts", Title: "Users and sessions", SourceLanguage: "en"}
		for _, route := range routes {
			meta.Actions = append(meta.Actions, controller.ActionMetadata{ID: route.id, Label: route.label, RouteNames: []string{"accounts." + route.id}})
		}
		descriptor, err := controller.NewDescriptor(meta)
		if err != nil {
			return nil, err
		}
		bindings, err := controller.NewBindings(s.Router(), descriptor)
		if err != nil {
			return nil, err
		}
		bound := map[string]*controller.BoundAction{}
		for _, route := range routes {
			action, err := bindings.Bind("accounts", route.id, route.handler, func(o *controller.Options) error {
				o.RejectUnknownFields = true
				o.StrictResponse = true
				o.MaxBodyBytes = 32768
				return nil
			})
			if err != nil {
				return nil, err
			}
			required := []string{admin.ReadPermission}
			switch route.id {
			case "create":
				required = append(required, admin.CreatePermission)
			case "edit":
				required = append(required, admin.ProfilePermission)
			case "status":
				required = append(required, admin.StatusPermission)
			case "reset_password":
				required = append(required, admin.PasswordPermission)
			case "revoke":
				required = append(required, admin.RevokePermission)
			case "inactivity", "set_inactivity":
				required = append(required, admin.InactivityPermission)
			}
			options := router.RouteOptions{Permissions: required, Name: "accounts." + route.id}
			switch route.id {
			case "schema", "query", "create", "details", "edit":
				options.Grid = "accounts"
				options.Wildcard = "/accounts/grid/{grid...}"
				options.Operation = route.id
			}
			if route.id == "status" {
				options.Grid = "accounts"
				options.Field = "status"
			}
			switch route.id {
			case "revoke":
				options.PreviousPattern = route.path
				route.path = "/accounts/revoke-sessions/{id}"
			case "reset_password":
				options.PreviousPattern = route.path
				route.path = "/accounts/reset-password/{id}"
			case "status":
				options.PreviousPattern = route.path
				route.path = "/accounts/status/{id}"
			}
			if err = action.Handle(group, route.method, route.path, options); err != nil {
				return nil, err
			}
			bound[route.id] = action
		}
		return func() error {
			if finish != nil {
				if err := finish(); err != nil {
					return err
				}
			}
			if err := finishKeys(); err != nil {
				return err
			}
			if _, err := bindings.Finalize(); err != nil {
				return err
			}
			api.grid, err = buildGrid(cfg.Grid.PageSize, bound["details"], bound["edit"], bound["create"])
			if err != nil {
				return err
			}
			s.RegisterGrid(api.grid)
			if cfg.Scheduler.Enabled {
				worker, err := s.Scheduler()
				if err != nil {
					return err
				}
				if _, err = worker.Add(scheduler.JobSpec{Name: "API usage retention", Tags: []string{"administration"}, Schedule: scheduler.Interval(24 * time.Hour), Singleton: true}, keys.PruneUsage); err != nil {
					return err
				}
				_, err = worker.Add(scheduler.JobSpec{Name: "Inactive accounts", Tags: []string{"administration"}, Schedule: scheduler.Interval(time.Hour), Singleton: true}, accounts.EnforceInactivity)
				return err
			}
			return nil
		}, nil
	}
	return p
}

type accountAPI struct {
	accounts  *admin.Service
	grid      *grid.Grid
	scheduled bool
}

func accountError(err error) error {
	switch {
	case errors.Is(err, rbac.ErrUnauthenticated):
		return &controller.HTTPError{Status: http.StatusUnauthorized, Code: "unauthenticated"}
	case errors.Is(err, rbac.ErrDenied):
		return &controller.HTTPError{Status: http.StatusForbidden, Code: "forbidden"}
	case errors.Is(err, apikey.ErrInvalid), errors.Is(err, rbac.ErrInvalid), errors.Is(err, admin.ErrInvalid), errors.Is(err, auth.ErrConfiguration):
		return &controller.HTTPError{Status: http.StatusBadRequest, Code: "invalid_request"}
	case errors.Is(err, apikey.ErrNotFound), errors.Is(err, rbac.ErrNotFound), errors.Is(err, auth.ErrUnknownIdentity):
		return &controller.HTTPError{Status: http.StatusNotFound, Code: "account_not_found"}
	case errors.Is(err, auth.ErrConflict):
		return &controller.HTTPError{Status: http.StatusConflict, Code: "account_conflict"}
	default:
		return &controller.HTTPError{Status: http.StatusServiceUnavailable, Code: "accounts_unavailable"}
	}
}

func (a accountAPI) create(c *controller.Context) error {
	actor, _ := authentication.From(c.Request)
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := c.DecodeJSON(&body); err != nil {
		return err
	}
	if err := a.accounts.CreateLocal(c.Request.Context(), actor, body.Login, body.Password); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a accountAPI) summary(c *controller.Context) error {
	actor, _ := authentication.From(c.Request)
	result, err := a.accounts.Summary(c.Request.Context(), actor)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, result)
}

func target(c *controller.Context) (auth.Principal, uuid.UUID, error) {
	actor, ok := authentication.From(c.Request)
	if !ok {
		return actor, uuid.Nil, accountError(rbac.ErrUnauthenticated)
	}
	id, err := uuid.Parse(c.Request.PathValue("id"))
	if err != nil || id == uuid.Nil {
		return actor, uuid.Nil, accountError(admin.ErrInvalid)
	}
	return actor, id, nil
}

func (a accountAPI) detail(c *controller.Context) error {
	actor, id, err := target(c)
	if err != nil {
		return err
	}
	detail, err := a.accounts.Detail(c.Request.Context(), actor, id)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, detail)
}

func (a accountAPI) revoke(c *controller.Context) error {
	actor, id, err := target(c)
	if err != nil {
		return err
	}
	if err = a.accounts.RevokeSessions(c.Request.Context(), actor, id); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a accountAPI) status(c *controller.Context) error {
	actor, id, err := target(c)
	if err != nil {
		return err
	}
	var body struct {
		Disabled *bool `json:"disabled"`
	}
	if err = c.DecodeJSON(&body); err != nil {
		return err
	}
	if body.Disabled == nil {
		return accountError(admin.ErrInvalid)
	}
	if err = a.accounts.SetDisabled(c.Request.Context(), actor, id, *body.Disabled); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a accountAPI) profile(c *controller.Context) error {
	actor, id, err := target(c)
	if err != nil {
		return err
	}
	var body struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
	if err = c.DecodeJSON(&body); err != nil {
		return err
	}
	if body.Name == nil || body.Email == nil {
		return accountError(admin.ErrInvalid)
	}
	if err = a.accounts.UpdateProfile(c.Request.Context(), actor, id, admin.Profile{Name: *body.Name, Email: *body.Email}); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
func (a accountAPI) password(c *controller.Context) error {
	actor, id, err := target(c)
	if err != nil {
		return err
	}
	var body struct {
		Password string `json:"password"`
	}
	if err = c.DecodeJSON(&body); err != nil {
		return err
	}
	if err = a.accounts.ResetPassword(c.Request.Context(), actor, id, body.Password); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
func (a accountAPI) inactivity(c *controller.Context) error {
	actor, _ := authentication.From(c.Request)
	policy, err := a.accounts.Inactivity(c.Request.Context(), actor)
	if err != nil {
		return accountError(err)
	}
	return c.JSON(http.StatusOK, struct {
		admin.InactivityPolicy
		Scheduled bool `json:"scheduled"`
	}{policy, a.scheduled})
}
func (a accountAPI) setInactivity(c *controller.Context) error {
	actor, _ := authentication.From(c.Request)
	var body struct {
		UseDefault bool `json:"useDefault"`
		Days       *int `json:"days"`
	}
	if err := c.DecodeJSON(&body); err != nil {
		return err
	}
	if body.UseDefault && body.Days == nil {
		if err := a.accounts.ResetInactivity(c.Request.Context(), actor); err != nil {
			return accountError(err)
		}
		return c.NoContent(http.StatusNoContent)
	}
	if body.UseDefault || body.Days == nil || *body.Days > 0 && !a.scheduled {
		return accountError(admin.ErrInvalid)
	}
	if err := a.accounts.SetInactivity(c.Request.Context(), actor, *body.Days); err != nil {
		return accountError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
