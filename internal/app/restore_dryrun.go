package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type RestoreDryRunInfo struct {
	HeldScheduled       int64 `json:"heldScheduled"`
	Verified            bool  `json:"verified"`
	Users               int64 `json:"users"`
	Chats               int64 `json:"chats"`
	Messages            int64 `json:"messages"`
	Sessions            int64 `json:"sessions"`
	UnusedInvites       int64 `json:"unusedInvites"`
	InvalidatedSessions int64 `json:"invalidatedSessions"`
	InvalidatedInvites  int64 `json:"invalidatedInvites"`
}

// RestoreDryRun copies a verified snapshot to a disposable, mode-0700 data
// directory and uses the same offline restore implementation. It also runs
// current schema migrations and checks integrity afterward. Neither the live
// data directory nor the input snapshot is opened writable. No user/message
// contents are returned. The isolated copy is always removed.
func RestoreDryRun(ctx context.Context, source string) (info RestoreDryRunInfo, err error) {
	if err = VerifyBackup(ctx, source); err != nil {
		return info, err
	}
	src, err := regularFile(source)
	if err != nil {
		return info, err
	}
	original, err := connectFile(source, true)
	if err != nil {
		return info, err
	}
	err = original.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM sessions),(SELECT count(*) FROM invites WHERE used_by IS NULL)").Scan(&info.InvalidatedSessions, &info.InvalidatedInvites)
	closeErr := original.Close()
	if err != nil {
		return info, err
	}
	if closeErr != nil {
		return info, closeErr
	}
	dir, err := os.MkdirTemp("", "gochat-restore-drill-")
	if err != nil {
		return info, err
	}
	defer os.RemoveAll(dir)
	free, err := freeBytes(dir)
	if err != nil {
		return info, err
	}
	if free < uint64(src.Size())*3+(32<<20) {
		return info, errors.New("insufficient temporary disk space for restore rehearsal")
	}
	if _, err = RestoreBackup(ctx, dir, source); err != nil {
		return info, err
	}
	db, err := connectFile(dbPath(dir), false)
	if err != nil {
		return info, err
	}
	// RestoreBackup has already invalidated sessions and unused invites; run
	// additive migrations to verify an older snapshot opens on this version.
	if _, err = db.ExecContext(ctx, schema); err == nil {
		err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM conversations),(SELECT count(*) FROM messages),(SELECT count(*) FROM sessions),(SELECT count(*) FROM invites WHERE used_by IS NULL)`).Scan(&info.Users, &info.Chats, &info.Messages, &info.Sessions, &info.UnusedInvites)
		if err == nil {
			var queued int64
			err = db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM scheduled_message_receipts WHERE status='blocked' AND EXISTS(SELECT 1 FROM scheduled_messages s WHERE s.conversation_id=scheduled_message_receipts.conversation_id AND s.user_id=scheduled_message_receipts.user_id AND s.client_id=scheduled_message_receipts.client_id)),(SELECT count(*) FROM scheduled_message_receipts WHERE status='queued')").Scan(&info.HeldScheduled, &queued)
			if err == nil && queued != 0 {
				err = errors.New("restored scheduled messages not held")
			}
		}

	}
	closeErr = db.Close()
	if err != nil {
		return info, err
	}
	if closeErr != nil {
		return info, closeErr
	}
	if info.Sessions != 0 || info.UnusedInvites != 0 {
		return info, errors.New("restored credentials were not invalidated")
	}
	if err = VerifyBackup(ctx, dbPath(dir)); err != nil {
		return info, err
	}
	info.Verified = true
	return info, nil
}
func (a *App) adminDryRunBackup(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm {
		fail(w, 400, "invalid_input")
		return
	}
	name := r.PathValue("name")
	if !backupNameRE.MatchString(name) {
		fail(w, 404, "not_found")
		return
	}
	// One rehearsal at once; a verified snapshot must not be pruned while copied.
	if !a.backupMu.TryLock() {
		fail(w, 429, "backup_busy")
		return
	}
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
	info, err := RestoreDryRun(ctx, path)
	if err != nil {
		fail(w, 409, "backup_failed")
		return
	}
	reply(w, 200, info)
}
