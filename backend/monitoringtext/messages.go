// Package monitoringtext supplies the public messages for the monitoring module.
// Applications may override them when publishing their locale catalogs.
package monitoringtext

import (
	_ "embed"
	"encoding/json"
	"github.com/gomnium/gomnium/locale"
)

//go:embed messages.json
var catalogs []byte

// Messages returns an independent dictionary for the requested catalog.
func Messages(language string) map[string]string {
	var all map[string]map[string]string
	if err := json.Unmarshal(catalogs, &all); err != nil {
		panic(err)
	}
	return all[language]
}

// Import supplies all bundled languages to the host translation editor.
func Import(s *locale.State) error {
	var all map[string]map[string]string
	if err := json.Unmarshal(catalogs, &all); err != nil {
		return err
	}
	if err := locale.ImportBundle(s, "administration", "en", all); err != nil {
		return err
	}
	for key := range all["en"] {
		m := s.Messages[key]
		if m.Owner == "administration" && m.Origin == locale.Plugin {
			m.External = true
			s.Messages[key] = m
		}
	}
	return nil
}
