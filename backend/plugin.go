// Package administration exposes account administration and operational monitoring.
package administration

import (
	"maps"
	"slices"

	"github.com/gomnium/gomnium/application"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
)

const ReadPermission = "settings:read"

func Plugin(s *server.Server, cfg server.Config, authorize router.Middleware, checks ...AttentionCheck) application.Plugin {
	m := monitor{app: s, checks: slices.Clone(checks), databases: slices.Sorted(maps.Keys(cfg.Database.Connections)), caches: slices.Sorted(maps.Keys(cfg.Cache.Providers))}
	return application.Plugin{Entry: application.Entry{ID: "settings", API: 1}, AnyPermission: []string{ReadPermission},
		Mount: func() (func() error, error) { return nil, m.mount("/api/settings", authorize) }}
}
