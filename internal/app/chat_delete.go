package app

import (
	"net/http"
	"time"
)

// Clearing only for oneself records a durable per-member high-water mark,
// without altering what other members can read. A direct chat deleted for
// both participants is removed atomically (including server-held messages,
// attachments, ciphertext and games). Reopening it creates a fresh chat ID.
func (a *App) deleteChat(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	var v struct {
		Scope string `json:"scope"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.Scope != "self" && v.Scope != "both" {
		fail(w, 400, "invalid_input")
		return
	}
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var kind string
	err = tx.QueryRow("SELECT c.kind FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? WHERE c.id=?", u.ID, id).Scan(&kind)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	affected := []string{u.ID}
	if v.Scope == "both" {
		if kind != "direct" {
			fail(w, 403, "delete_both_direct_only")
			return
		}
		rows, e := tx.Query("SELECT user_id FROM members WHERE conversation_id=? AND user_id<>?", id, u.ID)
		if e != nil {
			a.internal(w, e)
			return
		}
		for rows.Next() {
			var peer string
			if e = rows.Scan(&peer); e != nil {
				rows.Close()
				a.internal(w, e)
				return
			}
			affected = append(affected, peer)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			a.internal(w, e)
			return
		}
		// Explicitly remove reply edges first; older schemas use a non-cascading FK.
		if _, err = tx.Exec("UPDATE message_details SET reply_to=NULL WHERE reply_to IN (SELECT id FROM messages WHERE conversation_id=?)", id); err == nil {
			_, err = tx.Exec("DELETE FROM conversations WHERE id=?", id)
		}
	} else {
		_, err = tx.Exec(`INSERT INTO conversation_clears(conversation_id,user_id,through,hidden)
    SELECT ?,?,COALESCE(max(id),0),1 FROM messages WHERE conversation_id=?
    ON CONFLICT(conversation_id,user_id) DO UPDATE SET through=max(through,excluded.through),hidden=1`, id, u.ID, id)
		if err == nil {
			_, err = tx.Exec("DELETE FROM resumable_uploads WHERE conversation_id=? AND user_id=?", id, u.ID)
		}
		if err == nil {
			_, err = tx.Exec("UPDATE scheduled_message_receipts SET status='canceled',completed_at=? WHERE conversation_id=? AND user_id=? AND status='queued'", time.Now().UnixMilli(), id, u.ID)
		}
		if err == nil {
			_, err = tx.Exec("DELETE FROM scheduled_messages WHERE conversation_id=? AND user_id=?", id, u.ID)
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", id)
		}
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	for _, userID := range affected {
		a.hub.notify(userID)
	}
	reply(w, 200, map[string]bool{"ok": true})
}
