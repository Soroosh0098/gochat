package app

import (
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestMandatoryEncryptionPolicy(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	post := func(path string, value any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, value, c, testOrigin)
	}
	get := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	ids := []string{ou.ID, mu.ID}
	sort.Strings(ids)
	directKey := strings.Join(ids, ":")
	// Model a legacy database. Production migration runs before serving routes.
	for _, r := range []struct {
		id, kind string
		key      any
	}{{"legacy-direct", "direct", directKey}, {"legacy-group", "group", nil}, {"legacy-strict", "group", nil}} {
		if _, e := a.db.Exec("INSERT INTO conversations(id,kind,title,direct_key,created_at) VALUES(?,?,?,?,1)", r.id, r.kind, r.id, r.key); e != nil {
			t.Fatal(e)
		}
		if _, e := a.db.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES(?,?,'admin'),(?,?,'member')", r.id, ou.ID, r.id, mu.ID); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := a.db.Exec("INSERT INTO conversation_security VALUES('legacy-strict')"); e != nil {
		t.Fatal(e)
	}
	if _, e := a.db.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES('legacy-direct',?,'legacy-clear-msg-001','historical clear text',1)", ou.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := a.db.Exec("INSERT INTO scheduled_messages VALUES('legacy-direct',?,'legacy-schedule-001','held legacy draft',?,1)", ou.ID, time.Now().Add(24*time.Hour).UnixMilli()); e != nil {
		t.Fatal(e)
	}
	if _, e := a.db.Exec("INSERT INTO scheduled_message_receipts(conversation_id,user_id,client_id,body_hash,due_at,created_at,status) VALUES('legacy-direct',?,'legacy-schedule-001',?,?,1,'queued')", ou.ID, bodyHash("held legacy draft"), time.Now().Add(24*time.Hour).UnixMilli()); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if e := requireEncryptedConversations(a.db); e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e := a.db.QueryRow("SELECT count(*) FROM conversation_security").Scan(&count); e != nil || count != 3 {
		t.Fatal(count, e)
	}
	for _, id := range []string{"legacy-direct", "legacy-group", "legacy-strict"} {
		route := "/api/v1/chats/" + id
		want(t, get(route+"/devices", owner), 200)
		d := read[CryptoDirectory](t, get(route+"/devices", owner))
		if d.FirstContact != (id != "legacy-strict") {
			t.Fatal("incorrect trust policy", id, d.FirstContact)
		}
		want(t, post(route+"/messages", sendInput{Body: "plaintext forbidden", ClientID: "denied-clear-001"}, owner), 409)
		want(t, uploadTest(t, h, route+"/files", "legacy.txt", "file", "denied-file-0001", "", []byte("plaintext"), owner, testOrigin), 409)
	}
	r := get("/api/v1/chats/legacy-direct/messages", member)
	want(t, r, 200)
	history := read[[]Message](t, r)
	if len(history) != 1 || history[0].Body != "historical clear text" || history[0].Secure {
		t.Fatal(history)
	}
	if e := a.runScheduledMessages(t.Context(), time.Now().Add(48*time.Hour)); e != nil {
		t.Fatal(e)
	}
	var status, body string
	if e := a.db.QueryRow("SELECT r.status,s.body FROM scheduled_messages s JOIN scheduled_message_receipts r USING(conversation_id,user_id,client_id)").Scan(&status, &body); e != nil || status != "blocked" || body != "held legacy draft" {
		t.Fatal(status, body, e)
	}
	want(t, post("/api/v1/chats", map[string]any{"kind": "direct", "members": []string{mu.ID}, "encrypted": false}, owner), 409)
	r = post("/api/v1/chats", map[string]any{"kind": "direct", "members": []string{mu.ID}}, owner)
	want(t, r, 200)
	if read[map[string]string](t, r)["id"] != "legacy-direct" {
		t.Fatal("legacy direct not reused")
	}
	r = post("/api/v1/chats", map[string]any{"kind": "group", "title": "New encrypted group", "members": []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	if !read[CryptoDirectory](t, get("/api/v1/chats/"+id+"/devices", owner)).FirstContact {
		t.Fatal("group not automatic")
	}
	for _, d := range []struct {
		id, pw string
		c      *http.Cookie
	}{{"owner-automatic-device-01", "a good example password", owner}, {"peer-automatic-device-001", "another example password", member}} {
		want(t, post("/api/v1/crypto/devices", map[string]any{"id": d.id, "password": d.pw, "label": "Browser", "encryption": testPublic(t), "signing": testPublic(t)}, d.c), 200)
	}
	for _, id := range []string{"legacy-direct", "legacy-group"} {
		r = post("/api/v1/chats/"+id+"/encrypted", map[string]any{"clientId": "encrypted-after-upgrade-001", "senderDeviceId": "owner-automatic-device-01", "envelope": testEnvelope(t, "owner-automatic-device-01", "peer-automatic-device-001")}, owner)
		want(t, r, 200)
		m := read[Message](t, r)
		if !m.Secure || m.Body != "" {
			t.Fatal(m)
		}
	}
}
