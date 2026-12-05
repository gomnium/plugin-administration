package administration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/gomnium/gomnium/database/postgres"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/scheduler"
	"github.com/gomnium/gomnium/server"
)

type monitor struct {
	access            *uptimeAccess
	manage            router.Middleware
	app               *server.Server
	cors              server.CORSConfig
	databases, caches []string
	checks            []AttentionCheck
	uptime            *uptimeState
}

// mount installs read-only, authenticated operational views. The caller
// must supply its own authorization middleware; no routes are enabled by default.
func (s monitor) mount(prefix string, authorize router.Middleware) error {
	if authorize == nil {
		return errors.New("monitor requires authorization middleware")
	}
	if err := validateChecks(s.checks); err != nil {
		return err
	}
	group, err := s.app.Router().Group(prefix, router.GroupOptions{Access: router.Secure})
	if err != nil {
		return err
	}
	options := router.RouteOptions{Permissions: []string{ReadPermission}, Middleware: []router.Middleware{authorize}}
	if err = group.GET("/overview", s.overviewHandler(), options); err != nil {
		return err
	}
	if s.uptime != nil && s.uptime.db != nil {
		if err = group.POST("/uptime/{id}/acknowledge", http.HandlerFunc(s.uptime.acknowledge), options); err != nil {
			return err
		}
	}
	if err = group.GET("/uptime", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.uptime.touch()
		if s.uptime != nil && s.uptime.db != nil {
			if err := s.uptime.refreshDefinitions(r.Context()); err != nil {
				http.Error(w, "uptime unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		if r.URL.Query().Get("include") == "job" {
			monitoringHandler(func(ctx context.Context) (uptimeSummary, error) {
				rows, err := s.uptime.dashboardRows(ctx, r)
				return uptimeSummary{Checks: rows, JobStatus: s.uptimeJobStatus(), ReadOnly: s.uptime == nil || s.uptime.db == nil}, err
			}).ServeHTTP(w, r)
			return
		}
		monitoringHandler(func(ctx context.Context) ([]uptimeResult, error) { return s.uptime.dashboardRows(ctx, r) }).ServeHTTP(w, r)
	}), options); err != nil {
		return err
	}
	return group.GET("/scheduler", monitoringHandler(s.monitorJobs), options)
}

// Ordinary dashboard refreshes carry only counts. SQL is fetched explicitly
// and requires the host's management guard in addition to dashboard access.
func (s monitor) overviewHandler() http.Handler {
	var details http.Handler
	if s.manage != nil {
		details = s.manage(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := r.URL.Query().Get("slowQueries")
			if !slices.Contains(s.databases, name) {
				http.NotFound(w, r)
				return
			}
			stats := s.app.SlowQueries(name, true)
			if stats == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(stats)
		}))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.Query().Has("slowQueries") {
			monitoringHandler(func(ctx context.Context) (overview, error) {
				v, err := s.monitorOverview(ctx)
				// This is a display hint only. The details request always uses the guard.
				if s.manage != nil && s.access != nil && s.access.authorizer != nil {
					if p, ok := authentication.From(r); ok {
						allowed, accessErr := s.access.authorizer.Check(ctx, p, s.access.permission)
						v.InspectSQL = allowed && accessErr == nil
					}
				}
				return v, err
			}).ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if details == nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		details.ServeHTTP(w, r)
	})
}

func monitoringHandler[T any](read func(context.Context) (T, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		data, err := read(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"monitoring_unavailable"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(data)
	})
}

type uptimeSummary struct {
	ReadOnly  bool           `json:"readOnly"`
	Checks    []uptimeResult `json:"checks"`
	JobStatus string         `json:"jobStatus"`
}

func (s monitor) uptimeJobStatus() string {
	worker, err := s.app.Scheduler()
	if err != nil || s.uptime == nil {
		return "disabled"
	}
	status := worker.Status()
	if status != scheduler.Running {
		return status.String()
	}
	s.uptime.mu.Lock()
	id := s.uptime.jobID
	s.uptime.mu.Unlock()
	if id == "" {
		return "disabled"
	}
	job, err := worker.Job(id)
	if errors.Is(err, scheduler.ErrNotFound) {
		return "stopped"
	}
	if err != nil {
		return "unavailable"
	}
	if job.LastOutcome == scheduler.OutcomeFailed {
		return "failed"
	}
	return "running"
}

