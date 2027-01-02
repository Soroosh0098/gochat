//go:build linux

package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Soroosh0098/gochat/internal/app"
)

func TestOriginListen(t *testing.T) {
	for _, c := range []struct {
		origin, listen string
		tls            bool
		want           string
	}{
		{"http://192.168.1.2:8080", "", false, "0.0.0.0:8080"},
		{"http://localhost:8080", "", false, "127.0.0.1:8080"},
		{"https://chat.example.com", "", false, "127.0.0.1:8080"},
		{"https://chat.example.com", "", true, "0.0.0.0:443"},
		{"http://[::1]:8080", "", false, "[::1]:8080"},
	} {
		got, e := originListen(c.origin, c.listen, c.tls)
		if e != nil || got != c.want {
			t.Fatalf("%v: %s %v", c, got, e)
		}
	}
	for _, bad := range []string{"http://example.com/path", "http://user@example.com", "http://example.com\nGOCHAT_ADDR=x", "http://example.com:0", "ftp://example.com", "http://example.com?x=1"} {
		if _, e := originListen(bad, "", false); e == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, e := originListen("http://server.local", "127.0.0.1:0", false); e == nil {
		t.Fatal("port zero accepted")
	}
}

type simulatedCtl struct {
	calls   []string
	running bool
}

func (s *simulatedCtl) run(args ...string) (string, error) {
	call := strings.Join(args, " ")
	s.calls = append(s.calls, call)
	switch args[0] {
	case "show":
		if strings.Contains(call, "LoadState") {
			return "not-found", nil
		}
		return "256", nil
	case "enable", "start":
		s.running = true
	case "disable", "stop":
		s.running = false
	case "is-active":
		if !s.running {
			return "inactive", errors.New("inactive")
		}
	}
	return "", nil
}
func fixture(t *testing.T) (installer, *simulatedCtl) {
	t.Helper()
	root := t.TempDir()
	exe := filepath.Join(root, "new")
	if e := os.WriteFile(exe, []byte("new program"), 0755); e != nil {
		t.Fatal(e)
	}
	ctl := &simulatedCtl{}
	return installer{root: root, run: ctl.run, executable: exe, health: func(_, _, _, version string) error {
		if version != app.Version {
			t.Fatal(version)
		}
		return nil
	}}, ctl
}
func localAddr(t *testing.T) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}
func TestOfflineInstaller(t *testing.T) {
	i, ctl := fixture(t)
	listen := localAddr(t)
	if e := i.install("http://192.168.1.2:8080", listen, "", "", "test-token"); e != nil {
		t.Fatal(e)
	}
	cfg, e := parseConfig(i.conf())
	if e != nil {
		t.Fatal(e)
	}
	if cfg["GOCHAT_ALLOW_HTTP"] != "true" || cfg["GOCHAT_SETUP_TOKEN"] != "test-token" {
		t.Fatal(cfg)
	}
	for _, p := range []string{i.binary(), i.conf(), i.unit()} {
		if _, e = os.Stat(p); e != nil {
			t.Fatal(e)
		}
	}
	if stat, e := os.Stat(i.conf()); e != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("private config permissions", e)
	}
	if !ctl.running {
		t.Fatal("not started")
	}
	if e = i.install("http://localhost:8080", listen, "", "", "other"); e == nil {
		t.Fatal("overwriting existing install")
	}
	cfg, e = parseConfig(i.conf())
	if e != nil || cfg["GOCHAT_SETUP_TOKEN"] != "test-token" {
		t.Fatal("existing changed")
	}
	if strings.Contains(unitText("127.0.0.1:8080", false), "AmbientCapabilities") {
		t.Fatal("unneeded capability")
	}
	if !strings.Contains(unitText("0.0.0.0:443", true), "LoadCredential=gochat-key:") {
		t.Fatal("TLS credential missing")
	}
}
func TestInstallHealthFailureRollsBack(t *testing.T) {
	i, ctl := fixture(t)
	i.health = func(_, _, _, _ string) error { return errors.New("bad health") }
	if e := i.install("http://192.168.1.2:8080", localAddr(t), "", "", "token"); e == nil {
		t.Fatal("expected failure")
	}
	for _, p := range []string{i.binary(), i.conf(), i.unit()} {
		if existsFile(p) {
			t.Fatal("left file", p)
		}
	}
	if ctl.running {
		t.Fatal("left running")
	}
}
func TestVersionGreater(t *testing.T) {
	if !versionGreater("1.0.0", "0.9.9") || versionGreater("0.6.1", "0.6.2") || versionGreater("0.6.1", "bad") {
		t.Fatal("version ordering")
	}
}

func TestUpgradeBackupAndRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "rollback"}[fail], func(t *testing.T) {
			i, ctl := fixture(t)
			listen := localAddr(t)
			if e := i.install("http://192.168.1.2:8080", listen, "", "", "test-token"); e != nil {
				t.Fatal(e)
			}
			old := []byte("#!/bin/sh\necho 0.6.1\n")
			if e := os.WriteFile(i.binary(), old, 0755); e != nil {
				t.Fatal(e)
			}
			a, e := app.Open(app.Config{DataDir: i.data(), Origin: "http://localhost:8080", SetupToken: "test-setup-token-012345678901234567890"})
			if e != nil {
				t.Fatal(e)
			}
			a.Close()
			i.health = func(_, _, _, v string) error {
				if fail && v == app.Version {
					return errors.New("unhealthy upgrade")
				}
				return nil
			}
			e = i.upgrade()
			if (e != nil) != fail {
				t.Fatalf("upgrade fail=%t error=%v", fail, e)
			}
			if !ctl.running {
				t.Fatal("service not running")
			}
			got, e := os.ReadFile(i.binary())
			if e != nil {
				t.Fatal(e)
			}
			if fail && string(got) != string(old) {
				t.Fatal("old executable not restored")
			}
			if !fail && string(got) != "new program" {
				t.Fatal("new executable not installed")
			}
			backups, e := filepath.Glob(filepath.Join(i.path("/var/backups/gochat"), "upgrade-*", "gochat.sqlite"))
			if e != nil || len(backups) != 1 {
				t.Fatalf("backup missing: %v %v", backups, e)
			}
			if cfg, e := parseConfig(i.conf()); e != nil || cfg["GOCHAT_SETUP_TOKEN"] != "test-token" {
				t.Fatal("configuration changed")
			}
		})
	}
}

func TestManualRollbackPreservesCurrentDatabase(t *testing.T) {
	i, ctl := fixture(t)
	listen := localAddr(t)
	if e := os.WriteFile(i.executable, []byte("#!/bin/sh\necho "+app.Version+"\n"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := i.install("http://192.168.1.2:8080", listen, "", "", "test-token"); e != nil {
		t.Fatal(e)
	}
	old := []byte("#!/bin/sh\necho 0.9.0\n")
	if e := os.WriteFile(i.binary(), old, 0755); e != nil {
		t.Fatal(e)
	}
	a, e := app.Open(app.Config{DataDir: i.data(), Origin: "http://localhost:8080", SetupToken: "test-setup-token-012345678901234567890"})
	if e != nil {
		t.Fatal(e)
	}
	a.Close()
	i.health = func(_, _, _, v string) error { return nil }
	if e = i.upgrade(); e != nil {
		t.Fatal(e)
	}
	if e = i.rollback(); e != nil {
		t.Fatal(e)
	}
	if !ctl.running {
		t.Fatal("not running")
	}
	got, e := os.ReadFile(i.binary())
	if e != nil || string(got) != string(old) {
		t.Fatal("did not restore previous executable", e)
	}
	liveSnapshot := filepath.Join(t.TempDir(), "live.sqlite")
	if e = app.Snapshot(context.Background(), filepath.Join(i.data(), "gochat.sqlite"), liveSnapshot); e != nil {
		t.Fatal(e)
	}
	if e = app.VerifyBackup(context.Background(), liveSnapshot); e != nil {
		t.Fatal(e)
	}
	paths, e := filepath.Glob(filepath.Join(i.path("/var/backups/gochat"), "rollback-*", "gochat.sqlite"))
	if e != nil || len(paths) != 1 {
		t.Fatal(paths, e)
	}
	if e = app.VerifyBackup(context.Background(), paths[0]); e != nil {
		t.Fatal(e)
	}
}
