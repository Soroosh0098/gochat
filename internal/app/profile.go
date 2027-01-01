package app

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

func (a *App) updateProfile(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Name string `json:"name"`
		Bio  string `json:"bio"`
	}
	if !decode(w, r, &v) {
		return
	}
	v.Name = strings.TrimSpace(v.Name)
	v.Bio = strings.TrimSpace(v.Bio)
	if v.Name == "" || utf8.RuneCountInString(v.Name) > 80 || utf8.RuneCountInString(v.Bio) > 240 {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE users SET name=? WHERE id=?", v.Name, u.ID); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO user_profiles(user_id,bio) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET bio=excluded.bio", u.ID, v.Bio); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) SELECT conversation_id,1 FROM members WHERE user_id=? ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", u.ID); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	// Notify only users with a shared chat; no profile broadcast to unrelated accounts.
	rows, e := a.db.QueryContext(r.Context(), "SELECT DISTINCT x.user_id FROM members x JOIN members mine ON mine.conversation_id=x.conversation_id AND mine.user_id=?", u.ID)
	if e == nil {
		defer rows.Close()
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				a.hub.notify(id)
			}
		}
	}
	a.hub.notify(u.ID)
	u.Name = v.Name
	u.Bio = v.Bio
	reply(w, 200, u)
}
