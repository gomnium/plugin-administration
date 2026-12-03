package administration

import (
	"errors"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/locale"
	"github.com/gomnium/gomnium/locale/filesystem"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"net/http"
	"os"
)

type Translations struct {
	Editor    locale.Editor
	Source    func() (locale.State, error)
	Directory string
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
	return c.JSON(200, struct {
		locale.EditorView
		Options []map[string]string `json:"options"`
	}{v, options})
}
func (m management) translationSync(c *controller.Context) error {
	state, err := m.translations.Source()
	if err != nil {
		return translationError(err)
	}
	for _, d := range m.server.LocaleDescriptors() {
		if !d.Public || d.Source.Other == "" {
			continue
		}
		if old, ok := state.Messages[d.Key]; ok {
			d.Source = old.Source
		}
		msg := locale.Message{Descriptor: d, Revision: d.Revision()}
		state.Messages[d.Key] = msg
		for tag := range state.Languages {
			pair := locale.Pair{Key: d.Key, Language: tag}
			if tr, ok := state.Translations[pair]; ok {
				tr.Revision = msg.Revision
				tr.PublishedRevision = msg.Revision
				state.Translations[pair] = tr
			}
		}
	}
	if err = m.translations.Editor.Sync(c.Request.Context(), state); err != nil {
		return translationError(err)
	}
	return m.translationPublish(c)
}
func (m management) translationPublish(c *controller.Context) error {
	state, err := m.translations.Editor.Store.Load(c.Request.Context())
	if err != nil {
		return translationError(err)
	}
	// Keep runtime revisions above bundled publications when a client switches catalogs.
	state.Version += 1 << 40
	snap, err := locale.NewSnapshot(state)
	if err != nil {
		return translationError(err)
	}
	if err = os.MkdirAll(m.translations.Directory, 0755); err != nil {
		return translationError(err)
	}
	root, err := os.OpenRoot(m.translations.Directory)
	if err != nil {
		return translationError(err)
	}
	defer root.Close()
	pub, err := filesystem.New(root)
	if err == nil {
		_, err = pub.Publish(c.Request.Context(), snap)
	}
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
