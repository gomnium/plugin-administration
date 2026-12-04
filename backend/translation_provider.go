package administration

import (
	"context"
	"database/sql"
	"errors"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/locale"
	"net/url"
	"strings"
)

type providerPublic struct {
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
	Username string `json:"username"`
}
type providerSettings struct {
	providerPublic
	Password string `json:"password"`
	APIKey   string `json:"apiKey"`
}

func (t Translations) providerSettings(ctx context.Context) (providerSettings, bool, error) {
	var cfg providerSettings
	if t.ProviderDB == nil {
		return cfg, false, nil
	}
	err := t.ProviderDB.QueryRowContext(ctx, "SELECT provider,endpoint,username,password,api_key FROM gomnium_translation_provider WHERE id=1").Scan(&cfg.Provider, &cfg.Endpoint, &cfg.Username, &cfg.Password, &cfg.APIKey)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, false, nil
	}
	return cfg, err == nil, err
}

func (s providerSettings) build() (locale.MachineProvider, error) {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (s.Password != "" && s.Username == "") {
		return nil, locale.ErrInvalid
	}
	p, err := locale.NewProvider(s.Provider, map[string]any{"endpoint": s.Endpoint, "username": s.Username, "password": s.Password, "api_key": s.APIKey})
	if err != nil {
		return nil, locale.ErrInvalid
	}
	return p, nil
}
func (t Translations) activeProvider(ctx context.Context) (locale.MachineProvider, error) {
	cfg, stored, err := t.providerSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !stored {
		return t.Provider, nil
	}
	if cfg.Provider == "" {
		return nil, nil
	}
	return cfg.build()
}
func (m management) translationProvider(c *controller.Context) error {
	var cfg providerSettings
	if err := c.DecodeJSON(&cfg); err != nil {
		return err
	}
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.Provider != "" {
		if _, err := cfg.build(); err != nil {
			return translationError(err)
		}
	} else {
		cfg = providerSettings{}
	}
	db := m.translations.ProviderDB
	if db == nil {
		return translationError(locale.ErrUnavailable)
	}
	// Reuse a stored secret only for an unchanged destination and identity.
	_, err := db.ExecContext(c.Request.Context(), `INSERT INTO gomnium_translation_provider AS old (id,provider,endpoint,username,password,api_key) VALUES (1,$1,$2,$3,$4,$5)
 ON CONFLICT (id) DO UPDATE SET provider=$1,endpoint=$2,username=$3,
 password=CASE WHEN $1<>'' AND $4='' AND (old.provider,old.endpoint,old.username)=($1,$2,$3) THEN old.password ELSE $4 END,
 api_key=CASE WHEN $1<>'' AND $5='' AND (old.provider,old.endpoint,old.username)=($1,$2,$3) THEN old.api_key ELSE $5 END`, cfg.Provider, cfg.Endpoint, cfg.Username, cfg.Password, cfg.APIKey)
	if err != nil {
		return translationError(err)
	}
	return c.NoContent(204)
}
