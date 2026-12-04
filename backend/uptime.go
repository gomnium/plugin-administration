package administration

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/smtp"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type folderCheck struct {
	Path          string `validate:"required"`
	MaxFiles      *int   `validate:"omitempty,gte=0"`
	MaxAgeMinutes *int   `validate:"omitempty,gte=1"`
}
type uptimeCheck struct {
	ID                        string
	Name                      string `validate:"required"`
	Kind                      string `validate:"oneof=ping http https sftp smtp postgresql mysql mariadb sqlserver"`
	Target                    string `validate:"required"`
	User                      string `validate:"required_if=Kind sftp"`
	Password                  string `validate:"required_if=Kind sftp"`
	Database, Query           string
	HostKey                   string
	Method, ContentType, Body string
	Heartbeat                 int `validate:"gte=5,lte=86400"`
	IdleInterval              int `validate:"omitempty,gte=5,lte=604800"`
	Timeout                   int `validate:"gte=1,lte=120"`
	Retries                   int `validate:"gte=0,lte=20"`
	Folders                   []folderCheck
}
type folderResult struct {
	OldestMinutes int    `json:"oldestMinutes"`
	MaxAgeMinutes *int   `json:"maxAgeMinutes,omitempty"`
	Path          string `json:"path"`
	Files         int    `json:"files"`
	MaxFiles      *int   `json:"maxFiles,omitempty"`
}
type uptimeResult struct {
	Acknowledged bool           `json:"acknowledged,omitempty"`
	History      []heartbeat    `json:"history,omitempty"`
	LastDowntime *downtime      `json:"lastDowntime,omitempty"`
	ID           string         `json:"id"`
	Since        time.Time      `json:"since,omitzero"`
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`
	Status       string         `json:"status"`
	CheckedAt    time.Time      `json:"checkedAt,omitzero"`
	Duration     int64          `json:"durationMs"`
	Failures     int            `json:"failures"`
	Folders      []folderResult `json:"folders,omitempty"`
}

func (c uptimeCheck) probe(ctx context.Context) ([]folderResult, error) {
	switch c.Kind {
	case "ping":
		program, flag := "ping", "-c"
		if runtime.GOOS == "windows" {
			flag = "-n"
		} else if runtime.GOOS == "darwin" {
			if ip, err := netip.ParseAddr(c.Target); err == nil && ip.Is6() {
				program = "ping6"
			}
		}
		return nil, exec.CommandContext(ctx, program, flag, "1", c.Target).Run()
	case "http", "https":
		req, err := http.NewRequestWithContext(ctx, c.Method, c.Target, strings.NewReader(c.Body))
		if err != nil {
			return nil, err
		}
		if c.ContentType != "" {
			req.Header.Set("Content-Type", c.ContentType)
		}
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 400 {
			return nil, errors.New("unexpected HTTP status")
		}
		return nil, nil
	case "postgresql":
		u := url.URL{Scheme: "postgres", Host: c.Target, Path: "/" + c.Database, User: url.UserPassword(c.User, c.Password), RawQuery: "sslmode=verify-full"}
		db, err := pgx.Connect(ctx, u.String())
		if err != nil {
			return nil, err
		}
		defer db.Close(ctx)
		_, err = db.Exec(ctx, c.sql())
		return nil, err
	case "mysql", "mariadb":
		host, port, _ := net.SplitHostPort(c.Target)
		args := []string{"--no-defaults", "--protocol=TCP", "--local-infile=0", "--host=" + host, "--port=" + port, "--user=" + c.User, "--database=" + c.Database, "--batch"}
		if c.Kind == "mysql" {
			args = append(args, "--ssl-mode=VERIFY_IDENTITY")
		} else {
			args = append(args, "--ssl-verify-server-cert")
		}
		cmd := exec.CommandContext(ctx, c.Kind, append(args, "--execute="+c.sql())...)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+c.Password)
		return nil, cmd.Run()
	case "sqlserver":
		host, port, _ := net.SplitHostPort(c.Target)
		cmd := exec.CommandContext(ctx, "sqlcmd", "-S", "tcp:"+host+","+port, "-N", "-U", c.User, "-d", c.Database, "-b", "-X1", "-Q", c.sql())
		cmd.Env = append(os.Environ(), "SQLCMDPASSWORD="+c.Password)
		return nil, cmd.Run()
	}
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", c.Target)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if c.Kind == "smtp" {
		host, _, _ := net.SplitHostPort(c.Target)
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return nil, err
		}
		defer client.Close()
		return nil, client.Noop()
	}
	verify := func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != c.HostKey {
			return errors.New("SFTP host key mismatch")
		}
		return nil
	}
	transport, chans, requests, err := ssh.NewClientConn(conn, c.Target, &ssh.ClientConfig{User: c.User, Auth: []ssh.AuthMethod{ssh.Password(c.Password)}, HostKeyCallback: verify})
	if err != nil {
		return nil, err
	}
	client := ssh.NewClient(transport, chans, requests)
	defer client.Close()
	fs, err := sftp.NewClient(client)
	if err != nil {
		return nil, err
	}
	defer fs.Close()
	var counts []folderResult
	for _, f := range c.Folders {
		entries, err := fs.ReadDirContext(ctx, f.Path)
		if err != nil {
			return counts, err
		}
		count, oldest := 0, 0
		for _, e := range entries {
			if e.Mode().IsRegular() {
				count++
				oldest = max(oldest, int(time.Since(e.ModTime()).Minutes()))
			}
		}
		counts = append(counts, folderResult{Path: f.Path, Files: count, MaxFiles: f.MaxFiles, OldestMinutes: oldest, MaxAgeMinutes: f.MaxAgeMinutes})
	}
	return counts, nil
}
