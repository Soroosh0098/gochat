//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Soroosh0098/gochat/internal/app"
)

const serviceName = "gochat.service"
const installerMarker = "# GoChat offline installer v1\n"

type installer struct {
	root       string // empty in production; tests use an isolated directory
	run        func(...string) (string, error)
	health     func(origin, addr, cert, version string) error
	executable string
}

func (i installer) path(abs string) string {
	if i.root == "" {
		return abs
	}
	return filepath.Join(i.root, strings.TrimPrefix(abs, "/"))
}
func (i installer) binary() string { return i.path("/usr/local/lib/gochat/gochat") }
func (i installer) conf() string   { return i.path("/etc/gochat/gochat.env") }
func (i installer) unit() string   { return i.path("/etc/systemd/system/gochat.service") }
func (i installer) data() string   { return i.path("/var/lib/gochat") }
func (i installer) cert() string   { return i.path("/etc/gochat/tls-cert.pem") }
func (i installer) key() string    { return i.path("/etc/gochat/tls-key.pem") }

func ctl(args ...string) (string, error) {
	path := "/usr/bin/systemctl"
	if _, e := os.Stat(path); e != nil {
		path = "/bin/systemctl"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, path, args...).CombinedOutput()
	if err != nil {
		return string(b), fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(b)))
	}
	return string(b), nil
}
func defaultOrigin() string {
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") || strings.HasPrefix(iface.Name, "veth") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip != nil && ip.To4() != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
				return "http://" + net.JoinHostPort(ip.String(), "8080")
			}
		}
	}
	return "http://localhost:8080"
}
func installationCommand(command string, args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	inst := installer{run: ctl, health: localHealth, executable: exe}
	if command == "status" {
		if len(args) != 0 {
			return errors.New("usage: gochat status")
		}
		out, e := ctl("status", "--no-pager", serviceName)
		fmt.Print(out)
		return e
	}
	if os.Geteuid() != 0 {
		return errors.New("service installation requires root: sudo ./gochat " + command + " (or use ./gochat run without root)")
	}
	switch command {
	case "install":
		fs := flag.NewFlagSet("install", flag.ContinueOnError)
		origin := fs.String("origin", "", "URL users will open (default: detected server IP on HTTP port 8080)")
		addr := fs.String("listen", "", "override IP:port")
		cert := fs.String("tls-cert", "", "existing TLS certificate PEM (optional)")
		key := fs.String("tls-key", "", "existing TLS private key PEM (optional)")
		yes := fs.Bool("yes", false, "non-interactive installation")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		if (*cert == "") != (*key == "") {
			return errors.New("both --tls-cert and --tls-key are required")
		}
		input := bufio.NewReader(os.Stdin)
		if *origin == "" {
			def := defaultOrigin()
			if !*yes {
				fmt.Printf("GoChat %s offline setup\nEnter the URL users will open [%s]: ", app.Version, def)
				line, e := input.ReadString('\n')
				if e != nil && len(line) == 0 {
					return errors.New("interactive input unavailable; use --yes --origin URL")
				}
				*origin = strings.TrimSpace(line)
			}
			if *origin == "" {
				*origin = def
			}
		}
		u, e := parseOrigin(*origin)
		if e != nil {
			return e
		}
		if u.Scheme == "http" {
			fmt.Println("WARNING: HTTP does not encrypt passwords/messages in transit. Use a trusted private network; E2EE, voice recording and PWA need a secure browser context.")
			if !*yes {
				fmt.Print("Install in HTTP mode? [y/N]: ")
				reply, readErr := input.ReadString('\n')
				reply = strings.TrimSpace(reply)
				if (readErr != nil && reply == "") || !(strings.EqualFold(reply, "y") || strings.EqualFold(reply, "yes")) {
					return errors.New("installation cancelled; use HTTPS or --yes to explicitly allow HTTP")
				}
			}
		}
		listen, e := originListen(*origin, *addr, *cert != "")
		if e != nil {
			return e
		}
		token, e := setupToken()
		if e != nil {
			return e
		}
		if e = inst.install(*origin, listen, *cert, *key, token); e != nil {
			return e
		}
		fmt.Printf("\nGoChat %s installed and healthy.\nOpen: %s\nFirst-run setup token: %s\nKeep this token private.\n", app.Version, *origin, token)
		if u.Scheme == "https" && *cert == "" {
			fmt.Println("HTTPS proxy mode: configure the existing reverse proxy to", listen, ". No proxy or certificate was changed.")
		}
		fmt.Println("Manage: sudo systemctl status gochat | sudo systemctl restart gochat")
		return nil
	case "upgrade":
		fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
		yes := fs.Bool("yes", false, "confirm upgrade and short service interruption")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		if !*yes {
			fmt.Print("Upgrade GoChat with a verified backup and a brief restart? [y/N]: ")
			var v string
			if _, e := fmt.Fscanln(os.Stdin, &v); e != nil || !(strings.EqualFold(v, "y") || strings.EqualFold(v, "yes")) {
				return errors.New("upgrade cancelled")
			}
		}
		return inst.upgrade()
	case "rollback":
		fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
		yes := fs.Bool("yes", false, "confirm restoring previous verified binary")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		if !*yes {
			fmt.Print("Rollback to the previous verified GoChat binary? Current database is preserved; newer security features may be unavailable. [y/N]: ")
			var value string
			if _, e := fmt.Fscanln(os.Stdin, &value); e != nil || !strings.EqualFold(value, "y") && !strings.EqualFold(value, "yes") {
				return errors.New("rollback cancelled")
			}
		}
		return inst.rollback()
	}
	return errors.New("unknown installation command")
}

