package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gomnium/gomnium/scheduler"
	"github.com/gomnium/gomnium/server"
	"github.com/google/uuid"
)

const uptimeTick = 5 * time.Second

var errInvalidCheck = errors.New("invalid uptime configuration")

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
	secrets  *Secrets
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
	if checkValidator.Struct(c) != nil || (c.Query != "" && !healthQuery.MatchString(c.Query)) {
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
	s := &uptimeState{}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var checks []uptimeCheck
	if err = json.Unmarshal(data, &checks); err != nil || len(checks) > 64 {
		return nil, errInvalidCheck
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, c := range checks {
		id, err := uuid.Parse(c.ID)
		if err != nil || !c.valid() || ids[id.String()] || names[c.Name] {
			return nil, errInvalidCheck
		}
		c.ID = id.String()
		ids[c.ID], names[c.Name] = true, true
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
		if interval > 0 && now.Truncate(uptimeTick).Sub(e.lastScheduled) >= time.Duration(interval)*time.Second {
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
		e.lastScheduled = now.Truncate(uptimeTick)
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
func (s *uptimeState) register(app *server.Server) error {
	id, err := app.RegisterJob(scheduler.JobSpec{Name: "Uptime checks", Tags: []string{"uptime"}, Schedule: scheduler.Interval(uptimeTick), Singleton: false}, s.run)
	if err == nil {
		s.mu.Lock()
		s.jobID = id
		s.mu.Unlock()
	}
	return err
}
