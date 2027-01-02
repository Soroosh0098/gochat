package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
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
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	Preview        string `json:"preview"`
	PreviewDeleted bool   `json:"previewDeleted"`
	PreviewKind    string `json:"previewKind,omitempty"`
	Encrypted      bool   `json:"encrypted"`
	UpdatedAt      int64  `json:"updatedAt"`
	Unread         int    `json:"unread"`
	ReadThrough    int64  `json:"readThrough"`
	Revision       int64  `json:"revision"`
	LastMessageID  int64  `json:"lastMessageId"`
}
type Message struct {
	ID             int64       `json:"id"`
	SenderID       string      `json:"senderId"`
	SenderName     string      `json:"senderName"`
	Body           string      `json:"body"`
	CreatedAt      int64       `json:"createdAt"`
	ClientID       string      `json:"clientId"`
	ReplyTo        int64       `json:"replyTo,omitempty"`
	ReplyBody      string      `json:"replyBody,omitempty"`
	ReplyName      string      `json:"replyName,omitempty"`
	ReplyDeleted   bool        `json:"replyDeleted,omitempty"`
	EditedAt       int64       `json:"editedAt,omitempty"`
	DeletedAt      int64       `json:"deletedAt,omitempty"`
	Reactions      []Reaction  `json:"reactions"`
	Attachment     *Attachment `json:"attachment,omitempty"`
	Secure         bool        `json:"secure,omitempty"`
	SenderDeviceID string      `json:"senderDeviceId,omitempty"`
	EncryptedBytes int64       `json:"encryptedBytes,omitempty"`
}

func (a *App) users(w http.ResponseWriter, r *http.Request, u User, _ string) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	// The owner can browse; ordinary members can only resolve a complete,
	// case-sensitive randomly assigned user ID. Never expose a directory.
	var rows *sql.Rows
	var err error
	if u.Role == "owner" {
		rows, err = a.db.QueryContext(r.Context(), "SELECT id,username,name FROM users WHERE id<>? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=users.id) AND (id=? OR instr(lower(username),lower(?))>0 OR instr(name,?)>0) ORDER BY username LIMIT 50", u.ID, q, q, q)
	} else if len(q) == 24 {
		rows, err = a.db.QueryContext(r.Context(), "SELECT id,username,name FROM users WHERE id<>? AND id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=users.id)", u.ID, q)
	} else {
		reply(w, 200, []Person{})
		return
	}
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
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	kind := r.URL.Query().Get("kind")
	id := r.URL.Query().Get("id")
	offset := 0
	if s := r.URL.Query().Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 1000000 {
			fail(w, 400, "invalid_input")
			return
		}
		offset = n
	}
	if utf8.RuneCountInString(q) > 200 || (kind != "" && kind != "direct" && kind != "group") || len(id) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `WITH listed(id,kind,title,preview,updated_at,unread,read_through,revision,preview_deleted,preview_kind,encrypted,last_message_id) AS (SELECT c.id,c.kind,CASE WHEN c.kind='group' THEN c.title ELSE COALESCE((SELECT u.name FROM members x JOIN users u ON u.id=x.user_id WHERE x.conversation_id=c.id AND x.user_id<>? LIMIT 1),'Direct chat') END,
 COALESCE((SELECT CASE WHEN x.body<>'' THEN x.body WHEN f.content IS NOT NULL THEN f.filename ELSE '' END FROM messages x LEFT JOIN message_attachments f ON f.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),''),
 COALESCE((SELECT created_at FROM messages WHERE conversation_id=c.id AND id>COALESCE(cc.through,0) ORDER BY id DESC LIMIT 1),c.created_at),
 (SELECT count(*) FROM messages z LEFT JOIN message_details d ON d.message_id=z.id WHERE z.conversation_id=c.id AND z.id>max(m.last_read,COALESCE(cc.through,0)) AND z.sender_id<>? AND COALESCE(d.deleted_at,0)=0),
 COALESCE((SELECT min(other.last_read) FROM members other WHERE other.conversation_id=c.id AND other.user_id<>m.user_id),0),
 COALESCE((SELECT revision FROM conversation_revisions WHERE conversation_id=c.id),0),
 COALESCE((SELECT COALESCE(d.deleted_at,0)>0 FROM messages x LEFT JOIN message_details d ON d.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),0),
 COALESCE((SELECT CASE WHEN e.envelope IS NOT NULL THEN 'encrypted' WHEN x.body='' AND f.content IS NOT NULL THEN f.kind ELSE '' END FROM messages x LEFT JOIN message_attachments f ON f.message_id=x.id LEFT JOIN message_ciphertexts e ON e.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),''),
 EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=c.id),
 COALESCE((SELECT max(id) FROM messages WHERE conversation_id=c.id AND id>COALESCE(cc.through,0)),0)
 FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? LEFT JOIN conversation_clears cc ON cc.conversation_id=c.id AND cc.user_id=m.user_id WHERE (COALESCE(cc.hidden,0)=0 OR EXISTS(SELECT 1 FROM messages z WHERE z.conversation_id=c.id AND z.id>cc.through)) AND (?='' OR c.id=?))
 SELECT * FROM listed WHERE (?='' OR kind=?) AND (?='' OR instr(lower(title || ' ' || preview),lower(?))>0)
 ORDER BY updated_at DESC,id LIMIT 100 OFFSET ?`, u.ID, u.ID, u.ID, id, id, kind, kind, q, q, offset)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var c Chat
		if err = rows.Scan(&c.ID, &c.Kind, &c.Title, &c.Preview, &c.UpdatedAt, &c.Unread, &c.ReadThrough, &c.Revision, &c.PreviewDeleted, &c.PreviewKind, &c.Encrypted, &c.LastMessageID); err != nil {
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
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Members   []string `json:"members"`
	Encrypted bool     `json:"encrypted,omitempty"`
}

