package app

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestMessagingExperience(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	r = p(route+"/messages", sendInput{Body: "forwarded copy", ClientID: "forward-test-00001", Forwarded: true}, owner)
	want(t, r, 200)
	msg := read[Message](t, r)
	if !msg.Forwarded {
		t.Fatal(msg)
	}
	want(t, p(route+"/messages", sendInput{Body: "forwarded copy", ClientID: "forward-test-00001", Forwarded: false}, owner), 409)
	c := read[[]Chat](t, g("/api/v1/chats", member))
	if c[0].FirstUnread != msg.ID || !c[0].CanPin {
		t.Fatal(c)
	}
	act := fmt.Sprintf("%s/messages/%d/action", route, msg.ID)
	want(t, p(act, map[string]any{"action": "pin", "active": true}, member), 200)
	pins := read[[]Message](t, g(route+"/pins", owner))
	if len(pins) != 1 || !pins[0].Pinned || !pins[0].Forwarded {
		t.Fatal(pins)
	}
	c = read[[]Chat](t, g("/api/v1/chats", owner))
	if c[0].PinnedCount != 1 {
		t.Fatal(c)
	}
	want(t, p(route+"/typing", map[string]bool{"active": true}, member), 200)
	typed := read[[]map[string]any](t, g(route+"/typing", owner))
	if len(typed) != 1 || typed[0]["name"] == "" {
		t.Fatal(typed)
	}
	if len(read[[]map[string]any](t, g(route+"/typing", member))) != 0 {
		t.Fatal("own typing was exposed")
	}
	a.typingMu.Lock()
	for u := range a.typing[id] {
		a.typing[id][u] = time.Now().Add(-time.Second)
	}
	a.typingMu.Unlock()
	if len(read[[]map[string]any](t, g(route+"/typing", owner))) != 0 {
		t.Fatal("typing did not expire")
	}
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, member), 200)
	if len(read[[]Message](t, g(route+"/pins", member))) != 0 {
		t.Fatal("cleared pin visible")
	}
	if len(read[[]Message](t, g(route+"/pins", owner))) != 1 {
		t.Fatal("peer pin unexpectedly cleared")
	}
	want(t, p(act, map[string]any{"action": "delete"}, owner), 200)
	if len(read[[]Message](t, g(route+"/pins", member))) != 0 {
		t.Fatal("deleted pin visible")
	}
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Test group", Members: []string{"member"}}, owner)
	want(t, r, 201)
	group := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	r = p(group+"/messages", sendInput{Body: "group text", ClientID: "group-pin-test-0001"}, owner)
	want(t, r, 200)
	mid := read[Message](t, r).ID
	want(t, p(fmt.Sprintf("%s/messages/%d/action", group, mid), map[string]any{"action": "pin", "active": true}, member), 403)
	want(t, p(fmt.Sprintf("%s/messages/%d/action", group, mid), map[string]any{"action": "pin", "active": true}, owner), 200)
	want(t, g(group+"/pins", nil), 401)
}
