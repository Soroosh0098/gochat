package app

import (
	"fmt"
	"net/http"
	"testing"
)

func TestMessageActionsAndGroupMembership(t *testing.T) {
	a, h := newTest(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}, nil)
	want(t, r, 200)
	owner := r.cookie
	createUser := func(name string) *http.Cookie {
		r := p("/api/v1/invites", map[string]string{}, owner)
		want(t, r, 201)
		token := read[map[string]any](t, r)["token"].(string)
		r = p("/api/v1/register", credentials{Username: name, Name: name, Password: "another example password", Token: token}, nil)
		want(t, r, 200)
		return r.cookie
	}
	bob, eve := createUser("bob"), createUser("eve")
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"bob"}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	messages := route + "/messages"
	input := sendInput{Body: "Original", ClientID: "example-client-id-001"}
	r = p(messages, input, owner)
	want(t, r, 200)
	first := read[Message](t, r)
	action := fmt.Sprintf("%s/%d/action", messages, first.ID)
	want(t, p(action, map[string]any{"action": "edit", "body": "intruder"}, bob), 403)
	want(t, p(action, map[string]any{"action": "react", "emoji": "👍", "active": true}, eve), 404)
	want(t, g(route+"/members", eve), 404)
	want(t, p(messages, sendInput{Body: "invalid", ClientID: "example-client-id-002", ReplyTo: 999}, bob), 400)
	// A reply preserves the parent ID, sender and live quote. Cross-conversation IDs are rejected.
	r = p(messages, sendInput{Body: "Reply", ClientID: "example-client-id-003", ReplyTo: first.ID}, bob)
	want(t, r, 200)
	replyMsg := read[Message](t, r)
	if replyMsg.ReplyTo != first.ID || replyMsg.ReplyBody != "Original" || replyMsg.ReplyName != "Owner" {
		t.Fatalf("bad reply: %+v", replyMsg)
	}
	r = p(action, map[string]any{"action": "react", "emoji": "👍", "active": true}, bob)
	want(t, r, 200)
	want(t, p(action, map[string]any{"action": "react", "emoji": "👍", "active": true}, bob), 200)
	rs := read[[]Message](t, g(messages, bob))
	if len(rs[0].Reactions) != 1 || rs[0].Reactions[0].Count != 1 || rs[0].Reactions[0].Mine != 1 {
		t.Fatal(rs)
	}
	rs = read[[]Message](t, g(messages, owner))
	if rs[0].Reactions[0].Mine != 0 {
		t.Fatal("reaction leaked mine state")
	}
	want(t, p(action, map[string]any{"action": "react", "emoji": "👍", "active": false}, bob), 200)
	r = p(action, map[string]any{"action": "edit", "body": "New text"}, owner)
	want(t, r, 200)
	if msg := read[Message](t, r); msg.Body != "New text" || msg.EditedAt == 0 {
		t.Fatal(msg)
	}
	rs = read[[]Message](t, g(messages, bob))
	if rs[1].ReplyBody != "New text" {
		t.Fatal("stale quote", rs)
	}
	want(t, p(messages, input, owner), 200)
	if n := len(read[[]Message](t, g(messages+"?q=NEW", bob))); n != 1 {
		t.Fatal("search count", n)
	}
	want(t, p(route+"/read", map[string]int64{"through": first.ID}, bob), 200)
	cs := read[[]Chat](t, g("/api/v1/chats", owner))
	if cs[0].ReadThrough != first.ID || cs[0].Revision < 1 {
		t.Fatal("read/revision", cs)
	}
	want(t, p(action, map[string]string{"action": "delete"}, owner), 200)
	want(t, p(action, map[string]string{"action": "delete"}, owner), 200)
	want(t, p(messages, input, owner), 200)
	rs = read[[]Message](t, g(messages, bob))
	if rs[0].Body != "" || rs[0].DeletedAt == 0 || !rs[1].ReplyDeleted || rs[1].ReplyBody != "" {
		t.Fatal("tombstone", rs)
	}
	if n := len(read[[]Message](t, g(messages+"?q=New", bob))); n != 0 {
		t.Fatal("deleted searchable")
	}
	var raw string
	if err := a.db.QueryRow("SELECT body FROM messages WHERE id=?", first.ID).Scan(&raw); err != nil || raw != "" {
		t.Fatalf("deleted body still in active row: %s %v", raw, err)
	}
	want(t, p(action, map[string]any{"action": "react", "emoji": "👍", "active": true}, bob), 409)
	want(t, p(route+"/members", map[string]string{"action": "add", "username": "eve"}, owner), 403)
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Team", Members: []string{"bob"}}, owner)
	want(t, r, 201)
	group := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	want(t, p(group+"/messages", sendInput{Body: "cross", ClientID: "example-client-id-005", ReplyTo: replyMsg.ID}, bob), 400)
	want(t, p(group+"/members", map[string]string{"action": "add", "username": "eve"}, bob), 403)
	want(t, p(group+"/members", map[string]string{"action": "add", "username": "eve"}, owner), 200)
	if n := len(read[[]ChatMember](t, g(group+"/members", eve))); n != 3 {
		t.Fatal("members", n)
	}
	want(t, p(group+"/messages", sendInput{Body: "group message", ClientID: "example-client-id-006"}, eve), 200)
	want(t, p(group+"/members", map[string]string{"action": "remove", "username": "eve"}, owner), 200)
	want(t, g(group+"/messages", eve), 404)
	want(t, p(group+"/messages", sendInput{Body: "not allowed", ClientID: "example-client-id-007"}, eve), 404)
	want(t, g(group+"/members", eve), 404)
	want(t, p(group+"/members", map[string]string{"action": "remove", "username": "owner"}, owner), 400)
}

func TestLegacyMessageUpgrade(t *testing.T) {
	a, h := newTest(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	r := p("/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}, nil)
	want(t, r, 200)
	owner := r.cookie
	u := read[User](t, r)
	// Simulate 0.1.0 rows, then restart with additive migrations.
	if _, e := a.db.Exec("INSERT INTO conversations(id,kind,title,created_at) VALUES('legacy','group','Legacy',1)"); e != nil {
		t.Fatal(e)
	}
	if _, e := a.db.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES('legacy',?,'admin')", u.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := a.db.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES('legacy',?,'legacy-client-id-001','legacy',1)", u.ID); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"DROP TABLE message_reactions", "DROP TABLE message_details", "DROP TABLE conversation_revisions"} {
		if _, e := a.db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	cfg := a.cfg
	a.Close()
	upgraded, e := Open(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer upgraded.Close()
	h = upgraded.Handler(nil)
	r = do(t, h, "GET", "/api/v1/chats/legacy/messages", nil, owner, "")
	want(t, r, 200)
	msgs := read[[]Message](t, r)
	if len(msgs) != 1 || msgs[0].Body != "legacy" {
		t.Fatal(msgs)
	}
	id := msgs[0].ID
	want(t, p(fmt.Sprintf("/api/v1/chats/legacy/messages/%d/action", id), map[string]string{"action": "edit", "body": "updated"}, owner), 200)
	want(t, p("/api/v1/chats/legacy/messages", sendInput{Body: "legacy", ClientID: "legacy-client-id-001"}, owner), 200)
}
