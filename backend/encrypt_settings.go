package administration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
)

// EncryptLegacySettings upgrades stored plaintext after an explicit operator
// request. Already encrypted data is verified before commit. No probe runs,
// no files are changed and any invalid row or key rolls the transaction back.
func EncryptLegacySettings(ctx context.Context, db *sql.DB, secrets *Secrets) error {
	if secrets == nil || secrets.aead == nil {
		return errSecretKey
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE gomnium_uptime_state,gomnium_uptime_checks,gomnium_translation_provider IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	if err := secrets.upgradeChecks(ctx, tx); err != nil {
		return err
	}
	if err := secrets.upgradeProvider(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Secrets) upgradeChecks(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,definition FROM gomnium_uptime_checks")
	if err != nil {
		return err
	}
	defer rows.Close()
	updates := map[string][]byte{}
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		_, err := s.decodeCheck(id, raw)
		if err == nil {
			continue
		}
		if !errors.Is(err, errLegacySecret) {
			return err
		}
		var c uptimeCheck
		if err := json.Unmarshal(raw, &c); err != nil {
			return errInvalidCheck
		}
		encoded, err := s.encodeCheck(c)
		if err != nil {
			return err
		}
		updates[id] = encoded
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for id, raw := range updates {
		if _, err := tx.ExecContext(ctx, "UPDATE gomnium_uptime_checks SET revision=$2,definition=$3 WHERE id=$1", id, uuid.NewString(), string(raw)); err != nil {
			return err
		}
	}
	if len(updates) > 0 {
		_, err = tx.ExecContext(ctx, "UPDATE gomnium_uptime_state SET revision=$1 WHERE id=1", uuid.NewString())
	}
	return err
}

func (s *Secrets) upgradeProvider(ctx context.Context, tx *sql.Tx) error {
	var cfg providerSettings
	err := tx.QueryRowContext(ctx, "SELECT provider,endpoint,username,password,api_key FROM gomnium_translation_provider WHERE id=1").Scan(&cfg.Provider, &cfg.Endpoint, &cfg.Username, &cfg.Password, &cfg.APIKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	protected, err := cfg.transform(func(v string, aad []byte) (string, error) {
		_, err := s.open(v, aad)
		if errors.Is(err, errLegacySecret) {
			return s.seal(v, aad)
		}
		return v, err
	})
	if err != nil || protected == cfg {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE gomnium_translation_provider SET password=$1,api_key=$2 WHERE id=1", protected.Password, protected.APIKey)
	return err
}
