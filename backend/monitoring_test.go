package administration

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gomnium/gomnium/cache"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/scheduler"
	"github.com/gomnium/gomnium/server"
)

func TestMonitoringUsesLiveProviders(t *testing.T) {
	db, _, err := sqlmock.New()
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(4)
	c := server.DefaultConfig()
	c.Cache.Default = "local"
	c.Cache.Providers = map[string]server.ProviderConfig{"local": {Provider: "memory"}, "disabled": {Disabled: true}}
	c.Database.Connections = map[string]server.ProviderConfig{"unused": {Disabled: true}}
	c.Scheduler.Enabled = true
	c.Scheduler.DatabaseCheckInterval = time.Minute
	s := newApp(t, server.Options{Config: c, Databases: map[string]server.DatabaseResource{"primary": {DB: db}}})
	must(t, s.Init(t.Context()))
	m, err := s.Cache("")
	must(t, err)
	must(t, m.Set("private-key", "secret", cache.NoExpiration))
	_, err = m.Get("private-key")
	must(t, err)
	_, _ = m.Get("missing")
	conn, err := db.Conn(t.Context())
	must(t, err)
	defer conn.Close()
	mtr := monitor{app: s, databases: s.DatabaseNames(), caches: s.CacheNames()}
	v, err := mtr.monitorOverview(t.Context())
	must(t, err)
	if len(v.Databases) != 1 || v.Databases[0].InUse != 1 || v.Databases[0].MaxOpen != 4 {
		t.Fatalf("pool: %+v", v.Databases)
	}
	if len(v.Caches) != 1 {
		t.Fatal(v.Caches)
	}
	stats := v.Caches[0]
	if !stats.Available || stats.Entries != 1 || stats.Hits != 1 || stats.Misses != 1 || stats.PayloadBytes == nil || *stats.PayloadBytes != 6 {
		t.Fatalf("cache: %+v", stats)
	}
	rec := httptest.NewRecorder()
	monitoringHandler(mtr.monitorOverview).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "private-key") {
		t.Fatal(rec.Body.String())
	}
	must(t, m.Set("object", struct{}{}, cache.NoExpiration))
	if _, ok := m.PayloadBytes(); ok {
		t.Fatal("unmeasurable payload reported as known")
	}
	p, err := s.Scheduler()
	must(t, err)
	_, err = p.Add(scheduler.JobSpec{Name: "error-test", Schedule: scheduler.OnceAt(time.Now().Add(150 * time.Millisecond))}, func(context.Context) error { return errors.New("diagnostic") })
	must(t, err)
	must(t, p.Start())
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		detail, err := mtr.monitorJobs(t.Context())
		must(t, err)
		for _, j := range detail.Jobs {
			if j.Name == "error-test" && j.Outcome == "failed" && j.Failures == 1 && j.LastError == "diagnostic" && !j.LastFailedAt.IsZero() {
				v, err = mtr.monitorOverview(t.Context())
				must(t, err)
				if v.Scheduler.Total != 2 || v.Scheduler.NextRun.IsZero() {
					t.Fatal(v.Scheduler)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("failure did not appear in scheduler detail")
}

func TestMonitoringDisabledAndGuardRequired(t *testing.T) {
	s := newApp(t, server.Options{})
	mtr := monitor{app: s}
	if mtr.mount("/api/settings", nil) == nil {
		t.Fatal("missing authorization accepted")
	}
	v, err := mtr.monitorOverview(t.Context())
	must(t, err)
	jobs, err := mtr.monitorJobs(t.Context())
	must(t, err)
	if v.Scheduler.Status != "disabled" || jobs.Status != "disabled" || jobs.Jobs == nil {
		t.Fatal(v, jobs)
	}
}

func TestMonitoringRoutesRequirePermission(t *testing.T) {
	s := newApp(t, server.Options{})
	mtr := monitor{app: s}
	must(t, s.Init(t.Context()))
	must(t, s.Router().SetGuard(router.GuardFunc(func(r *http.Request, _ router.Route) (router.Identity, error) {
		if r.Header.Get("X-Test-Role") == "" {
			return router.Identity{}, router.ErrUnauthenticated
		}
		return router.Identity{Subject: "fixture"}, nil
	})))
	must(t, mtr.mount("/api/settings", func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test-Role") != "operator" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}))
	h, err := s.Router().Finalize()
	must(t, err)
	for _, path := range []string{"/api/settings/overview", "/api/settings/scheduler", "/api/settings/uptime"} {
		for role, want := range map[string]int{"": 401, "employee": 403, "operator": 200} {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("X-Test-Role", role)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Fatalf("%s %s: got %d want %d", path, role, rec.Code, want)
			}
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func newApp(t *testing.T, opts server.Options) *server.Server {
	t.Helper()
	if opts.Config.App.Name == "" {
		opts.Config = server.DefaultConfig()
	}
	opts.Config.Server.Port = 0
	opts.Config.Server.Banner.Enabled = false
	opts.LogOutput = io.Discard
	s, err := server.New(opts)
	must(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s
}

func TestUptimeChipTracksRegisteredJob(t *testing.T) {
	cfg := server.DefaultConfig()
	cfg.Scheduler.Enabled = true
	s := newApp(t, server.Options{Config: cfg})
	must(t, s.Init(t.Context()))
	worker, err := s.Scheduler()
	must(t, err)
	m := monitor{app: s, uptime: &uptimeState{}}
	must(t, worker.Start())
	assertStatus := func(want string) {
		t.Helper()
		if got := m.uptimeJobStatus(); got != want {
			t.Fatalf("uptime job status = %s, want %s", got, want)
		}
	}
	assertStatus("disabled")
	must(t, m.uptime.register(s))
	assertStatus("running")
	must(t, worker.Stop(t.Context()))
	assertStatus("stopped")
	must(t, worker.Start())
	must(t, worker.Remove(m.uptime.jobID))
	assertStatus("stopped")
}

func TestDashboardCORSSummary(t *testing.T) {
	cfg := server.CORSConfig{Origins: []string{"https://example.test"}, Headers: []string{"Content-Type"}, ExposedHeaders: []string{"Link"}, Credentials: true, MaxAge: time.Minute}
	if off := corsSummary(cfg); off.Enabled || len(off.Origins) > 0 {
		t.Fatalf("disabled policy: %+v", off)
	}
	cfg.Enabled = true
	on := corsSummary(cfg)
	if !on.Enabled || strings.Join(on.Methods, ",") != "GET,HEAD" || on.Origins[0] != cfg.Origins[0] || !on.Credentials || on.MaxAgeSeconds != 60 || on.Headers[0] != "Content-Type" || on.ExposedHeaders[0] != "Link" {
		t.Fatalf("enabled policy: %+v", on)
	}
	cfg.Methods = []string{"POST"}
	if got := strings.Join(corsSummary(cfg).Methods, ","); got != "POST" {
		t.Fatal(got)
	}
}