func (a *App) createChat(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v chatInput
	if !decode(w, r, &v) {
		return
	}
	if v.Encrypted && !a.encryptedTransportAllowed() {
		fail(w, 400, "crypto_unavailable")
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
	for _, identifier := range v.Members {
		var id string
		identifier = strings.TrimSpace(identifier)
		if u.Role == "owner" {
			err = tx.QueryRow("SELECT id FROM users WHERE (id=? OR username=?) AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=users.id)", identifier, strings.ToLower(identifier)).Scan(&id)
		} else {
			err = tx.QueryRow("SELECT id FROM users WHERE id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=users.id)", identifier).Scan(&id)
		}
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
		if v.Encrypted {
			k = "e2ee:" + k
		}
		key = k
		title = ""
		var existing string
		err = tx.QueryRow("SELECT id FROM conversations WHERE direct_key=?", k).Scan(&existing)
		if err == nil {
			if _, err = tx.Exec("UPDATE conversation_clears SET hidden=0 WHERE conversation_id=? AND user_id=?", existing, u.ID); err != nil {
				a.internal(w, err)
				return
			}
			if err = tx.Commit(); err != nil {
				a.internal(w, err)
				return
			}
			a.hub.notify(u.ID)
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
	if v.Encrypted {
		if _, err = tx.Exec("INSERT INTO conversation_security(conversation_id) VALUES(?)", id); err != nil {
			a.internal(w, err)
			return
		}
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

const messageSelect = `SELECT m.id,m.sender_id,u.name,m.body,m.created_at,m.client_id,
 CASE WHEN e.message_id IS NOT NULL THEN COALESCE(d.reply_to,0) ELSE COALESCE(parent.id,0) END,COALESCE(substr(CASE WHEN parent.body<>'' THEN parent.body WHEN pf.content IS NOT NULL THEN pf.filename ELSE '' END,1,160),''),COALESCE(pu.name,''),COALESCE(pd.deleted_at,0),
 COALESCE(d.edited_at,0),COALESCE(d.deleted_at,0),
 COALESCE((SELECT json_group_array(json_object('emoji', g.emoji,'count',g.n,'mine',g.mine)) FROM
   (SELECT emoji,count(*) n,max(CASE WHEN user_id=? THEN 1 ELSE 0 END) mine FROM message_reactions WHERE message_id=m.id GROUP BY emoji ORDER BY emoji) g),'[]'),
 CASE WHEN f.content IS NOT NULL AND COALESCE(d.deleted_at,0)=0 THEN json_object('id',f.id,'name',f.filename,'mime',f.mime,'kind',f.kind,'size',f.size) ELSE '' END,
 e.message_id IS NOT NULL,COALESCE(e.sender_device,''),CASE WHEN e.envelope IS NOT NULL THEN e.size ELSE 0 END
 FROM messages m JOIN users u ON u.id=m.sender_id
 LEFT JOIN message_details d ON d.message_id=m.id
 LEFT JOIN messages parent ON parent.id=d.reply_to AND parent.conversation_id=m.conversation_id AND parent.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=?),0)
 LEFT JOIN users pu ON pu.id=parent.sender_id
 LEFT JOIN message_details pd ON pd.message_id=parent.id
 LEFT JOIN message_attachments f ON f.message_id=m.id
 LEFT JOIN message_attachments pf ON pf.message_id=parent.id
 LEFT JOIN message_ciphertexts e ON e.message_id=m.id`

type Reaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  int    `json:"mine"`
}
type scanner interface{ Scan(...any) error }

func scanMessage(row scanner) (Message, error) {
	var m Message
	var replyDeleted int64
	var reactions, attachment string
	err := row.Scan(&m.ID, &m.SenderID, &m.SenderName, &m.Body, &m.CreatedAt, &m.ClientID, &m.ReplyTo, &m.ReplyBody, &m.ReplyName, &replyDeleted, &m.EditedAt, &m.DeletedAt, &reactions, &attachment, &m.Secure, &m.SenderDeviceID, &m.EncryptedBytes)
	if err != nil {
		return m, err
	}
	m.ReplyDeleted = replyDeleted > 0
	m.Reactions = []Reaction{}
	err = json.Unmarshal([]byte(reactions), &m.Reactions)
	if err == nil && attachment != "" {
		err = json.Unmarshal([]byte(attachment), &m.Attachment)
	}
	return m, err
}
func bodyHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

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
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 200 {
		fail(w, 400, "invalid_input")
		return
	}
	scope := " AND EXISTS (SELECT 1 FROM members x WHERE x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0))"
	if after != "" {
		n, e := strconv.ParseInt(after, 10, 64)
		if e != nil || n < 0 || r.URL.Query().Get("before") != "" || q != "" {
			fail(w, 400, "invalid_input")
			return
		}
		rows, err = a.db.QueryContext(r.Context(), messageSelect+" WHERE m.conversation_id=? AND m.id>?"+scope+" ORDER BY m.id ASC LIMIT 100", u.ID, u.ID, id, n, u.ID)
	} else {
		rows, err = a.db.QueryContext(r.Context(), messageSelect+" WHERE m.conversation_id=? AND m.id<?"+scope+" AND (?='' OR (COALESCE(d.deleted_at,0)=0 AND (instr(lower(m.body),lower(?))>0 OR (f.content IS NOT NULL AND instr(lower(f.filename),lower(?))>0)))) ORDER BY m.id DESC LIMIT 100", u.ID, u.ID, id, before, u.ID, q, q, q)
	}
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
	ReplyTo  int64  `json:"replyTo,omitempty"`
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
	a.persistMessage(w, r, u, id, v, nil)
}

func (a *App) persistMessage(w http.ResponseWriter, r *http.Request, u User, id string, v sendInput, file *uploadedFile) {
	v.Body = strings.TrimSpace(v.Body)
	if (v.Body == "" && file == nil) || utf8.RuneCountInString(v.Body) > 8000 || len(v.ClientID) < 16 || len(v.ClientID) > 80 {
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
	if err = tx.QueryRow("SELECT 1 FROM members WHERE conversation_id=? AND user_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=members.user_id)", id, u.ID).Scan(&allowed); err != nil {
		if checkRow(err) {
			fail(w, 404, "not_found")
		} else {
			a.internal(w, err)
		}
		return
	}
	var encrypted int
	if err = tx.QueryRow("SELECT count(*) FROM conversation_security WHERE conversation_id=?", id).Scan(&encrypted); err != nil {
		a.internal(w, err)
		return
	}
	if encrypted != 0 {
		fail(w, 409, "encryption_required")
		return
	}
	// An idempotent retry may arrive after an edit or deletion. Compare the original hash.
	var existing int64
	var original, current, previousFileHash, previousFileName, previousFileKind string
	var originalReply int64
	err = tx.QueryRow(`SELECT m.id,COALESCE(d.original_hash,''),m.body,COALESCE(d.reply_to,0),COALESCE(f.digest,''),COALESCE(f.filename,''),COALESCE(f.kind,'') FROM messages m LEFT JOIN message_details d ON d.message_id=m.id LEFT JOIN message_attachments f ON f.message_id=m.id WHERE m.conversation_id=? AND m.sender_id=? AND m.client_id=?`, id, u.ID, v.ClientID).Scan(&existing, &original, &current, &originalReply, &previousFileHash, &previousFileName, &previousFileKind)
	if err == nil {
		var through int64
		if err = tx.QueryRow("SELECT COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=? AND user_id=?),0)", id, u.ID).Scan(&through); err != nil {
			a.internal(w, err)
			return
		}
		if existing <= through {
			fail(w, 409, "chat_cleared")
			return
		}
		if original == "" {
			original = bodyHash(current)
		}
		fileConflict := (file == nil && previousFileHash != "") || (file != nil && (file.hash != previousFileHash || file.Name != previousFileName || file.Kind != previousFileKind))
		if original != bodyHash(v.Body) || originalReply != v.ReplyTo || fileConflict {
			fail(w, 409, "client_id_conflict")
			return
		}
	} else if checkRow(err) {
		var parent any
		if v.ReplyTo != 0 {
			var ok int
			err = tx.QueryRow("SELECT 1 FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=? AND COALESCE(d.deleted_at,0)=0 AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=?),0)", v.ReplyTo, id, u.ID).Scan(&ok)
			if checkRow(err) {
				fail(w, 400, "invalid_reply")
				return
			}
			if err != nil {
				a.internal(w, err)
				return
			}
			parent = v.ReplyTo
		}
		result, e := tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?)", id, u.ID, v.ClientID, v.Body, time.Now().UnixMilli())
		if e != nil {
			a.internal(w, e)
			return
		}
		existing, e = result.LastInsertId()
		if e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.Exec("INSERT INTO message_details(message_id,reply_to,original_hash) VALUES(?,?,?)", existing, parent, bodyHash(v.Body)); e != nil {
			a.internal(w, e)
			return
		}
		if file != nil {
			var userBytes, totalBytes int64
			if e = tx.QueryRow("SELECT (SELECT COALESCE(sum(f.size),0) FROM message_attachments f JOIN messages m ON m.id=f.message_id WHERE f.content IS NOT NULL AND m.sender_id=?)+(SELECT COALESCE(sum(e.size),0) FROM message_ciphertexts e JOIN messages m ON m.id=e.message_id WHERE e.envelope IS NOT NULL AND m.sender_id=?)", u.ID, u.ID).Scan(&userBytes); e != nil {
				a.internal(w, e)
				return
			}
			if e = tx.QueryRow("SELECT (SELECT COALESCE(sum(size),0) FROM message_attachments WHERE content IS NOT NULL)+(SELECT COALESCE(sum(size),0) FROM message_ciphertexts WHERE envelope IS NOT NULL)").Scan(&totalBytes); e != nil {
				a.internal(w, e)
				return
			}
			var userQuota, serverQuota int64
			if e = tx.QueryRow("SELECT user_quota_mib,server_quota_mib FROM server_settings WHERE id=1").Scan(&userQuota, &serverQuota); e != nil {
				a.internal(w, e)
				return
			}
			if userBytes+file.Size > userQuota*(1<<20) || totalBytes+file.Size > serverQuota*(1<<20) {
				fail(w, 413, "storage_quota")
				return
			}
			fileID, e := randomToken(18)
			if e != nil {
				a.internal(w, e)
				return
			}
			if _, e = tx.Exec("INSERT INTO message_attachments(id,message_id,filename,mime,kind,size,digest,content) VALUES(?,?,?,?,?,?,?,?)", fileID, existing, file.Name, file.Mime, file.Kind, file.Size, file.hash, file.content); e != nil {
				a.internal(w, e)
				return
			}
		}

	} else {
		a.internal(w, err)
		return
	}
	m, err := scanMessage(tx.QueryRow(messageSelect+" WHERE m.id=?", u.ID, u.ID, existing))
	if err != nil {
		a.internal(w, err)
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
	res, err := a.db.ExecContext(r.Context(), `UPDATE members SET last_read=COALESCE((SELECT max(id) FROM messages WHERE conversation_id=? AND id<=?),0) WHERE conversation_id=? AND user_id=? AND last_read<COALESCE((SELECT max(id) FROM messages WHERE conversation_id=? AND id<=?),0)`, id, v.Through, id, u.ID, id, v.Through)
	if err != nil {
		a.internal(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		a.notifyMembers(r.Context(), id)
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
		yes, err := exists(ctx, a.db, "SELECT 1 FROM sessions WHERE token_hash=? AND user_id=? AND expires_at>? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=sessions.user_id)", hash, u.ID, time.Now().Unix())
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