type poolView struct {
	SlowQueries *postgres.SlowQueryStats `json:"slowQueries,omitempty"`
	Name        string                   `json:"name"`
	Open        int                      `json:"open"`
	InUse       int                      `json:"inUse"`
	Idle        int                      `json:"idle"`
	MaxOpen     int                      `json:"maxOpen"`
}
type cacheView struct {
	Name         string  `json:"name"`
	Available    bool    `json:"available"`
	Entries      uint64  `json:"entries"`
	Hits         uint64  `json:"hits"`
	Misses       uint64  `json:"misses"`
	PayloadBytes *uint64 `json:"payloadBytes"`
}
type schedulerView struct {
	Status  string    `json:"status"`
	Total   int       `json:"total"`
	Active  int       `json:"active"`
	NextRun time.Time `json:"nextRun,omitzero"`
}
type corsView struct {
	Enabled        bool     `json:"enabled"`
	Origins        []string `json:"origins,omitempty"`
	Methods        []string `json:"methods,omitempty"`
	Headers        []string `json:"headers,omitempty"`
	ExposedHeaders []string `json:"exposedHeaders,omitempty"`
	Credentials    bool     `json:"credentials"`
	MaxAgeSeconds  int64    `json:"maxAgeSeconds"`
}

func corsSummary(c server.CORSConfig) corsView {
	if !c.Enabled {
		return corsView{}
	}
	methods := c.Methods
	if len(methods) == 0 {
		methods = []string{"GET", "HEAD"}
	}
	return corsView{Enabled: true, Origins: c.Origins, Methods: methods, Headers: c.Headers, ExposedHeaders: c.ExposedHeaders, Credentials: c.Credentials, MaxAgeSeconds: int64(c.MaxAge / time.Second)}
}

type overview struct {
	InspectSQL bool          `json:"inspectSql"`
	CORS       corsView      `json:"cors"`
	Attention  []notice      `json:"attention"`
	Databases  []poolView    `json:"databases"`
	Caches     []cacheView   `json:"caches"`
	Scheduler  schedulerView `json:"scheduler"`
}

func (s monitor) monitorOverview(ctx context.Context) (overview, error) {
	v := overview{CORS: corsSummary(s.cors), Databases: []poolView{}, Caches: []cacheView{}, Scheduler: schedulerView{Status: "disabled"}}
	for _, name := range s.databases {
		db, err := s.app.Database(name)
		if err != nil {
			return v, err
		}
		p := db.Stats()
		v.Databases = append(v.Databases, poolView{SlowQueries: s.app.SlowQueries(name, false), Name: name, Open: p.OpenConnections, InUse: p.InUse, Idle: p.Idle, MaxOpen: p.MaxOpenConnections})
	}
	for _, name := range s.caches {
		m, lookupErr := s.app.Cache(name)
		if lookupErr != nil {
			return v, lookupErr
		}
		stats, err := m.Stats()
		c := cacheView{Name: name, Available: err == nil, Entries: stats.Entries, Hits: stats.Hits, Misses: stats.Misses}
		if err == nil {
			if size, ok := m.PayloadBytes(); ok {
				c.PayloadBytes = &size
			}
		}
		v.Caches = append(v.Caches, c)
	}
	if sched, err := s.app.Scheduler(); err == nil {
		info, err := sched.Info()
		if err != nil {
			v.Scheduler.Status = "unavailable"
		} else {
			v.Scheduler = schedulerView{Status: info.Status.String(), Total: info.TotalJobs, Active: info.ActiveJobs, NextRun: info.NextRun}
		}
	}
	v.Attention = s.attention(ctx)
	return v, nil
}

type jobView struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Schedule      string    `json:"schedule"`
	NextRun       time.Time `json:"nextRun,omitzero"`
	LastCompleted time.Time `json:"lastCompleted,omitzero"`
	LastFailedAt  time.Time `json:"lastFailedAt,omitzero"`
	LastError     string    `json:"lastError,omitempty"`
	Outcome       string    `json:"outcome"`
	Runs          uint64    `json:"runs"`
	Failures      uint64    `json:"failures"`
	Running       uint64    `json:"running"`
}
type jobList struct {
	Status string    `json:"status"`
	Jobs   []jobView `json:"jobs"`
}

func (s monitor) monitorJobs(_ context.Context) (jobList, error) {
	v := jobList{Status: "disabled", Jobs: []jobView{}}
	p, err := s.app.Scheduler()
	if err != nil {
		return v, nil
	}
	v.Status = p.Status().String()
	jobs, err := p.Jobs()
	if err != nil {
		return v, err
	}
	for _, j := range jobs {
		v.Jobs = append(v.Jobs, jobView{ID: string(j.ID), Name: j.Name, Schedule: j.Schedule.String(), NextRun: j.NextRun, LastCompleted: j.LastCompleted, LastFailedAt: j.LastFailedAt, LastError: j.LastError, Outcome: j.LastOutcome.String(), Runs: j.RunCount, Failures: j.FailureCount, Running: j.Running})
	}
	return v, nil
}
