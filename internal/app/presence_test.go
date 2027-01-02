package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestPresenceIsScopedAndMultiConnection(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult {
		r := do(t, h, "GET", path, nil, c, "")
		want(t, r, 200)
		return r
	}
	r := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	direct := read[map[string]string](t, r)["id"]
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Presence group", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	group := read[map[string]string](t, r)["id"]
	invite := p("/api/v1/invites", map[string]string{}, owner)
	outsider := p("/api/v1/register", credentials{Username: "outsider", Name: "Outsider", Password: "another long password", Token: read[map[string]any](t, invite)["token"].(string)}, nil)
	want(t, outsider, 200)
	outsiderUser := read[User](t, outsider)
	outsiderSub, _ := a.hub.add(outsiderUser.ID)
	a.hub.activate(outsiderUser.ID, outsiderSub)
	defer a.hub.remove(outsiderUser.ID, outsiderSub)
	srv := httptest.NewServer(h)
	defer srv.Close()
	dial := func(c *http.Cookie) *websocket.Conn {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		opts := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": []string{testOrigin}, "Cookie": []string{c.Name + "=" + c.Value}}, Host: "localhost:8080"}
		ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", opts)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]string
		if err = wsjson.Read(ctx, ws, &v); err != nil || v["type"] != "sync" {
			t.Fatalf("initial sync: %v %v", v, err)
		}
		return ws
	}
	waitEvent := func(ws *websocket.Conn, kind string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for {
			var v map[string]string
			if err := wsjson.Read(ctx, ws, &v); err != nil {
				t.Fatalf("wait %s: %v", kind, err)
			}
			if v["type"] == kind {
				if len(v) != 1 {
					t.Fatal("presence identity leak", v)
				}
				return
			}
		}
	}
	get := func(c *http.Cookie) map[string]chatPresenceState {
		return read[map[string]chatPresenceState](t, g("/api/v1/chats/presence?ids="+direct+","+group+"&memberChat="+group, c))
	}
	check := func(dn, gn, nids int) {
		t.Helper()
		x := get(owner)
		if x[direct].OnlineCount != dn || x[group].OnlineCount != gn || len(x[group].OnlineIDs) != nids || len(x[direct].OnlineIDs) != 0 {
			t.Fatal("unexpected presence", x)
		}
	}
	aconn := dial(owner)
	defer aconn.CloseNow()
	check(0, 1, 1)
	if n := len(get(outsider.cookie)); n != 0 {
		t.Fatal("unrelated account received data")
	}
	bconn := dial(member)
	defer bconn.CloseNow()
	waitEvent(aconn, "presence")
	check(1, 2, 2)
	rows := read[[]Chat](t, g("/api/v1/chats", owner))
	for _, c := range rows {
		if c.ID == direct && c.OnlineCount != 1 {
			t.Fatal("direct count")
		}
		if c.ID == group && c.OnlineCount != 2 {
			t.Fatal("group count")
		}
	}
	members := read[[]ChatMember](t, g("/api/v1/chats/"+group+"/members", owner))
	for _, m := range members {
		if !m.Online {
			t.Fatal("member offline", m.ID)
		}
	}
	second := dial(member)
	defer second.CloseNow()
	bconn.CloseNow()
	deadline := time.Now().Add(2 * time.Second)
	for {
		a.hub.mu.Lock()
		n := len(a.hub.subs[mu.ID])
		a.hub.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("socket not removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(1, 2, 2)
	second.CloseNow()
	waitEvent(aconn, "presence")
	check(0, 1, 1)
	select {
	case <-outsiderSub.presence:
		t.Fatal("global presence broadcast")
	default:
	}
	// A reservation that has not accepted/authenticated a WebSocket is not online.
	reserved, _ := a.hub.add(mu.ID)
	if a.hub.online(mu.ID) {
		t.Fatal("unaccepted socket online")
	}
	if a.hub.remove(mu.ID, reserved) {
		t.Fatal("unaccepted socket emitted offline")
	}
	if !a.hub.online(ou.ID) {
		t.Fatal("owner should still be online")
	}
}
