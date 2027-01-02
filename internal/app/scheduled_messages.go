package app

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// ScheduledMessage is visible only to the sender until its due time.
type ScheduledMessage struct {
	ClientID  string `json:"clientId"`
	Body      string `json:"body"`
	DueAt     int64  `json:"dueAt"`
	CreatedAt int64  `json:"createdAt"`
	Status    string `json:"status,omitempty"`
}

func (a *App) scheduleMessage(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("schedule:"+u.ID, 60, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v ScheduledMessage
	if !decode(w, r, &v) {
		return
	}
	v.Body = strings.TrimSpace(v.Body)
	now := time.Now().UnixMilli()
	if v.Body == "" || utf8.RuneCountInString(v.Body) > 8000 || len(v.ClientID) < 16 || len(v.ClientID) > 80 || v.DueAt <= 0 || v.CreatedAt != 0 || v.Status != "" {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var secure bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=?) FROM members WHERE conversation_id=? AND user_id=? AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=members.user_id)`, id, id, u.ID).Scan(&secure)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if secure {
		fail(w, 409, "encrypted_action_unavailable")
		return
	}
	var priorHash, status string
	var priorDue, priorCreated int64
	err = tx.QueryRow(`SELECT body_hash,due_at,created_at,status FROM scheduled_message_receipts WHERE conversation_id=? AND user_id=? AND client_id=?`, id, u.ID, v.ClientID).Scan(&priorHash, &priorDue, &priorCreated, &status)
	if err == nil {
		if priorHash != bodyHash(v.Body) || priorDue != v.DueAt {
			fail(w, 409, "client_id_conflict")
			return
		}
		v.CreatedAt = priorCreated
		v.Status = status
		if status != "queued" {
			v.Body = ""
		}
		reply(w, 200, v)
		return
	}
	if !checkRow(err) {
		a.internal(w, err)
		return
	}
	if !a.allowDirectContact(w, r, tx, id, u.ID) {
		return
	}
	if v.DueAt < now+1000 || v.DueAt > now+90*24*60*60*1000 {
		fail(w, 400, "invalid_input")
		return
	}
	var count, total, receipts, allReceipts int
	if err = tx.QueryRow("SELECT count(*) FROM scheduled_messages WHERE user_id=?", u.ID).Scan(&count); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.QueryRow("SELECT count(*) FROM scheduled_messages").Scan(&total); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.QueryRow("SELECT count(*) FROM scheduled_message_receipts WHERE user_id=?", u.ID).Scan(&receipts); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.QueryRow("SELECT count(*) FROM scheduled_message_receipts").Scan(&allReceipts); err != nil {
		a.internal(w, err)
		return
	}
	if count >= 100 || total >= 10000 || receipts >= 2000 || allReceipts >= 100000 {
		fail(w, 409, "scheduled_limit")
		return
	}
	var used bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages WHERE conversation_id=? AND sender_id=? AND client_id=?)`, id, u.ID, v.ClientID).Scan(&used); err != nil {
		a.internal(w, err)
		return
	}
	if used {
		fail(w, 409, "client_id_conflict")
		return
	}
	if _, err = tx.Exec(`INSERT INTO scheduled_messages(conversation_id,user_id,client_id,body,due_at,created_at) VALUES(?,?,?,?,?,?)`, id, u.ID, v.ClientID, v.Body, v.DueAt, now); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec(`INSERT INTO scheduled_message_receipts(conversation_id,user_id,client_id,body_hash,due_at,created_at,status) VALUES(?,?,?,?,?,?,'queued')`, id, u.ID, v.ClientID, bodyHash(v.Body), v.DueAt, now); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	v.CreatedAt = now
	v.Status = "queued"
	a.hub.notify(u.ID)
	reply(w, 201, v)
}

