package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gomnium/gomnium/scheduler"
	"github.com/google/uuid"
)

type uptimeEntry struct {
	mode               string
	definitionRevision string
	lastScheduled      time.Time
	check              uptimeCheck
	result             uptimeResult
	running            bool
}
type uptimeState struct {
	jobID    scheduler.JobID
	db       *sql.DB
	path     string
	mu       sync.Mutex
	entries  []*uptimeEntry
	revision string
	lastView time.Time
}

func (c uptimeCheck) sql() string {
	if c.Query == "" {
		return "SELECT 1"
	}
	return c.Query
}

// Limit CLI probes to single scalar reads. In particular client meta-commands
// and multiple statements must never reach mysql or sqlcmd.
var healthQuery = regexp.MustCompile(`(?i)^SELECT +(?:[0-9]+|COUNT\(\*\) +FROM +[a-z_][a-z0-9_]*(?:\.[a-z_][a-z0-9_]*)?)$`)

var checkValidator = validator.New(validator.WithRequiredStructEnabled())

func validCheckHost(host string) bool {
	return checkValidator.Var(host, "required,hostname_rfc1123|fqdn|ip") == nil
}

func (c uptimeCheck) valid() bool {
	c.Name = strings.TrimSpace(c.Name)
	if checkValidator.Struct(c) != nil {
		return false
	}
	switch c.Kind {
	case "ping":
		return validCheckHost(c.Target)
	case "http", "https":
		u, err := url.Parse(c.Target)
		if err != nil || u.Scheme != c.Kind || u.Hostname() == "" || u.User != nil {
			return false
		}
		switch c.Method {
		case "GET", "HEAD", "POST", "PUT", "PATCH":
		default:
			return false
		}
		if (c.Method == "GET" || c.Method == "HEAD") && c.Body != "" {
			return false
		}
		switch c.ContentType {
		case "application/json":
			return c.Body == "" || json.Valid([]byte(c.Body))
		case "application/x-www-form-urlencoded", "text/plain", "":
			return true
		}
		return false
	}
	h, p, err := net.SplitHostPort(c.Target)
	port, e := strconv.Atoi(p)
	if err != nil || e != nil || checkValidator.Var(port, "min=1,max=65535") != nil || !validCheckHost(h) {
		return false
	}
	switch c.Kind {
	case "smtp":
		return true
	case "sftp":
		if !strings.HasPrefix(c.HostKey, "SHA256:") {
			return false
		}
		seen := map[string]bool{}
		for _, f := range c.Folders {
			if checkValidator.Struct(f) != nil || seen[f.Path] {
				return false
			}
			seen[f.Path] = true
		}
		return true
	case "postgresql", "mysql", "mariadb", "sqlserver":
		return c.User != "" && c.Database != "" && healthQuery.MatchString(c.sql())
	}
	return false
}
func newEntry(c uptimeCheck) *uptimeEntry {
	return &uptimeEntry{check: c, result: uptimeResult{ID: c.ID, Name: c.Name, Kind: c.Kind, Status: "pending"}}
}
func loadUptime(path string) (*uptimeState, error) {
	s := &uptimeState{path: path, revision: uuid.NewString()}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var checks []uptimeCheck
	if err = json.Unmarshal(data, &checks); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, c := range checks {
		if !c.valid() || c.ID == "" || ids[c.ID] {
			return nil, errors.New("invalid uptime configuration")
		}
		ids[c.ID] = true
		s.entries = append(s.entries, newEntry(c))
	}
	return s, nil
}
func (s *uptimeState) snapshot(context.Context) ([]uptimeResult, error) {
	rows := []uptimeResult{}
	if s == nil {
		return rows, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		rows = append(rows, e.result)
	}
	return rows, nil
}
func (s *uptimeState) touch() {
	if s != nil {
		s.mu.Lock()
		s.lastView = time.Now()
		s.mu.Unlock()
	}
}
func (s *uptimeState) due(now time.Time) []*uptimeEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	available := 4
	var due []*uptimeEntry
	for _, e := range s.entries {
		if e.running {
			available--
			continue
		}
		interval := e.check.IdleInterval
		if now.Sub(s.lastView) < 35*time.Second {
			interval = e.check.Heartbeat
		}
		if interval > 0 && now.Truncate(time.Minute).Sub(e.lastScheduled) >= time.Duration(interval)*time.Second {
			due = append(due, e)
		}
	}
	slices.SortStableFunc(due, func(a, b *uptimeEntry) int { return a.result.CheckedAt.Compare(b.result.CheckedAt) })
	due = due[:min(max(0, available), len(due))]
	for _, e := range due {
		e.running = true
		e.mode = "idle"
		if now.Sub(s.lastView) < 35*time.Second {
			e.mode = "live"
		}
		e.lastScheduled = now.Truncate(time.Minute)
	}
	return due
}
func (s *uptimeState) run(ctx context.Context) error {
	if s.db != nil {
		if err := s.refreshDefinitions(ctx); err != nil {
			return err
		}
	}
	var wg sync.WaitGroup
	var storeErr error

	for _, entry := range s.due(time.Now()) {
		wg.Add(1)
		go func() {
			defer wg.Done()

			start := time.Now()
			sub, cancel := context.WithTimeout(ctx, time.Duration(entry.check.Timeout)*time.Second)
			defer cancel()
			var folders []folderResult
			var err error
			if ctx.Err() == nil {
				folders, err = entry.check.probe(sub)
			}
			var result uptimeResult
			var writeErr error
			if ctx.Err() == nil && s.db != nil {
				result, writeErr = s.persistProbe(ctx, entry, start, folders, err)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			entry.running = false
			if ctx.Err() != nil {
				return
			}
			if writeErr != nil {
				storeErr = writeErr
				return
			}
			if s.db == nil {
				result = recordHeartbeat(entry.result, probeResult(entry.check, entry.result, folders, err, start), entry.mode)
			}
			if result.ID != "" {
				entry.result = result
			}
		}()
	}
	wg.Wait()
	return errors.Join(ctx.Err(), storeErr)
}
func probeResult(c uptimeCheck, prev uptimeResult, folders []folderResult, err error, start time.Time) uptimeResult {
	r := uptimeResult{ID: c.ID, Name: c.Name, Kind: c.Kind, Status: "up", CheckedAt: time.Now().UTC(), Duration: time.Since(start).Milliseconds(), Folders: folders}
	if err != nil {
		r.Failures = prev.Failures + 1
		r.Status = "retrying"
		if r.Failures > c.Retries {
			r.Status = "down"
		}
	} else {
		for _, f := range folders {
			if (f.MaxFiles != nil && f.Files > *f.MaxFiles) || (f.MaxAgeMinutes != nil && f.OldestMinutes >= *f.MaxAgeMinutes) {
				r.Status = "backlog"
			}
		}
	}
	if r.Status == "down" || r.Status == "backlog" {
		r.Since = prev.Since
		if prev.Status != r.Status || r.Since.IsZero() {
			r.Since = r.CheckedAt
		}
	}
	return r
}
func (s *uptimeState) register(worker scheduler.Provider) error {
	id, err := worker.Add(scheduler.JobSpec{Name: "Uptime checks", Tags: []string{"uptime"}, Schedule: scheduler.Interval(time.Minute), Singleton: false}, s.run)
	if err == nil {
		s.mu.Lock()
		s.jobID = id
		s.mu.Unlock()
	}
	return err
}

type uptimeEdit struct {
	Revision string
	Check    uptimeCheck
	Delete   bool
}

func (s *uptimeState) settings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == http.MethodPut {
		var edit uptimeEdit
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&edit); err != nil {
			http.Error(w, "invalid settings", 400)
			return
		}
		if edit.Revision != s.revision {
			http.Error(w, "settings changed", 409)
			return
		}
		c := edit.Check
		idx := -1
		next := append([]*uptimeEntry(nil), s.entries...)
		for i, e := range next {
			if e.check.ID == c.ID {
				idx = i
				break
			}
		}
		if c.ID != "" && idx < 0 {
			http.Error(w, "unknown check", 404)
			return
		}
		if edit.Delete {
			if idx < 0 {
				http.Error(w, "unknown check", 404)
				return
			}
			next = append(next[:idx], next[idx+1:]...)
		} else {
			if idx >= 0 && c.Password == "" {
				old := next[idx].check
				if old.Target == c.Target && old.User == c.User && old.Kind == c.Kind && old.HostKey == c.HostKey {
					c.Password = old.Password
				}
			}
			if !c.valid() {
				http.Error(w, "invalid check settings", 400)
				return
			}
			for i, e := range next {
				if i != idx && e.check.Name == c.Name {
					http.Error(w, "duplicate name", 400)
					return
				}
			}
			if idx < 0 {
				if len(next) >= 64 {
					http.Error(w, "check limit reached", 400)
					return
				}
				c.ID = uuid.NewString()
				next = append(next, newEntry(c))
			} else {
				next[idx] = newEntry(c)
			}
		}
		checks := make([]uptimeCheck, 0, len(next))
		for _, e := range next {
			checks = append(checks, e.check)
		}
		if err := s.persist(checks); err != nil {
			http.Error(w, "cannot save uptime settings", 500)
			return
		}
		s.entries = next
		s.revision = uuid.NewString()
	}
	checks := make([]uptimeCheck, 0, len(s.entries))
	for _, e := range s.entries {
		c := e.check
		c.Password = ""
		checks = append(checks, c)
	}
	json.NewEncoder(w).Encode(map[string]any{"revision": s.revision, "checks": checks})
}
func (s *uptimeState) persist(checks []uptimeCheck) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".uptime-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(checks)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path)
}
