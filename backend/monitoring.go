package administration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
)

type monitor struct {
	app               *server.Server
	databases, caches []string
	checks            []AttentionCheck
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
	options := router.RouteOptions{Middleware: []router.Middleware{authorize}}
	if err = group.GET("/overview", monitoringHandler(s.monitorOverview), options); err != nil {
		return err
	}
	return group.GET("/scheduler", monitoringHandler(s.monitorJobs), options)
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

type poolView struct {
	Name    string `json:"name"`
	Open    int    `json:"open"`
	InUse   int    `json:"inUse"`
	Idle    int    `json:"idle"`
	MaxOpen int    `json:"maxOpen"`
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
type overview struct {
	Attention []notice      `json:"attention"`
	Databases []poolView    `json:"databases"`
	Caches    []cacheView   `json:"caches"`
	Scheduler schedulerView `json:"scheduler"`
}

func (s monitor) monitorOverview(ctx context.Context) (overview, error) {
	v := overview{Databases: []poolView{}, Caches: []cacheView{}, Scheduler: schedulerView{Status: "disabled"}}
	for _, name := range s.databases {
		db, err := s.app.Database(name)
		if err != nil {
			return v, err
		}
		p := db.Stats()
		v.Databases = append(v.Databases, poolView{Name: name, Open: p.OpenConnections, InUse: p.InUse, Idle: p.Idle, MaxOpen: p.MaxOpenConnections})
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
