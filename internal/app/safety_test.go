package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSafetyModerationAndBlocking(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	chat := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + chat
	r = p(route+"/messages", sendInput{Body: "private report source", ClientID: "moderate-msg-000001"}, owner)
	want(t, r, 200)
	m := read[Message](t, r)
	// Mute affects only this viewer; unread and live history are not deleted.
	want(t, p(route+"/safety", map[string]string{"action": "notifications-none"}, member), 200)
	if !read[ChatSafety](t, g(route+"/safety", member)).Muted || read[ChatSafety](t, g(route+"/safety", owner)).Muted {
		t.Fatal("mute scope")
	}
	c := read[[]Chat](t, g("/api/v1/chats", member))
	if len(c) != 1 || c[0].Preferences.Notifications != "none" || c[0].Unread != 1 {
		t.Fatal(c)
	}
	// A report must be consented and fixed metadata, never arbitrary plaintext.
	input := map[string]any{"messageId": m.ID, "category": "harassment", "confirm": false}
	want(t, p(route+"/reports", input, member), 400)
	input["confirm"] = true
	input["body"] = "private report source"
	want(t, p(route+"/reports", input, member), 400)
	delete(input, "body")
	r = p(route+"/reports", input, member)
	want(t, r, 201)
	report := read[map[string]int64](t, r)["id"]
	want(t, p(route+"/reports", input, member), 409)
	want(t, g("/api/v1/admin/reports", member), 403)
	r = g("/api/v1/admin/reports", owner)
	want(t, r, 200)
	if strings.Contains(string(r.body), "private report source") {
		t.Fatal("message body exposed")
	}
	list := read[[]ModerationReport](t, r)
	if len(list) != 1 || list[0].TargetID != ou.ID || list[0].Status != "open" {
		t.Fatal(list)
	}
	action := fmt.Sprintf("/api/v1/admin/reports/%d/action", report)
	want(t, p(action, map[string]any{"action": "review", "confirm": false}, owner), 400)
	want(t, p(action, map[string]any{"action": "review", "confirm": true}, owner), 200)
	want(t, p(action, map[string]any{"action": "resolve", "confirm": true}, owner), 200)
	want(t, g("/api/v1/me", owner), 200) // reports never auto-disable
	want(t, p(action, map[string]any{"action": "reopen", "confirm": true}, owner), 200)
	// Blocking is explicit, symmetric for direct contact, and applies across plain/encrypted direct rooms.
	want(t, p(route+"/safety", map[string]string{"action": "block"}, member), 400)
	want(t, p(route+"/safety", map[string]any{"action": "block", "confirm": true}, member), 200)
	s := read[ChatSafety](t, g(route+"/safety", member))
	if !s.BlockedByMe || !s.DirectRestricted || !s.Muted {
		t.Fatal(s)
	}
	s = read[ChatSafety](t, g(route+"/safety", owner))
	if s.BlockedByMe || !s.DirectRestricted {
		t.Fatal(s)
	}
	for _, c := range []*http.Cookie{owner, member} {
		want(t, p(route+"/messages", sendInput{Body: "must not arrive", ClientID: "blocked-msg-000001"}, c), 403)
		want(t, p(route+"/typing", map[string]bool{"active": true}, c), 403)
	}
	want(t, uploadTest(t, h, route+"/files", "blocked.txt", "file", "blocked-file-00001", "", []byte("x"), owner, testOrigin), 403)
	want(t, p(route+"/games", map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner), 403)
	want(t, p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}, Encrypted: true}, owner), 403)
	msgs := read[[]Message](t, g(route+"/messages", member))
	if len(msgs) != 1 || msgs[0].Body != "private report source" {
		t.Fatal(msgs)
	}
	// Group participation remains visible, intentionally separate from direct blocks.
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Shared group", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	group := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	want(t, p(group+"/messages", sendInput{Body: "group message", ClientID: "group-msg-00000001"}, owner), 200)
	want(t, p(group+"/safety", map[string]any{"action": "block", "confirm": true}, member), 400)
	blocks := read[[]BlockedUser](t, g("/api/v1/safety/blocked", member))
	if len(blocks) != 1 || blocks[0].ID != ou.ID {
		t.Fatal(blocks)
	}
	want(t, p("/api/v1/safety/blocked/"+ou.ID+"/remove", map[string]bool{"confirm": true}, member), 200)
	want(t, p(route+"/messages", sendInput{Body: "contact restored", ClientID: "unblock-msg-000001"}, owner), 200)
	var reports int
	if e := a.db.QueryRow("SELECT count(*) FROM moderation_reports").Scan(&reports); e != nil || reports != 1 {
		t.Fatal(reports, e)
	}
}
func TestPerUserQuotaAndEncryptedReport(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	quota := "/api/v1/admin/users/" + mu.ID + "/quota"
	want(t, p(quota, map[string]any{"quotaMiB": 12, "confirm": true}, member), 403)
	want(t, p(quota, map[string]any{"quotaMiB": 12, "confirm": true}, owner), 200)
	rows := read[[]AdminUser](t, g("/api/v1/admin/users?q=member", owner))
	if len(rows) != 1 || rows[0].EffectiveQuotaMiB != 12 || rows[0].QuotaOverrideMiB != 12 {
		t.Fatal(rows)
	}
	r = uploadTest(t, h, route+"/files", "member.txt", "file", "quota-member-00001", "", []byte("small"), member, testOrigin)
	want(t, r, 200)
	id := read[Message](t, r).ID
	if _, e := a.db.Exec("UPDATE message_attachments SET size=? WHERE message_id=?", maxFileSize, id); e != nil {
		t.Fatal(e)
	}
	want(t, uploadTest(t, h, route+"/files", "blocked.txt", "file", "quota-member-00002", "", []byte("x"), member, testOrigin), 413)
	want(t, uploadTest(t, h, route+"/files", "owner.txt", "file", "quota-owner-000001", "", []byte("x"), owner, testOrigin), 200)
	// Overrides do not remove existing payloads and still respect global policy.
	want(t, p(quota, map[string]any{"quotaMiB": 0, "confirm": true}, owner), 200)
	want(t, uploadTest(t, h, route+"/files", "allowed.txt", "file", "quota-member-00003", "", []byte("x"), member, testOrigin), 200)
	if _, e := a.db.Exec("UPDATE message_attachments SET size=5 WHERE message_id=?", id); e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		id, password string
		c            *http.Cookie
	}{{"owner-device-00001", "a good example password", owner}, {"member-device-0001", "another example password", member}} {
		want(t, p("/api/v1/crypto/devices", map[string]any{"id": x.id, "label": "test", "password": x.password, "encryption": testPublic(t), "signing": testPublic(t)}, x.c), 200)
	}
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}, Encrypted: true}, owner)
	want(t, r, 201)
	secure := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	env := testEnvelope(t, "owner-device-00001", "member-device-0001")
	r = p(secure+"/encrypted", map[string]any{"clientId": "cipher-moderate-0001", "senderDeviceId": "owner-device-00001", "envelope": env}, owner)
	want(t, r, 200)
	sm := read[Message](t, r)
	want(t, p(secure+"/reports", map[string]any{"messageId": sm.ID, "category": "spam", "confirm": true}, member), 201)
	r = g("/api/v1/admin/reports", owner)
	want(t, r, 200)
	if strings.Contains(string(r.body), env.Ciphertext) {
		t.Fatal("ciphertext leaked")
	}
	report := read[[]ModerationReport](t, r)[0]
	if !report.Encrypted || report.TargetID != ou.ID {
		t.Fatal(report)
	}
	want(t, p(route+"/safety", map[string]any{"action": "block", "confirm": true}, member), 200)
	want(t, p(secure+"/encrypted", map[string]any{"clientId": "cipher-moderate-0002", "senderDeviceId": "owner-device-00001", "envelope": testEnvelope(t, "owner-device-00001", "member-device-0001")}, owner), 403)
}
func TestRestoreDryRunAndHealthBounds(t *testing.T) {
	a, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	want(t, p(route+"/messages", sendInput{Body: "persisted content", ClientID: "restore-message-001"}, owner), 200)
	want(t, p("/api/v1/invites", map[string]string{}, owner), 201)
	out := filepath.Join(t.TempDir(), "verified.sqlite")
	ctx := context.Background()
	if e := Snapshot(ctx, dbPath(a.cfg.DataDir), out); e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	v, e := RestoreDryRun(ctx, out)
	if e != nil {
		t.Fatal(e)
	}
	if !v.Verified || v.Users != 2 || v.Chats != 1 || v.Messages != 1 || v.Sessions != 0 || v.UnusedInvites != 0 || v.InvalidatedSessions != 2 || v.InvalidatedInvites < 1 {
		t.Fatal(v)
	}
	after, e := os.ReadFile(out)
	if e != nil || string(before) != string(after) {
		t.Fatal("source changed", e)
	}
	want(t, g("/api/v1/me", owner), 200)
	want(t, g("/api/v1/me", member), 200)
	if len(read[[]Message](t, g(route+"/messages", member))) != 1 {
		t.Fatal("live changed")
	}
	want(t, g("/api/v1/admin/health/history", member), 403)
	now := time.Now().Add(5 * time.Minute)
	for i := 1; i < 320; i++ {
		if _, e = a.db.Exec("INSERT OR IGNORE INTO health_samples VALUES(?,0,0,0,NULL,0,0,0,0,0,0)", now.Unix()/300*300-int64(i*300)); e != nil {
			t.Fatal(e)
		}
	}
	if e = a.recordHealth(ctx, now); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = a.db.QueryRow("SELECT count(*) FROM health_samples").Scan(&n); e != nil || n > healthSampleCount {
		t.Fatal(n, e)
	}
	r = g("/api/v1/admin/health/history", owner)
	want(t, r, 200)
	if strings.Contains(string(r.body), "persisted content") {
		t.Fatal("metric content leak")
	}
}

