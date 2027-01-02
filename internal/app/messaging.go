package app

import (
	"net/http"
	"time"
)

func (a *App) listPins(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), messageSelect+` JOIN conversation_pins p ON p.message_id=m.id AND p.conversation_id=m.conversation_id WHERE m.conversation_id=? AND COALESCE(d.deleted_at,0)=0 AND EXISTS(SELECT 1 FROM members x WHERE x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0)) ORDER BY p.pinned_at DESC,m.id DESC LIMIT 20`, u.ID, u.ID, u.ID, u.ID, u.ID, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, e := scanMessage(rows)
		if e != nil {
			a.internal(w, e)
			return
		}
		out = append(out, m)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}

const typingTTL = 7 * time.Second

// Ephemeral typing state contains no draft content and never persists to disk.
func (a *App) setTyping(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v struct {
		Active bool `json:"active"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.Active && !a.allowDirectContact(w, r, a.db, id, u.ID) {
		return
	}
	now := time.Now()
	a.typingMu.Lock()
	if a.typing == nil {
		a.typing = make(map[string]map[string]time.Time)
	}
	total := 0
	for chat, users := range a.typing {
		for user, until := range users {
			if !until.After(now) {
				delete(users, user)
			} else {
				total++
			}
		}
		if len(users) == 0 {
			delete(a.typing, chat)
		}
	}
	if a.typing[id] == nil {
		a.typing[id] = make(map[string]time.Time)
	}
	previous := a.typing[id][u.ID]
	changed := false
	if v.Active {
		if previous.IsZero() && total >= 4096 {
			a.typingMu.Unlock()
			fail(w, 429, "try_again")
			return
		}
		if previous.IsZero() || previous.Sub(now) <= typingTTL-2*time.Second {
			a.typing[id][u.ID] = now.Add(typingTTL)
			changed = true
		}
	} else if !previous.IsZero() {
		delete(a.typing[id], u.ID)
		changed = true
	}
	if len(a.typing[id]) == 0 {
		delete(a.typing, id)
	}
	a.typingMu.Unlock()
	if changed {
		rows, e := a.db.QueryContext(r.Context(), "SELECT user_id FROM members WHERE conversation_id=? AND user_id<>?", id, u.ID)
		if e == nil {
			defer rows.Close()
			for rows.Next() {
				var peer string
				if rows.Scan(&peer) == nil {
					a.hub.notifyTyping(peer)
				}
			}
		}
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (h *hub) notifyTyping(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, active := range h.subs[user] {
		if active {
			select {
			case ch.typing <- struct{}{}:
			default:
			}
		}
	}
}
func (a *App) listTyping(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	blocked, err := directRestricted(r.Context(), a.db, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if blocked {
		reply(w, 200, []Person{})
		return
	}
	now := time.Now()
	a.typingMu.Lock()
	active := map[string]time.Time{}
	for uid, expires := range a.typing[id] {
		if uid != u.ID && expires.After(now) {
			active[uid] = expires
		}
	}
	a.typingMu.Unlock()
	type TypingPerson struct {
		Name      string `json:"name"`
		ExpiresAt int64  `json:"expiresAt"`
	}
	out := []TypingPerson{}
	if len(active) == 0 {
		reply(w, 200, out)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT u.id,u.name FROM members m JOIN users u ON u.id=m.user_id WHERE m.conversation_id=? AND m.user_id<>? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id) AND EXISTS(SELECT 1 FROM members viewer WHERE viewer.conversation_id=m.conversation_id AND viewer.user_id=?)", id, u.ID, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var uid, name string
		if err = rows.Scan(&uid, &name); err != nil {
			a.internal(w, err)
			return
		}
		if expiry, ok := active[uid]; ok {
			out = append(out, TypingPerson{Name: name, ExpiresAt: expiry.Sub(now).Milliseconds()})
		}
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
