package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type BackupPolicy struct {
	IntervalHours int    `json:"intervalHours"`
	KeepCount     int    `json:"keepCount"`
	NextDue       int64  `json:"nextDue"`
	LastAttempt   int64  `json:"lastAttempt"`
	LastSuccess   int64  `json:"lastSuccess"`
	LastError     string `json:"lastError"`
}

func (a *App) readBackupPolicy(ctx context.Context) (BackupPolicy, error) {
	var p BackupPolicy
	err := a.db.QueryRowContext(ctx, "SELECT interval_hours,keep_count,next_due,last_attempt,last_success,last_error FROM backup_schedule WHERE id=1").Scan(&p.IntervalHours, &p.KeepCount, &p.NextDue, &p.LastAttempt, &p.LastSuccess, &p.LastError)
	return p, err
}
func (a *App) adminBackupPolicy(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		IntervalHours int `json:"intervalHours"`
		KeepCount     int `json:"keepCount"`
	}
	if !decode(w, r, &v) {
		return
	}
	switch v.IntervalHours {
	case 0, 6, 12, 24, 48, 168:
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if v.KeepCount < 1 || v.KeepCount > 10 {
		fail(w, 400, "invalid_input")
		return
	}
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	if a.backupRunning {
		fail(w, 429, "backup_busy")
		return
	}
	next := int64(0)
	if v.IntervalHours > 0 {
		next = time.Now().Add(time.Duration(v.IntervalHours) * time.Hour).Unix()
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE backup_schedule SET interval_hours=?,keep_count=?,next_due=? WHERE id=1", v.IntervalHours, v.KeepCount, next); err != nil {
		a.internal(w, err)
		return
	}
	if err = logAdmin(tx, u.ID, "backup_policy_updated", ""); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	p, err := a.readBackupPolicy(r.Context())
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, p)
}
func (a *App) automaticBackupTick(ctx context.Context, now time.Time) {
	a.backupMu.Lock()
	if a.backupRunning {
		a.backupMu.Unlock()
		return
	}
	p, err := a.readBackupPolicy(ctx)
	if err != nil || p.IntervalHours == 0 || p.NextDue > now.Unix() {
		a.backupMu.Unlock()
		return
	}
	var users int
	if err = a.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&users); err != nil || users == 0 {
		a.backupMu.Unlock()
		return
	}
	// Claim the due slot persistently before work, so restart does not duplicate it.
	next := now.Add(time.Duration(p.IntervalHours) * time.Hour).Unix()
	if _, err = a.db.ExecContext(ctx, "UPDATE backup_schedule SET next_due=?,last_attempt=?,last_error='' WHERE id=1", next, now.Unix()); err != nil {
		a.backupMu.Unlock()
		return
	}
	a.backupRunning = true
	a.backupError = ""
	a.backupMu.Unlock()
	defer func() { a.backupMu.Lock(); a.backupRunning = false; a.backupMu.Unlock() }()
	code, name := "", ""
	dir, err := a.backupDir()
	if err == nil {
		var token string
		token, err = randomToken(6)
		if err == nil {
			name = "gochat-auto-" + now.UTC().Format("20060102T150405Z") + "-" + token + ".sqlite"
		}
	}
	if err == nil {
		work, cancel := context.WithTimeout(ctx, 10*time.Minute)
		err = Snapshot(work, dbPath(a.cfg.DataDir), filepath.Join(dir, name))
		cancel()
	}
	if err != nil {
		code = "backup_failed"
		slog.Error("automatic backup failed", "error", err)
	}
	// Only after a new verified snapshot exists, prune this scheduler's own older files.
	if code == "" {
		list, e := a.listBackups()
		if e == nil {
			automatic := 0
			for _, b := range list {
				if !b.Automatic {
					continue
				}
				automatic++
				if automatic <= p.KeepCount {
					continue
				}
				path := filepath.Join(dir, b.Name)
				if _, e = regularFile(path); e == nil {
					e = os.Remove(path)
				}
				if e != nil {
					break
				}
			}
		}
		if e != nil {
			code = "backup_prune_failed"
			slog.Error("automatic backup retention failed", "error", e)
		}
	}
	save, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if code == "backup_failed" {
		_, _ = a.db.ExecContext(save, "UPDATE backup_schedule SET last_error=?,next_due=? WHERE id=1", code, now.Add(time.Hour).Unix())
	} else {
		_, _ = a.db.ExecContext(save, "UPDATE backup_schedule SET last_error=?,last_success=? WHERE id=1", code, now.Unix())
		_, _ = a.db.ExecContext(save, "INSERT INTO admin_events(actor_id,action,target,created_at) VALUES('system','backup_created',?,?)", name, now.UnixMilli())
	}
}
func (a *App) adminVerifyBackup(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct{}
	if !decode(w, r, &v) {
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
	path := filepath.Join(dir, name)
	if _, err = regularFile(path); err != nil {
		fail(w, 404, "not_found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err = VerifyBackup(ctx, path); err != nil {
		fail(w, 409, "backup_failed")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (h *hub) connectionCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, subs := range h.subs {
		for _, active := range subs {
			if active {
				n++
			}
		}
	}
	return n
}
