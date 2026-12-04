package administration

import (
	"testing"
	"time"
)

func TestUptimeHeartbeatHistoryAndRecovery(t *testing.T) {
	start := time.Now().UTC()
	var row uptimeResult
	add := func(i int, status, mode string) {
		row = recordHeartbeat(row, uptimeResult{Status: status, CheckedAt: start.Add(time.Duration(i) * time.Minute)}, mode)
	}
	add(0, "retrying", "idle")
	if row.LastDowntime != nil {
		t.Fatal("unconfirmed failure opened incident")
	}
	add(1, "down", "idle")
	add(2, "down", "idle")
	add(3, "up", "idle")
	for i := 4; i < 15; i++ {
		add(i, "up", "live")
	}
	if len(row.History) != 10 || row.History[0].At != start.Add(5*time.Minute) || row.History[9].Mode != "live" {
		t.Fatal(row.History)
	}
	if row.LastDowntime.Started != start.Add(time.Minute) || row.LastDowntime.Recovered != start.Add(3*time.Minute) {
		t.Fatal(row.LastDowntime)
	}
	add(15, "down", "live")
	if !row.LastDowntime.Recovered.IsZero() || row.LastDowntime.Started != start.Add(15*time.Minute) {
		t.Fatal("new incident did not reopen")
	}
}