func (a *App) listScheduledMessages(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT s.client_id,s.body,s.due_at,s.created_at,r.status FROM scheduled_messages s JOIN scheduled_message_receipts r ON r.conversation_id=s.conversation_id AND r.user_id=s.user_id AND r.client_id=s.client_id JOIN members m ON m.conversation_id=s.conversation_id AND m.user_id=s.user_id WHERE s.conversation_id=? AND s.user_id=? ORDER BY s.due_at,s.client_id LIMIT 100`, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []ScheduledMessage{}
	for rows.Next() {
		v := ScheduledMessage{}
		if err = rows.Scan(&v.ClientID, &v.Body, &v.DueAt, &v.CreatedAt, &v.Status); err != nil {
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
func (a *App) cancelScheduledMessage(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("schedule-cancel:"+u.ID, 60, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	client := r.PathValue("client")
	if len(client) < 16 || len(client) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	var empty struct{}
	if !decode(w, r, &empty) {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRow(`SELECT status FROM scheduled_message_receipts WHERE conversation_id=? AND user_id=? AND client_id=?`, id, u.ID, client).Scan(&status)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if status == "sent" {
		fail(w, 409, "already_delivered")
		return
	}
	if status == "queued" || status == "blocked" {
		if _, err = tx.Exec(`UPDATE scheduled_message_receipts SET status='canceled',completed_at=? WHERE conversation_id=? AND user_id=? AND client_id=?`, time.Now().UnixMilli(), id, u.ID, client); err != nil {
			a.internal(w, err)
			return
		}
		if _, err = tx.Exec("DELETE FROM scheduled_messages WHERE conversation_id=? AND user_id=? AND client_id=?", id, u.ID, client); err != nil {
			a.internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.hub.notify(u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}

func scheduledIDReserved(tx *sql.Tx, chat, user, client string) (bool, error) {
	var reserved bool
	err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM scheduled_message_receipts WHERE conversation_id=? AND user_id=? AND client_id=?)", chat, user, client).Scan(&reserved)
	return reserved, err
}

func (a *App) scheduledLoop(ctx context.Context) {
	defer a.bg.Done()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	run := func(now time.Time) {
		if err := a.runScheduledMessages(ctx, now); err != nil && ctx.Err() == nil {
			slog.Error("scheduled messages maintenance failed", "error", err)
		}
	}
	run(time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			run(now)
		case now := <-cleanup.C:
			_, _ = a.db.ExecContext(ctx, "DELETE FROM scheduled_message_receipts WHERE completed_at IS NOT NULL AND completed_at<?", now.Add(-7*24*time.Hour).UnixMilli())
		}
	}
}

// A bounded batch of due rows is atomically dispatched, never replayed after
// a restart. Invalid users/rooms are skipped without notifying other peers.
func (a *App) runScheduledMessages(ctx context.Context, now time.Time) error {
	for i := 0; i < 25; i++ {
		chat, user, delivered, err := a.deliverScheduled(ctx, now.UnixMilli())
		if err != nil {
			return err
		}
		if chat == "" {
			return nil
		}
		if delivered {
			a.notifyMembers(ctx, chat)
		} else {
			a.hub.notify(user)
		}
	}
	return nil
}
func (a *App) deliverScheduled(ctx context.Context, now int64) (string, string, bool, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", false, err
	}
	defer tx.Rollback()
	var id, uid, client, body, status string
	var allowed, protected bool
	err = tx.QueryRow(`SELECT s.conversation_id,s.user_id,s.client_id,s.body,
 NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=s.user_id) AND NOT EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=s.conversation_id) AND EXISTS(SELECT 1 FROM members WHERE conversation_id=s.conversation_id AND user_id=s.user_id),
 COALESCE((SELECT status FROM scheduled_message_receipts r WHERE r.conversation_id=s.conversation_id AND r.user_id=s.user_id AND r.client_id=s.client_id),'blocked'),
 EXISTS(SELECT 1 FROM conversation_security c WHERE c.conversation_id=s.conversation_id)
 FROM scheduled_messages s WHERE s.due_at<=? AND COALESCE((SELECT status FROM scheduled_message_receipts r WHERE r.conversation_id=s.conversation_id AND r.user_id=s.user_id AND r.client_id=s.client_id),'blocked')='queued' ORDER BY s.due_at,s.client_id LIMIT 1`, now).Scan(&id, &uid, &client, &body, &allowed, &status, &protected)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	blocked, err := directRestricted(ctx, tx, id, uid)
	if err != nil {
		return "", "", false, err
	}
	if blocked || protected {
		// Preserve the private legacy draft (never transmit its plaintext) or blocked draft and block the receipt; even a later
		// unblock does not trigger an old scheduled message automatically.
		if _, err = tx.Exec("UPDATE scheduled_message_receipts SET status='blocked' WHERE conversation_id=? AND user_id=? AND client_id=? AND status='queued'", id, uid, client); err != nil {
			return "", "", false, err
		}
		if err = tx.Commit(); err != nil {
			return "", "", false, err
		}
		return id, uid, false, nil
	}
	var mid any
	delivered := false
	final := "blocked"
	if allowed && status == "queued" {
		res, e := tx.Exec(`INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?) ON CONFLICT(conversation_id,sender_id,client_id) DO NOTHING`, id, uid, client, body, now)
		if e != nil {
			return "", "", false, e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return "", "", false, e
		}
		if n > 0 {
			m, e := res.LastInsertId()
			if e != nil {
				return "", "", false, e
			}
			if _, e = tx.Exec("INSERT INTO message_details(message_id,original_hash) VALUES(?,?)", m, bodyHash(body)); e != nil {
				return "", "", false, e
			}
			if e = syncMentions(tx, id, m, body); e != nil {
				return "", "", false, e
			}
			mid = m
			final = "sent"
			delivered = true
		}
	}
	if _, err = tx.Exec("UPDATE scheduled_message_receipts SET status=?,completed_at=?,message_id=? WHERE conversation_id=? AND user_id=? AND client_id=? AND status='queued'", final, now, mid, id, uid, client); err != nil {
		return "", "", false, err
	}
	if _, err = tx.Exec("DELETE FROM scheduled_messages WHERE conversation_id=? AND user_id=? AND client_id=?", id, uid, client); err != nil {
		return "", "", false, err
	}
	if err = tx.Commit(); err != nil {
		return "", "", false, err
	}
	return id, uid, delivered, nil
}
