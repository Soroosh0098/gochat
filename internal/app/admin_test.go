package app

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func adminFixture(t *testing.T) (*App, http.Handler, *http.Cookie, *http.Cookie, User, User) {
	t.Helper()
	a, h := newTest(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	r := p("/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}, nil)
	want(t, r, 200)
	owner := r.cookie
	ou := read[User](t, r)
	r = p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	r = p("/api/v1/register", credentials{Username: "member", Name: "Member", Password: "another example password", Token: token}, nil)
	want(t, r, 200)
	return a, h, owner, r.cookie, ou, read[User](t, r)
}
func TestAdministration(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	base := "/api/v1/admin/"
	for _, path := range []string{"overview", "users", "invites", "backups", "audit"} {
		want(t, g(base+path, member), 403)
		want(t, g(base+path, nil), 401)
		want(t, g(base+path, owner), 200)
	}
	overview := read[adminOverview](t, g(base+"overview", owner))
	if overview.Users != 2 || overview.Disabled != 0 || overview.Settings.RetentionDays != 0 {
		t.Fatal(overview)
	}
	users := read[[]AdminUser](t, g(base+"users?q=member", owner))
	if len(users) != 1 || users[0].Username != "member" || users[0].Sessions != 1 {
		t.Fatal(users)
	}
	want(t, p(base+"users/"+ou.ID+"/action", map[string]string{"action": "disable"}, owner), 403)
	target := base + "users/" + mu.ID + "/action"
	want(t, p(target, map[string]string{"action": "disable"}, member), 403)
	want(t, p(target, map[string]string{"action": "disable"}, owner), 200)
	want(t, g("/api/v1/me", member), 401)
	creds := credentials{Username: "member", Password: "another example password"}
	want(t, p("/api/v1/login", creds, nil), 401)
	want(t, p(target, map[string]string{"action": "enable"}, owner), 200)
	want(t, g("/api/v1/me", member), 401)
	r := p("/api/v1/login", creds, nil)
	want(t, r, 200)
	member = r.cookie
	want(t, p(target, map[string]string{"action": "revoke_sessions"}, owner), 200)
	want(t, g("/api/v1/me", member), 401)
	r = p("/api/v1/login", creds, nil)
	want(t, r, 200)
	member = r.cookie
	// Revoke only unused invites without disclosing tokens in list.
	r = p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	list := g(base+"invites", owner)
	if strings.Contains(string(list.body), token) || strings.Contains(string(list.body), digest(token)) {
		t.Fatal("invitation secret exposed")
	}
	var activeID string
	for _, v := range read[[]AdminInvite](t, list) {
		if v.Status == "active" {
			activeID = v.ID
		}
	}
	if activeID == "" {
		t.Fatal("active invite absent")
	}
	want(t, p(base+"invites/"+activeID+"/revoke", map[string]string{}, owner), 200)
	want(t, p("/api/v1/register", credentials{Username: "revoked", Name: "Revoked", Password: "some valid example password", Token: token}, nil), 400)
	// Retention is disabled until explicitly configured. Owner may choose quotas and retention.
	policy := map[string]any{"userQuotaMiB": 12, "serverQuotaMiB": 24, "retentionDays": 7}
	want(t, p(base+"settings", policy, owner), 400)
	policy["confirmRetention"] = true
	want(t, p(base+"settings", policy, owner), 200)
	want(t, p(base+"settings", map[string]any{"userQuotaMiB": 100, "serverQuotaMiB": 12, "retentionDays": 0}, owner), 400)
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	chat := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	r = uploadTest(t, h, chat+"/files", "old.txt", "file", "old-message-id-0001", "old body", []byte("old file"), owner, testOrigin)
	want(t, r, 200)
	old := read[Message](t, r)
	// Fill simulated accounting quota (payload stays small, actual size is checked on GET).
	if _, err := a.db.Exec("UPDATE message_attachments SET size=? WHERE message_id=?", maxFileSize, old.ID); err != nil {
		t.Fatal(err)
	}
	want(t, uploadTest(t, h, chat+"/files", "new.txt", "file", "quota-fail-id-0001", "", []byte("x"), owner, testOrigin), 413)
	// Restore the real size for integrity checks, mark the older message as eligible.
	if _, err := a.db.Exec("UPDATE message_attachments SET size=? WHERE message_id=?", len("old file"), old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("UPDATE messages SET created_at=? WHERE id=?", time.Now().AddDate(0, 0, -8).UnixMilli(), old.ID); err != nil {
		t.Fatal(err)
	}
	r = p(chat+"/messages", sendInput{Body: "new reply", ClientID: "new-message-id-0001", ReplyTo: old.ID}, member)
	want(t, r, 200)
	want(t, p(base+"retention", map[string]bool{"confirm": false}, owner), 400)
	overview = read[adminOverview](t, g(base+"overview", owner))
	if overview.Eligible != 1 {
		t.Fatal(overview)
	}
	r = p(base+"retention", map[string]bool{"confirm": true}, owner)
	want(t, r, 200)
	if read[map[string]int](t, r)["purged"] != 1 {
		t.Fatal(r)
	}
	msgs := read[[]Message](t, g(chat+"/messages", member))
	if len(msgs) != 2 || msgs[0].DeletedAt == 0 || msgs[0].Attachment != nil || msgs[0].Body != "" || !msgs[1].ReplyDeleted || msgs[1].Body != "new reply" {
		t.Fatal(msgs)
	}
	want(t, g(chat+"/attachments/"+old.Attachment.ID, owner), 404)
	want(t, uploadTest(t, h, chat+"/files", "old.txt", "file", "old-message-id-0001", "old body", []byte("old file"), owner, testOrigin), 200)
	r = g(base+"audit", owner)
	want(t, r, 200)
	if len(read[[]AuditEvent](t, r)) < 5 || strings.Contains(string(r.body), token) || strings.Contains(string(r.body), "old body") {
		t.Fatal("audit leak/missing events")
	}
}

func TestSnapshotAndRestore(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	chat := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	r = p(chat+"/messages", sendInput{Body: "before snapshot", ClientID: "before-snapshot-001"}, owner)
	want(t, r, 200)
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "verified.sqlite")
	if err := Snapshot(ctx, dbPath(a.cfg.DataDir), out); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBackup(ctx, out); err != nil {
		t.Fatal(err)
	}
	if err := Snapshot(ctx, dbPath(a.cfg.DataDir), out); err == nil {
		t.Fatal("overwrote backup")
	}
	if _, err := RestoreBackup(ctx, a.cfg.DataDir, out); err == nil {
		t.Fatal("restore allowed while server running")
	}
	// The owner web console creates and validates a server-local snapshot; peers cannot do so.
	base := "/api/v1/admin/backups"
	want(t, p(base, map[string]string{}, member), 403)
	r = p(base, map[string]string{}, owner)
	want(t, r, 202)
	name := read[map[string]string](t, r)["name"]
	deadline := time.Now().Add(10 * time.Second)
	for {
		r = g(base, owner)
		want(t, r, 200)
		v := read[map[string]any](t, r)
		if !v["running"].(bool) {
			if v["error"] != "" {
				t.Fatal(v)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("backup worker timed out")
		}
		time.Sleep(20 * time.Millisecond)
	}
	file := filepath.Join(a.cfg.DataDir, "backups", name)
	if err := VerifyBackup(ctx, file); err != nil {
		t.Fatal(err)
	}
	want(t, p(base+"/"+name+"/delete", map[string]bool{"confirm": false}, owner), 400)
	want(t, p(base+"/"+name+"/delete", map[string]bool{"confirm": true}, owner), 200)
	// New messages after snapshot must not be in restored database. The previous database is backed up.
	want(t, p(chat+"/messages", sendInput{Body: "after snapshot", ClientID: "after-snapshot-001"}, member), 200)
	cfg := a.cfg
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	previous, err := RestoreBackup(ctx, cfg.DataDir, out)
	if err != nil {
		t.Fatal(err)
	}
	if previous == "" {
		t.Fatal("missing pre-restore snapshot")
	}
	if err = VerifyBackup(ctx, previous); err != nil {
		t.Fatal(err)
	}
	b, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	h = b.Handler(nil)
	want(t, g("/api/v1/me", owner), 401)
	want(t, g("/api/v1/me", member), 401)
	r = p("/api/v1/login", credentials{Username: "owner", Password: "a good example password"}, nil)
	want(t, r, 200)
	msgs := read[[]Message](t, g(chat+"/messages", r.cookie))
	if len(msgs) != 1 || msgs[0].Body != "before snapshot" {
		t.Fatal(fmt.Sprintf("restore messages %+v", msgs))
	}
}

func TestForeignKeysSurviveConnectionReplacement(t *testing.T) {
	a, h, owner, _, _, _ := adminFixture(t)
	a.db.SetMaxIdleConns(0)
	for i := 0; i < 5; i++ {
		var enabled int
		if e := a.db.QueryRow("PRAGMA foreign_keys").Scan(&enabled); e != nil || enabled != 1 {
			t.Fatalf("foreign keys disabled after reconnect: %d %v", enabled, e)
		}
	}
	r := do(t, h, "POST", "/api/v1/invites", map[string]string{}, owner, testOrigin)
	want(t, r, 201)
	active := read[[]AdminInvite](t, do(t, h, "GET", "/api/v1/admin/invites", nil, owner, ""))
	var id string
	for _, v := range active {
		if v.Status == "active" {
			id = v.ID
		}
	}
	if id == "" {
		t.Fatal("invite absent")
	}
	want(t, do(t, h, "POST", "/api/v1/admin/invites/"+id+"/revoke", map[string]string{}, owner, testOrigin), 200)
	var n int
	if e := a.db.QueryRow("SELECT count(*) FROM invite_labels WHERE id=?", id).Scan(&n); e != nil || n != 0 {
		t.Fatal("cascade not applied", n, e)
	}
	if e := Snapshot(context.Background(), dbPath(a.cfg.DataDir), filepath.Join(t.TempDir(), "verified-after-reconnect.sqlite")); e != nil {
		t.Fatal(e)
	}
}
