//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Soroosh0098/gochat/internal/app"
	"golang.org/x/sys/unix"
)

type upgradeManifest struct {
	From        string `json:"from"`
	To          string `json:"to"`
	BinarySHA   string `json:"binarySha256"`
	SnapshotSHA string `json:"snapshotSha256"`
}

func (i installer) lockUpgrade() (func(), error) {
	base := i.path("/var/backups/gochat")
	if err := secureDir(base, 0700); err != nil {
		return nil, err
	}
	fd, err := unix.Open(filepath.Join(base, ".upgrade.lock"), unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		unix.Close(fd)
		return nil, errors.New("another installation upgrade or rollback is running")
	}
	return func() { _ = unix.Flock(fd, unix.LOCK_UN); _ = unix.Close(fd) }, nil
}
func fileDigest(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("backup must be a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func writeUpgradeManifest(dir, from, to string) error {
	binary, e := fileDigest(filepath.Join(dir, "gochat"))
	if e != nil {
		return e
	}
	snap, e := fileDigest(filepath.Join(dir, "gochat.sqlite"))
	if e != nil {
		return e
	}
	data, e := json.Marshal(upgradeManifest{From: from, To: to, BinarySHA: binary, SnapshotSHA: snap})
	if e != nil {
		return e
	}
	return atomicCopy(filepath.Join(dir, "manifest.json"), strings.NewReader(string(data)), 0600)
}
func (i installer) previousUpgrade(current string) (string, upgradeManifest, error) {
	root := i.path("/var/backups/gochat")
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", upgradeManifest{}, err
	}
	var chosen string
	var m upgradeManifest
	var newest time.Time
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "upgrade-") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		path := filepath.Join(dir, "manifest.json")
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
			continue
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			continue
		}
		var candidate upgradeManifest
		if json.Unmarshal(raw, &candidate) != nil || candidate.To != current || !versionGreater(current, candidate.From) {
			continue
		}
		if chosen == "" || info.ModTime().After(newest) {
			chosen, m, newest = dir, candidate, info.ModTime()
		}
	}
	if chosen == "" {
		return "", m, errors.New("no verified upgrade manifest for the current version")
	}
	binary, e := fileDigest(filepath.Join(chosen, "gochat"))
	if e != nil || binary != m.BinarySHA {
		return "", m, errors.New("previous binary checksum mismatch")
	}
	snap, e := fileDigest(filepath.Join(chosen, "gochat.sqlite"))
	if e != nil || snap != m.SnapshotSHA {
		return "", m, errors.New("previous snapshot checksum mismatch")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if e = app.VerifyBackup(ctx, filepath.Join(chosen, "gochat.sqlite")); e != nil {
		return "", m, e
	}
	return chosen, m, nil
}

// rollback restores an installer-owned executable only. The live database is
// snapshotted again, never replaced with an older snapshot without a separate
// operator-authorized restore command.
func (i installer) rollback() (err error) {
	unlock, e := i.lockUpgrade()
	if e != nil {
		return e
	}
	defer unlock()
	cfg, e := parseConfig(i.conf())
	if e != nil {
		return e
	}
	unit, e := os.ReadFile(i.unit())
	if e != nil || !strings.HasPrefix(string(unit), installerMarker) {
		return errors.New("not an installer-managed service")
	}
	out, e := exec.Command(i.binary(), "version").Output()
	if e != nil {
		return e
	}
	current := strings.TrimSpace(string(out))
	prior, manifest, e := i.previousUpgrade(current)
	if e != nil {
		return e
	}
	recovery, e := os.MkdirTemp(i.path("/var/backups/gochat"), "rollback-")
	if e != nil {
		return e
	}
	if e = copyFile(i.binary(), filepath.Join(recovery, "gochat"), 0755); e != nil {
		return e
	}
	cert := ""
	if cfg["GOCHAT_TLS_CREDENTIALS"] == "true" {
		cert = i.cert()
	}
	stopped, replaced := false, false
	defer func() {
		if err == nil || !stopped {
			return
		}
		if replaced {
			if _, e := i.run("stop", serviceName); e != nil {
				err = fmt.Errorf("%w; failed stopping previous binary: %v", err, e)
				return
			}
			if e := copyFile(filepath.Join(recovery, "gochat"), i.binary(), 0755); e != nil {
				err = fmt.Errorf("%w; current binary recovery failed: %v", err, e)
				return
			}
		}
		if _, e := i.run("start", serviceName); e != nil {
			err = fmt.Errorf("%w; could not restart current binary: %v", err, e)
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
	if e = app.Snapshot(ctx, filepath.Join(i.data(), "gochat.sqlite"), filepath.Join(recovery, "gochat.sqlite")); e != nil {
		return e
	}
	if e = copyFile(filepath.Join(prior, "gochat"), i.binary(), 0755); e != nil {
		return e
	}
	replaced = true
	if _, e = i.run("start", serviceName); e != nil {
		return e
	}
	if e = i.health(cfg["GOCHAT_ORIGIN"], cfg["GOCHAT_ADDR"], cert, manifest.From); e != nil {
		return e
	}
	fmt.Printf("GoChat rolled back from %s to %s; live database preserved, verified current backup: %s\n", current, manifest.From, recovery)
	return nil
}
