package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Poll never includes voter identities; votes are scoped to active members.
type Poll struct {
	MessageID int64    `json:"messageId"`
	Question  string   `json:"question"`
	Options   []string `json:"options"`
	Counts    []int    `json:"counts"`
	MyChoice  int      `json:"myChoice"`
	Closed    bool     `json:"closed"`
	CanClose  bool     `json:"canClose"`
}

func (a *App) createPoll(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("poll-create:"+u.ID, 30, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v struct {
		Question string   `json:"question"`
		Options  []string `json:"options"`
		ClientID string   `json:"clientId"`
	}
	if !decode(w, r, &v) {
		return
	}
	v.Question = strings.TrimSpace(v.Question)
	if v.Question == "" || utf8.RuneCountInString(v.Question) > 250 || len(v.Options) < 2 || len(v.Options) > 8 || len(v.ClientID) < 16 || len(v.ClientID) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	seen := map[string]bool{}
	for i, opt := range v.Options {
		opt = strings.TrimSpace(opt)
		key := strings.ToLower(opt)
		if opt == "" || utf8.RuneCountInString(opt) > 120 || seen[key] {
			fail(w, 400, "invalid_input")
			return
		}
		seen[key] = true
		v.Options[i] = opt
	}
	raw, err := json.Marshal(v.Options)
	if err != nil {
		a.internal(w, err)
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
	if reserved, e := scheduledIDReserved(tx, id, u.ID, v.ClientID); e != nil {
		a.internal(w, e)
		return
	} else if reserved {
		fail(w, 409, "client_id_conflict")
		return
	}
	var mid int64
	var body, opts string
	var deleted, through int64
	err = tx.QueryRow(`SELECT m.id,m.body,COALESCE(p.options,''),COALESCE(d.deleted_at,0),COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=m.sender_id),0) FROM messages m LEFT JOIN message_polls p ON p.message_id=m.id LEFT JOIN message_details d ON d.message_id=m.id WHERE m.conversation_id=? AND m.sender_id=? AND m.client_id=?`, id, u.ID, v.ClientID).Scan(&mid, &body, &opts, &deleted, &through)
	if err == nil {
		if mid <= through {
			fail(w, 409, "chat_cleared")
			return
		}
		if deleted > 0 || body != v.Question || opts != string(raw) {
			fail(w, 409, "client_id_conflict")
			return
		}
		reply(w, 200, map[string]int64{"messageId": mid})
		return
	} else if checkRow(err) {
		if !a.allowDirectContact(w, r, tx, id, u.ID) {
			return
		}
		res, e := tx.Exec(`INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?)`, id, u.ID, v.ClientID, v.Question, time.Now().UnixMilli())
		if e != nil {
			a.internal(w, e)
			return
		}
		mid, e = res.LastInsertId()
		if e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.Exec(`INSERT INTO message_details(message_id,original_hash) VALUES(?,?)`, mid, bodyHash(v.Question)); e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.Exec(`INSERT INTO message_polls(message_id,options) VALUES(?,?)`, mid, string(raw)); e != nil {
			a.internal(w, e)
			return
		}
		if e = syncMentions(tx, id, mid, v.Question); e != nil {
			a.internal(w, e)
			return
		}
	} else {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), id)
	reply(w, 201, map[string]int64{"messageId": mid})
}

func (a *App) listPolls(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	before := int64(9223372036854775807)
	if s := r.URL.Query().Get("before"); s != "" {
		n, e := strconv.ParseInt(s, 10, 64)
		if e != nil || n < 1 {
			fail(w, 400, "invalid_input")
			return
		}
		before = n
	}
	rows, err := a.db.QueryContext(r.Context(), messageSelect+` WHERE m.conversation_id=? AND m.id<? AND mp.message_id IS NOT NULL AND COALESCE(d.deleted_at,0)=0 AND EXISTS(SELECT 1 FROM members x WHERE x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0)) ORDER BY m.id DESC LIMIT 100`, u.ID, u.ID, u.ID, u.ID, u.ID, id, before, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Poll{}
	for rows.Next() {
		m, e := scanMessage(rows)
		if e != nil {
			a.internal(w, e)
			return
		}
		if m.Poll != nil {
			out = append(out, *m.Poll)
		}
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) pollAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limitKey("poll-vote:"+u.ID, 120, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("id")
	mid, e := strconv.ParseInt(r.PathValue("message"), 10, 64)
	if e != nil || mid < 1 {
		fail(w, 400, "invalid_input")
		return
	}
	var v struct {
		Action string `json:"action"`
		Choice *int   `json:"choice,omitempty"`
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
	var sender, options string
	var closed bool
	err = tx.QueryRow(`SELECT m.sender_id,p.options,p.closed FROM message_polls p JOIN messages m ON m.id=p.message_id JOIN members x ON x.conversation_id=m.conversation_id AND x.user_id=? LEFT JOIN message_details d ON d.message_id=m.id WHERE m.conversation_id=? AND m.id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0) AND COALESCE(d.deleted_at,0)=0 AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=x.user_id)`, u.ID, id, mid).Scan(&sender, &options, &closed)
	if checkRow(err) {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if !a.allowDirectContact(w, r, tx, id, u.ID) {
		return
	}
	var changed sql.Result
	switch v.Action {
	case "vote":
		if closed {
			fail(w, 409, "poll_closed")
			return
		}
		var opts []string
		if err = json.Unmarshal([]byte(options), &opts); err != nil {
			a.internal(w, err)
			return
		}
		if v.Choice == nil || *v.Choice < -1 || *v.Choice >= len(opts) {
			fail(w, 400, "invalid_input")
			return
		}
		if *v.Choice == -1 {
			changed, err = tx.Exec(`DELETE FROM poll_votes WHERE message_id=? AND voter_id=?`, mid, u.ID)
		} else {
			changed, err = tx.Exec(`INSERT INTO poll_votes(message_id,voter_id,choice) VALUES(?,?,?) ON CONFLICT(message_id,voter_id) DO UPDATE SET choice=excluded.choice WHERE choice<>excluded.choice`, mid, u.ID, *v.Choice)
		}
	case "close":
		if sender != u.ID {
			fail(w, 403, "forbidden")
			return
		}
		if closed {
			reply(w, 200, map[string]bool{"ok": true})
			return
		}
		if _, err = tx.Exec(`DELETE FROM poll_votes WHERE message_id=? AND (NOT EXISTS(SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=poll_votes.voter_id) OR EXISTS(SELECT 1 FROM account_state WHERE user_id=poll_votes.voter_id))`, mid, id); err == nil {
			changed, err = tx.Exec(`UPDATE message_polls SET closed=1 WHERE message_id=?`, mid)
		}
	default:
		fail(w, 400, "invalid_input")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, e := changed.RowsAffected(); e != nil {
		a.internal(w, e)
		return
	} else if n == 0 {
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if _, err = tx.Exec(`INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1`, id); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), id)
	reply(w, 200, map[string]bool{"ok": true})
}

// A removed or disabled member cannot retain a vote in an open poll.
// Closed polls preserve their final tally. The same transaction invalidates
// the relevant message-page revisions, so current viewers refresh old cards.
func invalidateOpenPollVotes(tx *sql.Tx, user, chat string) ([]string, error) {
	rows, err := tx.Query(`SELECT DISTINCT m.conversation_id FROM poll_votes v JOIN message_polls p ON p.message_id=v.message_id JOIN messages m ON m.id=v.message_id WHERE v.voter_id=? AND p.closed=0 AND (?='' OR m.conversation_id=?)`, user, chat, chat)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`DELETE FROM poll_votes WHERE voter_id=? AND message_id IN (SELECT p.message_id FROM message_polls p JOIN messages m ON m.id=p.message_id WHERE p.closed=0 AND (?='' OR m.conversation_id=?))`, user, chat, chat); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", id); err != nil {
			return nil, err
		}
	}
	return ids, nil
}
