package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/gomnium/gomnium/auth/middleware/authentication"
	"github.com/google/uuid"
	"net/http"
	"time"
)

const heartbeatLimit = 10

type heartbeat struct {
	At     time.Time `json:"at"`
	Status string    `json:"status"`
	Mode   string    `json:"mode"`
}
type downtime struct {
	Started   time.Time `json:"started"`
	Recovered time.Time `json:"recovered,omitzero"`
}

func recordHeartbeat(prev, current uptimeResult, mode string) uptimeResult {
	history := prev.History
	if len(history) >= heartbeatLimit {
		history = history[len(history)-heartbeatLimit+1:]
	}
	current.History = append(append([]heartbeat(nil), history...), heartbeat{current.CheckedAt, current.Status, mode})
	current.LastDowntime = prev.LastDowntime
	if current.Status == "down" && (current.LastDowntime == nil || !current.LastDowntime.Recovered.IsZero()) {
		current.LastDowntime = &downtime{Started: current.CheckedAt}
	}
	if (current.Status == "up" || current.Status == "backlog") && current.LastDowntime != nil && current.LastDowntime.Recovered.IsZero() {
		current.LastDowntime = &downtime{Started: current.LastDowntime.Started, Recovered: current.CheckedAt}
	}
	return current
}

// Serialize completed observations and discard probes for a changed or removed definition.
func (s *uptimeState) persistProbe(ctx context.Context, e *uptimeEntry, start time.Time, folders []folderResult, probeErr error) (uptimeResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return uptimeResult{}, err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT last_probe FROM gomnium_uptime_checks WHERE id=$1 AND revision=$2 FOR UPDATE", e.check.ID, e.definitionRevision).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return uptimeResult{}, nil
	}
	if err != nil {
		return uptimeResult{}, err
	}
	var prev uptimeResult
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &prev); err != nil {
			return uptimeResult{}, err
		}
		if !prev.CheckedAt.Before(start) {
			return prev, nil
		}
	}
	current := recordHeartbeat(prev, probeResult(e.check, prev, folders, probeErr, start), e.mode)
	raw, err = json.Marshal(current)
	if err != nil {
		return uptimeResult{}, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE gomnium_uptime_checks SET last_probe=$2 WHERE id=$1", e.check.ID, string(raw)); err != nil {
		return uptimeResult{}, err
	}
	return current, tx.Commit()
}

func (s *uptimeState) dashboardRows(ctx context.Context, r *http.Request) ([]uptimeResult, error) {
	if s == nil || s.db == nil {
		return s.snapshot(ctx)
	}
	actor, ok := authentication.From(r)
	if !ok {
		return nil, errors.New("missing monitor identity")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id,c.name,c.kind,c.last_probe,
 COALESCE(a.incident=c.last_probe->'lastDowntime'->>'started',false)
 FROM gomnium_uptime_checks c LEFT JOIN gomnium_uptime_acknowledgements a ON c.id=a.check_id AND a.user_id=$1 ORDER BY c.name`, actor.User().ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []uptimeResult{}
	for rows.Next() {
		var id, name, kind string
		var raw []byte
		var ack bool
		if err := rows.Scan(&id, &name, &kind, &raw, &ack); err != nil {
			return nil, err
		}
		row := uptimeResult{Status: "pending"}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
		}
		row.ID, row.Name, row.Kind, row.Acknowledged = id, name, kind, ack
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *uptimeState) acknowledge(w http.ResponseWriter, r *http.Request) {
	actor, ok := authentication.From(r)
	if !ok {
		http.Error(w, "unauthorized", 401)
		return
	}
	if s == nil || s.db == nil {
		http.Error(w, "history unavailable", 503)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	var in struct{ Started string }
	if err != nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.Started == "" {
		http.Error(w, "invalid incident", 400)
		return
	}
	result, err := s.db.ExecContext(r.Context(), `INSERT INTO gomnium_uptime_acknowledgements(check_id,user_id,incident)
 SELECT id,$2,$3 FROM gomnium_uptime_checks WHERE id=$1 AND last_probe->'lastDowntime'->>'started'=$3
 ON CONFLICT(check_id,user_id) DO UPDATE SET incident=excluded.incident`, id, actor.User().ID, in.Started)
	if err != nil {
		http.Error(w, "history unavailable", 503)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "history unavailable", 503)
		return
	}
	if n == 0 {
		http.Error(w, "incident changed", 409)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
