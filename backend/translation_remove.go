package administration

import (
	"context"

	"github.com/gomnium/gomnium/controller"
	"github.com/gomnium/gomnium/locale"
)

func (m management) translationRemove(c *controller.Context) error {
	var input struct {
		Tag string `json:"tag"`
		Version uint64 `json:"version,string"`
	}
	if err := c.DecodeJSON(&input); err != nil {
		return err
	}
	tag, err := locale.CanonicalTag(input.Tag)
	if err != nil {
		return translationError(err)
	}
	source, err := m.translations.Source()
	if err != nil {
		return translationError(err)
	}
	if _, bundled := source.Languages[tag]; bundled {
		return &controller.HTTPError{Status: 409, Code: "bundled_language"}
	}
	store, ok := m.translations.Editor.Store.(interface {
		RemoveLanguage(context.Context, string, uint64) error
	})
	if !ok {
		return translationError(locale.ErrUnavailable)
	}
	if err := store.RemoveLanguage(c.Request.Context(), tag, input.Version); err != nil {
		return translationError(err)
	}
	return m.translationPublish(c)
}
