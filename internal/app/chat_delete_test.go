package app

import (
	"fmt"
	"net/http"
	"testing"
)

func TestDeleteConversationScopes(t *testing.T) {
	a, h, owner, member, ou, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	outsider := p("/api/v1/register", credentials{Username: "outsider", Name: "Outsider", Password: "another example password", Token: read[map[string]any](t, r)["token"].(string)}, nil).cookie
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	oldInput := sendInput{Body: "old private content", ClientID: "delete-demo-msg-old1"}
	oldID := legacyFixtureMessage(t, a, h, route, member, oldInput.ClientID, oldInput.Body, 0)
	file := legacyFixtureFile(t, a, h, route, owner, "delete-demo-file-01", "", "old-private.txt", "application/octet-stream", "file", []byte("private file"))
	oldURL := route + "/attachments/" + file.Attachment.ID
	want(t, g(oldURL, member), 200)
	want(t, p(route+"/delete", map[string]string{"scope": "both"}, outsider), 404)
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, nil), 401)
	want(t, do(t, h, "POST", route+"/delete", map[string]string{"scope": "both"}, member, "https://wrong.invalid"), 403)
	// Only the member clears their history.
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, member), 200)
	if list := read[[]Chat](t, g("/api/v1/chats", member)); len(list) != 0 {
		t.Fatal("hidden chat still listed", list)
	}
	if list := read[[]Chat](t, g("/api/v1/chats?id="+id, member)); len(list) != 0 {
		t.Fatal("exact lookup exposed hidden chat")
	}
	for _, q := range []string{"", "?after=0", "?before=999999"} {
		if list := read[[]Message](t, g(route+"/messages"+q, member)); len(list) != 0 {
			t.Fatal("cleared history", list)
		}
	}
	want(t, g(route+"/messages?q=old", member), 409)
	want(t, g(oldURL, member), 404)
	want(t, g(oldURL, owner), 200)
	want(t, p(fmt.Sprintf("%s/messages/%d/action", route, oldID), map[string]string{"action": "delete"}, member), 404)
	want(t, p(route+"/messages", oldInput, member), 409)
	want(t, encryptedFixtureSend(t, a, h, route, member, "hidden-parent-00001", oldID), 400)
	if list := read[[]Message](t, g(route+"/messages", owner)); len(list) != 2 {
		t.Fatal("peer history changed", list)
	}
	// Explicitly opening resumes same conversation, not old content.
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{ou.ID}}, member)
	want(t, r, 200)
	if read[map[string]string](t, r)["id"] != id {
		t.Fatal("unexpected chat ID")
	}
	if list := read[[]Chat](t, g("/api/v1/chats", member)); len(list) != 1 || list[0].Preview != "" || list[0].LastMessageID != 0 || list[0].Unread != 0 {
		t.Fatal("reopen preview", list)
	}
	// New reply to hidden content must never expose the old reply or old filename.
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, member), 200)
	r = encryptedFixtureSend(t, a, h, route, owner, "delete-demo-msg-new1", file.ID)
	want(t, r, 200)
	if list := read[[]Message](t, g(route+"/messages", member)); len(list) != 1 || !list[0].Secure || list[0].Body != "" || list[0].ReplyBody != "" || list[0].ReplyName != "" || list[0].ReplyTo != file.ID {
		// Signed ciphertext binds the reply ID; the inaccessible quote content/name remain absent.
		t.Fatal("resurrection/quoted privacy", list)
	}
	if list := read[[]Chat](t, g("/api/v1/chats", member)); len(list) != 1 || list[0].PreviewKind != "encrypted" || list[0].Unread != 1 {
		t.Fatal("revive on message", list)
	}
	// Deleting both invalidates the entire original conversation and its replies/files.
	want(t, p(route+"/delete", map[string]string{"scope": "both"}, member), 200)
	for _, c := range []*http.Cookie{owner, member} {
		want(t, g(route+"/messages", c), 404)
		want(t, g(oldURL, c), 404)
		if len(read[[]Chat](t, g("/api/v1/chats", c))) != 0 {
			t.Fatal("chat still exists")
		}
	}
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM messages WHERE conversation_id=?", id).Scan(&count); err != nil || count != 0 {
		t.Fatal("messages not removed", err, count)
	}
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	if read[map[string]string](t, r)["id"] == id {
		t.Fatal("deleted chat reused")
	}
	// Group admins and members cannot delete everybody's group history.
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Test group", Members: []string{"member"}}, owner)
	want(t, r, 201)
	group := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	want(t, p(group+"/delete", map[string]string{"scope": "both"}, owner), 403)
	want(t, p(group+"/delete", map[string]string{"scope": "both"}, member), 403)
	want(t, p(group+"/delete", map[string]string{"scope": "self"}, member), 200)
	if list := read[[]Chat](t, g("/api/v1/chats?kind=group", member)); len(list) != 0 {
		t.Fatal("group not hidden")
	}
	want(t, encryptedFixtureSend(t, a, h, group, owner, "group-restored-0001", 0), 200)
	if list := read[[]Chat](t, g("/api/v1/chats?kind=group", member)); len(list) != 1 || list[0].PreviewKind != "encrypted" {
		t.Fatal("group didn't resume", list)
	}
}

func TestDeleteEncryptedConversationScopes(t *testing.T) {
	_, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	d1, d2 := "owner-device-00001", "member-device-0001"
	for i, c := range [](*http.Cookie){owner, member} {
		d := []string{d1, d2}[i]
		password := "another example password"
		if c == owner {
			password = "a good example password"
		}
		want(t, p("/api/v1/crypto/devices", map[string]any{"password": password, "id": d, "label": "Device", "encryption": testPublic(t), "signing": testPublic(t)}, c), 200)
	}
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}, Encrypted: true}, owner)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	input := map[string]any{"clientId": "cipher-delete-001", "senderDeviceId": d2, "envelope": testEnvelope(t, d1, d2)}
	r = p(route+"/encrypted", input, member)
	want(t, r, 200)
	old := read[Message](t, r)
	wire := fmt.Sprintf("%s/encrypted/%d", route, old.ID)
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, member), 200)
	want(t, g(wire, member), 404)
	want(t, g(wire, owner), 200)
	want(t, p(route+"/encrypted", input, member), 409)
	r = p(route+"/encrypted", map[string]any{"clientId": "cipher-delete-002", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2), "replyTo": old.ID}, owner)
	want(t, r, 200)
	newMsg := read[Message](t, r)
	// Reply ID remains in authenticated envelope metadata, but never includes old quoted data.
	list := read[[]Message](t, g(route+"/messages", member))
	if len(list) != 1 || list[0].ID != newMsg.ID || list[0].ReplyTo != old.ID || list[0].ReplyName != "" || list[0].ReplyBody != "" {
		t.Fatal(list)
	}
	want(t, p(route+"/delete", map[string]string{"scope": "both"}, member), 200)
	want(t, g(wire, owner), 404)
	want(t, g(fmt.Sprintf("%s/encrypted/%d", route, newMsg.ID), member), 404)
}
