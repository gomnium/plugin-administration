// Package administration exposes account administration and operational monitoring.
package administration

import (
	"errors"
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

// MonitoringFromFile mounts read-only probes from an explicit host-owned file.
// Changes require a restart. No settings file is ever discovered or rewritten.
func MonitoringFromFile(s *server.Server, cfg server.Config, authorize router.Middleware, path string, checks ...AttentionCheck) application.Plugin {
	return monitoring(s, cfg, authorize, nil, nil, path, checks...)
}
func monitoringWithStorage(s *server.Server, cfg server.Config, authorize, manage router.Middleware, access *uptimeAccess, checks ...AttentionCheck) application.Plugin {
	return monitoring(s, cfg, authorize, manage, access, "", checks...)
}

func monitoring(s *server.Server, cfg server.Config, authorize, manage router.Middleware, access *uptimeAccess, path string, checks ...AttentionCheck) application.Plugin {
	var gridID string
	if access != nil {
		gridID = "uptime_checks"
	}
	m := monitor{access: access, manage: manage, app: s, cors: cfg.HTTP.CORS, checks: slices.Clone(checks)}
	return application.Plugin{Pages: []application.Page{
		{ID: "settings.dashboard", Title: "Dashboard", Permission: ReadPermission},
		{ID: "settings.scheduler", Title: "Scheduler", Permission: ReadPermission},
		{ID: "settings.uptime", Title: "Uptime", Permission: ReadPermission, Grid: gridID},
	}, ImportLocales: monitoringtext.Import, Entry: application.Entry{ID: "settings", API: 1}, AnyPermission: []string{ReadPermission},
		Mount: func() (func() error, error) {
			m.databases, m.caches = s.DatabaseNames(), s.CacheNames()
			if access != nil {
				db, err := s.Database("")
				if err != nil {
					return nil, err
				}
				state := &uptimeState{db: db, secrets: access.secrets}
				m.uptime = state
				if err = m.mount("/api/settings", authorize); err != nil {
					return nil, err
				}
				return mountUptimeGrid(s, state, cfg, access, authorize, manage)
			}
			uptime, err := loadUptime(path)
			if err != nil {
				return nil, err
			}
			m.uptime = uptime
			if err = m.mount("/api/settings", authorize); err != nil {
				return nil, err
			}
			if len(uptime.entries) == 0 {
				return nil, nil
			}
			if !cfg.Scheduler.Enabled {
				return nil, errors.New("configured uptime checks require the scheduler")
			}
			return func() error { return uptime.register(s) }, nil
		}}
}