func TestSafetyPreservesPreferencesAndHoldsScheduledPollCall(t *testing.T) {
	a, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	prefs := ChatPreferences{Folder: "Family", Archived: true, Notifications: "mentions"}
	want(t, p(route+"/preferences", prefs, member), 200)
	s := read[ChatSafety](t, g(route+"/safety", member))
	if s.Notifications != "mentions" || s.Muted {
		t.Fatal(s)
	}
	want(t, p(route+"/safety", map[string]string{"action": "notifications-none"}, member), 200)
	want(t, p(route+"/safety", map[string]string{"action": "notifications-mentions"}, member), 200)
	list := read[[]Chat](t, g("/api/v1/chats?id="+id, member))
	if len(list) != 1 || list[0].Preferences != prefs {
		t.Fatal("unified preference lost", list)
	}
	ownerPrefs := read[[]Chat](t, g("/api/v1/chats?id="+id, owner))
	if len(ownerPrefs) != 1 || ownerPrefs[0].Preferences.Notifications != "all" {
		t.Fatal(ownerPrefs)
	}
	due := time.Now().Add(time.Hour)
	ds := []ScheduledMessage{{ClientID: "blocked-schedule-a01", Body: "private draft one", DueAt: due.UnixMilli()}, {ClientID: "blocked-schedule-b01", Body: "private draft two", DueAt: due.UnixMilli()}}
	want(t, p(route+"/scheduled", ds[0], owner), 201)
	want(t, p(route+"/scheduled", ds[1], member), 201)
	poll := map[string]any{"clientId": "blocked-poll-001001", "question": "Before block", "options": []string{"A", "B"}}
	r = p(route+"/polls", poll, owner)
	want(t, r, 201)
	mid := read[map[string]int64](t, r)["messageId"]
	call := p(route+"/call", map[string]string{"client": callTestClientA, "mode": "audio"}, owner)
	want(t, call, 201)
	room := read[callRoomView](t, call)
	cp := "/api/v1/calls/" + room.ID
	want(t, p(cp+"/action", map[string]string{"client": callTestClientB, "action": "accept"}, member), 200)
	want(t, p(cp+"/signal", map[string]any{"client": callTestClientA, "to": mu.ID, "signal": map[string]string{"type": "offer", "sdp": "v=0\r\nexample"}}, owner), 200)
	want(t, p(route+"/safety", map[string]any{"action": "block", "confirm": true}, member), 200)
	for i, c := range []*http.Cookie{owner, member} {
		rows := read[[]ScheduledMessage](t, g(route+"/scheduled", c))
		if len(rows) != 1 || rows[0].Status != "blocked" || rows[0].Body != ds[i].Body {
			t.Fatal("held draft or privacy", rows)
		}
		want(t, p(route+"/scheduled", ScheduledMessage{ClientID: fmt.Sprintf("blocked-new-schedule-%d", i), Body: "never send", DueAt: due.UnixMilli()}, c), 403)
		want(t, p(route+"/call", map[string]string{"client": callTestClientA, "mode": "audio"}, c), 403)
		want(t, p(fmt.Sprintf("%s/polls/%d/action", route, mid), map[string]any{"action": "vote", "choice": 1}, c), 403)
		want(t, p(route+"/polls", map[string]any{"clientId": fmt.Sprintf("blocked-new-poll-%03d", i), "question": "Never", "options": []string{"A", "B"}}, c), 403)
	}
	r = p("/api/v1/calls/poll", map[string]any{"client": callTestClientB, "after": 0}, member)
	want(t, r, 200)
	v := read[callPollView](t, r)
	if len(v.Rooms) != 0 || len(v.Events) != 0 || len(v.ICE) != 0 {
		t.Fatal("blocked call signaling remains", v)
	}
	want(t, p(cp+"/signal", map[string]any{"client": callTestClientA, "to": mu.ID, "signal": map[string]string{"type": "offer", "sdp": "v=0\r\nexample"}}, owner), 404)
	want(t, p(route+"/safety", map[string]any{"action": "unblock", "confirm": true}, member), 200)
	if e := a.runScheduledMessages(context.Background(), due); e != nil {
		t.Fatal(e)
	}
	rows := read[[]Message](t, g(route+"/messages", member))
	if len(rows) != 1 || rows[0].ID != mid {
		t.Fatal("held draft sent after unblock", rows)
	}
	for i, c := range []*http.Cookie{owner, member} {
		want(t, p(route+"/scheduled/"+ds[i].ClientID+"/cancel", map[string]any{}, c), 200)
		if len(read[[]ScheduledMessage](t, g(route+"/scheduled", c))) != 0 {
			t.Fatal("discard did not clear sender draft")
		}
	}
	want(t, p(fmt.Sprintf("%s/polls/%d/action", route, mid), map[string]any{"action": "vote", "choice": 1}, member), 200)
	want(t, p(route+"/call", map[string]string{"client": callTestClientA, "mode": "audio"}, owner), 201)
}
func TestRestoreDryRunHoldsScheduledDrafts(t *testing.T) {
	a, h, owner, _, _, mu := adminFixture(t)
	p := func(path string, data any) requestResult { return do(t, h, "POST", path, data, owner, testOrigin) }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}})
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	due := time.Now().Add(time.Hour)
	want(t, p("/api/v1/chats/"+id+"/scheduled", ScheduledMessage{ClientID: "restore-schedule-0001", Body: "private planned draft", DueAt: due.UnixMilli()}), 201)
	snapshot := filepath.Join(t.TempDir(), "restore-hold.sqlite")
	ctx := context.Background()
	if e := Snapshot(ctx, dbPath(a.cfg.DataDir), snapshot); e != nil {
		t.Fatal(e)
	}
	result, e := RestoreDryRun(ctx, snapshot)
	if e != nil || result.HeldScheduled != 1 || !result.Verified {
		t.Fatal(result, e)
	}
	var status string
	if e = a.db.QueryRow("SELECT status FROM scheduled_message_receipts WHERE conversation_id=?", id).Scan(&status); e != nil || status != "queued" {
		t.Fatal("live changed", status, e)
	}
	restoredDir := t.TempDir()
	if _, e = RestoreBackup(ctx, restoredDir, snapshot); e != nil {
		t.Fatal(e)
	}
	db, e := connectFile(dbPath(restoredDir), true)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var draft string
	e = db.QueryRow("SELECT r.status,s.body FROM scheduled_message_receipts r JOIN scheduled_messages s USING(conversation_id,user_id,client_id) WHERE r.conversation_id=?", id).Scan(&status, &draft)
	if e != nil || status != "blocked" || draft != "private planned draft" {
		t.Fatal("restored draft not held", status, e)
	}
}
