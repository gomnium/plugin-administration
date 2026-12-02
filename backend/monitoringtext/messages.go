// Package monitoringtext supplies the public messages for the monitoring module.
// Applications may override them when publishing their locale catalogs.
package monitoringtext

import (
	_ "embed"
	"encoding/json"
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
