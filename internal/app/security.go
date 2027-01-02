package app

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

func sessionID(hash string) string { return digest("gochat-session-id:" + hash) }
func sessionLabel(agent string) string {
	ua := strings.ToLower(agent)
	platform := "Browser"
	switch {
	case strings.Contains(ua, "android"):
		platform = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		platform = "iOS / iPadOS"
	case strings.Contains(ua, "windows"):
		platform = "Windows"
	case strings.Contains(ua, "macintosh"):
		platform = "macOS"
	case strings.Contains(ua, "linux"):
		platform = "Linux"
	}
	browser := ""
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		browser = "Chrome"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	}
	if browser != "" {
		return platform + " · " + browser
	}
	return platform
}
func (a *App) revokeSession(w http.ResponseWriter, r *http.Request, u User, current string) {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	id := r.PathValue("session")
	if !v.Confirm || !uploadDigest.MatchString(id) {
		fail(w, 400, "invalid_input")
		return
	}
	if subtle.ConstantTimeCompare([]byte(id), []byte(sessionID(current))) == 1 {
		fail(w, 400, "invalid_input")
		return
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT token_hash FROM sessions WHERE user_id=? AND expires_at>?", u.ID, time.Now().Unix())
	if err != nil {
		a.internal(w, err)
		return
	}
	target := ""
	for rows.Next() {
		var hash string
		if err = rows.Scan(&hash); err != nil {
			rows.Close()
			a.internal(w, err)
			return
		}
		if subtle.ConstantTimeCompare([]byte(id), []byte(sessionID(hash))) == 1 {
			target = hash
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		a.internal(w, err)
		return
	}
	if target == "" {
		fail(w, 404, "not_found")
		return
	}
	result, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=? AND token_hash=? AND token_hash<>?", u.ID, target, current)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := result.RowsAffected(); n != 1 {
		fail(w, 404, "not_found")
		return
	}
	a.hub.notify(u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) limitAuthenticated(w http.ResponseWriter, r *http.Request, user string) bool {
	class, max := "read", 1200
	if r.Method != "GET" && r.Method != "HEAD" {
		class, max = "write", 600
	}
	switch {
	case strings.HasSuffix(r.Pattern, "/typing") && r.Method == "POST":
		class, max = "typing", 60
	case strings.HasSuffix(r.Pattern, "/uploads/{client}/part"):
		class, max = "upload", 300
	case r.Pattern == "GET /api/v1/users":
		class, max = "lookup", 120
	case r.Pattern == "POST /api/v1/chats":
		class, max = "chat-create", 300
	}
	if !a.limitKey("user:"+class+":"+user, max, time.Minute) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "try_again")
		return false
	}
	return true
}
func (a *App) confirmPassword(w http.ResponseWriter, r *http.Request, u User, password string) bool {
	if len(password) == 0 || len(password) > 256 {
		fail(w, 400, "password_required")
		return false
	}
	if !a.limitKey("reauth:"+u.ID, 8, time.Minute) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "try_again")
		return false
	}
	if !readyPassword(w) {
		return false
	}
	defer func() { <-hashSlots }()
	var encoded string
	if err := a.db.QueryRowContext(r.Context(), "SELECT password FROM users WHERE id=? AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=?)", u.ID, u.ID).Scan(&encoded); err != nil {
		if checkRow(err) {
			fail(w, 401, "unauthorized")
		} else {
			a.internal(w, err)
		}
		return false
	}
	if !verifyPassword(password, encoded) {
		fail(w, 403, "invalid_credentials")
		return false
	}
	return true
}
func (a *App) renameCryptoDevice(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Label string `json:"label"`
	}
	if !decode(w, r, &v) {
		return
	}
	v.Label = strings.TrimSpace(v.Label)
	if v.Label == "" || len([]rune(v.Label)) > 60 {
		fail(w, 400, "invalid_input")
		return
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE crypto_devices SET label=? WHERE id=? AND user_id=? AND revoked_at=0", v.Label, r.PathValue("device"), u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := result.RowsAffected(); n != 1 {
		fail(w, 404, "not_found")
		return
	}
	a.notifyCryptoPeers(r, u.ID)
	reply(w, 200, map[string]bool{"ok": true})
}
