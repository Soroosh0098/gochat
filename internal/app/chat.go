package app

import (
	"context"
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type Person struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}
type Chat struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Preview   string `json:"preview"`
	UpdatedAt int64  `json:"updatedAt"`
	Unread    int    `json:"unread"`
}
type Message struct {
	ID         int64  `json:"id"`
	SenderID   string `json:"senderId"`
	SenderName string `json:"senderName"`
	Body       string `json:"body"`
	CreatedAt  int64  `json:"createdAt"`
	ClientID   string `json:"clientId"`
}

func (a *App) users(w http.ResponseWriter, r *http.Request, u User, _ string) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if len(q) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT id,username,name FROM users WHERE id<>? AND (instr(lower(username),?)>0 OR instr(name,?)>0) ORDER BY username LIMIT 50", u.ID, q, q)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err = rows.Scan(&p.ID, &p.Username, &p.Name); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, p)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) chats(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT c.id,c.kind,CASE WHEN c.kind='group' THEN c.title ELSE COALESCE((SELECT u.name FROM members x JOIN users u ON u.id=x.user_id WHERE x.conversation_id=c.id AND x.user_id<>? LIMIT 1),'Direct chat') END,
 COALESCE((SELECT body FROM messages WHERE conversation_id=c.id ORDER BY id DESC LIMIT 1),''),
 COALESCE((SELECT created_at FROM messages WHERE conversation_id=c.id ORDER BY id DESC LIMIT 1),c.created_at),
 (SELECT count(*) FROM messages z WHERE z.conversation_id=c.id AND z.id>m.last_read AND z.sender_id<>?)
 FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? ORDER BY 5 DESC,c.id LIMIT 200`, u.ID, u.ID, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var c Chat
		if err = rows.Scan(&c.ID, &c.Kind, &c.Title, &c.Preview, &c.UpdatedAt, &c.Unread); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}

type chatInput struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	Members []string `json:"members"`
}

func (a *App) createChat(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v chatInput
	if !decode(w, r, &v) {
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	v.Kind = strings.ToLower(v.Kind)
	if (v.Kind != "direct" && v.Kind != "group") || len(v.Members) < 1 || len(v.Members) > 49 || (v.Kind == "direct" && len(v.Members) != 1) || (v.Kind == "group" && (v.Title == "" || utf8.RuneCountInString(v.Title) > 80)) {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	ids := []string{u.ID}
	seen := map[string]bool{u.ID: true}
	for _, name := range v.Members {
		var id string
		err = tx.QueryRow("SELECT id FROM users WHERE username=?", strings.ToLower(strings.TrimSpace(name))).Scan(&id)
		if checkRow(err) || seen[id] {
			fail(w, 400, "invalid_member")
			return
		}
		if err != nil {
			a.internal(w, err)
			return
		}
		ids = append(ids, id)
		seen[id] = true
	}
	var key any
	title := v.Title
	if v.Kind == "direct" {
		sort.Strings(ids)
		k := strings.Join(ids, ":")
		key = k
		title = ""
		var existing string
		err = tx.QueryRow("SELECT id FROM conversations WHERE direct_key=?", k).Scan(&existing)
		if err == nil {
			reply(w, 200, map[string]string{"id": existing})
			return
		}
		if !checkRow(err) {
			a.internal(w, err)
			return
		}
	}
	id, err := randomToken(18)
	if err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO conversations(id,kind,title,direct_key,created_at) VALUES(?,?,?,?,?)", id, v.Kind, title, key, time.Now().UnixMilli()); err != nil {
		a.internal(w, err)
		return
	}
	for _, member := range ids {
		role := "member"
		if member == u.ID {
			role = "admin"
		}
		if _, err = tx.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES(?,?,?)", id, member, role); err != nil {
			a.internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	for _, member := range ids {
		a.hub.notify(member)
	}
	reply(w, 201, map[string]string{"id": id})
}
func (a *App) member(w http.ResponseWriter, r *http.Request, u User, id string) bool {
	ok, err := exists(r.Context(), a.db, "SELECT 1 FROM members WHERE conversation_id=? AND user_id=?", id, u.ID)
	if err != nil {
		a.internal(w, err)
		return false
	}
	if !ok {
		fail(w, 404, "not_found")
		return false
	}
	return true
}
func (a *App) messages(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	before := int64(9223372036854775807)
	if s := r.URL.Query().Get("before"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1 {
			fail(w, 400, "invalid_input")
			return
		}
		before = n
	}
	after := r.URL.Query().Get("after")
	var rows *sql.Rows
	var err error
	if after != "" {
		n, e := strconv.ParseInt(after, 10, 64)
		if e != nil || n < 0 || r.URL.Query().Get("before") != "" {
			fail(w, 400, "invalid_input")
			return
		}
		rows, err = a.db.QueryContext(r.Context(), `SELECT m.id,m.sender_id,u.name,m.body,m.created_at,m.client_id FROM messages m JOIN users u ON u.id=m.sender_id WHERE m.conversation_id=? AND m.id>? ORDER BY m.id ASC LIMIT 100`, id, n)
	} else {
		rows, err = a.db.QueryContext(r.Context(), `SELECT m.id,m.sender_id,u.name,m.body,m.created_at,m.client_id FROM messages m JOIN users u ON u.id=m.sender_id WHERE m.conversation_id=? AND m.id<? ORDER BY m.id DESC LIMIT 100`, id, before)
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err = rows.Scan(&m.ID, &m.SenderID, &m.SenderName, &m.Body, &m.CreatedAt, &m.ClientID); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, m)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	if after == "" {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	reply(w, 200, out)
}

type sendInput struct {
	Body     string `json:"body"`
	ClientID string `json:"clientId"`
}

func (a *App) send(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v sendInput
	if !decode(w, r, &v) {
		return
	}
	v.Body = strings.TrimSpace(v.Body)
	if v.Body == "" || utf8.RuneCountInString(v.Body) > 8000 || len(v.ClientID) < 16 || len(v.ClientID) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?) ON CONFLICT(conversation_id,sender_id,client_id) DO NOTHING", id, u.ID, v.ClientID, v.Body, time.Now().UnixMilli()); err != nil {
		a.internal(w, err)
		return
	}
	var m Message
	m.SenderID = u.ID
	m.SenderName = u.Name
	m.ClientID = v.ClientID
	if err = tx.QueryRow("SELECT id,body,created_at FROM messages WHERE conversation_id=? AND sender_id=? AND client_id=?", id, u.ID, v.ClientID).Scan(&m.ID, &m.Body, &m.CreatedAt); err != nil {
		a.internal(w, err)
		return
	}
	if m.Body != v.Body {
		fail(w, 409, "client_id_conflict")
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), id)
	reply(w, 200, m)
}
func (a *App) markRead(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	var v struct {
		Through int64 `json:"through"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.Through < 0 {
		fail(w, 400, "invalid_input")
		return
	}
	_, err := a.db.ExecContext(r.Context(), `UPDATE members SET last_read=max(last_read,COALESCE((SELECT max(id) FROM messages WHERE conversation_id=? AND id<=?),0)) WHERE conversation_id=? AND user_id=?`, id, v.Through, id, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) notifyMembers(ctx context.Context, id string) {
	rows, err := a.db.QueryContext(ctx, "SELECT user_id FROM members WHERE conversation_id=?", id)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var user string
		if rows.Scan(&user) == nil {
			a.hub.notify(user)
		}
	}
}

