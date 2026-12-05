package administration

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSlowQueryDetailsRequireManagement(t *testing.T) {
	m := monitor{}
	req := httptest.NewRequest("GET", "/api/settings/overview?slowQueries=main", nil)
	w := httptest.NewRecorder()
	m.overviewHandler().ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	called := false
	m.manage = func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(403) })
	}
	w = httptest.NewRecorder()
	m.overviewHandler().ServeHTTP(w, req)
	if !called || w.Code != 403 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("management guard bypassed")
	}
}
