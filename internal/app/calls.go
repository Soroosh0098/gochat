package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	callMaxParticipants = 4
	callMaxRooms        = 64
	callMaxInvitations  = 4
	callRingLifetime    = 45 * time.Second
	callHeartbeatLimit  = 35 * time.Second
	callLifetime        = 4 * time.Hour
	callQueueLifetime   = 30 * time.Second
	callMaxQueue        = 64
	callMaxQueueBytes   = 256 << 10
)

var callClientPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)
var callICESyntax = regexp.MustCompile(`^(stun|stuns|turn|turns):[A-Za-z0-9.:%_\[\]-]+(\?transport=(udp|tcp))?$`)

// Optional operator-provided ICE servers. No default public STUN service is
// used. TURN credentials are provided only to joined call participants and
// their enrolled browser/session; use dedicated, restricted relay credentials.
type callICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

func parseCallICE(raw string, turnSecret ...string) ([]callICEServer, error) {
	secret := ""
	if len(turnSecret) != 0 {
		secret = turnSecret[0]
	}
	if secret != "" && (len(secret) < 32 || len(secret) > 256) {
		return nil, errors.New("GOCHAT_TURN_SECRET must be 32–256 bytes")
	}
	out := []callICEServer{}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	bad := errors.New("invalid GOCHAT_ICE_SERVERS (expected bounded JSON STUN/TURN configuration)")
	if len(raw) > 8192 {
		return nil, bad
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&out) != nil || d.Decode(new(any)) != io.EOF || out == nil || len(out) > 4 {
		return nil, bad
	}
	for _, s := range out {
		if len(s.URLs) == 0 || len(s.URLs) > 4 || len(s.Username) > 256 || len(s.Credential) > 256 {
			return nil, bad
		}
		turn := false
		for _, u := range s.URLs {
			if len(u) > 255 || !callICESyntax.MatchString(u) {
				return nil, bad
			}
			if strings.HasPrefix(u, "turn:") || strings.HasPrefix(u, "turns:") {
				turn = true
			}
		}
		if turn {
			if secret != "" {
				// Shared-secret credentials are generated for the joined browser;
				// don't silently mix them with static relay passwords.
				if s.Username != "" || s.Credential != "" {
					return nil, bad
				}
			} else if s.Username == "" || s.Credential == "" {
				return nil, bad
			}
		}
		if !turn && (s.Username != "" || s.Credential != "") {
			return nil, bad
		}
	}
	return out, nil
}

