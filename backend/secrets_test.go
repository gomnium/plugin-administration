package administration

import (
	"bytes"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gomnium/gomnium/controller"
	_ "github.com/gomnium/gomnium/locale/libretranslate"
	"github.com/google/uuid"
)

func secretFixture(t *testing.T, n byte) *Secrets {
	t.Helper()
	key, err := NewSecrets(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{n}, 32)))
	must(t, err)
	return key
}

func checkFixture() uptimeCheck {
	return uptimeCheck{ID: uuid.NewString(), Name: "Web", Kind: "https", Target: "https://fixture.invalid/path?token=query-fixture", Method: "POST", Body: "body-fixture", Timeout: 10, Heartbeat: 60}
}

func TestConfidentialCheckRequiresKeyAndIsBoundToDestination(t *testing.T) {
	key := secretFixture(t, 1)
	if _, err := NewSecrets("invalid"); err == nil {
		t.Fatal("short key accepted")
	}
	empty, err := NewSecrets("")
	must(t, err)
	c := checkFixture()
	if _, err = empty.encodeCheck(c); !errors.Is(err, errSecretKey) {
		t.Fatal("secret stored without key")
	}
	public, _ := splitCheck(c)
	if _, err = empty.encodeCheck(public); err != nil {
		t.Fatal(err)
	}
	raw, err := key.encodeCheck(c)
	must(t, err)
	other, err := key.encodeCheck(c)
	must(t, err)
	if bytes.Equal(raw, other) || bytes.Contains(raw, []byte("body-fixture")) || bytes.Contains(raw, []byte("query-fixture")) {
		t.Fatal("deterministic or plaintext storage")
	}
	restored, err := key.decodeCheck(c.ID, raw)
	must(t, err)
	if !reflect.DeepEqual(c, restored) {
		t.Fatal("lost check data")
	}
	for _, wrong := range []*Secrets{nil, secretFixture(t, 2)} {
		if _, err := wrong.decodeCheck(c.ID, raw); err == nil {
			t.Fatal("wrong key accepted")
		}
	}
	if _, err = key.decodeCheck(c.ID, bytes.Replace(raw, []byte("fixture.invalid"), []byte("attacker.invalid"), 1)); err == nil {
		t.Fatal("unbound target")
	}
	if _, err = key.decodeCheck(uuid.NewString(), raw); err == nil {
		t.Fatal("unbound record")
	}
	legacy, err := json.Marshal(c)
	must(t, err)
	if _, err = key.decodeCheck(c.ID, legacy); !errors.Is(err, errLegacySecret) {
		t.Fatal("no explicit migration required")
	}
}

func TestCheckEditCannotReadOrRedirectSecrets(t *testing.T) {
	key := secretFixture(t, 1)
	db, mock, err := sqlmock.New()
	must(t, err)
	defer db.Close()
	state := uptimeState{db: db, secrets: key}
	cases := []uptimeCheck{checkFixture(), {ID: uuid.NewString(), Name: "files", Kind: "sftp", Target: "files.example:22", HostKey: "SHA256:fixture", User: "reader", Password: "credential-fixture", Heartbeat: 60, Timeout: 5}}
	for _, old := range cases {
		raw, err := key.encodeCheck(old)
		must(t, err)
		mock.ExpectQuery("SELECT revision,definition").WillReturnRows(sqlmock.NewRows([]string{"revision", "definition"}).AddRow(uuid.NewString(), raw))
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", old.ID)
		must(t, state.detail(&controller.Context{Writer: w, Request: r}))
		for _, s := range []string{"body-fixture", "query-fixture", "credential-fixture", secretPrefix} {
			if strings.Contains(w.Body.String(), s) {
				t.Fatal("confidential response")
			}
		}
		var doc checkDocument
		must(t, json.Unmarshal(w.Body.Bytes(), &doc))
		if !reflect.DeepEqual(old, doc.withPrevious(old)) {
			t.Fatal("edit lost data")
		}
		for _, clear := range []bool{true, false} {
			doc.ClearBody, doc.ClearPassword, doc.ClearQuery = clear, clear, clear
			if !clear {
				doc.Check.Target = "different.target"
			}
			_, hidden := splitCheck(doc.withPrevious(old))
			if hidden != (hiddenCheck{}) {
				t.Fatal("reused secret")
			}
		}
	}
	must(t, mock.ExpectationsWereMet())
}

