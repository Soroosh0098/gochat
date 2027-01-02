package app

import (
	"database/sql"
	"net/http"
	"strings"
)

func usernameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-'
}

// Only real, exact current chat usernames are resolved. No directory search or
// scanning of ciphertext, and email/embedded tokens are ignored.
func syncMentions(tx *sql.Tx, chat string, message int64, body string) error {
	if _, err := tx.Exec("DELETE FROM message_mentions WHERE message_id=?", message); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := 0; i < len(body) && len(seen) < 32; i++ {
		if body[i] != '@' || i > 0 && (usernameChar(body[i-1]) || body[i-1] == '@') {
			continue
		}
		end := i + 1
		for end < len(body) && usernameChar(body[end]) {
			end++
		}
		name := strings.ToLower(body[i+1 : end])
		i = end - 1
		if !usernameRE.MatchString(name) || seen[name] || end < len(body) && body[end] == '@' {
			continue
		}
		seen[name] = true
		if _, err := tx.Exec(`INSERT OR IGNORE INTO message_mentions(message_id,user_id) SELECT ?,u.id FROM users u JOIN members m ON m.user_id=u.id AND m.conversation_id=? WHERE u.username=? AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=u.id)`, message, chat, name); err != nil {
			return err
		}
	}
	return nil
}

// One generic notification watermark independent of paging, filters and
// archived chats. A muted chat never advances this cursor, mentions-only
// chats advance it solely for exact ordinary message mentions of the viewer.
func (a *App) notificationCursor(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var latest int64
	err := a.db.QueryRowContext(r.Context(), `SELECT COALESCE(max(m.id),0) FROM members v JOIN messages m ON m.conversation_id=v.conversation_id
 LEFT JOIN message_details d ON d.message_id=m.id
 LEFT JOIN conversation_clears cc ON cc.conversation_id=v.conversation_id AND cc.user_id=v.user_id
 LEFT JOIN member_chat_preferences p ON p.conversation_id=v.conversation_id AND p.user_id=v.user_id
 WHERE v.user_id=? AND m.sender_id<>v.user_id AND m.id>max(v.last_read,COALESCE(cc.through,0)) AND COALESCE(d.deleted_at,0)=0
 AND NOT EXISTS(SELECT 1 FROM conversations c JOIN members peer ON peer.conversation_id=c.id AND peer.user_id<>v.user_id JOIN user_blocks b ON ((b.blocker_id=v.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=v.user_id)) WHERE c.id=v.conversation_id AND c.kind='direct')
 AND (COALESCE(p.notifications,'all')='all' OR (p.notifications='mentions' AND EXISTS(SELECT 1 FROM message_mentions mm WHERE mm.message_id=m.id AND mm.user_id=v.user_id)))`, u.ID).Scan(&latest)
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]int64{"latest": latest})
}
