package app

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ChatPreferences belongs to one member, never to the other participants.
type ChatPreferences struct {
	Folder        string `json:"folder"`
	Archived      bool   `json:"archived"`
	Notifications string `json:"notifications"`
}

func (a *App) setChatPreferences(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("chat-preferences:"+u.ID, 60, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v ChatPreferences
	if !decode(w, r, &v) {
		return
	}
	v.Folder = strings.TrimSpace(v.Folder)
	if utf8.RuneCountInString(v.Folder) > 48 || strings.IndexFunc(v.Folder, func(r rune) bool { return unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != '\u200c') }) >= 0 || (v.Notifications != "all" && v.Notifications != "mentions" && v.Notifications != "none") {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	var allowed int
	if err = tx.QueryRow(`SELECT 1 FROM members WHERE conversation_id=? AND user_id=? AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=members.user_id)`, id, u.ID).Scan(&allowed); checkRow(err) {
		fail(w, 404, "not_found")
		return
	} else if err != nil {
		a.internal(w, err)
		return
	}
	if v.Folder != "" {
		var n int
		if err = tx.QueryRow(`SELECT count(DISTINCT folder) FROM member_chat_preferences WHERE user_id=? AND folder<>'' AND folder<>? AND conversation_id<>?`, u.ID, v.Folder, id).Scan(&n); err != nil {
			a.internal(w, err)
			return
		}
		if n >= 20 {
			fail(w, 409, "folder_limit")
			return
		}
	}
	if _, err = tx.Exec(`INSERT INTO member_chat_preferences(conversation_id,user_id,folder,archived,notifications) VALUES(?,?,?,?,?) ON CONFLICT(conversation_id,user_id) DO UPDATE SET folder=excluded.folder,archived=excluded.archived,notifications=excluded.notifications`, id, u.ID, v.Folder, v.Archived, v.Notifications); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.hub.notify(u.ID)
	reply(w, 200, v)
}

func (a *App) listChatFolders(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT DISTINCT folder FROM member_chat_preferences WHERE user_id=? AND folder<>'' ORDER BY folder LIMIT 20`, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, name)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
