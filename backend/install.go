package administration

import (
	"github.com/gomnium/gomnium/application"
	nav "github.com/gomnium/gomnium/application/navigation/postgres"
	"github.com/gomnium/gomnium/auth"
	authpg "github.com/gomnium/gomnium/auth/postgres"
	"github.com/gomnium/gomnium/database/migrate"
	"github.com/gomnium/gomnium/server"
	"github.com/gomnium/plugin-administration/backend/translationstore"
	"github.com/gomnium/plugin-administration/backend/uptimestore"
)

// Histories lists the schema owned by the optional Administration UI. The host
// installs authentication, field requirements, locale and navigation separately.
func Histories() []migrate.Factory {
	return []migrate.Factory{uptimestore.Migrations, translationstore.Migrations}
}

type Options struct {
	Auth         *authpg.Runtime
	Navigation   nav.Store
	Translations Translations
	Checks       []AttentionCheck
}

// New composes the PostgreSQL installation. The role management guard and
// permission always come from the same host-selected authentication runtime.
// Call ImportUptime on first startup, even with no import path, to initialize
// the definition revision. New never imports files or applies migrations.
func New(s *server.Server, cfg server.Config, o Options) (application.Plugin, error) {
	r := o.Auth
	if s == nil || r == nil || r.Authorization == nil || r.Authorizer == nil || r.PolicyStore == nil ||
		r.ManagementPermission() == "" || r.AccountDirectory == nil || r.AccountAdmin == nil ||
		r.APIKeys == nil || o.Navigation.DB == nil || o.Translations.Source == nil || o.Translations.Editor.Store == nil {
		return application.Plugin{}, auth.ErrConfiguration
	}
	manage := r.ManagementPermission()
	guard := r.Authorization.Require(manage)
	checks := append([]AttentionCheck{FieldReviewAttention(s, o.Navigation.DB)}, o.Checks...)
	monitor := monitoringWithStorage(s, cfg, r.Authorization.Require(ReadPermission), guard,
		&uptimeAccess{authorizer: r.Authorizer, permission: manage, secrets: o.Translations.Secrets}, checks...)
	plugin := administrationWithMonitor(monitor, s, cfg, r.AccountAdmin, r.AccountGrid, r.APIKeys)
	return WithManagement(plugin, s, r.PolicyStore, o.Navigation, r.Authorizer, manage, guard, o.Translations), nil
}
