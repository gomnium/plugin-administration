package administration

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"

	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/locale"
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

func (p providerPublic) binding(field string) []byte {
	return binding("translation-provider", field, p.Provider, p.Endpoint, p.Username)
}

// Each field uses separate associated data so encrypted values cannot be
// swapped between fields or destinations.
func (c providerSettings) transform(f func(string, []byte) (string, error)) (providerSettings, error) {
	var err error
	c.Password, err = f(c.Password, c.binding("password"))
	if err != nil {
		return providerSettings{}, err
	}
	c.APIKey, err = f(c.APIKey, c.binding("apiKey"))
	if err != nil {
		return providerSettings{}, err
	}
	return c, nil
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
	if err != nil {
		return providerSettings{}, false, err
	}
	cfg, err = cfg.transform(t.Secrets.open)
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
	protected, err := cfg.transform(m.translations.Secrets.seal)
	if errors.Is(err, errSecretKey) {
		return &controller.HTTPError{Status: 503, Code: "administration_key_required"}
	}
	if err != nil {
		return translationError(err)
	}
	// A preserved value stays encrypted. Reject legacy values until the
	// operator explicitly migrates them or supplies a replacement.
	result, err := db.ExecContext(c.Request.Context(), `INSERT INTO gomnium_translation_provider AS old (id,provider,endpoint,username,password,api_key) VALUES (1,$1,$2,$3,$4,$5)
 ON CONFLICT (id) DO UPDATE SET provider=$1,endpoint=$2,username=$3,
 password=CASE WHEN $1<>'' AND $4='' AND (old.provider,old.endpoint,old.username)=($1,$2,$3) THEN old.password ELSE $4 END,
 api_key=CASE WHEN $1<>'' AND $5='' AND (old.provider,old.endpoint,old.username)=($1,$2,$3) THEN old.api_key ELSE $5 END
 WHERE $1='' OR (old.provider,old.endpoint,old.username)<>($1,$2,$3)
 OR (($4<>'' OR old.password='' OR starts_with(old.password,$6)) AND ($5<>'' OR old.api_key='' OR starts_with(old.api_key,$6)))`,
		protected.Provider, protected.Endpoint, protected.Username, protected.Password, protected.APIKey, secretPrefix)
	if err == nil {
		var count int64
		count, err = result.RowsAffected()
		if err == nil && count == 0 {
			err = errLegacySecret
		}
	}
	if err != nil {
		return translationError(err)
	}
	return c.NoContent(204)
}
