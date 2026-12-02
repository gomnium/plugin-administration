package monitoringtext

import "testing"

func TestMonitoringCatalogs(t *testing.T) {
	en, de := Messages("en"), Messages("de")
	for key, value := range en {
		if value == "" || de[key] == "" {
			t.Fatalf("missing message %s", key)
		}
	}
	if len(en) == 0 || len(en) != len(de) || Messages("xx") != nil {
		t.Fatal("unexpected catalog set")
	}
	en["monitor.settings"] = "overridden"
	if Messages("en")["monitor.settings"] != "Settings" {
		t.Fatal("application changed the shared catalog")
	}
}