type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan struct{}]bool
}

func newHub() *hub { return &hub{subs: make(map[string]map[chan struct{}]bool)} }
func (h *hub) add(user string) (chan struct{}, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs[user]) >= 8 {
		return nil, false
	}
	ch := make(chan struct{}, 1)
	if h.subs[user] == nil {
		h.subs[user] = make(map[chan struct{}]bool)
	}
	h.subs[user][ch] = true
	return ch, true
}
func (h *hub) remove(user string, ch chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs[user], ch)
	if len(h.subs[user]) == 0 {
		delete(h.subs, user)
	}
}
func (h *hub) notify(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (a *App) socket(w http.ResponseWriter, r *http.Request, u User, hash string) {
	if r.Header.Get("Origin") != a.origin {
		fail(w, 403, "invalid_origin")
		return
	}
	ch, ok := a.hub.add(u.ID)
	if !ok {
		fail(w, 429, "too_many_connections")
		return
	}
	defer a.hub.remove(u.ID, ch)
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := conn.CloseRead(r.Context())
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	active := func() bool {
		yes, err := exists(ctx, a.db, "SELECT 1 FROM sessions WHERE token_hash=? AND user_id=? AND expires_at>?", hash, u.ID, time.Now().Unix())
		return err == nil && yes
	}
	emit := func() bool {
		if !active() {
			_ = conn.Close(websocket.StatusPolicyViolation, "session expired")
			return false
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return wsjson.Write(c, conn, map[string]string{"type": "sync"}) == nil
	}
	if !emit() {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			if !emit() {
				return
			}
		case <-ticker.C:
			if !active() {
				_ = conn.Close(websocket.StatusPolicyViolation, "session expired")
				return
			}
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Ping(c)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