func TestProviderSecretsAreBoundAndNeverDowngraded(t *testing.T) {
	key := secretFixture(t, 1)
	plain := providerSettings{providerPublic: providerPublic{Provider: "libretranslate", Endpoint: "https://fixture.invalid", Username: "reader"}, Password: "one", APIKey: "two"}
	enc, err := plain.transform(key.seal)
	must(t, err)
	if enc.Password == plain.Password || enc.APIKey == plain.APIKey {
		t.Fatal("unencrypted provider settings")
	}
	restored, err := enc.transform(key.open)
	must(t, err)
	if restored != plain {
		t.Fatal("lost credential")
	}
	for _, v := range []string{"plaintext", "gomnium:v2:xyz", secretPrefix + "invalid", enc.Password} {
		if _, err := key.open(v, enc.binding("apiKey")); err == nil {
			t.Fatal("accepted invalid credential")
		}
	}
	enc.Endpoint = "https://other.invalid"
	if _, err := enc.transform(key.open); err == nil {
		t.Fatal("credential redirected")
	}
}

type protectedSetting struct{}

func (protectedSetting) Match(v driver.Value) bool {
	s, ok := v.(string)
	return ok && !strings.Contains(s, "body-fixture") && !strings.Contains(s, "query-fixture") && strings.Contains(s, secretPrefix)
}

func TestEncryptLegacySettingsAtomic(t *testing.T) {
	key := secretFixture(t, 1)
	db, mock, err := sqlmock.New()
	must(t, err)
	defer db.Close()
	c := checkFixture()
	raw, err := json.Marshal(c)
	must(t, err)
	for _, bad := range []bool{true, false} {
		mock.ExpectBegin()
		mock.ExpectExec("LOCK TABLE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT id,definition").WillReturnRows(sqlmock.NewRows([]string{"id", "definition"}).AddRow(c.ID, raw))
		mock.ExpectExec("UPDATE gomnium_uptime_checks").WithArgs(c.ID, sqlmock.AnyArg(), protectedSetting{}).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE gomnium_uptime_state").WillReturnResult(sqlmock.NewResult(0, 1))
		password := "body-fixture"
		if bad {
			password = secretPrefix + "invalid"
		}
		mock.ExpectQuery("SELECT provider,endpoint").WillReturnRows(sqlmock.NewRows([]string{"provider", "endpoint", "username", "password", "api_key"}).AddRow("libretranslate", "https://fixture.invalid", "reader", password, "query-fixture"))
		if bad {
			mock.ExpectRollback()
			if err := EncryptLegacySettings(t.Context(), db, key); !errors.Is(err, errInvalidSecret) {
				t.Fatal(err)
			}
		} else {
			mock.ExpectExec("UPDATE gomnium_translation_provider").WithArgs(protectedSetting{}, protectedSetting{}).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			must(t, EncryptLegacySettings(t.Context(), db, key))
		}
		must(t, mock.ExpectationsWereMet())
	}
}

func TestSecretWritesViaHTTP(t *testing.T) {
	db, mock, err := sqlmock.New()
	must(t, err)
	defer db.Close()
	for _, key := range []*Secrets{nil, secretFixture(t, 1)} {
		call := func(method string, fn controller.Func, input any) {
			t.Helper()
			h, err := controller.Handler(fn)
			must(t, err)
			body, err := json.Marshal(input)
			must(t, err)
			req := httptest.NewRequest(method, "/", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h(w, req)
			status := 204
			if key == nil {
				status = 503
			}
			if w.Code != status {
				t.Fatalf("status %d, wanted %d", w.Code, status)
			}
			for _, secret := range []string{"body-fixture", "query-fixture", secretPrefix} {
				if strings.Contains(w.Body.String(), secret) {
					t.Fatal("secret in response")
				}
			}
			must(t, mock.ExpectationsWereMet())
		}
		s := uptimeState{db: db, secrets: key}
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT revision FROM gomnium_uptime_state").WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(uuid.NewString()))
		mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		if key != nil {
			mock.ExpectExec("INSERT INTO gomnium_uptime_checks").WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), protectedSetting{}).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("UPDATE gomnium_uptime_state").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		call("POST", s.mutate, checkDocument{Check: checkFixture()})
		m := management{translations: Translations{ProviderDB: db, Secrets: key}}
		provider := providerSettings{providerPublic: providerPublic{Provider: "libretranslate", Endpoint: "https://fixture.invalid", Username: "reader"}, Password: "body-fixture", APIKey: "query-fixture"}
		if key != nil {
			mock.ExpectExec("INSERT INTO gomnium_translation_provider").WithArgs("libretranslate", "https://fixture.invalid", "reader", protectedSetting{}, protectedSetting{}, secretPrefix).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		call("PUT", m.translationProvider, provider)
	}
}
