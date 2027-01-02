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
	ID               string          `json:"id"`
	Kind             string          `json:"kind"`
	Title            string          `json:"title"`
	Preview          string          `json:"preview"`
	PreviewDeleted   bool            `json:"previewDeleted"`
	PreviewKind      string          `json:"previewKind,omitempty"`
	Encrypted        bool            `json:"encrypted"`
	FirstContact     bool            `json:"firstContact"`
	UpdatedAt        int64           `json:"updatedAt"`
	Unread           int             `json:"unread"`
	ReadThrough      int64           `json:"readThrough"`
	DeliveredThrough int64           `json:"deliveredThrough"`
	Revision         int64           `json:"revision"`
	LastMessageID    int64           `json:"lastMessageId"`
	OnlineCount      int             `json:"onlineCount"`
	FirstUnread      int64           `json:"firstUnread"`
	PinnedCount      int             `json:"pinnedCount"`
	CanPin           bool            `json:"canPin"`
	Preferences      ChatPreferences `json:"preferences"`
	DirectRestricted bool            `json:"directRestricted"`
}
type Message struct {
	Forwarded      bool            `json:"forwarded,omitempty"`
	Pinned         bool            `json:"pinned,omitempty"`
	Poll           *Poll           `json:"poll,omitempty"`
	ID             int64           `json:"id"`
	SenderID       string          `json:"senderId"`
	SenderName     string          `json:"senderName"`
	Body           string          `json:"body"`
	CreatedAt      int64           `json:"createdAt"`
	ClientID       string          `json:"clientId"`
	ReplyTo        int64           `json:"replyTo,omitempty"`
	ReplyBody      string          `json:"replyBody,omitempty"`
	ReplyName      string          `json:"replyName,omitempty"`
	ReplyDeleted   bool            `json:"replyDeleted,omitempty"`
	EditedAt       int64           `json:"editedAt,omitempty"`
	DeletedAt      int64           `json:"deletedAt,omitempty"`
	Reactions      []Reaction      `json:"reactions"`
	Attachment     *Attachment     `json:"attachment,omitempty"`
	Secure         bool            `json:"secure,omitempty"`
	SenderDeviceID string          `json:"senderDeviceId,omitempty"`
	EncryptedBytes int64           `json:"encryptedBytes,omitempty"`
	GameInvite     *GameInvitation `json:"gameInvite,omitempty"`
}

