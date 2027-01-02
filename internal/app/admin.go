package app

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ServerSettings struct {
	UserQuotaMiB   int64 `json:"userQuotaMiB"`
	ServerQuotaMiB int64 `json:"serverQuotaMiB"`
	RetentionDays  int   `json:"retentionDays"`
}

func (a *App) admin(next authed) http.HandlerFunc {
	return a.auth(func(w http.ResponseWriter, r *http.Request, u User, h string) {
		if u.Role != "owner" {
			fail(w, 403, "forbidden")
			return
		}
		next(w, r, u, h)
	})
}
func logAdmin(tx *sql.Tx, actor, action, target string) error {
	_, err := tx.Exec("INSERT INTO admin_events(actor_id,action,target,created_at) VALUES(?,?,?,?)", actor, action, target, time.Now().UnixMilli())
	return err
}
func readSettings(ctx context.Context, db *sql.DB) (ServerSettings, error) {
	var s ServerSettings
	err := db.QueryRowContext(ctx, "SELECT user_quota_mib,server_quota_mib,retention_days FROM server_settings WHERE id=1").Scan(&s.UserQuotaMiB, &s.ServerQuotaMiB, &s.RetentionDays)
	return s, err
}

type adminOverview struct {
	UptimeSeconds   int64          `json:"uptimeSeconds"`
	MemoryBytes     uint64         `json:"memoryBytes"`
	FreeDiskBytes   *uint64        `json:"freeDiskBytes"`
	Connections     int            `json:"connections"`
	Goroutines      int            `json:"goroutines"`
	BackupBytes     int64          `json:"backupBytes"`
	BackupPolicy    BackupPolicy   `json:"backupPolicy"`
	Version         string         `json:"version"`
	Users           int64          `json:"users"`
	Disabled        int64          `json:"disabled"`
	Sessions        int64          `json:"sessions"`
	Chats           int64          `json:"chats"`
	Messages        int64          `json:"messages"`
	AttachmentBytes int64          `json:"attachmentBytes"`
	DatabaseBytes   int64          `json:"databaseBytes"`
	Eligible        int64          `json:"eligible"`
	Settings        ServerSettings `json:"settings"`
}

func (a *App) adminOverview(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v adminOverview
	v.Version = Version
	v.UptimeSeconds = int64(time.Since(a.startedAt).Seconds())
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	v.MemoryBytes = mem.Alloc
	v.Goroutines = runtime.NumGoroutine()
	v.Connections = a.hub.connectionCount()
	if bytes, e := freeBytes(a.cfg.DataDir); e == nil {
		v.FreeDiskBytes = &bytes
	}
	if list, e := a.listBackups(); e == nil {
		for _, b := range list {
			v.BackupBytes += b.Size
		}
	}

	err := a.db.QueryRowContext(r.Context(), `SELECT
 (SELECT count(*) FROM users),(SELECT count(*) FROM account_state),(SELECT count(*) FROM sessions WHERE expires_at>?),
 (SELECT count(*) FROM conversations),
 (SELECT count(*) FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE COALESCE(d.deleted_at,0)=0),
 (SELECT COALESCE(sum(size),0) FROM message_attachments WHERE content IS NOT NULL)+(SELECT COALESCE(sum(size),0) FROM message_ciphertexts WHERE envelope IS NOT NULL)`, time.Now().Unix()).Scan(&v.Users, &v.Disabled, &v.Sessions, &v.Chats, &v.Messages, &v.AttachmentBytes)
	if err != nil {
		a.internal(w, err)
		return
	}
	v.BackupPolicy, err = a.readBackupPolicy(r.Context())
	if err != nil {
		a.internal(w, err)
		return
	}
	v.Settings, err = readSettings(r.Context(), a.db)
	if err != nil {
		a.internal(w, err)
		return
	}
	for _, name := range []string{"gochat.sqlite", "gochat.sqlite-wal", "gochat.sqlite-shm"} {
		if stat, e := os.Stat(filepath.Join(a.cfg.DataDir, name)); e == nil {
			v.DatabaseBytes += stat.Size()
		}
	}
	if v.Settings.RetentionDays > 0 {
		v.Eligible, err = a.retentionCount(r.Context(), v.Settings.RetentionDays, time.Now())
		if err != nil {
			a.internal(w, err)
			return
		}
	}
	reply(w, 200, v)
}

type AdminUser struct {
	ID                string `json:"id"`
	Username          string `json:"username"`
	Name              string `json:"name"`
	Role              string `json:"role"`
	CreatedAt         int64  `json:"createdAt"`
	DisabledAt        int64  `json:"disabledAt"`
	Sessions          int64  `json:"sessions"`
	AttachmentBytes   int64  `json:"attachmentBytes"`
	QuotaOverrideMiB  int64  `json:"quotaOverrideMiB"`
	EffectiveQuotaMiB int64  `json:"effectiveQuotaMiB"`
}

