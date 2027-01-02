package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const backupLimit = 10

var backupNameRE = regexp.MustCompile(`^gochat-(?:auto-)?[0-9]{8}T[0-9]{6}Z-[A-Za-z0-9_-]{8}\.sqlite$`)

type BackupInfo struct {
	Automatic bool   `json:"automatic"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"createdAt"`
}

func dbPath(dir string) string { return filepath.Join(dir, "gochat.sqlite") }
func regularFile(name string) (os.FileInfo, error) {
	st, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("expected a regular file")
	}
	return st, nil
}
func sqlitePath(name string, readOnly bool) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	p := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	// modernc applies DSN pragmas to every newly opened physical connection.
	// A canceled context may cause database/sql to replace even a single connection.
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(10000)")
	if readOnly {
		q.Set("mode", "ro")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func connectFile(name string, readOnly bool) (*sql.DB, error) {
	if _, err := regularFile(name); err != nil {
		return nil, err
	}
	dsn, err := sqlitePath(name, readOnly)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=10000"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// VerifyBackup rejects damaged SQLite files or unrelated databases. An operator
// snapshot must be a self-contained file, not a copied live WAL database.
func VerifyBackup(ctx context.Context, name string) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if st, err := os.Stat(name + suffix); err == nil && st.Size() > 0 {
			return errors.New("backup has a WAL/SHM sidecar; make a consistent snapshot first")
		}
	}
	db, err := connectFile(name, true)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err = db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("SQLite backup integrity check failed")
	}
	// Essential original tables allow migration of backups from all earlier GoChat versions.
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('users','sessions','invites','conversations','members','messages')`).Scan(&count); err != nil {
		return err
	}
	if count != 6 {
		return errors.New("not a GoChat database")
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("backup contains invalid foreign keys")
	}
	return rows.Err()
}

// Snapshot creates a consistent SQLite database using VACUUM INTO. The completed
// file is published without overwriting an existing destination.
func Snapshot(ctx context.Context, source, out string) error {
	st, err := regularFile(source)
	if err != nil {
		return err
	}
	dest, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(dest); err == nil {
		return errors.New("backup destination already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	need := uint64(st.Size())
	if wal, e := os.Stat(source + "-wal"); e == nil {
		need += uint64(wal.Size())
	}
	available, e := freeBytes(filepath.Dir(dest))
	if e != nil {
		return fmt.Errorf("check backup disk space: %w", e)
	}
	if available < need*2+(32<<20) {
		return errors.New("insufficient disk space for a safe database snapshot")
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".gochat-snapshot-*.sqlite")
	if err != nil {
		return err
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	db, err := connectFile(source, true)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", name)
	closeErr := db.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = VerifyBackup(ctx, name); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err = f.Chmod(0600); err == nil {
		err = f.Sync()
	}
	f.Close()
	if err != nil {
		return err
	}
	// Hard link is atomic and refuses an existing path; temp lives in the same directory.
	if err = os.Link(name, dest); err != nil {
		return fmt.Errorf("publish backup: %w", err)
	}
	return nil
}

// RestoreBackup requires exclusive ownership of the data directory. It preserves
// the previous database in a verified snapshot and invalidates restored sessions
// and unused invitations. It must not be used by a running GoChat process.
func RestoreBackup(ctx context.Context, dir, source string) (string, error) {
	if err := VerifyBackup(ctx, source); err != nil {
		return "", err
	}
	lock, err := lockData(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	target := dbPath(dir)
	src, err := regularFile(source)
	if err != nil {
		return "", err
	}
	current, err := os.Lstat(target)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if exists && (!current.Mode().IsRegular() || os.SameFile(src, current)) {
		return "", errors.New("restore source must be a different regular snapshot file")
	}
	stage, err := os.CreateTemp(dir, ".gochat-restore-*.sqlite")
	if err != nil {
		return "", err
	}
	name := stage.Name()
	defer os.Remove(name)
	in, err := os.Open(source)
	if err != nil {
		stage.Close()
		return "", err
	}
	_, err = io.Copy(stage, in)
	in.Close()
	if err == nil {
		err = stage.Sync()
	}
	stage.Close()
	if err != nil {
		return "", err
	}
	if err = VerifyBackup(ctx, name); err != nil {
		return "", err
	}
	db, err := connectFile(name, false)
	if err != nil {
		return "", err
	}
	for _, q := range []string{"PRAGMA journal_mode=DELETE", "PRAGMA foreign_keys=ON", "DELETE FROM sessions", "DELETE FROM invites WHERE used_by IS NULL"} {
		if _, err = db.ExecContext(ctx, q); err != nil {
			db.Close()
			return "", err
		}
	}
	// Restoring a historical snapshot must never replay its pending scheduled
	// messages. Retain the drafts privately, but hold their receipts until
	// the owner of the draft explicitly cancels/recreates a schedule.
	var hasSchedules bool
	if err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='scheduled_message_receipts')").Scan(&hasSchedules); err != nil {
		db.Close()
		return "", err
	}
	if hasSchedules {
		if _, err = db.ExecContext(ctx, "UPDATE scheduled_message_receipts SET status='blocked' WHERE status='queued'"); err != nil {
			db.Close()
			return "", err
		}
	}
	if err = db.Close(); err != nil {
		return "", err
	}
	if err = VerifyBackup(ctx, name); err != nil {
		return "", err
	}
	before := ""
	if exists {
		// Flush any WAL from a cleanly stopped instance before atomic replacement.
		old, e := connectFile(target, false)
		if e != nil {
			return "", e
		}
		var busy, log, checkpointed int
		e = old.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &checkpointed)
		closeErr := old.Close()
		if e != nil {
			return "", e
		}
		if closeErr != nil {
			return "", closeErr
		}
		if busy != 0 {
			return "", errors.New("database busy; stop every GoChat process")
		}
		token, e := randomToken(6)
		if e != nil {
			return "", e
		}
		before = filepath.Join(dir, "before-restore-"+time.Now().UTC().Format("20060102T150405Z")+"-"+token+".sqlite")
		if e = Snapshot(ctx, target, before); e != nil {
			return "", e
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			if st, e := os.Stat(target + suffix); e == nil {
				if st.Size() != 0 && suffix == "-wal" {
					return before, errors.New("WAL is not empty after checkpoint")
				}
				if e = os.Remove(target + suffix); e != nil {
					return before, e
				}
			}
		}
	}
	if err = os.Chmod(name, 0600); err != nil {
		return before, err
	}
	if exists {
		if err = preserveOwner(name, current); err != nil {
			return before, err
		}
	} else if info, e := os.Stat(dir); e == nil {
		if err = preserveOwner(name, info); err != nil {
			return before, err
		}
	}
	if err = os.Rename(name, target); err != nil {
		return before, err
	}
	return before, nil
}

func (a *App) backupDir() (string, error) {
	dir := filepath.Join(a.cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("backup directory must be a real directory")
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}
func (a *App) listBackups() ([]BackupInfo, error) {
	dir, err := a.backupDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []BackupInfo{}
	for _, e := range entries {
		if !backupNameRE.MatchString(e.Name()) {
			continue
		}
		st, err := regularFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{Name: e.Name(), Size: st.Size(), CreatedAt: st.ModTime().UnixMilli(), Automatic: strings.HasPrefix(e.Name(), "gochat-auto-")})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt == out[j].CreatedAt {
			return out[i].Name > out[j].Name
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, nil
}
func (a *App) adminBackups(w http.ResponseWriter, r *http.Request, u User, _ string) {
	a.backupMu.Lock()
	running, lastError := a.backupRunning, a.backupError
	a.backupMu.Unlock()
	out, err := a.listBackups()
	if err != nil {
		a.internal(w, err)
		return
	}
	policy, err := a.readBackupPolicy(r.Context())
	if err != nil {
		a.internal(w, err)
		return
	}
	manual := 0
	for _, b := range out {
		if !b.Automatic {
			manual++
		}
	}
	reply(w, 200, map[string]any{"items": out, "running": running, "error": lastError, "limit": backupLimit, "manualCount": manual, "policy": policy})
}
func (a *App) adminStartBackup(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct{}
	if !decode(w, r, &v) {
		return
	}
	a.backupMu.Lock()
	if a.backupRunning {
		a.backupMu.Unlock()
		fail(w, 429, "backup_busy")
		return
	}
	list, err := a.listBackups()
	if err != nil {
		a.backupMu.Unlock()
		a.internal(w, err)
		return
	}
	manual := 0
	for _, b := range list {
		if !b.Automatic {
			manual++
		}
	}
	if manual >= backupLimit {
		a.backupMu.Unlock()
		fail(w, 409, "backup_limit")
		return
	}
	dir, err := a.backupDir()
	if err != nil {
		a.backupMu.Unlock()
		a.internal(w, err)
		return
	}
	token, err := randomToken(6)
	if err != nil {
		a.backupMu.Unlock()
		a.internal(w, err)
		return
	}
	name := "gochat-" + time.Now().UTC().Format("20060102T150405Z") + "-" + token + ".sqlite"
	a.backupRunning = true
	a.backupError = ""
	a.backupMu.Unlock()
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		ctx, cancel := context.WithTimeout(a.bgCtx, 10*time.Minute)
		defer cancel()
		err := Snapshot(ctx, dbPath(a.cfg.DataDir), filepath.Join(dir, name))
		if err == nil {
			_, e := a.db.ExecContext(ctx, "INSERT INTO admin_events(actor_id,action,target,created_at) VALUES(?,?,?,?)", u.ID, "backup_created", name, time.Now().UnixMilli())
			if e != nil {
				slog.Error("backup audit failed", "error", e)
			}
		}
		a.backupMu.Lock()
		a.backupRunning = false
		if err != nil {
			a.backupError = "backup_failed"
			slog.Error("backup failed", "error", err)
		}
		a.backupMu.Unlock()
	}()
	reply(w, 202, map[string]string{"name": name})
}
func (a *App) adminDeleteBackup(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm {
		fail(w, 400, "confirm_backup_delete")
		return
	}
	name := r.PathValue("name")
	if !backupNameRE.MatchString(name) {
		fail(w, 404, "not_found")
		return
	}
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	if a.backupRunning {
		fail(w, 429, "backup_busy")
		return
	}
	dir, err := a.backupDir()
	if err != nil {
		a.internal(w, err)
		return
	}
	file := filepath.Join(dir, name)
	if _, err = regularFile(file); err != nil {
		fail(w, 404, "not_found")
		return
	}
	if err = os.Remove(file); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = a.db.ExecContext(r.Context(), "INSERT INTO admin_events(actor_id,action,target,created_at) VALUES(?,?,?,?)", u.ID, "backup_deleted", name, time.Now().UnixMilli()); err != nil {
		slog.Error("backup deletion audit failed", "error", err)
	}
	reply(w, 200, map[string]bool{"ok": true})
}