type GameInvitationPlayer struct {
	Name     string `json:"name"`
	Accepted bool   `json:"accepted"`
}
type GameInvitation struct {
	Watchable  bool                   `json:"watchable,omitempty"`
	RoomID     string                 `json:"roomId,omitempty"`
	Kind       string                 `json:"kind"`
	Status     string                 `json:"status"`
	Total      int                    `json:"total"`
	Accepted   int                    `json:"accepted"`
	Invited    bool                   `json:"invited"`
	MyAccepted bool                   `json:"myAccepted"`
	Players    []GameInvitationPlayer `json:"players,omitempty"`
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
	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	archive := r.URL.Query().Get("archive")
	if archive == "" {
		archive = "0"
	}
	if utf8.RuneCountInString(folder) > 48 || (archive != "0" && archive != "1" && archive != "all") {
		fail(w, 400, "invalid_input")
		return
	}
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
	rows, err := a.db.QueryContext(r.Context(), `WITH listed(id,kind,title,preview,updated_at,unread,read_through,delivered_through,revision,preview_deleted,preview_kind,encrypted,first_contact,last_message_id,first_unread,pinned_count,can_pin,folder,archived,notifications,direct_restricted) AS (SELECT c.id,c.kind,CASE WHEN c.kind='group' THEN c.title ELSE COALESCE((SELECT u.name FROM members x JOIN users u ON u.id=x.user_id WHERE x.conversation_id=c.id AND x.user_id<>? LIMIT 1),'Direct chat') END,
 COALESCE((SELECT CASE WHEN x.body<>'' THEN x.body WHEN f.content IS NOT NULL THEN f.filename ELSE '' END FROM messages x LEFT JOIN message_attachments f ON f.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),''),
 COALESCE((SELECT created_at FROM messages WHERE conversation_id=c.id AND id>COALESCE(cc.through,0) ORDER BY id DESC LIMIT 1),c.created_at),
 (SELECT count(*) FROM messages z LEFT JOIN message_details d ON d.message_id=z.id WHERE z.conversation_id=c.id AND z.id>max(m.last_read,COALESCE(cc.through,0)) AND z.sender_id<>? AND COALESCE(d.deleted_at,0)=0),
 COALESCE((SELECT min(other.last_read) FROM members other WHERE other.conversation_id=c.id AND other.user_id<>m.user_id),0),
 COALESCE((SELECT min(max(other.last_read,COALESCE(md.through,0))) FROM members other LEFT JOIN member_deliveries md ON md.conversation_id=other.conversation_id AND md.user_id=other.user_id WHERE other.conversation_id=c.id AND other.user_id<>m.user_id),0),
 COALESCE((SELECT revision FROM conversation_revisions WHERE conversation_id=c.id),0),
 COALESCE((SELECT COALESCE(d.deleted_at,0)>0 FROM messages x LEFT JOIN message_details d ON d.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),0),
 COALESCE((SELECT CASE WHEN gi.message_id IS NOT NULL THEN 'game_invite' WHEN e.envelope IS NOT NULL THEN 'encrypted' WHEN x.body='' AND f.content IS NOT NULL THEN f.kind ELSE '' END FROM messages x LEFT JOIN message_attachments f ON f.message_id=x.id LEFT JOIN message_ciphertexts e ON e.message_id=x.id LEFT JOIN game_invitation_messages gi ON gi.message_id=x.id WHERE x.conversation_id=c.id AND x.id>COALESCE(cc.through,0) ORDER BY x.id DESC LIMIT 1),''),
 EXISTS(SELECT 1 FROM conversation_security WHERE conversation_id=c.id),
 EXISTS(SELECT 1 FROM conversation_first_contact WHERE conversation_id=c.id),
 COALESCE((SELECT max(id) FROM messages WHERE conversation_id=c.id AND id>COALESCE(cc.through,0)),0),
 COALESCE((SELECT min(z.id) FROM messages z LEFT JOIN message_details d ON d.message_id=z.id WHERE z.conversation_id=c.id AND z.id>max(m.last_read,COALESCE(cc.through,0)) AND z.sender_id<>m.user_id AND COALESCE(d.deleted_at,0)=0),0),
 (SELECT count(*) FROM conversation_pins p LEFT JOIN message_details d ON d.message_id=p.message_id WHERE p.conversation_id=c.id AND p.message_id>COALESCE(cc.through,0) AND COALESCE(d.deleted_at,0)=0),
 (c.kind='direct' OR m.role='admin'), COALESCE(prefs.folder,''), COALESCE(prefs.archived,0), COALESCE(prefs.notifications,'all'),
 (c.kind='direct' AND EXISTS(SELECT 1 FROM members peer JOIN user_blocks b ON ((b.blocker_id=m.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=m.user_id)) WHERE peer.conversation_id=c.id AND peer.user_id<>m.user_id))
 FROM conversations c JOIN members m ON m.conversation_id=c.id AND m.user_id=? LEFT JOIN conversation_clears cc ON cc.conversation_id=c.id AND cc.user_id=m.user_id LEFT JOIN member_chat_preferences prefs ON prefs.conversation_id=c.id AND prefs.user_id=m.user_id WHERE (COALESCE(cc.hidden,0)=0 OR EXISTS(SELECT 1 FROM messages z WHERE z.conversation_id=c.id AND z.id>cc.through)) AND (?='' OR c.id=?))
 SELECT * FROM listed WHERE (?<>'' OR ((?='all' OR archived=CASE WHEN ?='1' THEN 1 ELSE 0 END) AND (?='' OR folder=?))) AND (?='' OR kind=?) AND (?='' OR instr(lower(title || ' ' || preview),lower(?))>0)
 ORDER BY updated_at DESC,id LIMIT 100 OFFSET ?`, u.ID, u.ID, u.ID, id, id, id, archive, archive, folder, folder, kind, kind, q, q, offset)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var c Chat
		if err = rows.Scan(&c.ID, &c.Kind, &c.Title, &c.Preview, &c.UpdatedAt, &c.Unread, &c.ReadThrough, &c.DeliveredThrough, &c.Revision, &c.PreviewDeleted, &c.PreviewKind, &c.Encrypted, &c.FirstContact, &c.LastMessageID, &c.FirstUnread, &c.PinnedCount, &c.CanPin, &c.Preferences.Folder, &c.Preferences.Archived, &c.Preferences.Notifications, &c.DirectRestricted); err != nil {
			a.internal(w, err)
			return
		}
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	rows.Close()
	ids := make([]string, 0, len(out))
	for _, c := range out {
		ids = append(ids, c.ID)
	}
	presence, err := a.chatPresence(r.Context(), u.ID, ids, "")
	if err != nil {
		a.internal(w, err)
		return
	}
	for i := range out {
		out[i].OnlineCount = presence[out[i].ID].OnlineCount
	}
	// Conditional authenticated metadata reads reduce transfer on polling and
	// receipt/presence-only websocket notifications. Never cache on disk/CDNs.
	raw, err := json.Marshal(out)
	if err != nil {
		a.internal(w, err)
		return
	}
	etag := strconv.Quote(bodyHash(u.ID + ":" + string(raw)))
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

type chatInput struct {
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Members   []string `json:"members"`
	Encrypted bool     `json:"encrypted"`
}

func (a *App) createChat(w http.ResponseWriter, r *http.Request, u User, _ string) {
	// New messages must be encrypted, including legacy direct/group rooms.
	// A legacy client requesting plaintext must update rather than downgrade.
	var request struct {
		Kind         string   `json:"kind"`
		Title        string   `json:"title"`
		Members      []string `json:"members"`
		Encrypted    *bool    `json:"encrypted"`
		FirstContact bool     `json:"firstContact,omitempty"`
	}
	if !decode(w, r, &request) {
		return
	}
	if request.Encrypted != nil && !*request.Encrypted {
		fail(w, 409, "encryption_required")
		return
	}
	v := chatInput{Kind: request.Kind, Title: request.Title, Members: request.Members, Encrypted: true}
	firstContact := v.Encrypted && (request.Encrypted == nil || request.FirstContact)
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
		if v.Encrypted {
			// Use a legacy direct room only when its policy matches. A request
			// for first-contact mode must not reopen an old strict room, and a
			// request for strict verification must never silently downgrade.
			// Preserve each old room and its messages; the alternate gets its
			// own unique direct key.
			var existingFirst bool
			err = tx.QueryRow("SELECT id, EXISTS(SELECT 1 FROM conversation_first_contact WHERE conversation_id=conversations.id) FROM conversations WHERE direct_key=?", k).Scan(&existing, &existingFirst)
			if err == nil && existingFirst != firstContact {
				prefix := "e2ee-strict:"
				if firstContact {
					prefix = "e2ee-first:"
				}
				k = prefix + strings.Join(ids, ":")
				key = k
				err = tx.QueryRow("SELECT id FROM conversations WHERE direct_key=?", k).Scan(&existing)
			}
			// If the original room was deleted, prefer an existing alternate
			// rather than accidentally creating a duplicate of that policy.
			if checkRow(err) && k == "e2ee:"+strings.Join(ids, ":") {
				prefix := "e2ee-strict:"
				if firstContact {
					prefix = "e2ee-first:"
				}
				err = tx.QueryRow("SELECT id FROM conversations WHERE direct_key=?", prefix+strings.Join(ids, ":")).Scan(&existing)
			}
			// A previously ordinary direct chat was upgraded in place at startup.
			// Prefer a matching automatic E2EE room if already one exists; otherwise
			// reopen the legacy room without replacing its existing history.
			if checkRow(err) && firstContact {
				err = tx.QueryRow("SELECT c.id FROM conversations c JOIN conversation_first_contact f ON f.conversation_id=c.id WHERE c.direct_key=?", strings.Join(ids, ":")).Scan(&existing)
			}
		} else {
			err = tx.QueryRow("SELECT id FROM conversations WHERE direct_key=?", k).Scan(&existing)
		}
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
		blocked, e := blockedPair(r.Context(), tx, ids[0], ids[1])
		if e != nil {
			a.internal(w, e)
			return
		}
		if blocked {
			fail(w, 403, "chat_unavailable")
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
		if firstContact {
			if _, err = tx.Exec("INSERT INTO conversation_first_contact(conversation_id) VALUES(?)", id); err != nil {
				a.internal(w, err)
				return
			}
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
 e.message_id IS NOT NULL,COALESCE(e.sender_device,''),CASE WHEN e.envelope IS NOT NULL THEN e.size ELSE 0 END,
 CASE WHEN gr.id IS NOT NULL AND COALESCE(d.deleted_at,0)=0 THEN json_object(
   'roomId',CASE WHEN gm.user_id IS NOT NULL OR (COALESCE(go.allow_spectators,0)=1 AND gr.status IN ('active','finished')) THEN gr.id ELSE '' END,
 'watchable',json(CASE WHEN gm.user_id IS NULL AND COALESCE(go.allow_spectators,0)=1 AND gr.status IN ('active','finished') THEN 'true' ELSE 'false' END),
   'kind',gr.kind,'status',gr.status,
   'total',(SELECT count(*) FROM game_players gq WHERE gq.game_id=gr.id),
   'accepted',(SELECT count(*) FROM game_players gq WHERE gq.game_id=gr.id AND gq.accepted=1),
   'invited',json(CASE WHEN gm.user_id IS NOT NULL THEN 'true' ELSE 'false' END),
   'myAccepted',json(CASE WHEN gm.accepted=1 THEN 'true' ELSE 'false' END),
   'players',json(CASE WHEN gm.user_id IS NOT NULL THEN COALESCE((SELECT json_group_array(json_object(
     'name',gp.name,'accepted',json(CASE WHEN gp.accepted=1 THEN 'true' ELSE 'false' END))) FROM
     (SELECT gu.name,gpp.accepted FROM game_players gpp JOIN users gu ON gu.id=gpp.user_id WHERE gpp.game_id=gr.id ORDER BY gpp.seat) gp),'[]') ELSE '[]' END)
 ) ELSE '' END, EXISTS(SELECT 1 FROM message_forwards fw WHERE fw.message_id=m.id), EXISTS(SELECT 1 FROM conversation_pins pin WHERE pin.message_id=m.id),
 CASE WHEN mp.message_id IS NOT NULL AND COALESCE(d.deleted_at,0)=0 THEN json_object(
 'messageId',m.id,'question',m.body,'options',json(mp.options),
 'counts',json(COALESCE((SELECT json_group_array(n) FROM (SELECT (SELECT count(*) FROM poll_votes pv2 WHERE pv2.message_id=m.id AND pv2.choice=CAST(opt.key AS INTEGER) AND (mp.closed=1 OR (EXISTS(SELECT 1 FROM members pm WHERE pm.conversation_id=m.conversation_id AND pm.user_id=pv2.voter_id) AND NOT EXISTS(SELECT 1 FROM account_state WHERE user_id=pv2.voter_id)))) n FROM json_each(mp.options) opt ORDER BY CAST(opt.key AS INTEGER))),'[]')),
 'myChoice',COALESCE(pv.choice,-1),'closed',json(CASE WHEN mp.closed=1 THEN 'true' ELSE 'false' END),'canClose',json(CASE WHEN m.sender_id=? THEN 'true' ELSE 'false' END)
 ) ELSE '' END
 FROM messages m JOIN users u ON u.id=m.sender_id
 LEFT JOIN message_details d ON d.message_id=m.id
 LEFT JOIN messages parent ON parent.id=d.reply_to AND parent.conversation_id=m.conversation_id AND parent.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=?),0)
 LEFT JOIN users pu ON pu.id=parent.sender_id
 LEFT JOIN message_details pd ON pd.message_id=parent.id
 LEFT JOIN message_attachments f ON f.message_id=m.id
 LEFT JOIN message_attachments pf ON pf.message_id=parent.id
 LEFT JOIN message_ciphertexts e ON e.message_id=m.id
 LEFT JOIN game_invitation_messages gi ON gi.message_id=m.id
 LEFT JOIN game_rooms gr ON gr.id=gi.game_id AND gr.conversation_id=m.conversation_id
 LEFT JOIN game_room_options go ON go.game_id=gr.id
 LEFT JOIN game_players gm ON gm.game_id=gr.id AND gm.user_id=?
 LEFT JOIN message_polls mp ON mp.message_id=m.id
 LEFT JOIN poll_votes pv ON pv.message_id=m.id AND pv.voter_id=?`

type Reaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  int    `json:"mine"`
}
type scanner interface{ Scan(...any) error }

func scanMessage(row scanner) (Message, error) {
	var m Message
	var replyDeleted int64
	var reactions, attachment, gameInvite, poll string
	err := row.Scan(&m.ID, &m.SenderID, &m.SenderName, &m.Body, &m.CreatedAt, &m.ClientID, &m.ReplyTo, &m.ReplyBody, &m.ReplyName, &replyDeleted, &m.EditedAt, &m.DeletedAt, &reactions, &attachment, &m.Secure, &m.SenderDeviceID, &m.EncryptedBytes, &gameInvite, &m.Forwarded, &m.Pinned, &poll)
	if err != nil {
		return m, err
	}
	m.ReplyDeleted = replyDeleted > 0
	m.Reactions = []Reaction{}
	err = json.Unmarshal([]byte(reactions), &m.Reactions)
	if err == nil && attachment != "" {
		err = json.Unmarshal([]byte(attachment), &m.Attachment)
	}
	if err == nil && gameInvite != "" {
		err = json.Unmarshal([]byte(gameInvite), &m.GameInvite)
	}
	if err == nil && poll != "" {
		err = json.Unmarshal([]byte(poll), &m.Poll)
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
	if q != "" {
		secure, e := exists(r.Context(), a.db, "SELECT 1 FROM conversation_security WHERE conversation_id=?", id)
		if e != nil {
			a.internal(w, e)
			return
		}
		if secure {
			fail(w, 409, "encrypted_action_unavailable")
			return
		}
	}
	scope := " AND EXISTS (SELECT 1 FROM members x WHERE x.conversation_id=m.conversation_id AND x.user_id=? AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=x.conversation_id AND user_id=x.user_id),0))"
	if after != "" {
		n, e := strconv.ParseInt(after, 10, 64)
		if e != nil || n < 0 || r.URL.Query().Get("before") != "" || q != "" {
			fail(w, 400, "invalid_input")
			return
		}
		rows, err = a.db.QueryContext(r.Context(), messageSelect+" WHERE m.conversation_id=? AND m.id>?"+scope+" ORDER BY m.id ASC LIMIT 100", u.ID, u.ID, u.ID, u.ID, u.ID, id, n, u.ID)
	} else {
		rows, err = a.db.QueryContext(r.Context(), messageSelect+" WHERE m.conversation_id=? AND m.id<?"+scope+" AND (?='' OR (COALESCE(d.deleted_at,0)=0 AND (instr(lower(m.body),lower(?))>0 OR (f.content IS NOT NULL AND instr(lower(f.filename),lower(?))>0)))) ORDER BY m.id DESC LIMIT 100", u.ID, u.ID, u.ID, u.ID, u.ID, id, before, u.ID, q, q, q)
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
	Body      string `json:"body"`
	ClientID  string `json:"clientId"`
	ReplyTo   int64  `json:"replyTo,omitempty"`
	Forwarded bool   `json:"forwarded,omitempty"`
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
	if reserved, e := scheduledIDReserved(tx, id, u.ID, v.ClientID); e != nil {
		a.internal(w, e)
		return
	} else if reserved {
		fail(w, 409, "client_id_conflict")
		return
	}
	// An idempotent retry may arrive after an edit or deletion. Compare the original hash.
	var existing int64
	var original, current, previousFileHash, previousFileName, previousFileKind string
	var originalReply int64
	var originalForwarded, originalPoll bool
	err = tx.QueryRow(`SELECT m.id,COALESCE(d.original_hash,''),m.body,COALESCE(d.reply_to,0),COALESCE(f.digest,''),COALESCE(f.filename,''),COALESCE(f.kind,''),EXISTS(SELECT 1 FROM message_forwards fw WHERE fw.message_id=m.id),EXISTS(SELECT 1 FROM message_polls p WHERE p.message_id=m.id) FROM messages m LEFT JOIN message_details d ON d.message_id=m.id LEFT JOIN message_attachments f ON f.message_id=m.id WHERE m.conversation_id=? AND m.sender_id=? AND m.client_id=?`, id, u.ID, v.ClientID).Scan(&existing, &original, &current, &originalReply, &previousFileHash, &previousFileName, &previousFileKind, &originalForwarded, &originalPoll)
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
		if originalPoll || original != bodyHash(v.Body) || originalReply != v.ReplyTo || originalForwarded != v.Forwarded || fileConflict {
			fail(w, 409, "client_id_conflict")
			return
		}
	} else if checkRow(err) {
		if !a.allowDirectContact(w, r, tx, id, u.ID) {
			return
		}
		var parent any
		if v.ReplyTo != 0 {
			var ok int
			err = tx.QueryRow("SELECT 1 FROM messages m LEFT JOIN message_details d ON d.message_id=m.id WHERE m.id=? AND m.conversation_id=? AND COALESCE(d.deleted_at,0)=0 AND NOT EXISTS(SELECT 1 FROM game_invitation_messages gi WHERE gi.message_id=m.id) AND m.id>COALESCE((SELECT through FROM conversation_clears WHERE conversation_id=m.conversation_id AND user_id=?),0)", v.ReplyTo, id, u.ID).Scan(&ok)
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
		if e = syncMentions(tx, id, existing, v.Body); e != nil {
			a.internal(w, e)
			return
		}
		if v.Forwarded {
			if _, e = tx.Exec("INSERT INTO message_forwards(message_id) VALUES(?)", existing); e != nil {
				a.internal(w, e)
				return
			}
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
			if e = tx.QueryRow("SELECT COALESCE((SELECT quota_mib FROM user_quota_overrides WHERE user_id=?),user_quota_mib),server_quota_mib FROM server_settings WHERE id=1", u.ID).Scan(&userQuota, &serverQuota); e != nil {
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
	m, err := scanMessage(tx.QueryRow(messageSelect+" WHERE m.id=?", u.ID, u.ID, u.ID, u.ID, u.ID, existing))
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

type subscription struct {
	sync     chan struct{}
	presence chan struct{}
	typing   chan struct{}
}
type hub struct {
	mu   sync.Mutex
	subs map[string]map[*subscription]bool // false reserves a connection slot before acceptance
}

func newHub() *hub { return &hub{subs: make(map[string]map[*subscription]bool)} }
func (h *hub) add(user string) (*subscription, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs[user]) >= 8 {
		return nil, false
	}
	ch := &subscription{sync: make(chan struct{}, 1), presence: make(chan struct{}, 1), typing: make(chan struct{}, 1)}
	if h.subs[user] == nil {
		h.subs[user] = make(map[*subscription]bool)
	}
	h.subs[user][ch] = false
	return ch, true
}
func (h *hub) activate(user string, ch *subscription) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[user][ch]; !ok {
		return false
	}
	wasOnline := h.onlineLocked(user)
	h.subs[user][ch] = true
	return !wasOnline
}
func (h *hub) onlineLocked(user string) bool {
	for _, online := range h.subs[user] {
		if online {
			return true
		}
	}
	return false
}
func (h *hub) online(user string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.onlineLocked(user)
}
func (h *hub) remove(user string, ch *subscription) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	wasOnline := h.subs[user][ch]
	delete(h.subs[user], ch)
	if len(h.subs[user]) == 0 {
		delete(h.subs, user)
	}
	return wasOnline && !h.onlineLocked(user)
}
func (h *hub) notify(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		select {
		case ch.sync <- struct{}{}:
		default:
		}
	}
}
func (h *hub) notifyPresence(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, active := range h.subs[user] {
		if active {
			select {
			case ch.presence <- struct{}{}:
			default:
			}
		}
	}
}

// Only peers who currently share a conversation with this account receive a
// generic presence invalidation. The event deliberately contains no user ID.
func (a *App) notifyPresencePeers(user string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := a.db.QueryContext(ctx, `SELECT DISTINCT peer.user_id FROM members mine JOIN members peer ON peer.conversation_id=mine.conversation_id WHERE mine.user_id=? AND peer.user_id<>?`, user, user)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var peer string
		if rows.Scan(&peer) == nil {
			a.hub.notifyPresence(peer)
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
	defer func() {
		if a.hub.remove(u.ID, ch) {
			a.notifyPresencePeers(u.ID)
		}
	}()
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
	emit := func(kind string) bool {
		if !active() {
			_ = conn.Close(websocket.StatusPolicyViolation, "session expired")
			return false
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return wsjson.Write(c, conn, map[string]string{"type": kind}) == nil
	}
	if !active() {
		_ = conn.Close(websocket.StatusPolicyViolation, "session expired")
		return
	}
	firstOnline := a.hub.activate(u.ID, ch)
	if !emit("sync") {
		return
	}
	if firstOnline {
		a.notifyPresencePeers(u.ID)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch.sync:
			if !emit("sync") {
				return
			}
		case <-ch.typing:
			if !emit("typing") {
				return
			}
		case <-ch.presence:
			if !emit("presence") {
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
