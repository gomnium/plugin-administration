package administration

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gomnium/plugin-administration/backend/uptimestore"
)

func TestUptimeImportsLegacyOnlyOnce(t *testing.T) {
	db, mock, err := sqlmock.New()
	must(t, err)
	defer db.Close()
	runner, err := uptimestore.Migrations(db)
	must(t, err)
	must(t, runner.Validate())
	path := filepath.Join(t.TempDir(), "uptime.json")
	t.Setenv("GOMNIUM_UPTIME_CONFIG", path)
	must(t, os.WriteFile(path, []byte(`[{"ID":"3f451792-24e2-40a4-b18f-f899315c9b08","Name":"local","Kind":"https","Method":"GET","Target":"https://example.test","Heartbeat":60,"Timeout":5}]`), 0600))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO gomnium_uptime_state").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO gomnium_uptime_checks").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	must(t, ImportUptime(t.Context(), db, true))
	must(t, os.WriteFile(path, []byte("already imported"), 0600))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO gomnium_uptime_state").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	must(t, ImportUptime(t.Context(), db, true))
	must(t, mock.ExpectationsWereMet())
}
func TestUptimeMinuteCadenceAndIncidentTime(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	entry := newEntry(uptimeCheck{Heartbeat: 60, IdleInterval: 3600})
	state := uptimeState{entries: []*uptimeEntry{entry}, lastView: now}
	if len(state.due(now)) != 1 {
		t.Fatal("missing initial check")
	}
	entry.running = false
	entry.result.CheckedAt = now.Add(8 * time.Second)
	if len(state.due(now.Add(20*time.Second))) != 0 {
		t.Fatal("duplicate in the same minute")
	}
	state.lastView = now.Add(58 * time.Second)
	if len(state.due(now.Add(time.Minute))) != 1 {
		t.Fatal("completion delayed next heartbeat")
	}
	first := probeResult(entry.check, uptimeResult{}, nil, os.ErrDeadlineExceeded, now)
	next := probeResult(entry.check, first, nil, os.ErrDeadlineExceeded, now)
	if first.Since.IsZero() || first.Since != next.Since {
		t.Fatal("incident timestamp changed")
	}
	if !probeResult(entry.check, next, nil, nil, now).Since.IsZero() {
		t.Fatal("recovered incident still active")
	}
}