type callService struct {
	mu         sync.Mutex
	rooms      map[string]*callRoom
	seq        uint64
	ice        []callICEServer
	turnSecret string
}
type callRoom struct {
	id, chat, kind, title, mode, caller string
	created                             time.Time
	peers                               map[string]*callPeer
}
type callPeer struct {
	id, name, status, client, session string
	seen                              time.Time
	queue                             []callEvent
	queueBytes                        int
	overflow                          bool
}
type callSignal struct {
	Type             string  `json:"type"`
	Generation       uint8   `json:"generation,omitempty"`
	SDP              string  `json:"sdp,omitempty"`
	Candidate        string  `json:"candidate,omitempty"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment string  `json:"usernameFragment,omitempty"`
}
type callEvent struct {
	Seq    uint64     `json:"seq"`
	Call   string     `json:"call"`
	From   string     `json:"from"`
	Signal callSignal `json:"signal"`
	at     time.Time
	size   int
}
type callPeerView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}
type callRoomView struct {
	ID         string         `json:"id"`
	Chat       string         `json:"chat"`
	Kind       string         `json:"kind"`
	Title      string         `json:"title"`
	Mode       string         `json:"mode"`
	Caller     string         `json:"caller"`
	Created    int64          `json:"created"`
	RingUntil  int64          `json:"ringUntil"`
	Peers      []callPeerView `json:"peers"`
	Mine       string         `json:"mine"`
	JoinedHere bool           `json:"joinedHere"`
}
type callPollView struct {
	Rooms  []callRoomView  `json:"rooms"`
	Events []callEvent     `json:"events"`
	ICE    []callICEServer `json:"iceServers"`
}
type callIdentity struct{ client, session string }
type callSnapshot struct {
	id, chat string
	sessions map[string]string
}
type callMembership struct {
	kind, title string
	members     map[string]string
}

func newCallService(ice []callICEServer, turnSecret ...string) *callService {
	s := &callService{rooms: make(map[string]*callRoom), ice: ice}
	if len(turnSecret) != 0 {
		s.turnSecret = turnSecret[0]
	}
	return s
}

// The coturn TURN REST authentication protocol requires HMAC-SHA1 and
// standard base64, not a password hash. The shared secret never leaves
// the application. Each joined user receives a scoped, expiring credential
// stable for the call's lifetime plus time for relay refreshes.
func (s *callService) iceFor(room *callRoom, user string) []callICEServer {
	if s.turnSecret == "" {
		return s.ice
	}
	out := make([]callICEServer, 0, len(s.ice))
	for _, config := range s.ice {
		for _, url := range config.URLs {
			if strings.HasPrefix(url, "turn:") || strings.HasPrefix(url, "turns:") {
				config.Username = strconv.FormatInt(room.created.Add(callLifetime+10*time.Minute).Unix(), 10) + ":" + room.id + ":" + user
				config.Credential = turnPassword(s.turnSecret, config.Username)
				break
			}
		}
		out = append(out, config)
	}
	return out
}

func turnPassword(secret, username string) string {
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(username))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Embedded TURN authenticates only the exact credential of an active
// joined call participant, never a merely invited or expired user.
func (s *callService) relayAuthorized(username string) bool {
	parts := strings.Split(username, ":")
	if len(parts) != 3 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[parts[1]]
	now := time.Now()
	if room == nil || now.Sub(room.created) > callLifetime || parts[0] != strconv.FormatInt(room.created.Add(callLifetime+10*time.Minute).Unix(), 10) {
		return false
	}
	p := room.peers[parts[2]]
	return p != nil && p.status == "joined" && p.session != "" && now.Sub(p.seen) <= callHeartbeatLimit
}

func (s *callService) sweep(now time.Time) {
	for id, room := range s.rooms {
		if now.Sub(room.created) > callLifetime {
			delete(s.rooms, id)
			continue
		}
		joined, pending := 0, 0
		for _, p := range room.peers {
			switch p.status {
			case "invited":
				if now.Sub(room.created) > callRingLifetime {
					p.status = "missed"
				} else {
					pending++
				}
			case "joined":
				// Lost signaling cannot be recovered silently: expire the peer,
				// and let the honest remaining clients close its DTLS connection.
				if p.overflow || now.Sub(p.seen) > callHeartbeatLimit ||
					(len(p.queue) > 0 && now.Sub(p.queue[0].at) > callQueueLifetime) {
					p.status = "left"
					clear(p.queue)
					p.queue = nil
					p.queueBytes = 0
					p.client = ""
					p.session = ""
				} else {
					joined++
				}
			}
		}
		if joined == 0 || (joined < 2 && pending == 0) {
			delete(s.rooms, id)
			continue
		}
		for _, p := range room.peers {
			n := p.queue[:0]
			p.queueBytes = 0
			for _, event := range p.queue {
				if sender := room.peers[event.From]; sender != nil && sender.status == "joined" {
					n = append(n, event)
					p.queueBytes += event.size
				}
			}
			clear(p.queue[len(n):])
			p.queue = n
		}
	}
}

func (a *App) callMaintenance(ctx context.Context) {
	defer a.bg.Done()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			a.calls.mu.Lock()
			clear(a.calls.rooms)
			a.calls.mu.Unlock()
			return
		case now := <-t.C:
			a.calls.mu.Lock()
			a.calls.sweep(now)
			a.calls.mu.Unlock()
		}
	}
}

func (a *App) callAllowed(w http.ResponseWriter) bool {
	if a.calls == nil || !a.encryptedTransportAllowed() {
		fail(w, 403, "call_secure_context_required")
		return false
	}
	return true
}
func (a *App) callRate(w http.ResponseWriter, user, class string, limit int) bool {
	if !a.limitKey("call:"+class+":"+user, limit, time.Minute) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "try_again")
		return false
	}
	return true
}
func (a *App) callMembers(ctx context.Context, chat string) (callMembership, error) {
	out := callMembership{members: make(map[string]string)}
	rows, e := a.db.QueryContext(ctx, `SELECT c.kind,c.title,u.id,u.name FROM conversations c JOIN members m ON m.conversation_id=c.id JOIN users u ON u.id=m.user_id WHERE c.id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=u.id)`, chat)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if e = rows.Scan(&out.kind, &out.title, &id, &name); e != nil {
			return out, e
		}
		out.members[id] = name
	}
	return out, rows.Err()
}
func (s *callService) snapshot(id, user string) (callSnapshot, bool) {
	room := s.rooms[id]
	if room == nil || room.peers[user] == nil {
		return callSnapshot{}, false
	}
	x := callSnapshot{id: id, chat: room.chat, sessions: make(map[string]string)}
	for uid, p := range room.peers {
		if p.status == "joined" {
			x.sessions[uid] = p.session
		}
	}
	return x, true
}

// Re-check access and active authentication of every joined peer before
// returning signaling or accepting a signal. A newly added conversation
// member is not automatically enrolled into the existing call.
func (a *App) refreshCall(ctx context.Context, id, user string) (bool, error) {
	s := a.calls
	s.mu.Lock()
	s.sweep(time.Now())
	snap, ok := s.snapshot(id, user)
	s.mu.Unlock()
	if !ok {
		return false, nil
	}
	blocked, e := directRestricted(ctx, a.db, snap.chat, user)
	if e != nil {
		return false, e
	}
	if blocked {
		s.mu.Lock()
		delete(s.rooms, id)
		s.mu.Unlock()
		return false, nil
	}
	m, e := a.callMembers(ctx, snap.chat)
	if e != nil {
		return false, e
	}
	active := map[string]bool{}
	for uid, hash := range snap.sessions {
		if _, ok := m.members[uid]; ok {
			yes, err := exists(ctx, a.db, `SELECT 1 FROM sessions WHERE token_hash=? AND user_id=? AND expires_at>? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=sessions.user_id)`, hash, uid, time.Now().Unix())
			if err != nil {
				return false, err
			}
			active[uid] = yes
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[id]
	if room == nil {
		return false, nil
	}
	for uid, p := range room.peers {
		name, member := m.members[uid]
		revoked := p.status == "joined" && snap.sessions[uid] != "" && snap.sessions[uid] == p.session && !active[uid]
		if !member || revoked {
			// Remove pending directed signaling involving a now unauthorized peer.
			for _, other := range room.peers {
				n := other.queue[:0]
				other.queueBytes = 0
				for _, event := range other.queue {
					if event.From != uid {
						n = append(n, event)
						other.queueBytes += event.size
					}
				}
				clear(other.queue[len(n):])
				other.queue = n
			}
			delete(room.peers, uid)
		} else {
			p.name = name
		}
	}
	s.sweep(time.Now())
	room = s.rooms[id]
	return room != nil && room.peers[user] != nil, nil
}
func callBound(p *callPeer, id callIdentity) bool {
	return p != nil && p.status == "joined" && p.client == id.client && p.session == id.session
}
func callPublic(r *callRoom, user string, id callIdentity) callRoomView {
	out := callRoomView{ID: r.id, Chat: r.chat, Kind: r.kind, Title: r.title, Mode: r.mode, Caller: r.caller,
		Created: r.created.UnixMilli(), RingUntil: r.created.Add(callRingLifetime).UnixMilli(), Peers: []callPeerView{}}
	if r.kind == "direct" {
		for uid, p := range r.peers {
			if uid != user {
				out.Title = p.name
				break
			}
		}
	}
	if p := r.peers[user]; p != nil {
		out.Mine = p.status
		out.JoinedHere = callBound(p, id)
	}
	for _, p := range r.peers {
		out.Peers = append(out.Peers, callPeerView{ID: p.id, Name: p.name, Status: p.status})
	}
	sort.Slice(out.Peers, func(i, j int) bool { return out.Peers[i].ID < out.Peers[j].ID })
	return out
}
func (s *callService) joinedElsewhere(user string) bool {
	for _, r := range s.rooms {
		if p := r.peers[user]; p != nil && p.status == "joined" {
			return true
		}
	}
	return false
}

func (a *App) createCall(w http.ResponseWriter, r *http.Request, u User, hash string) {
	if !a.callAllowed(w) || !a.callRate(w, u.ID, "create", 8) {
		return
	}
	var v struct {
		Client string `json:"client"`
		Mode   string `json:"mode"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !callClientPattern.MatchString(v.Client) || (v.Mode != "audio" && v.Mode != "video") {
		fail(w, 400, "invalid_input")
		return
	}
	id := r.PathValue("id")
	m, e := a.callMembers(r.Context(), id)
	if e != nil {
		fail(w, 500, "server_error")
		return
	}
	if _, ok := m.members[u.ID]; !ok {
		fail(w, 404, "not_found")
		return
	}
	if len(m.members) < 2 || len(m.members) > callMaxParticipants {
		fail(w, 409, "call_group_limit")
		return
	}
	callID, e := randomToken(18)
	if e != nil {
		fail(w, 500, "server_error")
		return
	}
	now := time.Now()
	s := a.calls
	s.mu.Lock()
	defer s.mu.Unlock()
	if !a.allowDirectContact(w, r, a.db, id, u.ID) {
		return
	}
	s.sweep(now)
	if len(s.rooms) >= callMaxRooms {
		fail(w, 429, "call_capacity")
		return
	}
	if s.joinedElsewhere(u.ID) {
		fail(w, 409, "call_busy")
		return
	}
	for _, room := range s.rooms {
		if room.chat == id {
			fail(w, 409, "call_exists")
			return
		}
	}
	peers := map[string]*callPeer{}
	for uid, name := range m.members {
		p := &callPeer{id: uid, name: name, status: "invited"}
		if uid == u.ID {
			p.status = "joined"
			p.client = v.Client
			p.session = hash
			p.seen = now
		} else {
			invited := 0
			for _, room := range s.rooms {
				if other := room.peers[uid]; other != nil && other.status == "invited" {
					invited++
				}
			}
			if s.joinedElsewhere(uid) || invited >= callMaxInvitations {
				p.status = "busy"
			}
		}
		peers[uid] = p
	}
	available := false
	for _, p := range peers {
		if p.status == "invited" {
			available = true
		}
	}
	if !available {
		fail(w, 409, "call_busy")
		return
	}
	room := &callRoom{id: callID, chat: id, kind: m.kind, title: m.title, mode: v.Mode, caller: u.ID, created: now, peers: peers}
	s.rooms[callID] = room
	reply(w, 201, callPublic(room, u.ID, callIdentity{v.Client, hash}))
}
func (a *App) callAction(w http.ResponseWriter, r *http.Request, u User, hash string) {
	if !a.callAllowed(w) || !a.callRate(w, u.ID, "action", 30) {
		return
	}
	var v struct {
		Client string `json:"client"`
		Action string `json:"action"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !callClientPattern.MatchString(v.Client) {
		fail(w, 400, "invalid_input")
		return
	}
	id := r.PathValue("call")
	ok, e := a.refreshCall(r.Context(), id, u.ID)
	if e != nil {
		fail(w, 500, "server_error")
		return
	}
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	s := a.calls
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweep(now)
	room := s.rooms[id]
	if room == nil || room.peers[u.ID] == nil {
		fail(w, 404, "not_found")
		return
	}
	p := room.peers[u.ID]
	identity := callIdentity{v.Client, hash}
	switch v.Action {
	case "accept":
		if callBound(p, identity) {
			reply(w, 200, callPublic(room, u.ID, identity))
			return
		}
		if p.status != "invited" || s.joinedElsewhere(u.ID) {
			fail(w, 409, "call_busy")
			return
		}
		p.status, p.client, p.session, p.seen = "joined", v.Client, hash, now
		reply(w, 200, callPublic(room, u.ID, identity))
	case "decline":
		if p.status != "invited" {
			fail(w, 409, "call_not_invited")
			return
		}
		p.status = "declined"
		s.sweep(now)
		reply(w, 200, map[string]bool{"ok": true})
	case "leave":
		if !callBound(p, identity) {
			fail(w, 403, "call_device_mismatch")
			return
		}
		p.status = "left"
		p.client = ""
		p.session = ""
		clear(p.queue)
		p.queue = nil
		p.queueBytes = 0
		for _, other := range room.peers {
			n := other.queue[:0]
			other.queueBytes = 0
			for _, event := range other.queue {
				if event.From != u.ID {
					n = append(n, event)
					other.queueBytes += event.size
				}
			}
			clear(other.queue[len(n):])
			other.queue = n
		}
		s.sweep(now)
		reply(w, 200, map[string]bool{"ok": true})
	default:
		fail(w, 400, "invalid_input")
	}
}
func validCallSignal(v callSignal) bool {
	if v.Generation > 2 {
		return false
	}
	switch v.Type {
	case "restart":
		return v.SDP == "" && v.Candidate == "" && v.SDPMid == nil && v.SDPMLineIndex == nil && v.UsernameFragment == ""
	case "offer", "answer":
		return len(v.SDP) > 3 && len(v.SDP) <= 48<<10 && strings.HasPrefix(v.SDP, "v=0") && v.Candidate == "" && v.SDPMid == nil && v.SDPMLineIndex == nil && v.UsernameFragment == ""
	case "candidate":
		return v.SDP == "" && len(v.Candidate) > 0 && len(v.Candidate) <= 2048 && strings.HasPrefix(v.Candidate, "candidate:") &&
			(v.SDPMid != nil || v.SDPMLineIndex != nil) && (v.SDPMid == nil || len(*v.SDPMid) <= 64) && (v.SDPMLineIndex == nil || *v.SDPMLineIndex <= 8) && len(v.UsernameFragment) <= 256
	default:
		return false
	}
}
func (a *App) postCallSignal(w http.ResponseWriter, r *http.Request, u User, hash string) {
	if !a.callAllowed(w) || !a.callRate(w, u.ID, "signal", 240) {
		return
	}
	var v struct {
		Client string     `json:"client"`
		To     string     `json:"to"`
		Signal callSignal `json:"signal"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !callClientPattern.MatchString(v.Client) || v.To == u.ID || !validCallSignal(v.Signal) {
		fail(w, 400, "invalid_input")
		return
	}
	id := r.PathValue("call")
	ok, e := a.refreshCall(r.Context(), id, u.ID)
	if e != nil {
		fail(w, 500, "server_error")
		return
	}
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	s := a.calls
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweep(now)
	room := s.rooms[id]
	if room == nil {
		fail(w, 404, "not_found")
		return
	}
	from, to := room.peers[u.ID], room.peers[v.To]
	if !callBound(from, callIdentity{v.Client, hash}) || to == nil || to.status != "joined" {
		fail(w, 403, "call_peer_unavailable")
		return
	}
	b, _ := json.Marshal(v.Signal)
	size := len(b)
	if len(to.queue) >= callMaxQueue || to.queueBytes+size > callMaxQueueBytes {
		to.overflow = true
		fail(w, 429, "call_signal_overflow")
		return
	}
	s.seq++
	to.queue = append(to.queue, callEvent{Seq: s.seq, Call: room.id, From: u.ID, Signal: v.Signal, at: now, size: size})
	to.queueBytes += size
	from.seen = now
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) pollCalls(w http.ResponseWriter, r *http.Request, u User, hash string) {
	if !a.callAllowed(w) || !a.callRate(w, u.ID, "poll", 240) {
		return
	}
	var v struct {
		Client string `json:"client"`
		After  uint64 `json:"after"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !callClientPattern.MatchString(v.Client) {
		fail(w, 400, "invalid_input")
		return
	}
	s := a.calls
	s.mu.Lock()
	s.sweep(time.Now())
	ids := []string{}
	for id, room := range s.rooms {
		if p := room.peers[u.ID]; p != nil && (p.status == "joined" || p.status == "invited") {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	for _, id := range ids {
		if _, e := a.refreshCall(r.Context(), id, u.ID); e != nil {
			fail(w, 500, "server_error")
			return
		}
	}
	out := callPollView{Rooms: []callRoomView{}, Events: []callEvent{}, ICE: []callICEServer{}}
	identity := callIdentity{v.Client, hash}
	s.mu.Lock()
	now := time.Now()
	s.sweep(now)
	for _, id := range ids {
		room := s.rooms[id]
		if room == nil {
			continue
		}
		p := room.peers[u.ID]
		if p == nil || (p.status != "joined" && p.status != "invited") {
			continue
		}
		out.Rooms = append(out.Rooms, callPublic(room, u.ID, identity))
		if !callBound(p, identity) {
			continue
		}
		p.seen = now
		n := p.queue[:0]
		p.queueBytes = 0
		for _, event := range p.queue {
			if event.Seq > v.After {
				n = append(n, event)
				p.queueBytes += event.size
				out.Events = append(out.Events, event)
			}
		}
		clear(p.queue[len(n):])
		p.queue = n
		if len(s.ice) > 0 {
			out.ICE = append(out.ICE, s.iceFor(room, u.ID)...)
		}
	}
	s.mu.Unlock()
	sort.Slice(out.Rooms, func(i, j int) bool { return out.Rooms[i].Created < out.Rooms[j].Created })
	sort.Slice(out.Events, func(i, j int) bool { return out.Events[i].Seq < out.Events[j].Seq })
	// Explicit no-store is also set by the application's /api handler.
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, out)
}

// Dedicated routes are attached inside Handler with existing origin, auth,
// rate and same-site session checks. The request payload is never logged.
func (a *App) registerCallRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/chats/{id}/call", a.auth(a.createCall))
	m.HandleFunc("POST /api/v1/calls/poll", a.auth(a.pollCalls))
	m.HandleFunc("POST /api/v1/calls/{call}/action", a.auth(a.callAction))
	m.HandleFunc("POST /api/v1/calls/{call}/signal", a.auth(a.postCallSignal))
}

// The server cannot remotely stop arbitrary malicious clients' WebRTC media,
// but removing a blocked direct room immediately drops signaling and causes
// honest clients to close the peer connection on the next poll.
func (a *App) endBlockedDirectCalls(user, target string) {
	if a.calls == nil {
		return
	}
	a.calls.mu.Lock()
	defer a.calls.mu.Unlock()
	for id, room := range a.calls.rooms {
		if room.kind == "direct" && room.peers[user] != nil && room.peers[target] != nil {
			delete(a.calls.rooms, id)
		}
	}
}
