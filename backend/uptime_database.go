package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"reflect"

	"github.com/gomnium/gomnium/controller"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// ImportUptime imports the former settings file exactly once per database.
func ImportUptime(ctx context.Context, db *sql.DB, legacyPath string, secrets *Secrets) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "INSERT INTO gomnium_uptime_state(id,revision) VALUES(1,$1) ON CONFLICT DO NOTHING", uuid.NewString())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 && legacyPath != "" {
		legacy, err := loadUptime(legacyPath)
		if err != nil {
			return err
		}
		for _, entry := range legacy.entries {
			if err := secrets.insertCheck(ctx, tx, entry.check); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (s *Secrets) insertCheck(ctx context.Context, tx *sql.Tx, c uptimeCheck) error {
	data, err := s.encodeCheck(c)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO gomnium_uptime_checks(id,revision,definition) VALUES($1,$2,$3)", c.ID, uuid.NewString(), string(data))
	return err
}

// Only reload definitions when changed. Preserve ongoing probes and their latest result.
func (s *uptimeState) refreshDefinitions(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rev string
	if err := s.db.QueryRowContext(ctx, "SELECT revision FROM gomnium_uptime_state WHERE id=1").Scan(&rev); err != nil {
		return err
	}
	if rev == s.revision {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, revision, definition, last_probe FROM gomnium_uptime_checks ORDER BY name")
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := map[string]*uptimeEntry{}
	for _, e := range s.entries {
		existing[e.check.ID] = e
	}
	var entries []*uptimeEntry
	for rows.Next() {
		var data, previous []byte
		var id, version string
		var c uptimeCheck
		if err := rows.Scan(&id, &version, &data, &previous); err != nil {
			return err
		}
		c, err = s.secrets.decodeCheck(id, data)
		if err != nil {
			return err
		}
		entry := existing[c.ID]
		if entry == nil || entry.definitionRevision != version || !reflect.DeepEqual(entry.check, c) {
			entry = newEntry(c)
			entry.definitionRevision = version
			if len(previous) > 0 {
				if err := json.Unmarshal(previous, &entry.result); err != nil {
					return err
				}
				entry.result.Name = c.Name
				entry.result.Kind = c.Kind
				entry.lastScheduled = entry.result.CheckedAt.Truncate(uptimeTick)
			}
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.entries = entries
	s.revision = rev
	return nil
}

type checkDocument struct {
	ClearBody     bool        `json:"clearBody,omitempty"`
	ClearQuery    bool        `json:"clearQuery,omitempty"`
	ClearPassword bool        `json:"clearPassword,omitempty"`
	Revision      string      `json:"revision"`
	Check         uptimeCheck `json:"check"`
}

func uptimeFailure(status int, code string) error {
	return &controller.HTTPError{Status: status, Code: code}
}
func databaseError(err error) error {
	if errors.Is(err, errSecretKey) {
		return uptimeFailure(503, "administration_key_required")
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return uptimeFailure(422, "duplicate_check_name")
	}
	if errors.Is(err, sql.ErrNoRows) {
		return uptimeFailure(404, "check_not_found")
	}
	return uptimeFailure(503, "uptime_store_unavailable")
}
func (s *uptimeState) readCheck(c *controller.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (checkDocument, error) {
	var doc checkDocument
	var data []byte
	id, err := uuid.Parse(c.Request.PathValue("id"))
	if err != nil {
		return doc, uptimeFailure(400, "invalid_check_id")
	}
	err = q.QueryRowContext(c.Request.Context(), "SELECT revision,definition FROM gomnium_uptime_checks WHERE id=$1", id).Scan(&doc.Revision, &data)
	if err != nil {
		return doc, databaseError(err)
	}
	doc.Check, err = s.secrets.decodeCheck(id.String(), data)
	if err != nil {
		return doc, databaseError(err)
	}
	return doc, nil
}
func (s *uptimeState) detail(c *controller.Context) error {
	doc, err := s.readCheck(c, s.db)
	if err != nil {
		return err
	}
	public, hidden := splitCheck(doc.Check)
	doc.Check = public
	c.Writer.Header().Set("Cache-Control", "no-store")
	return c.JSON(200, struct {
		checkDocument
		HasBody     bool `json:"hasBody,omitempty"`
		HasQuery    bool `json:"hasQuery,omitempty"`
		HasPassword bool `json:"hasPassword,omitempty"`
	}{doc, hidden.Body != "", hidden.URLSuffix != "", hidden.Password != ""})
}
func (s *uptimeState) mutate(c *controller.Context) error {
	ctx := c.Request.Context()
	method := c.Request.Method
	var input checkDocument
	if method != "DELETE" {
		if err := c.DecodeJSON(&input); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return databaseError(err)
	}
	defer tx.Rollback()
	// Serialize changes including the check limit and revision update.
	var rev string
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM gomnium_uptime_state WHERE id=1 FOR UPDATE").Scan(&rev); err != nil {
		return databaseError(err)
	}
	check := input.Check
	if method == "POST" {
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM gomnium_uptime_checks").Scan(&count); err != nil {
			return databaseError(err)
		}
		if count >= 64 {
			return uptimeFailure(409, "uptime_limit")
		}
		check.ID = uuid.NewString()
	} else {
		old, err := s.readCheck(c, tx)
		if err != nil {
			return err
		}
		check.ID = old.Check.ID
		if method != "DELETE" {
			if input.Revision != old.Revision {
				return uptimeFailure(409, "uptime_conflict")
			}
			check = input.withPrevious(old.Check)
		}
	}
	if method != "DELETE" && !check.valid() {
		if check.Kind != "http" && check.Kind != "https" {
			host := check.Target
			if check.Kind != "ping" {
				host, _, _ = net.SplitHostPort(host)
			}
			if !validCheckHost(host) {
				return uptimeFailure(422, "invalid_check_hostname")
			}
		}
		return uptimeFailure(422, "invalid_check")
	}
	switch method {
	case "POST":
		err = s.secrets.insertCheck(ctx, tx, check)
	case "PATCH":
		data, e := s.secrets.encodeCheck(check)
		if e != nil {
			return databaseError(e)
		}
		_, err = tx.ExecContext(ctx, "UPDATE gomnium_uptime_checks SET revision=$2,definition=$3 WHERE id=$1", check.ID, uuid.NewString(), string(data))
	case "DELETE":
		_, err = tx.ExecContext(ctx, "DELETE FROM gomnium_uptime_checks WHERE id=$1", check.ID)
	}
	if err != nil {
		return databaseError(err)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE gomnium_uptime_state SET revision=$1 WHERE id=1", uuid.NewString()); err != nil {
		return databaseError(err)
	}
	if err = tx.Commit(); err != nil {
		return databaseError(err)
	}
	return c.NoContent(204)
}
