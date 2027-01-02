package app

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const callTestClientA = "device-caller-00000001"
const callTestClientB = "device-bob-00000000001"
const callTestClientC = "device-eve-00000000001"

func callTestAccount(t *testing.T, h http.Handler, owner *http.Cookie, username string) (*http.Cookie, User) {
	t.Helper()
	r := do(t, h, "POST", "/api/v1/invites", map[string]string{}, owner, testOrigin)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	r = do(t, h, "POST", "/api/v1/register", credentials{Username: username, Name: username, Password: "long example password 123", Token: token}, nil, testOrigin)
	want(t, r, 200)
	return r.cookie, read[User](t, do(t, h, "GET", "/api/v1/me", nil, r.cookie, ""))
}
func callTestSetup(t *testing.T) (*App, http.Handler, *http.Cookie, *http.Cookie, User, *http.Cookie, User) {
	t.Helper()
	a, h := newTest(t)
	r := do(t, h, "POST", "/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "long example password 123", Token: testSecret}, nil, testOrigin)
	want(t, r, 200)
	owner := r.cookie
	b, bob := callTestAccount(t, h, owner, "bob")
	c, eve := callTestAccount(t, h, owner, "eve")
	return a, h, owner, b, bob, c, eve
}
func callTestPost(t *testing.T, h http.Handler, path string, c *http.Cookie, v any, status int) requestResult {
	t.Helper()
	r := do(t, h, "POST", path, v, c, testOrigin)
	want(t, r, status)
	return r
}
func TestCallsScopedAndBound(t *testing.T) {
	t.Setenv("GOCHAT_ICE_SERVERS", `[{"urls":["turn:relay.example.test:3478"],"username":"call-user","credential":"call-only-secret"}]`)
	a, h, owner, bob, bobUser, eve, eveUser := callTestSetup(t)
	group := callTestPost(t, h, "/api/v1/chats", owner, chatInput{Encrypted: true, Kind: "direct", Members: []string{"bob"}}, 201)
	chat := read[map[string]string](t, group)["id"]
	start := "/api/v1/chats/" + chat + "/call"
	callTestPost(t, h, start, eve, map[string]string{"client": callTestClientC, "mode": "audio"}, 404)
	callTestPost(t, h, start, owner, map[string]string{"client": "invalid", "mode": "video"}, 400)
	want(t, do(t, h, "POST", start, map[string]string{"client": callTestClientA, "mode": "audio"}, owner, "https://outside.invalid"), 403)
	r := callTestPost(t, h, start, owner, map[string]string{"client": callTestClientA, "mode": "video"}, 201)
	room := read[callRoomView](t, r)
	if len(room.Peers) != 2 || room.Mine != "joined" || !room.JoinedHere || room.Title != "bob" {
		t.Fatal(room)
	}
	path := "/api/v1/calls/" + room.ID
	poll := func(c *http.Cookie, client string, after uint64) callPollView {
		return read[callPollView](t, callTestPost(t, h, "/api/v1/calls/poll", c, map[string]any{"client": client, "after": after}, 200))
	}
	if v := poll(eve, callTestClientC, 0); len(v.Rooms) != 0 || len(v.Events) != 0 || len(v.ICE) != 0 {
		t.Fatal("outsider got room or credentials")
	}
	if v := poll(bob, callTestClientB, 0); len(v.Rooms) != 1 || v.Rooms[0].Mine != "invited" || len(v.ICE) != 0 {
		t.Fatal("invitation leaked credentials")
	}
	if v := poll(owner, callTestClientA, 0); len(v.ICE) != 1 || v.ICE[0].Credential != "call-only-secret" {
		t.Fatal("joined ICE missing")
	}
	if v := poll(owner, callTestClientC, 0); len(v.ICE) != 0 || v.Rooms[0].JoinedHere {
		t.Fatal("different tab got credentials")
	}
	signal := map[string]any{"client": callTestClientA, "to": bobUser.ID, "signal": map[string]string{"type": "offer", "sdp": "v=0\r\nexample"}}
	callTestPost(t, h, path+"/signal", owner, signal, 403)
	callTestPost(t, h, path+"/action", eve, map[string]string{"client": callTestClientC, "action": "accept"}, 404)
	callTestPost(t, h, path+"/action", bob, map[string]string{"client": callTestClientB, "action": "accept"}, 200)
	callTestPost(t, h, path+"/action", bob, map[string]string{"client": callTestClientC, "action": "leave"}, 403)
	signal["to"] = eveUser.ID
	callTestPost(t, h, path+"/signal", owner, signal, 403)
	signal["to"] = bobUser.ID
	callTestPost(t, h, path+"/signal", owner, signal, 200)
	if v := poll(owner, callTestClientA, 0); len(v.Events) != 0 {
		t.Fatal("signal echoed")
	}
	if v := poll(bob, callTestClientC, 0); len(v.Events) != 0 || len(v.ICE) != 0 {
		t.Fatal("wrong client sees signal")
	}
	v := poll(bob, callTestClientB, 0)
	if len(v.Events) != 1 || v.Events[0].Signal.Type != "offer" || v.Events[0].Call != room.ID || len(v.ICE) != 1 {
		t.Fatal("signal missing")
	}
	seq := v.Events[0].Seq
	if v = poll(bob, callTestClientB, 0); len(v.Events) != 1 {
		t.Fatal("unacknowledged signal lost")
	}
	if v = poll(bob, callTestClientB, seq); len(v.Events) != 0 {
		t.Fatal("acknowledged signal persisted")
	}
	// Revocation is observed by the recipient's next authenticated poll.
	callTestPost(t, h, "/api/v1/logout", bob, map[string]string{}, 200)
	if v = poll(owner, callTestClientA, 0); len(v.Rooms) != 0 {
		t.Fatal("revoked session remained in direct call")
	}
	a.calls.mu.Lock()
	left := len(a.calls.rooms)
	a.calls.mu.Unlock()
	if left != 0 {
		t.Fatal("expired call retained")
	}
}
func TestCallsGroupRemovalAndNoNewEnrollment(t *testing.T) {
	a, h, owner, bob, bobUser, eve, eveUser := callTestSetup(t)
	dave, daveUser := callTestAccount(t, h, owner, "dave")
	group := callTestPost(t, h, "/api/v1/chats", owner, chatInput{Encrypted: true, Kind: "group", Title: "Team", Members: []string{"bob", "eve"}}, 201)
	chat := read[map[string]string](t, group)["id"]
	r := callTestPost(t, h, "/api/v1/chats/"+chat+"/call", owner, map[string]string{"client": callTestClientA, "mode": "audio"}, 201)
	room := read[callRoomView](t, r)
	path := "/api/v1/calls/" + room.ID
	for _, p := range []struct {
		c  *http.Cookie
		id string
	}{{bob, callTestClientB}, {eve, callTestClientC}} {
		callTestPost(t, h, path+"/action", p.c, map[string]string{"client": p.id, "action": "accept"}, 200)
	}
	sig := func(to string) map[string]any {
		return map[string]any{"client": callTestClientA, "to": to, "signal": map[string]any{"type": "candidate", "candidate": "candidate:1 1 UDP 1 1.1.1.1 123 typ host", "sdpMid": "0"}}
	}
	callTestPost(t, h, path+"/signal", owner, sig(eveUser.ID), 200)
	callTestPost(t, h, "/api/v1/chats/"+chat+"/members", owner, map[string]string{"action": "remove", "username": "eve"}, 200)
	callTestPost(t, h, path+"/signal", owner, sig(eveUser.ID), 403)
	r = callTestPost(t, h, "/api/v1/calls/poll", eve, map[string]any{"client": callTestClientC, "after": 0}, 200)
	if v := read[callPollView](t, r); len(v.Rooms) != 0 || len(v.Events) != 0 || len(v.ICE) != 0 {
		t.Fatal("removed member has access")
	}
	callTestPost(t, h, path+"/signal", owner, sig(bobUser.ID), 200)
	callTestPost(t, h, "/api/v1/chats/"+chat+"/members", owner, map[string]string{"action": "add", "username": "dave"}, 200)
	callTestPost(t, h, path+"/action", dave, map[string]string{"client": callTestClientC, "action": "accept"}, 404)
	callTestPost(t, h, path+"/signal", owner, sig(daveUser.ID), 403)
	// Expiring a room purges queued SDP/ICE from memory, not merely view.
	a.calls.mu.Lock()
	a.calls.rooms[room.ID].created = time.Now().Add(-callLifetime - time.Second)
	a.calls.sweep(time.Now())
	left := len(a.calls.rooms)
	a.calls.mu.Unlock()
	if left != 0 {
		t.Fatal("expired room retained")
	}
}
func TestCallsValidationAndExpiry(t *testing.T) {
	for _, bad := range []string{"null", "{", `[{"urls":["https://bad"]}]`, `[{"urls":["turn:bad"]}]`, `[{"urls":["stun:bad"],"username":"leaks","credential":"bad"}]`, `[{"urls":["stun:bad"],"evil":"unknown"}]`} {
		if _, e := parseCallICE(bad); e == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	for _, good := range []string{"", `[]`, `[{"urls":["stun:stun.example.test:3478"]}]`, `[{"urls":["turns:[::1]:5349?transport=tcp"],"username":"dedicated","credential":"test"}]`} {
		if _, e := parseCallICE(good); e != nil {
			t.Fatal("valid ICE configuration rejected", e)
		}
	}
	if !validCallSignal(callSignal{Type: "restart", Generation: 1}) || !validCallSignal(callSignal{Type: "offer", Generation: 2, SDP: "v=0\r\nrestart"}) ||
		validCallSignal(callSignal{Type: "restart", Generation: 3}) || validCallSignal(callSignal{Type: "restart", SDP: "v=0\r\nnot empty"}) {
		t.Fatal("invalid ICE recovery generation validation")
	}
	if validCallSignal(callSignal{Type: "offer", SDP: "v=0" + strings.Repeat("x", 49<<10)}) || validCallSignal(callSignal{Type: "answer", SDP: "not SDP"}) || validCallSignal(callSignal{Type: "candidate", Candidate: "candidate:1"}) {
		t.Fatal("invalid signaling accepted")
	}
	now := time.Now()
	s := newCallService(nil)
	s.rooms["stale"] = &callRoom{created: now.Add(-time.Minute), peers: map[string]*callPeer{"one": {status: "joined", seen: now.Add(-callHeartbeatLimit - time.Second)}, "two": {status: "invited"}}}
	s.sweep(now)
	if len(s.rooms) != 0 {
		t.Fatal("stale invitation/call did not expire")
	}
}

func TestCallsQueueAndGroupLimit(t *testing.T) {
	a, h, owner, bob, bobUser, _, _ := callTestSetup(t)
	group := callTestPost(t, h, "/api/v1/chats", owner, chatInput{Encrypted: true, Kind: "direct", Members: []string{"bob"}}, 201)
	chat := read[map[string]string](t, group)["id"]
	r := callTestPost(t, h, "/api/v1/chats/"+chat+"/call", owner, map[string]string{"client": callTestClientA, "mode": "audio"}, 201)
	room := read[callRoomView](t, r)
	path := "/api/v1/calls/" + room.ID
	callTestPost(t, h, path+"/action", bob, map[string]string{"client": callTestClientB, "action": "accept"}, 200)
	signal := map[string]any{"client": callTestClientA, "to": bobUser.ID, "signal": map[string]string{"type": "offer", "sdp": "v=0" + strings.Repeat("x", 47<<10)}}
	for i := 0; i < 5; i++ {
		callTestPost(t, h, path+"/signal", owner, signal, 200)
	}
	callTestPost(t, h, path+"/signal", owner, signal, 429)
	a.calls.mu.Lock()
	p := a.calls.rooms[room.ID].peers[bobUser.ID]
	bounded := p.queueBytes <= callMaxQueueBytes && len(p.queue) <= callMaxQueue && p.overflow
	a.calls.sweep(time.Now())
	left := len(a.calls.rooms)
	a.calls.mu.Unlock()
	if !bounded {
		t.Fatal("unbounded queue")
	}
	if left != 0 {
		t.Fatal("overloaded call retained")
	}
	_, _ = callTestAccount(t, h, owner, "dave")
	_, _ = callTestAccount(t, h, owner, "faye")
	r = callTestPost(t, h, "/api/v1/chats", owner, chatInput{Encrypted: true, Kind: "group", Title: "Too big", Members: []string{"bob", "eve", "dave", "faye"}}, 201)
	chat = read[map[string]string](t, r)["id"]
	callTestPost(t, h, "/api/v1/chats/"+chat+"/call", owner, map[string]string{"client": callTestClientA, "mode": "audio"}, 409)
}

func TestCallTemporaryRelayCredentials(t *testing.T) {
	secret := strings.Repeat("x", 48)
	t.Setenv("GOCHAT_TURN_SECRET", secret)
	t.Setenv("GOCHAT_ICE_SERVERS", `[{"urls":["stun:relay.example.test:3478"]},{"urls":["turn:relay.example.test:3478"]}]`)
	_, h, owner, bob, _, eve, _ := callTestSetup(t)
	group := callTestPost(t, h, "/api/v1/chats", owner, chatInput{Encrypted: true, Kind: "direct", Members: []string{"bob"}}, 201)
	chat := read[map[string]string](t, group)["id"]
	room := read[callRoomView](t, callTestPost(t, h, "/api/v1/chats/"+chat+"/call", owner, map[string]string{"client": callTestClientA, "mode": "audio"}, 201))
	poll := func(c *http.Cookie, client string) callPollView {
		return read[callPollView](t, callTestPost(t, h, "/api/v1/calls/poll", c, map[string]any{"client": client, "after": 0}, 200))
	}
	if len(poll(eve, callTestClientC).ICE) != 0 || len(poll(bob, callTestClientB).ICE) != 0 {
		t.Fatal("temporary credential leaked before join")
	}
	caller := poll(owner, callTestClientA).ICE
	if len(caller) != 2 || caller[0].Username != "" || caller[0].Credential != "" {
		t.Fatal("STUN config must have no credential", caller)
	}
	relay := caller[1]
	if relay.Username == "" || relay.Credential == "" || relay.Credential == secret || relay.Username == secret {
		t.Fatal("missing or exposed TURN credential")
	}
	exp, err := strconv.ParseInt(strings.Split(relay.Username, ":")[0], 10, 64)
	if err != nil || exp < time.Now().Add(callLifetime).Unix() || exp > time.Now().Add(callLifetime+11*time.Minute).Unix() {
		t.Fatal("invalid temporary credential expiry", exp)
	}
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(relay.Username))
	if relay.Credential != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("credential is not the TURN REST HMAC")
	}
	if again := poll(owner, callTestClientA).ICE[1]; again.Username != relay.Username || again.Credential != relay.Credential {
		t.Fatal("credential changed during same call")
	}
	callTestPost(t, h, "/api/v1/calls/"+room.ID+"/action", bob, map[string]string{"client": callTestClientB, "action": "accept"}, 200)
	if other := poll(bob, callTestClientB).ICE[1]; other.Username == relay.Username || other.Credential == relay.Credential {
		t.Fatal("joined users must have distinct credentials")
	}
	if len(poll(owner, callTestClientC).ICE) != 0 {
		t.Fatal("unbound tab got temporary credential")
	}
	if _, err := parseCallICE(`[{"urls":["turn:relay.example.test:3478"],"username":"static","credential":"static"}]`, secret); err == nil {
		t.Fatal("mixed static and shared-secret auth accepted")
	}
	if _, err := parseCallICE(`[{"urls":["turn:relay.example.test:3478"]}]`, "short"); err == nil {
		t.Fatal("short shared secret accepted")
	}
}
