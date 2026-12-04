// Package administration exposes account administration and operational monitoring.
package administration

import (
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/gomnium/gomnium/application"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/gomnium/plugin-administration/backend/monitoringtext"
)

const ReadPermission = "settings:read"

func Plugin(s *server.Server, cfg server.Config, authorize router.Middleware, checks ...AttentionCheck) application.Plugin {
	return monitoringPlugin(s, cfg, authorize, nil, checks...)
}
func monitoringPlugin(s *server.Server, cfg server.Config, authorize, manage router.Middleware, checks ...AttentionCheck) application.Plugin {
	return monitoringWithStorage(s, cfg, authorize, manage, nil, checks...)
}
func legacyUptimePath(development bool) (string, error) {
	path := os.Getenv("GOMNIUM_UPTIME_CONFIG")
	if path == "" && development {
		dir := os.Getenv("GOMNIUM_MAC_STATE_DIR")
		if dir == "" {
			root, err := os.UserConfigDir()
			if err != nil {
				return "", err
			}
			dir = filepath.Join(root, "Gomnium Skeleton", "local-dev")
		}
		path = filepath.Join(dir, "uptime.json")
	}
	return path, nil
}
func monitoringWithStorage(s *server.Server, cfg server.Config, authorize, manage router.Middleware, access *uptimeAccess, checks ...AttentionCheck) application.Plugin {
	m := monitor{app: s, cors: cfg.HTTP.CORS, checks: slices.Clone(checks), databases: slices.Sorted(maps.Keys(cfg.Database.Connections)), caches: slices.Sorted(maps.Keys(cfg.Cache.Providers))}
	return application.Plugin{Pages: []application.Page{
		{ID: "settings.dashboard", Title: "Dashboard", Permission: ReadPermission},
		{ID: "settings.scheduler", Title: "Scheduler", Permission: ReadPermission},
		{ID: "settings.uptime", Title: "Uptime", Permission: ReadPermission, Grid: "uptime_checks"},
	}, ImportLocales: monitoringtext.Import, Entry: application.Entry{ID: "settings", API: 1}, AnyPermission: []string{ReadPermission},
		Mount: func() (func() error, error) {
			if access != nil {
				db, err := s.Database("")
				if err != nil {
					return nil, err
				}
				state := &uptimeState{db: db}
				m.uptime = state
				if err = m.mount("/api/settings", authorize); err != nil {
					return nil, err
				}
				return mountUptimeGrid(s, state, cfg, access, authorize, manage)
			}
			path, err := legacyUptimePath(manage != nil && cfg.App.Environment == "development")
			if err != nil {
				return nil, err
			}
			uptime, err := loadUptime(path)
			if err != nil {
				return nil, err
			}
			m.uptime = uptime
			if err = m.mount("/api/settings", authorize); err != nil {
				return nil, err
			}
			if uptime.path == "" {
				return nil, nil
			}
			if !cfg.Scheduler.Enabled {
				if len(uptime.entries) == 0 {
					return nil, nil
				}
				return nil, errors.New("configured uptime checks require the scheduler")
			}
			if manage != nil {
				group, err := s.Router().SecureGroup("/api/settings/uptime")
				if err != nil {
					return nil, err
				}
				opts := router.RouteOptions{Middleware: []router.Middleware{manage}}
				h := http.HandlerFunc(uptime.settings)
				if err = group.GET("/settings", h, opts); err != nil {
					return nil, err
				}
				if err = group.PUT("/settings", h, opts); err != nil {
					return nil, err
				}
			}
			return func() error {
				worker, err := s.Scheduler()
				if err != nil {
					return err
				}
				return uptime.register(worker)
			}, nil
		}}
}
