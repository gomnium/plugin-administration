package administration

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gomnium/gomnium/scheduler"
)

// AttentionCheck reads application-owned state on each authorized dashboard request.
// Return nil, nil when healthy. A read error is displayed as an unavailable check.
type AttentionCheck struct {
	ID       string
	Evaluate func(context.Context) (*Finding, error)
}

// Finding is visible to users with settings:read. TitleKey comes from the host's
// public locale catalog. Detail is optional display text and Path is a site-relative URL.
type Finding struct {
	TitleKey string    `json:"titleKey"`
	Detail   string    `json:"detail,omitempty"`
	Since    time.Time `json:"since,omitzero"`
	Path     string    `json:"path,omitempty"`
	Critical bool      `json:"critical,omitempty"`
}

type notice struct {
	Finding
	ID        string `json:"id"`
	Scheduler bool   `json:"scheduler,omitempty"`
}

func validateChecks(checks []AttentionCheck) error {
	seen := map[string]bool{}
	for _, check := range checks {
		if strings.TrimSpace(check.ID) == "" || check.Evaluate == nil || seen[check.ID] {
			return fmt.Errorf("invalid or duplicate attention check %q", check.ID)
		}
		seen[check.ID] = true
	}
	return nil
}

func safePath(path string) bool {
	if path == "" {
		return true
	}
	u, err := url.ParseRequestURI(path)
	return err == nil && strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.ContainsAny(path, "\\\r\n\t") && !u.IsAbs() && u.Host == ""
}

func (s monitor) attention(ctx context.Context) []notice {
	items := []notice{}
	if p, err := s.app.Scheduler(); err == nil {
		status := p.Status()
		jobs, err := p.Jobs()
		if err != nil {
			items = append(items, notice{Finding: Finding{TitleKey: "monitor.scheduler_unavailable"}, ID: "scheduler/status", Scheduler: true})
		} else {
			items = append(items, schedulerNotices(status, jobs, time.Now())...)
		}
	}
	for _, check := range s.checks {
		if ctx.Err() != nil {
			break
		}
		finding, err := check.Evaluate(ctx)
		if err != nil || (finding != nil && (strings.TrimSpace(finding.TitleKey) == "" || !safePath(finding.Path))) {
			finding = &Finding{TitleKey: "monitor.check_unavailable", Detail: check.ID}
		}
		if finding != nil {
			items = append(items, notice{Finding: *finding, ID: "app/" + check.ID})
		}
	}
	checks, _ := s.uptime.snapshot(ctx)
	for _, check := range checks {
		if check.Status == "down" || check.Status == "backlog" {
			items = append(items, notice{ID: "uptime/" + check.Name, Finding: Finding{TitleKey: "monitor.uptime_" + check.Status, Detail: check.Name, Since: check.Since, Critical: check.Status == "down"}})
		}
	}
	slices.SortFunc(items, func(a, b notice) int {
		if a.Critical != b.Critical {
			if a.Critical {
				return -1
			}
			return 1
		}
		if c := a.Since.Compare(b.Since); c != 0 {
			if a.Since.IsZero() {
				return 1
			}
			if b.Since.IsZero() {
				return -1
			}
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return items
}

func schedulerNotices(status scheduler.Status, jobs []scheduler.JobInfo, now time.Time) []notice {
	var items []notice
	if len(jobs) > 0 && status != scheduler.Running {
		items = append(items, notice{Finding: Finding{TitleKey: "monitor.scheduler_paused"}, ID: "scheduler/status", Scheduler: true})
	}
	for _, j := range jobs {
		item := Finding{Detail: j.Name}
		if item.Detail == "" {
			item.Detail = string(j.ID)
		}
		if j.LastOutcome == scheduler.OutcomeFailed || j.LastFailedAt.After(j.LastSucceededAt) {
			item.TitleKey = "monitor.job_failed"
			item.Since = j.LastFailedAt
			item.Critical = true
		} else if status == scheduler.Running {
			var due time.Time
			if j.Interval > 0 && !j.ScheduledSince.IsZero() {
				latest := j.ScheduledSince
				if j.LastSucceededAt.After(latest) {
					latest = j.LastSucceededAt
				}
				due = latest.Add(j.Interval).Add(j.Interval)
			} else if j.Running == 0 && !j.NextRun.IsZero() {
				due = j.NextRun.Add(time.Minute)
			}
			if !due.IsZero() && !now.Before(due) {
				item.TitleKey = "monitor.job_overdue"
				item.Since = due
			}
		}
		if item.TitleKey != "" {
			items = append(items, notice{Finding: item, ID: "scheduler/job/" + string(j.ID), Scheduler: true})
		}
	}
	return items
}
