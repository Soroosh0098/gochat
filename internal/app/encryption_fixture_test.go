package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// API tests exercise server envelope/roster rules with structural test ciphertext.
// Browser smoke tests exercise actual signing, encryption and decryption.
func encryptedFixtureInput(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, clientID string, reply int64) map[string]any {
	t.Helper()
	uid := read[User](t, do(t, h, "GET", "/api/v1/me", nil, user, "")).ID
	chat := strings.TrimPrefix(route, "/api/v1/chats/")
	rows, err := a.db.Query("SELECT m.user_id FROM members m WHERE m.conversation_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id) ORDER BY m.user_id", chat)
	if err != nil {
		t.Fatal(err)
	}
	var users []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		users = append(users, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	for _, id := range users {
		var n int
		if err = a.db.QueryRow("SELECT count(*) FROM crypto_devices WHERE user_id=? AND revoked_at=0", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			enc, _ := json.Marshal(testPublic(t))
			sign, _ := json.Marshal(testPublic(t))
			if _, err = a.db.Exec("INSERT INTO crypto_devices(id,user_id,label,encryption_jwk,signing_jwk,created_at) VALUES(?,?,?,?,?,?)", "fixture-"+id, id, "Fixture device", string(enc), string(sign), time.Now().UnixMilli()); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows, err = a.db.Query("SELECT d.id,d.user_id FROM crypto_devices d JOIN members m ON m.user_id=d.user_id WHERE m.conversation_id=? AND d.revoked_at=0 AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=d.user_id) ORDER BY d.id", chat)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var devices []string
	sender := ""
	for rows.Next() {
		var d, id string
		if err = rows.Scan(&d, &id); err != nil {
			t.Fatal(err)
		}
		devices = append(devices, d)
		if uid == id && sender == "" {
			sender = d
		}
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if sender == "" {
		sender = "unauthorized-fixture-device"
	}
	return map[string]any{"clientId": clientID, "senderDeviceId": sender, "replyTo": reply, "envelope": testEnvelope(t, devices...)}
}
func encryptedFixtureSend(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, clientID string, reply int64) requestResult {
	t.Helper()
	return do(t, h, "POST", route+"/encrypted", encryptedFixtureInput(t, a, h, route, user, clientID, reply), user, testOrigin)
}

// Historical fixtures represent rows that existed before the mandatory policy.
// They are inserted explicitly rather than permitting a plaintext production API.
func legacyFixtureMessage(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, clientID, body string, reply int64) int64 {
	t.Helper()
	uid := read[User](t, do(t, h, "GET", "/api/v1/me", nil, user, "")).ID
	chat := strings.TrimPrefix(route, "/api/v1/chats/")
	r, err := a.db.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?)", chat, uid, clientID, body, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	mid, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	var parent any
	if reply > 0 {
		parent = reply
	}
	if _, err = a.db.Exec("INSERT INTO message_details(message_id,original_hash,reply_to) VALUES(?,?,?)", mid, bodyHash(body), parent); err != nil {
		t.Fatal(err)
	}
	return mid
}
func legacyFixtureFile(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, clientID, body, name, mime, kind string, bytes []byte) Message {
	t.Helper()
	mid := legacyFixtureMessage(t, a, h, route, user, clientID, body, 0)
	if _, err := a.db.Exec("INSERT INTO message_attachments(id,message_id,filename,mime,kind,size,digest,content) VALUES(?,?,?,?,?,?,?,?)", fmt.Sprintf("legacy-file-%d", mid), mid, name, mime, kind, len(bytes), bodyHash(string(bytes)), bytes); err != nil {
		t.Fatal(err)
	}
	for _, m := range read[[]Message](t, do(t, h, "GET", route+"/messages", nil, user, "")) {
		if m.ID == mid {
			return m
		}
	}
	t.Fatal("legacy fixture not available")
	return Message{}
}
func legacyFixturePoll(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, clientID, question string, options []string) int64 {
	t.Helper()
	mid := legacyFixtureMessage(t, a, h, route, user, clientID, question, 0)
	raw, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("INSERT INTO message_polls(message_id,options) VALUES(?,?)", mid, string(raw)); err != nil {
		t.Fatal(err)
	}
	return mid
}
func legacyFixtureSchedule(t *testing.T, a *App, h http.Handler, route string, user *http.Cookie, v ScheduledMessage, status string) {
	t.Helper()
	uid := read[User](t, do(t, h, "GET", "/api/v1/me", nil, user, "")).ID
	chat := strings.TrimPrefix(route, "/api/v1/chats/")
	now := time.Now().UnixMilli()
	if _, err := a.db.Exec("INSERT INTO scheduled_messages(conversation_id,user_id,client_id,body,due_at,created_at) VALUES(?,?,?,?,?,?)", chat, uid, v.ClientID, v.Body, v.DueAt, now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO scheduled_message_receipts(conversation_id,user_id,client_id,body_hash,due_at,created_at,status) VALUES(?,?,?,?,?,?,?)", chat, uid, v.ClientID, bodyHash(v.Body), v.DueAt, now, status); err != nil {
		t.Fatal(err)
	}
}
