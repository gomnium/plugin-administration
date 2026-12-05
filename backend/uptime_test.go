package administration

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gomnium/gomnium/router"
	"github.com/gomnium/gomnium/server"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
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

func TestMonitoringOnlyNoImplicitFilesOrEditor(t *testing.T) {
	cfg := server.DefaultConfig()
	cfg.App.Environment = "development"
	s := newApp(t, server.Options{Config: cfg})
	must(t, s.Init(t.Context()))
	must(t, s.Router().SetGuard(router.GuardFunc(func(r *http.Request, _ router.Route) (router.Identity, error) {
		return router.Identity{Subject: "fixture"}, nil
	})))
	t.Setenv("GOMNIUM_UPTIME_CONFIG", "does-not-exist")
	plugin := Plugin(s, cfg, func(h http.Handler) http.Handler { return h })
	finish, err := plugin.Mount()
	must(t, err)
	if finish != nil || plugin.Pages[2].Grid != "" {
		t.Fatal("monitor-only install advertised a grid or attached a job")
	}
	h, err := s.Router().Finalize()
	must(t, err)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/settings/uptime?include=job", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"readOnly":true`) {
		t.Fatal(w.Body.String())
	}
	for _, r := range s.Router().Routes() {
		if strings.HasPrefix(r.Pattern, "/api/settings/uptime/") {
			t.Fatal(r.Pattern)
		}
	}
}

func TestFiveSecondHeartbeat(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	entry := newEntry(uptimeCheck{Heartbeat: 5})
	state := uptimeState{entries: []*uptimeEntry{entry}, lastView: now}
	if len(state.due(now)) != 1 {
		t.Fatal("missing initial probe")
	}
	entry.running = false
	if len(state.due(now.Add(4*time.Second))) != 0 || len(state.due(now.Add(5*time.Second))) != 1 {
		t.Fatal("wrong interval")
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
