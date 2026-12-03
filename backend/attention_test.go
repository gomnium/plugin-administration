package administration

import (
	"context"
	"errors"
	"github.com/gomnium/gomnium/scheduler"
	"github.com/gomnium/gomnium/server"
	"strings"
	"testing"
	"time"
)

func TestSchedulerAttention(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	job := scheduler.JobInfo{ID: "import", Interval: 5 * time.Minute, ScheduledSince: now.Add(-10 * time.Minute), NextRun: now.Add(time.Minute)}
	check := func(want string) {
		t.Helper()
		got := schedulerNotices(scheduler.Running, []scheduler.JobInfo{job}, now)
		if want == "" {
			if len(got) != 0 {
				t.Fatal(got)
			}
			return
		}
		if len(got) != 1 || got[0].TitleKey != want || !got[0].Scheduler {
			t.Fatal(got)
		}
	}
	check("monitor.job_overdue")
	job.LastSucceededAt = now.Add(-3 * time.Minute)
	check("")
	job.LastFailedAt = now.Add(-time.Minute)
	job.LastOutcome = scheduler.OutcomeCancelled
	check("monitor.job_failed")
	job.LastSucceededAt = now
	job.LastOutcome = scheduler.OutcomeSuccess
	check("")
	job.Interval = 0
	job.NextRun = now.Add(-2 * time.Minute)
	check("monitor.job_overdue")
	job.Running = 1
	check("")
}

func TestApplicationContributionsAndRecovery(t *testing.T) {
	m := monitor{app: newApp(t, server.Options{})}
	active := true
	m.checks = []AttentionCheck{
		{ID: "library.catalog-sync", Evaluate: func(context.Context) (*Finding, error) {
			if !active {
				return nil, nil
			}
			return &Finding{TitleKey: "library.catalog_sync_overdue", Critical: true, Path: "/library/sync"}, nil
		}},
		{ID: "unavailable", Evaluate: func(context.Context) (*Finding, error) { return nil, errors.New("private connection string") }},
	}
	ctx := t.Context()
	v, err := m.monitorOverview(ctx)
	must(t, err)
	if len(v.Attention) != 2 || v.Attention[0].Path != "/library/sync" || v.Attention[1].Detail != "unavailable" {
		t.Fatal(v.Attention)
	}
	active = false
	got := m.attention(ctx)
	if len(got) != 1 || got[0].TitleKey != "monitor.check_unavailable" || strings.Contains(got[0].Detail, "private") {
		t.Fatal(got)
	}
	if validateChecks(append(m.checks, m.checks[0])) == nil {
		t.Fatal("duplicate check accepted")
	}
	for _, p := range []string{"https://example.org", "//example.org", "/\\example.org", "/pa\nth"} {
		if safePath(p) {
			t.Errorf("accepted %q", p)
		}
	}
}
