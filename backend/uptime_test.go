package administration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUptimeHeartbeatAndRetries(t *testing.T) {
	c := uptimeCheck{Name: "fixture", Kind: "ping", Target: "127.0.0.1", Heartbeat: 60, Timeout: 5, Retries: 3}
	entry := newEntry(c)
	s := uptimeState{entries: []*uptimeEntry{entry}}
	now := time.Now()
	if len(s.due(now)) != 0 {
		t.Fatal("idle probe")
	}
	s.lastView = now
	if len(s.due(now)) != 1 || len(s.due(now)) != 0 {
		t.Fatal("duplicate or missing probe")
	}
	entry.running = false
	entry.result.CheckedAt = now
	entry.check.IdleInterval = 3600
	if len(s.due(now.Add(time.Minute))) != 0 || len(s.due(now.Add(time.Hour))) != 1 {
		t.Fatal("idle cadence")
	}
	var r uptimeResult
	for i := 1; i <= 4; i++ {
		r = probeResult(c, r, nil, errors.New("failure"), now)
		if (r.Status == "down") != (i == 4) {
			t.Fatal(r)
		}
	}
	limit := 1
	r = probeResult(c, r, []folderResult{{Files: 2, MaxFiles: &limit}}, nil, now)
	if r.Status != "backlog" || r.Failures != 0 {
		t.Fatal(r)
	}
	r = probeResult(c, r, []folderResult{{Files: 1, OldestMinutes: 3, MaxAgeMinutes: &limit}}, nil, now)
	if r.Status != "backlog" {
		t.Fatal(r)
	}
}
func TestUptimeHTTPPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]bool
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&m) != nil || !m["ok"] {
			t.Error("wrong request")
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	c := uptimeCheck{Name: "HTTP", Kind: "http", Target: server.URL, Method: "POST", ContentType: "application/json", Body: `{"ok":true}`, Timeout: 10, Heartbeat: 60}
	if !c.valid() {
		t.Fatal("invalid HTTP check")
	}
	if _, err := c.probe(t.Context()); err != nil {
		t.Fatal(err)
	}
}
func TestUptimeWriteOnlyPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "uptime.json")
	s, err := loadUptime(path)
	if err != nil {
		t.Fatal(err)
	}
	c := uptimeCheck{Name: "files", Kind: "sftp", Target: "files.example:22", User: "reader", Password: "fixture-only", HostKey: "SHA256:fixture", Heartbeat: 60, Timeout: 5}
	put := func(edit uptimeEdit) int {
		data, _ := json.Marshal(edit)
		w := httptest.NewRecorder()
		s.settings(w, httptest.NewRequest("PUT", "/", bytes.NewReader(data)))
		if strings.Contains(w.Body.String(), "fixture-only") {
			t.Fatal("returned password")
		}
		return w.Code
	}
	edit := uptimeEdit{Revision: s.revision, Check: c}
	if put(edit) != 200 || put(edit) != 409 {
		t.Fatal("save or conflict")
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("private config")
	}
	loaded, err := loadUptime(path)
	if err != nil || loaded.entries[0].check.Password != "fixture-only" {
		t.Fatal("lost credential")
	}
	c = loaded.entries[0].check
	c.Password = ""
	c.Heartbeat = 90
	if put(uptimeEdit{Revision: s.revision, Check: c}) != 200 || s.entries[0].check.Password != "fixture-only" {
		t.Fatal("edit lost password")
	}
	c.Target = "other.example:22"
	if put(uptimeEdit{Revision: s.revision, Check: c}) != 400 {
		t.Fatal("credential transferred")
	}
	if put(uptimeEdit{Revision: s.revision, Check: c, Delete: true}) != 200 {
		t.Fatal("delete")
	}
	rows, _ := s.snapshot(context.Background())
	if len(rows) != 0 {
		t.Fatal("delete not effective")
	}
}

func TestUptimeSFTPPasswordAndFolderCounts(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	must(t, err)
	cfg := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if m.User() == "reader" && string(p) == "fixture" {
			return nil, nil
		}
		return nil, errors.New("bad credentials")
	}}
	cfg.AddHostKey(signer)
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "queued"), []byte("fixture"), 0600))
	old := time.Now().Add(-time.Hour)
	must(t, os.Chtimes(filepath.Join(root, "queued"), old, old))
	must(t, os.Mkdir(filepath.Join(root, "subfolder"), 0700))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		server, chans, requests, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		defer server.Close()
		go ssh.DiscardRequests(requests)
		ch := <-chans
		if ch == nil {
			return
		}
		channel, reqs, err := ch.Accept()
		if err != nil {
			return
		}
		defer channel.Close()
		req := <-reqs
		if req == nil || req.Type != "subsystem" {
			return
		}
		req.Reply(true, nil)
		fs, err := sftp.NewServer(channel, sftp.ReadOnly())
		if err != nil {
			return
		}
		defer fs.Close()
		_ = fs.Serve()
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	limit := 0
	c := uptimeCheck{Kind: "sftp", Target: ln.Addr().String(), User: "reader", Password: "fixture", HostKey: ssh.FingerprintSHA256(signer.PublicKey()), Folders: []folderCheck{{Path: root, MaxFiles: &limit}}}
	counts, err := c.probe(ctx)
	must(t, err)
	if len(counts) != 1 || counts[0].Files != 1 || counts[0].OldestMinutes < 59 || probeResult(c, uptimeResult{}, counts, nil, time.Now()).Status != "backlog" {
		t.Fatal(counts)
	}
	<-done
}

func TestUptimeManagementRoutes(t *testing.T) {
	cfg := server.DefaultConfig()
	cfg.Database.Connections = nil
	cfg.Scheduler.Enabled = true
	s := newApp(t, server.Options{Config: cfg})
	must(t, s.Init(t.Context()))
	must(t, s.Router().SetGuard(router.GuardFunc(func(r *http.Request, _ router.Route) (router.Identity, error) {
		if r.Header.Get("Role") == "" {
			return router.Identity{}, router.ErrUnauthenticated
		}
		return router.Identity{Subject: "fixture"}, nil
	})))
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Role") != "manage" {
				http.Error(w, "forbidden", 403)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	read := func(next http.Handler) http.Handler { return next }
	cfg.App.Environment = "development"
	t.Setenv("GOMNIUM_UPTIME_CONFIG", "")
	t.Setenv("GOMNIUM_MAC_STATE_DIR", filepath.Join(t.TempDir(), "state"))
	finish, err := monitoringPlugin(s, cfg, read, guard).Mount()
	must(t, err)
	must(t, finish())
	handler, err := s.Router().Finalize()
	must(t, err)
	for role, want := range map[string]int{"": 401, "reader": 403, "manage": 200} {
		req := httptest.NewRequest("GET", "/api/settings/uptime/settings", nil)
		req.Header.Set("Role", role)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d want %d", role, w.Code, want)
		}
	}
}

func TestCheckValidationTags(t *testing.T) {
	check := uptimeCheck{Name: "Office", Kind: "ping", Target: "router-01.internal", Heartbeat: 60, Timeout: 10}
	for _, host := range []string{"router-01.internal", "localhost", "2001:db8::1", "192.0.2.1"} {
		check.Target = host
		if !check.valid() {
			t.Errorf("rejected host %q", host)
		}
	}
	for _, host := range []string{"", "-invalid", "host/path", "not a host", "example..org"} {
		check.Target = host
		if check.valid() {
			t.Errorf("accepted host %q", host)
		}
	}
	check.Target = "localhost"
	check.Name = "  "
	if check.valid() {
		t.Fatal("accepted blank name")
	}
}
