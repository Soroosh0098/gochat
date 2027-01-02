package app

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (a *App) messageAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	mid, e := strconv.ParseInt(r.PathValue("message"), 10, 64)
	if e != nil || mid < 1 {
		fail(w, 400, "invalid_input")
		return
	}
	var v struct {
		Action string `json:"action"`
		Body   string `json:"body,omitempty"`
		Emoji  string `json:"emoji,omitempty"`
		Active bool   `json:"active,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var sender, body string
	var deleted int64
	var hasFile, secure, gameEvent, pollEvent bool
	err = tx.QueryRow(`SELECT m.sender_id,m.body,COALESCE(d.deleted_at,0),EXISTS(SELECT 1 FROM message_attachments f WHERE f.message_id=m.id AND f.content IS NOT NULL),EXISTS(SELECT 1 FROM message_ciphertexts e WHERE e.message_id=m.id),EXISTS(SELECT 1 FROM game_invitation_messages gi WHERE gi.message_id=m.id),EXISTS(SELECT 1 FROM message_polls p WHERE p.message_id=m.id) FROM messages m JOIN members x ON x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0) LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=?`, u.ID, mid, id).Scan(&sender, &body, &deleted, &hasFile, &secure, &gameEvent, &pollEvent)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if v.Action != "delete" && !a.allowDirectContact(w, r, tx, id, u.ID) {
		return
	}
	// Editing legacy clear text would write new plaintext into an upgraded room.
	if v.Action == "edit" {
		var roomSecure bool
		e := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=?)", id).Scan(&roomSecure)
		if e != nil {
			a.internal(w, e)
			return
		}
		if roomSecure {
			fail(w, 409, "encrypted_action_unavailable")
			return
		}
	}
	if gameEvent {
		fail(w, 409, "game_event_read_only")
		return
	}
	if pollEvent && v.Action == "edit" {
		fail(w, 409, "poll_read_only")
		return
	}
	if secure && v.Action != "delete" && v.Action != "pin" {
		fail(w, 409, "encrypted_action_unavailable")
		return
	}
	switch v.Action {
	case "edit", "delete":
		if sender != u.ID {
			fail(w, 403, "forbidden")
			return
		}
		if deleted > 0 && v.Action != "delete" {
			fail(w, 409, "message_deleted")
			return
		}
		if deleted == 0 {
			if v.Action == "edit" {
				v.Body = strings.TrimSpace(v.Body)
				if (v.Body == "" && !hasFile) || utf8.RuneCountInString(v.Body) > 8000 {
					fail(w, 400, "invalid_input")
					return
				}
			}
			if _, err = tx.Exec("INSERT INTO message_details(message_id,original_hash) VALUES(?,?) ON CONFLICT(message_id) DO NOTHING", mid, bodyHash(body)); err != nil {
				a.internal(w, err)
				return
			}
			if v.Action == "edit" {
				if _, err = tx.Exec("UPDATE messages SET body=? WHERE id=?", v.Body, mid); err == nil {
					_, err = tx.Exec("UPDATE message_details SET edited_at=? WHERE message_id=?", time.Now().UnixMilli(), mid)
				}
				if err == nil {
					err = syncMentions(tx, id, mid, v.Body)
				}
			} else {
				if _, err = tx.Exec("UPDATE messages SET body='' WHERE id=?", mid); err == nil {
					_, err = tx.Exec("UPDATE message_details SET deleted_at=? WHERE message_id=?", time.Now().UnixMilli(), mid)
				}
				if err == nil {
					_, err = tx.Exec("DELETE FROM message_reactions WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("UPDATE message_attachments SET content=NULL WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("UPDATE message_ciphertexts SET envelope=NULL WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("DELETE FROM conversation_pins WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("DELETE FROM message_mentions WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("DELETE FROM poll_votes WHERE message_id=?", mid)
				}
				if err == nil {
					_, err = tx.Exec("UPDATE message_polls SET options='[]',closed=1 WHERE message_id=?", mid)
				}

			}
		}
	case "pin":
		if deleted > 0 {
			fail(w, 409, "message_deleted")
			return
		}
		var role, kind string
		if err = tx.QueryRow("SELECT m.role,c.kind FROM members m JOIN conversations c ON c.id=m.conversation_id WHERE m.conversation_id=? AND m.user_id=?", id, u.ID).Scan(&role, &kind); err != nil {
			a.internal(w, err)
			return
		}
		if kind == "group" && role != "admin" {
			fail(w, 403, "forbidden")
			return
		}
		if v.Active {
			var count int
			if err = tx.QueryRow("SELECT count(*) FROM conversation_pins p LEFT JOIN message_details d ON d.message_id=p.message_id WHERE p.conversation_id=? AND p.message_id<>? AND COALESCE(d.deleted_at,0)=0", id, mid).Scan(&count); err != nil {
				a.internal(w, err)
				return
			}
			if count >= 20 {
				fail(w, 409, "pins_full")
				return
			}
			_, err = tx.Exec("INSERT INTO conversation_pins(conversation_id,message_id,pinned_by,pinned_at) VALUES(?,?,?,?) ON CONFLICT(message_id) DO NOTHING", id, mid, u.ID, time.Now().UnixMilli())
		} else {
			_, err = tx.Exec("DELETE FROM conversation_pins WHERE conversation_id=? AND message_id=?", id, mid)
		}
	case "react":
		if deleted > 0 {
			fail(w, 409, "message_deleted")
			return
		}
		switch v.Emoji {
		case "👍", "❤️", "😂", "😮", "😢", "🔥":
		default:
			fail(w, 400, "invalid_input")
			return
		}
		if v.Active {
			_, err = tx.Exec("INSERT INTO message_reactions(message_id,user_id,emoji) VALUES(?,?,?) ON CONFLICT DO NOTHING", mid, u.ID, v.Emoji)
		} else {
			_, err = tx.Exec("DELETE FROM message_reactions WHERE message_id=? AND user_id=? AND emoji=?", mid, u.ID, v.Emoji)
		}
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", id); err != nil {
		a.internal(w, err)
		return
	}
	msg, err := scanMessage(tx.QueryRow(messageSelect+" WHERE m.id=?", u.ID, u.ID, u.ID, u.ID, u.ID, mid))
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), id)
	reply(w, 200, msg)
}

type ChatMember struct {
	Person
	Role   string `json:"role"`
	Bio    string `json:"bio"`
	Online bool   `json:"online"`
}

func (a *App) chatMembers(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id,u.username,u.name,m.role,COALESCE(p.bio,''),NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id) FROM members m JOIN users u ON u.id=m.user_id LEFT JOIN user_profiles p ON p.user_id=u.id WHERE m.conversation_id=? AND EXISTS(SELECT 1 FROM members x WHERE x.conversation_id=m.conversation_id AND x.user_id=?) ORDER BY m.role,u.username`, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	res := []ChatMember{}
	for rows.Next() {
		var m ChatMember
		var enabled bool
		if err = rows.Scan(&m.ID, &m.Username, &m.Name, &m.Role, &m.Bio, &enabled); err != nil {
			a.internal(w, err)
			return
		}
		m.Online = enabled && a.hub.online(m.ID)
		res = append(res, m)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, res)
}