func (a *App) adminUsers(w http.ResponseWriter, r *http.Request, u User, _ string) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 || n > 100000 {
			fail(w, 400, "invalid_input")
			return
		}
		offset = n
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id,u.username,u.name,u.role,u.created_at,COALESCE(x.disabled_at,0),
 (SELECT count(*) FROM sessions s WHERE s.user_id=u.id AND s.expires_at>?),
 (SELECT COALESCE(sum(f.size),0) FROM message_attachments f JOIN messages m ON m.id=f.message_id WHERE m.sender_id=u.id AND f.content IS NOT NULL)+(SELECT COALESCE(sum(e.size),0) FROM message_ciphertexts e JOIN messages m ON m.id=e.message_id WHERE m.sender_id=u.id AND e.envelope IS NOT NULL)
 ,COALESCE((SELECT quota_mib FROM user_quota_overrides WHERE user_id=u.id),0),COALESCE((SELECT quota_mib FROM user_quota_overrides WHERE user_id=u.id),(SELECT user_quota_mib FROM server_settings WHERE id=1))
 FROM users u LEFT JOIN account_state x ON x.user_id=u.id WHERE instr(lower(u.username),lower(?))>0 OR instr(u.name,?)>0 ORDER BY u.username LIMIT 100 OFFSET ?`, time.Now().Unix(), q, q, offset)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []AdminUser{}
	for rows.Next() {
		var v AdminUser
		if err = rows.Scan(&v.ID, &v.Username, &v.Name, &v.Role, &v.CreatedAt, &v.DisabledAt, &v.Sessions, &v.AttachmentBytes, &v.QuotaOverrideMiB, &v.EffectiveQuotaMiB); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) adminUserAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var input struct {
		Action string `json:"action"`
	}
	if !decode(w, r, &input) {
		return
	}
	target := r.PathValue("user")
	if target == u.ID {
		fail(w, 403, "forbidden")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var role string
	err = tx.QueryRow("SELECT role FROM users WHERE id=?", target).Scan(&role)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if role == "owner" {
		fail(w, 403, "forbidden")
		return
	}
	var voteChats []string
	switch input.Action {
	case "disable":
		_, err = tx.Exec("INSERT INTO account_state(user_id,disabled_at) VALUES(?,?) ON CONFLICT DO NOTHING", target, time.Now().UnixMilli())
		if err == nil {
			_, err = tx.Exec("UPDATE scheduled_message_receipts SET status='blocked',completed_at=? WHERE user_id=? AND status='queued'", time.Now().UnixMilli(), target)
		}
		if err == nil {
			_, err = tx.Exec("DELETE FROM scheduled_messages WHERE user_id=?", target)
		}
		if err == nil {
			voteChats, err = invalidateOpenPollVotes(tx, target, "")
		}
		if err == nil {
			_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", target)
		}
	case "enable":
		_, err = tx.Exec("DELETE FROM account_state WHERE user_id=?", target)
	case "revoke_sessions":
		_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", target)
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = logAdmin(tx, u.ID, "user_"+input.Action, target); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.hub.notify(target)
	for _, chat := range voteChats {
		a.notifyMembers(r.Context(), chat)
	}
	reply(w, 200, map[string]bool{"ok": true})
}

type AdminInvite struct {
	ID        string `json:"id"`
	ExpiresAt int64  `json:"expiresAt"`
	UsedBy    string `json:"usedBy,omitempty"`
	Status    string `json:"status"`
}

func (a *App) adminInvites(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT l.id,i.expires_at,COALESCE(u.username,''),CASE WHEN i.used_by IS NOT NULL THEN 'used' WHEN i.expires_at<=? THEN 'expired' ELSE 'active' END FROM invites i JOIN invite_labels l ON l.token_hash=i.token_hash LEFT JOIN users u ON u.id=i.used_by ORDER BY i.expires_at DESC LIMIT 200`, time.Now().Unix())
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []AdminInvite{}
	for rows.Next() {
		var v AdminInvite
		if err = rows.Scan(&v.ID, &v.ExpiresAt, &v.UsedBy, &v.Status); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) adminRevokeInvite(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var input struct{}
	if !decode(w, r, &input) {
		return
	}
	id := r.PathValue("invite")
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec("DELETE FROM invites WHERE token_hash=(SELECT token_hash FROM invite_labels WHERE id=?) AND used_by IS NULL", id)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		fail(w, 404, "not_found")
		return
	}
	if err = logAdmin(tx, u.ID, "invite_revoked", id); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) adminSettings(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var input struct {
		ServerSettings
		ConfirmRetention bool `json:"confirmRetention"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.UserQuotaMiB < 12 || input.ServerQuotaMiB < input.UserQuotaMiB || input.ServerQuotaMiB > 1048576 || (input.RetentionDays != 0 && (input.RetentionDays < 7 || input.RetentionDays > 3650)) {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var before int
	if err = tx.QueryRow("SELECT retention_days FROM server_settings WHERE id=1").Scan(&before); err != nil {
		a.internal(w, err)
		return
	}
	if input.RetentionDays > 0 && input.RetentionDays != before && !input.ConfirmRetention {
		fail(w, 400, "confirm_retention")
		return
	}
	if _, err = tx.Exec("UPDATE server_settings SET user_quota_mib=?,server_quota_mib=?,retention_days=? WHERE id=1", input.UserQuotaMiB, input.ServerQuotaMiB, input.RetentionDays); err != nil {
		a.internal(w, err)
		return
	}
	if err = logAdmin(tx, u.ID, "settings_updated", ""); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, input.ServerSettings)
}
func (a *App) retentionCount(ctx context.Context, days int, now time.Time) (int64, error) {
	var n int64
	err := a.db.QueryRowContext(ctx, "SELECT count(*) FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.created_at<? AND COALESCE(d.deleted_at,0)=0", now.AddDate(0, 0, -days).UnixMilli()).Scan(&n)
	return n, err
}
func (a *App) adminRetention(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm {
		fail(w, 400, "confirm_retention")
		return
	}
	n, err := a.purgeRetention(r.Context(), u.ID, time.Now())
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]int{"purged": n})
}

// Purge at most 500 old message bodies per run. IDs/times and retry fingerprints
// remain to keep replies, sync and duplicate prevention safe. Backups are unaffected.
func (a *App) purgeRetention(ctx context.Context, actor string, now time.Time) (int, error) {
	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var days int
	if err = tx.QueryRow("SELECT retention_days FROM server_settings WHERE id=1").Scan(&days); err != nil {
		return 0, err
	}
	if days == 0 {
		return 0, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.conversation_id,m.body FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.created_at<? AND COALESCE(d.deleted_at,0)=0 ORDER BY m.id LIMIT 500`, now.AddDate(0, 0, -days).UnixMilli())
	if err != nil {
		return 0, err
	}
	type old struct {
		id         int64
		chat, body string
	}
	var batch []old
	for rows.Next() {
		var v old
		if err = rows.Scan(&v.id, &v.chat, &v.body); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	chats := map[string]bool{}
	for _, v := range batch {
		if _, err = tx.Exec("INSERT INTO message_details(message_id,original_hash,deleted_at) VALUES(?,?,?) ON CONFLICT(message_id) DO UPDATE SET deleted_at=excluded.deleted_at", v.id, bodyHash(v.body), now.UnixMilli()); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("UPDATE messages SET body='' WHERE id=?", v.id); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("UPDATE message_attachments SET content=NULL WHERE message_id=?", v.id); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("UPDATE message_ciphertexts SET envelope=NULL WHERE message_id=?", v.id); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("DELETE FROM message_reactions WHERE message_id=?", v.id); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("DELETE FROM conversation_pins WHERE message_id=?", v.id); err != nil {
			return 0, err
		}
		chats[v.chat] = true
	}
	for chat := range chats {
		if _, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", chat); err != nil {
			return 0, err
		}
	}
	if len(batch) > 0 {
		if err = logAdmin(tx, actor, "retention_purged", strconv.Itoa(len(batch))); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	for chat := range chats {
		a.notifyMembers(ctx, chat)
	}
	return len(batch), nil
}
func (a *App) maintenance(ctx context.Context) {
	defer a.bg.Done()
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	backupTick := time.NewTicker(time.Minute)
	defer backupTick.Stop()
	healthTick := time.NewTicker(5 * time.Minute)
	defer healthTick.Stop()
	// Initial start-up observation; bounded sampling is independent of request volume.
	_ = a.recordHealth(ctx, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-healthTick.C:
			if err := a.recordHealth(ctx, now); err != nil && ctx.Err() == nil {
				slog.Warn("health sampling failed", "error", err)
			}
		case now := <-backupTick.C:
			a.automaticBackupTick(ctx, now)
		case now := <-tick.C:
			if _, err := a.purgeRetention(ctx, "system", now); err != nil && ctx.Err() == nil {
				slog.Error("retention maintenance failed", "error", err)
			}
			_, _ = a.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now.Unix())
			a.uploadMu.Lock()
			_, _ = a.db.ExecContext(ctx, "DELETE FROM resumable_uploads WHERE expires_at<=?", now.Unix())
			a.uploadMu.Unlock()
		}
	}
}

type AuditEvent struct {
	ID        int64  `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	CreatedAt int64  `json:"createdAt"`
}

func (a *App) adminAudit(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT e.id,COALESCE(u.username,e.actor_id),e.action,COALESCE(t.username,e.target),e.created_at FROM admin_events e LEFT JOIN users u ON u.id=e.actor_id LEFT JOIN users t ON t.id=e.target ORDER BY e.id DESC LIMIT 100`)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var v AuditEvent
		if err = rows.Scan(&v.ID, &v.Actor, &v.Action, &v.Target, &v.CreatedAt); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
