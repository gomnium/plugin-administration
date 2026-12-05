package administration

import (
	"context"
	"database/sql"
	"errors"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/locale"
	"github.com/gomnium/gomnium/locale/filesystem"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"net/http"
)

type Translations struct {
	Secrets    *Secrets
	ProviderDB *sql.DB
	Provider   locale.MachineProvider
	Editor     locale.Editor
	Source     func() (locale.State, error)
	Directory  string
}

func translationError(err error) error {
	status := http.StatusServiceUnavailable
	switch {
	case errors.Is(err, locale.ErrConflict), errors.Is(err, locale.ErrStale):
		status = 409
	case errors.Is(err, locale.ErrInvalid), errors.Is(err, locale.ErrNotFound):
		status = 400
	}
	return &controller.HTTPError{Status: status, Code: "translation_failed"}
}
func (m management) translationView(c *controller.Context) error {
	v, err := m.translations.Editor.View(c.Request.Context(), c.Request.URL.Query().Get("language"))
	if err != nil {
		return translationError(err)
	}
	options := []map[string]string{}
	for _, base := range language.Supported.BaseLanguages() {
		tag := base.String()
		if len(tag) == 2 {
			options = append(options, map[string]string{"tag": tag, "name": display.English.Languages().Name(base)})
		}
	}
	cfg, stored, err := m.translations.providerSettings(c.Request.Context())
	if err != nil {
		return translationError(err)
	}
	enabled := m.translations.Provider != nil
	if stored {
		enabled = cfg.Provider != ""
	}
	return c.JSON(200, struct {
		locale.EditorView
		MachineEnabled bool                `json:"machineEnabled"`
		Settings       providerPublic      `json:"providerSettings"`
		Providers      []string            `json:"providers"`
		Options        []map[string]string `json:"options"`
	}{v, enabled, cfg.providerPublic, locale.Providers(), options})
}
func (m management) translationSync(c *controller.Context) error {
	if err := m.translations.Initialize(c.Request.Context(), m.server.LocaleDescriptors()); err != nil {
		return translationError(err)
	}
	return c.NoContent(204)
}

// Catalog exposes the host's publication service without provider credentials.
func (t Translations) Catalog() filesystem.Catalog {
	return filesystem.Catalog{Editor: t.Editor, Source: t.Source, Directory: t.Directory}
}

func (t Translations) Initialize(ctx context.Context, descriptors []locale.Descriptor) error {
	return t.Catalog().Initialize(ctx, descriptors)
}

func (m management) translationPublish(c *controller.Context) error {
	err := m.translations.Catalog().Publish(c.Request.Context())
	if err != nil {
		return translationError(err)
	}
	return c.NoContent(204)
}
func (m management) translationSave(c *controller.Context) error {
	var in struct {
		Key, Language string
		Version       uint64 `json:"version,string"`
		Value         locale.Forms
	}
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	actor, ok := authentication.From(c.Request)
	if !ok {
		return &controller.HTTPError{Status: 401, Code: "unauthenticated"}
	}
	if err := m.translations.Editor.Save(c.Request.Context(), actor.User().ID, in.Version, in.Language, in.Key, in.Value); err != nil {
		return translationError(err)
	}
	return m.translationPublish(c)
}
func (m management) translationAdd(c *controller.Context) error {
	var in struct{ Tag, Name string }
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	if err := m.translations.Editor.Add(c.Request.Context(), in.Tag, in.Name); err != nil {
		return translationError(err)
	}
	return m.translationPublish(c)
}

func (m management) translationSuggest(c *controller.Context) error {
	var in struct {
		Key, Language string
		Version       uint64 `json:"version,string"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	provider, err := m.translations.activeProvider(c.Request.Context())
	if err != nil {
		return translationError(err)
	}
	forms, err := m.translations.Editor.Suggest(c.Request.Context(), provider, in.Language, in.Key, in.Version)
	if errors.Is(err, locale.ErrDenied) {
		return &controller.HTTPError{Status: http.StatusForbidden, Code: "translation_denied"}
	}
	if err != nil {
		return translationError(err)
	}
	return c.JSON(200, forms)
}

func (m management) translationFill(c *controller.Context) error {
	var in struct{ Language, After string }
	if err := c.DecodeJSON(&in); err != nil {
		return err
	}
	actor, ok := authentication.From(c.Request)
	if !ok {
		return &controller.HTTPError{Status: 401, Code: "unauthenticated"}
	}
	provider, err := m.translations.activeProvider(c.Request.Context())
	if err != nil {
		return translationError(err)
	}
	result, err := m.translations.Editor.FillMissing(c.Request.Context(), provider, actor.User().ID, in.Language, in.After)
	if err != nil {
		return translationError(err)
	}
	if err = m.translations.Catalog().Publish(c.Request.Context()); err != nil {
		return translationError(err)
	}
	return c.JSON(200, result)
}
