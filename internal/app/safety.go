package app

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type contextQueryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func directRestricted(ctx context.Context, q contextQueryRower, chat, user string) (bool, error) {
	var blocked bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? JOIN members peer ON peer.conversation_id=c.id AND peer.user_id<>m.user_id JOIN user_blocks b ON ((b.blocker_id=m.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=m.user_id)) WHERE c.id=? AND c.kind='direct')`, user, chat).Scan(&blocked)
	return blocked, err
}
func blockedPair(ctx context.Context, q contextQueryRower, a, b string) (bool, error) {
	var blocked bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_blocks WHERE (blocker_id=? AND target_id=?) OR (blocker_id=? AND target_id=?))`, a, b, b, a).Scan(&blocked)
	return blocked, err
}
func (a *App) allowDirectContact(w http.ResponseWriter, r *http.Request, q contextQueryRower, chat, user string) bool {
	blocked, err := directRestricted(r.Context(), q, chat, user)
	if err != nil {
		a.internal(w, err)
		return false
	}
	if blocked {
		fail(w, 403, "chat_unavailable")
		return false
	}
	return true
}

type ChatSafety struct {
	Notifications    string `json:"notifications"`
	Muted            bool   `json:"muted"`
	BlockedByMe      bool   `json:"blockedByMe"`
	DirectRestricted bool   `json:"directRestricted"`
	PeerID           string `json:"peerId,omitempty"`
	Kind             string `json:"kind"`
}