func (a *App) changeMembers(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	var v struct {
		Action   string `json:"action"`
		Username string `json:"username"`
	}
	if !decode(w, r, &v) {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var role, kind string
	err = tx.QueryRow("SELECT m.role,c.kind FROM members m JOIN conversations c ON c.id=m.conversation_id WHERE m.conversation_id=? AND m.user_id=?", id, u.ID).Scan(&role, &kind)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if role != "admin" || kind != "group" {
		fail(w, 403, "forbidden")
		return
	}
	var target string
	identifier := strings.TrimSpace(v.Username)
	// Adding new people requires the complete ID unless the caller is the
	// system owner. Removal may resolve an existing group member only.
	if v.Action == "remove" {
		err = tx.QueryRow("SELECT u.id FROM users u JOIN members m ON m.user_id=u.id WHERE m.conversation_id=? AND (u.id=? OR u.username=?)", id, identifier, strings.ToLower(identifier)).Scan(&target)
	} else if v.Action == "add" && u.Role == "owner" {
		err = tx.QueryRow("SELECT id FROM users WHERE id=? OR username=?", identifier, strings.ToLower(identifier)).Scan(&target)
	} else if v.Action == "add" {
		err = tx.QueryRow("SELECT id FROM users WHERE id=?", identifier).Scan(&target)
	} else {
		fail(w, 400, "invalid_input")
		return
	}
	if checkRow(err) || target == u.ID {
		fail(w, 400, "invalid_member")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	switch v.Action {
	case "add":
		var disabled int
		if e := tx.QueryRow("SELECT count(*) FROM account_state WHERE user_id=?", target).Scan(&disabled); e != nil {
			a.internal(w, e)
			return
		}
		if disabled > 0 {
			fail(w, 400, "invalid_member")
			return
		}
		var n int
		if err = tx.QueryRow("SELECT count(*) FROM members WHERE conversation_id=?", id).Scan(&n); err != nil {
			a.internal(w, err)
			return
		}
		if n >= 50 {
			fail(w, 409, "group_full")
			return
		}
		// New members may access group history, but must actually read it before a receipt is recorded.
		_, err = tx.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES(?,?,'member') ON CONFLICT DO NOTHING", id, target)
	case "remove":
		var changed sql.Result
		changed, err = tx.Exec("DELETE FROM members WHERE conversation_id=? AND user_id=? AND role='member'", id, target)
		if err == nil {
			var n int64
			n, err = changed.RowsAffected()
			if err == nil && n > 0 {
				_, err = invalidateOpenPollVotes(tx, target, id)
			}
		}
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.hub.notify(target)
	a.notifyMembers(r.Context(), id)
	reply(w, 200, map[string]bool{"ok": true})
}