func existsFile(p string) bool { _, e := os.Lstat(p); return !os.IsNotExist(e) }
func secureDir(path string, mode os.FileMode) error {
	if info, e := os.Lstat(path); e == nil {
		if !info.IsDir() || info.Mode()&0022 != 0 {
			return fmt.Errorf("unsafe writable or non-directory path: %s", path)
		}
		return nil
	}
	if e := os.MkdirAll(path, mode); e != nil {
		return e
	}
	return nil
}
func atomicCopy(path string, r io.Reader, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".gochat-*")
	if e != nil {
		return e
	}
	temp := f.Name()
	defer os.Remove(temp)
	defer f.Close()
	if e = f.Chmod(mode); e != nil {
		return e
	}
	if _, e = io.Copy(f, r); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(temp, path)
}
func copyFile(src, dst string, mode os.FileMode) error {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return errors.New("source must be a regular file")
	}
	return atomicCopy(dst, f, mode)
}
func configText(origin, listen, token string, secureTLS bool) string {
	return fmt.Sprintf("%sGOCHAT_ORIGIN=%s\nGOCHAT_ADDR=%s\nGOCHAT_DATA_DIR=/var/lib/gochat\nGOCHAT_SETUP_TOKEN=%s\nGOCHAT_ALLOW_HTTP=%t\nGOCHAT_TLS_CREDENTIALS=%t\n", installerMarker, origin, listen, token, strings.HasPrefix(origin, "http://"), secureTLS)
}
func unitText(addr string, secureTLS bool) string {
	_, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	capability := "CapabilityBoundingSet=\n"
	if port < 1024 {
		capability = "CapabilityBoundingSet=CAP_NET_BIND_SERVICE\nAmbientCapabilities=CAP_NET_BIND_SERVICE\n"
	}
	credentials := ""
	if secureTLS {
		credentials = "LoadCredential=gochat-cert:/etc/gochat/tls-cert.pem\nLoadCredential=gochat-key:/etc/gochat/tls-key.pem\n"
	}
	return installerMarker + `[Unit]
Description=GoChat offline self-hosted messenger
After=network.target

[Service]
Type=simple
DynamicUser=yes
StateDirectory=gochat
StateDirectoryMode=0700
WorkingDirectory=/var/lib/gochat
EnvironmentFile=/etc/gochat/gochat.env
ExecStart=/usr/local/lib/gochat/gochat
Restart=on-failure
RestartSec=3
UMask=0077
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6
` + capability + credentials + `
[Install]
WantedBy=multi-user.target
`
}
func (i installer) install(origin, listen, cert, key, token string) (err error) {
	if _, err = i.run("show", "--property=Version", "--value"); err != nil {
		return fmt.Errorf("systemd is unavailable; use gochat run instead: %w", err)
	}
	for _, p := range []string{i.binary(), i.conf(), i.unit(), i.cert(), i.key()} {
		if existsFile(p) {
			return fmt.Errorf("existing installation/configuration at %s; not overwritten. Use upgrade for installer-managed services", p)
		}
	}
	if out, e := i.run("show", "--property=LoadState", "--value", serviceName); strings.TrimSpace(out) != "not-found" {
		if e != nil {
			return fmt.Errorf("cannot verify GoChat service is absent: %w", e)
		}
		return errors.New("an existing GoChat systemd unit is present; refusing to overwrite it")
	}
	if info, e := os.Stat(i.data()); e == nil && info.IsDir() {
		entries, e := os.ReadDir(i.data())
		if e != nil || len(entries) > 0 {
			return errors.New("existing GoChat data directory; refusing to overwrite or adopt it")
		}
	}
	if cert != "" {
		if _, e := tls.LoadX509KeyPair(cert, key); e != nil {
			return fmt.Errorf("invalid certificate/key: %w", e)
		}
	}
	l, e := net.Listen("tcp", listen)
	if e != nil {
		return fmt.Errorf("listen address unavailable: %w", e)
	}
	l.Close()
	for _, d := range []string{filepath.Dir(i.binary()), filepath.Dir(i.conf()), filepath.Dir(i.unit())} {
		if e = secureDir(d, 0755); e != nil {
			return e
		}
	}
	created := []string{}
	configured := false
	defer func() {
		if err != nil {
			if configured { // Never remove a binary/config from a service we could not stop.
				if _, stopErr := i.run("disable", "--now", serviceName); stopErr != nil {
					err = fmt.Errorf("%w; service cleanup failed: %v", err, stopErr)
					return
				}
			}
			for _, p := range created {
				_ = os.Remove(p)
			}
			_, _ = i.run("daemon-reload")
		}
	}()
	installFile := func(dst string, reader io.Reader, mode os.FileMode) error {
		if e := atomicCopy(dst, reader, mode); e != nil {
			return e
		}
		created = append(created, dst)
		return nil
	}
	f, e := os.Open(i.executable)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = installFile(i.binary(), f, 0755); e != nil {
		return e
	}
	if cert != "" {
		for _, p := range [][2]string{{cert, i.cert()}, {key, i.key()}} {
			v, e := os.Open(p[0])
			if e != nil {
				return e
			}
			e = installFile(p[1], v, 0600)
			v.Close()
			if e != nil {
				return e
			}
		}
	}
	if e = installFile(i.conf(), strings.NewReader(configText(origin, listen, token, cert != "")), 0600); e != nil {
		return e
	}
	if e = installFile(i.unit(), strings.NewReader(unitText(listen, cert != "")), 0644); e != nil {
		return e
	}
	if _, e = i.run("daemon-reload"); e != nil {
		return e
	}
	configured = true
	if _, e = i.run("enable", "--now", serviceName); e != nil {
		return e
	}
	pin := ""
	if cert != "" {
		pin = i.cert()
	}
	return i.health(origin, listen, pin, app.Version)
}
func parseConfig(path string) (map[string]string, error) {
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	if !bytes.HasPrefix(raw, []byte(installerMarker)) {
		return nil, errors.New("not an offline-installer managed configuration")
	}
	v := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && !strings.HasPrefix(key, "#") {
			v[key] = value
		}
	}
	return v, nil
}
func (i installer) upgrade() (err error) {
	unlock, e := i.lockUpgrade()
	if e != nil {
		return e
	}
	defer unlock()
	v, e := parseConfig(i.conf())
	if e != nil {
		return e
	}
	unit, e := os.ReadFile(i.unit())
	if e != nil || !bytes.HasPrefix(unit, []byte(installerMarker)) {
		return errors.New("not an installer-managed service; no changes made")
	}
	if _, e = i.run("is-active", "--quiet", serviceName); e != nil {
		return errors.New("service must be running before upgrade")
	}
	cert := ""
	if v["GOCHAT_TLS_CREDENTIALS"] == "true" {
		cert = i.cert()
	}
	b, e := exec.Command(i.binary(), "version").Output()
	if e != nil {
		return e
	}
	old := strings.TrimSpace(string(b))
	if old == app.Version {
		fmt.Println("GoChat", old, "is already installed.")
		return nil
	}
	if !versionGreater(app.Version, old) {
		return errors.New("refusing downgrade or unknown version")
	}
	if e = i.health(v["GOCHAT_ORIGIN"], v["GOCHAT_ADDR"], cert, old); e != nil {
		return fmt.Errorf("current service unhealthy: %w", e)
	}
	base := i.path("/var/backups/gochat")
	if e = secureDir(base, 0700); e != nil {
		return e
	}
	backup, e := os.MkdirTemp(base, "upgrade-")
	if e != nil {
		return e
	}
	fmt.Println("Backing up before upgrade:", backup)
	if e = copyFile(i.binary(), filepath.Join(backup, "gochat"), 0755); e != nil {
		return e
	}
	stopped := false
	replaced := false
	defer func() {
		if err != nil && stopped {
			if replaced {
				if _, e := i.run("stop", serviceName); e != nil {
					err = fmt.Errorf("%w; rollback could not stop failed service: %v", err, e)
					return
				}
				if e := copyFile(filepath.Join(backup, "gochat"), i.binary(), 0755); e != nil {
					err = fmt.Errorf("%w; binary rollback failed: %v", err, e)
					return
				}
			}
			if _, e := i.run("start", serviceName); e != nil {
				err = fmt.Errorf("%w; manual recovery required: %v", err, e)
			} else {
				fmt.Println("Previous binary restarted; verified backup retained:", backup)
			}
		}
	}()
	if _, e = i.run("stop", serviceName); e != nil {
		return e
	}
	stopped = true
	if _, e = i.run("is-active", "--quiet", serviceName); e == nil {
		return errors.New("service did not stop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	snapshot := filepath.Join(backup, "gochat.sqlite")
	if e = app.Snapshot(ctx, filepath.Join(i.data(), "gochat.sqlite"), snapshot); e != nil {
		return e
	}
	if e = app.VerifyBackup(ctx, snapshot); e != nil {
		return e
	}
	if e = copyFile(i.executable, i.binary(), 0755); e != nil {
		return e
	}
	replaced = true
	if _, e = i.run("start", serviceName); e != nil {
		return e
	}
	if e = i.health(v["GOCHAT_ORIGIN"], v["GOCHAT_ADDR"], cert, app.Version); e != nil {
		return e
	}
	if e = writeUpgradeManifest(backup, old, app.Version); e != nil {
		return e
	}
	fmt.Println("GoChat", app.Version, "installed and healthy; backup:", backup)
	return nil
}
func versionGreater(a, b string) bool {
	var x, y [3]int
	for i, v := range []string{a, b} {
		parts := strings.Split(v, ".")
		if len(parts) != 3 {
			return false
		}
		for j, p := range parts {
			n, e := strconv.Atoi(p)
			if e != nil || n < 0 {
				return false
			}
			if i == 0 {
				x[j] = n
			} else {
				y[j] = n
			}
		}
	}
	for j := range x {
		if x[j] != y[j] {
			return x[j] > y[j]
		}
	}
	return false
}
func localHealth(origin, addr, cert, version string) error {
	if _, e := parseOrigin(origin); e != nil {
		return e
	}
	host, port, e := net.SplitHostPort(addr)
	if e != nil {
		return e
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	} else if host == "::" {
		host = "::1"
	}
	url := "http://" + net.JoinHostPort(host, port) + "/healthz"
	transport := &http.Transport{Proxy: nil}
	if cert != "" {
		// Health check connects to the configured local listener only. Pin the
		// installed leaf exactly; don't need online CA, DNS or system trust.
		raw, e := os.ReadFile(cert)
		if e != nil {
			return e
		}
		block, _ := pem.Decode(raw)
		if block == nil || block.Type != "CERTIFICATE" {
			return errors.New("invalid local TLS certificate")
		}
		leaf := block.Bytes
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || !bytes.Equal(cs.PeerCertificates[0].Raw, leaf) {
				return errors.New("unexpected local TLS certificate")
			}
			return nil
		}}
		url = "https://" + net.JoinHostPort(host, port) + "/healthz"
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer transport.CloseIdleConnections()
	for n := 0; n < 20; n++ {
		resp, e := client.Get(url)
		if e == nil {
			var h struct {
				Status  string `json:"status"`
				Version string `json:"version"`
			}
			er := json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&h)
			resp.Body.Close()
			if er == nil && resp.StatusCode == 200 && h.Status == "ok" && h.Version == version {
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("GoChat %s did not become healthy on %s", version, url)
}