func readChatSafety(ctx context.Context, q contextQueryRower, chat, user string) (ChatSafety, error) {
	var s ChatSafety
	err := q.QueryRowContext(ctx, `SELECT c.kind,COALESCE((SELECT notifications FROM member_chat_preferences x WHERE x.conversation_id=c.id AND x.user_id=m.user_id),'all'),CASE WHEN c.kind='direct' THEN COALESCE((SELECT peer.user_id FROM members peer WHERE peer.conversation_id=c.id AND peer.user_id<>m.user_id LIMIT 1),'') ELSE '' END FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? WHERE c.id=?`, user, chat).Scan(&s.Kind, &s.Notifications, &s.PeerID)
	if err != nil {
		return s, err
	}
	s.Muted = s.Notifications == "none"
	if s.PeerID != "" {
		err = q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_blocks WHERE blocker_id=? AND target_id=?)`, user, s.PeerID).Scan(&s.BlockedByMe)
		if err == nil {
			s.DirectRestricted, err = blockedPair(ctx, q, user, s.PeerID)
		}
	}
	return s, err
}
func (a *App) getChatSafety(w http.ResponseWriter, r *http.Request, u User, _ string) {
	s, e := readChatSafety(r.Context(), a.db, r.PathValue("id"), u.ID)
	if checkRow(e) {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, s)
}
func (a *App) changeChatSafety(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Action  string `json:"action"`
		Confirm bool   `json:"confirm,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	chat := r.PathValue("id")
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	s, e := readChatSafety(r.Context(), tx, chat, u.ID)
	if checkRow(e) {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	switch v.Action {
	case "notifications-all", "notifications-mentions", "notifications-none":
		mode := strings.TrimPrefix(v.Action, "notifications-")
		_, e = tx.Exec("INSERT INTO member_chat_preferences(conversation_id,user_id,notifications) VALUES(?,?,?) ON CONFLICT(conversation_id,user_id) DO UPDATE SET notifications=excluded.notifications", chat, u.ID, mode)
	case "block", "unblock":
		if s.Kind != "direct" || s.PeerID == "" || !v.Confirm {
			fail(w, 400, "invalid_input")
			return
		}
		if v.Action == "block" {
			_, e = tx.Exec("INSERT INTO user_blocks(blocker_id,target_id,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", u.ID, s.PeerID, time.Now().UnixMilli())
			if e == nil {
				_, e = tx.Exec(`UPDATE scheduled_message_receipts SET status='blocked' WHERE status='queued' AND conversation_id IN (SELECT c.id FROM conversations c JOIN members a ON a.conversation_id=c.id AND a.user_id=? JOIN members b ON b.conversation_id=c.id AND b.user_id=? WHERE c.kind='direct') AND EXISTS(SELECT 1 FROM scheduled_messages s WHERE s.conversation_id=scheduled_message_receipts.conversation_id AND s.user_id=scheduled_message_receipts.user_id AND s.client_id=scheduled_message_receipts.client_id)`, u.ID, s.PeerID)
			}
		} else {
			_, e = tx.Exec("DELETE FROM user_blocks WHERE blocker_id=? AND target_id=?", u.ID, s.PeerID)
		}
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	s, e = readChatSafety(r.Context(), tx, chat, u.ID)
	if e != nil {
		a.internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	a.hub.notify(u.ID)
	if v.Action == "block" || v.Action == "unblock" {
		// Block applies to all ordinary/encrypted direct contacts, not shared groups.
		if v.Action == "block" {
			a.endBlockedDirectCalls(u.ID, s.PeerID)
		}
		a.hub.notify(s.PeerID)
	}
	reply(w, 200, s)
}

type BlockedUser struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Username  string `json:"username"`
	CreatedAt int64  `json:"createdAt"`
}

func (a *App) listBlocked(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, e := a.db.QueryContext(r.Context(), `SELECT x.id,x.name,x.username,b.created_at FROM user_blocks b JOIN users x ON x.id=b.target_id WHERE b.blocker_id=? ORDER BY b.created_at DESC LIMIT 100`, u.ID)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer rows.Close()
	out := []BlockedUser{}
	for rows.Next() {
		var v BlockedUser
		if e = rows.Scan(&v.ID, &v.Name, &v.Username, &v.CreatedAt); e != nil {
			a.internal(w, e)
			return
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, out)
}
func (a *App) unblockUser(w http.ResponseWriter, r *http.Request, u User, _ string) {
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
	target := r.PathValue("user")
	res, e := a.db.ExecContext(r.Context(), "DELETE FROM user_blocks WHERE blocker_id=? AND target_id=?", u.ID, target)
	if e != nil {
		a.internal(w, e)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 404, "not_found")
		return
	}
	a.hub.notify(u.ID)
	a.hub.notify(target)
	reply(w, 200, map[string]bool{"ok": true})
}

// Reports contain only the selected account/message ID and a fixed category.
// In particular, no report endpoint accepts message text, file names, content,
// ciphertext, keys, or a note that could unintentionally copy private plaintext.
func (a *App) createReport(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("report:"+u.ID, 12, time.Hour) {
		fail(w, 429, "try_again")
		return
	}
	var v struct {
		TargetID  string `json:"targetId,omitempty"`
		MessageID int64  `json:"messageId,omitempty"`
		Category  string `json:"category"`
		Confirm   bool   `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm || v.MessageID < 0 {
		fail(w, 400, "invalid_input")
		return
	}
	switch v.Category {
	case "spam", "harassment", "threats", "impersonation", "other":
	default:
		fail(w, 400, "invalid_input")
		return
	}
	chat := r.PathValue("id")
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	var encrypted bool
	e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=c.id) FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? WHERE c.id=?", u.ID, chat).Scan(&encrypted)
	if checkRow(e) {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	target := v.TargetID
	if v.MessageID > 0 {
		e = tx.QueryRow(`SELECT sender_id FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=? AND COALESCE(d.deleted_at,0)=0 AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=? AND user_id=?),0)`, v.MessageID, chat, chat, u.ID).Scan(&target)
		if checkRow(e) || e == nil && v.TargetID != "" && v.TargetID != target {
			fail(w, 404, "not_found")
			return
		}
	} else {
		var ok bool
		e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM members WHERE conversation_id=? AND user_id=?)", chat, target).Scan(&ok)
		if e == nil && !ok {
			fail(w, 404, "not_found")
			return
		}
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	if target == "" || target == u.ID {
		fail(w, 400, "invalid_input")
		return
	}
	var existing int64
	e = tx.QueryRow("SELECT id FROM moderation_reports WHERE reporter_id=? AND target_id=? AND conversation_id=? AND message_id=? AND status IN ('open','reviewed')", u.ID, target, chat, v.MessageID).Scan(&existing)
	if e == nil {
		fail(w, 409, "report_already_open")
		return
	}
	if !checkRow(e) {
		a.internal(w, e)
		return
	}
	res, e := tx.Exec("INSERT INTO moderation_reports(reporter_id,target_id,conversation_id,message_id,category,encrypted,created_at) VALUES(?,?,?,?,?,?,?)", u.ID, target, chat, v.MessageID, v.Category, encrypted, time.Now().UnixMilli())
	if e != nil {
		a.internal(w, e)
		return
	}
	id, e := res.LastInsertId()
	if e != nil {
		a.internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 201, map[string]int64{"id": id})
}

type ModerationReport struct {
	ID             int64  `json:"id"`
	Reporter       string `json:"reporter"`
	Target         string `json:"target"`
	TargetID       string `json:"targetId"`
	TargetRole     string `json:"targetRole"`
	TargetDisabled bool   `json:"targetDisabled"`
	ConversationID string `json:"conversationId"`
	MessageID      int64  `json:"messageId"`
	Category       string `json:"category"`
	Encrypted      bool   `json:"encrypted"`
	Status         string `json:"status"`
	CreatedAt      int64  `json:"createdAt"`
	ReviewedAt     int64  `json:"reviewedAt"`
	Reviewer       string `json:"reviewer,omitempty"`
}

func (a *App) adminReports(w http.ResponseWriter, r *http.Request, u User, _ string) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", "open", "reviewed", "resolved", "dismissed":
	default:
		fail(w, 400, "invalid_input")
		return
	}
	offset := 0
	if s := r.URL.Query().Get("offset"); s != "" {
		n, e := strconv.Atoi(s)
		if e != nil || n < 0 || n > 100000 {
			fail(w, 400, "invalid_input")
			return
		}
		offset = n
	}
	rows, e := a.db.QueryContext(r.Context(), `SELECT x.id,reporter.username,target.username,target.id,target.role,EXISTS(SELECT 1 FROM account_state WHERE user_id=target.id),x.conversation_id,x.message_id,x.category,x.encrypted,x.status,x.created_at,x.reviewed_at,COALESCE(reviewer.username,'') FROM moderation_reports x JOIN users reporter ON reporter.id=x.reporter_id JOIN users target ON target.id=x.target_id LEFT JOIN users reviewer ON reviewer.id=x.reviewer_id WHERE (?='' OR x.status=?) ORDER BY CASE x.status WHEN 'open' THEN 0 WHEN 'reviewed' THEN 1 ELSE 2 END,x.id DESC LIMIT 100 OFFSET ?`, status, status, offset)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer rows.Close()
	out := []ModerationReport{}
	for rows.Next() {
		var v ModerationReport
		if e = rows.Scan(&v.ID, &v.Reporter, &v.Target, &v.TargetID, &v.TargetRole, &v.TargetDisabled, &v.ConversationID, &v.MessageID, &v.Category, &v.Encrypted, &v.Status, &v.CreatedAt, &v.ReviewedAt, &v.Reviewer); e != nil {
			a.internal(w, e)
			return
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, out)
}
func (a *App) adminReportAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	id, e := strconv.ParseInt(r.PathValue("report"), 10, 64)
	if e != nil || id < 1 || !v.Confirm {
		fail(w, 400, "invalid_input")
		return
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	var status, reporter, target, chat string
	var message int64
	e = tx.QueryRow("SELECT status,reporter_id,target_id,conversation_id,message_id FROM moderation_reports WHERE id=?", id).Scan(&status, &reporter, &target, &chat, &message)
	if checkRow(e) {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	next := ""
	switch v.Action {
	case "review":
		if status == "open" {
			next = "reviewed"
		}
	case "resolve":
		if status == "open" || status == "reviewed" {
			next = "resolved"
		}
	case "dismiss":
		if status == "open" || status == "reviewed" {
			next = "dismissed"
		}
	case "reopen":
		if status == "resolved" || status == "dismissed" {
			next = "open"
		}
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if next == "" {
		fail(w, 409, "report_state_changed")
		return
	}
	if next == "open" {
		var n int
		e = tx.QueryRow("SELECT count(*) FROM moderation_reports WHERE reporter_id=? AND target_id=? AND conversation_id=? AND message_id=? AND status IN ('open','reviewed')", reporter, target, chat, message).Scan(&n)
		if e != nil {
			a.internal(w, e)
			return
		}
		if n != 0 {
			fail(w, 409, "report_already_open")
			return
		}
	}
	_, e = tx.Exec("UPDATE moderation_reports SET status=?,reviewed_at=?,reviewer_id=? WHERE id=?", next, time.Now().UnixMilli(), u.ID, id)
	if e == nil {
		e = logAdmin(tx, u.ID, "report_"+v.Action, strconv.FormatInt(id, 10))
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	// Deliberately never disable users, delete messages, or create blocks from a report action.
	reply(w, 200, map[string]string{"status": next})
}
func (a *App) adminUserQuota(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		QuotaMiB int64 `json:"quotaMiB"`
		Confirm  bool  `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !v.Confirm || v.QuotaMiB != 0 && (v.QuotaMiB < 12 || v.QuotaMiB > 1048576) {
		fail(w, 400, "invalid_input")
		return
	}
	id := r.PathValue("user")
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	var role string
	e = tx.QueryRow("SELECT role FROM users WHERE id=?", id).Scan(&role)
	if checkRow(e) {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	if v.QuotaMiB == 0 {
		_, e = tx.Exec("DELETE FROM user_quota_overrides WHERE user_id=?", id)
	} else {
		_, e = tx.Exec("INSERT INTO user_quota_overrides(user_id,quota_mib) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET quota_mib=excluded.quota_mib", id, v.QuotaMiB)
	}
	if e == nil {
		e = logAdmin(tx, u.ID, "user_quota_updated", id)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
