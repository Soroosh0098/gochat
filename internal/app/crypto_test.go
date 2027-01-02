package app

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func testPublic(t *testing.T) publicJWK {
	t.Helper()
	k, e := ecdh.P256().GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	b := k.PublicKey().Bytes()
	return publicJWK{Kty: "EC", Crv: "P-256", X: base64.RawURLEncoding.EncodeToString(b[1:33]), Y: base64.RawURLEncoding.EncodeToString(b[33:])}
}
func testEncoded(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		t.Fatal(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func testEnvelope(t *testing.T, ids ...string) envelope {
	t.Helper()
	e := envelope{Protected: base64.RawURLEncoding.EncodeToString([]byte(`{"enc":"A256GCM","typ":"gochat+jwe"}`)), IV: testEncoded(t, 12), Tag: testEncoded(t, 16), Ciphertext: testEncoded(t, 80)}
	for _, id := range ids {
		e.Recipients = append(e.Recipients, envelopeRecipient{Header: envelopeHeader{Alg: "ECDH-ES+A256KW", Kid: id, EPK: testPublic(t)}, EncryptedKey: testEncoded(t, 40)})
	}
	return e
}
func TestEncryptedConversations(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	register := func(id string, c *http.Cookie) {
		password := "another example password"
		if c == owner {
			password = "a good example password"
		} else if id == "third-device-00001" {
			password = "third example password"
		}
		r := p("/api/v1/crypto/devices", map[string]any{"id": id, "password": password, "label": "Test device", "encryption": testPublic(t), "signing": testPublic(t)}, c)
		want(t, r, 200)
	}
	d1 := "owner-device-00001"
	d2 := "member-device-0001"
	d3 := "member-device-0002"
	register(d1, owner)
	want(t, p("/api/v1/crypto/devices", map[string]any{"id": d1, "label": "Changed", "encryption": testPublic(t), "signing": testPublic(t)}, owner), 409)
	bad := map[string]any{"kty": "EC", "crv": "P-256", "x": "1", "y": "2", "d": "private"}
	want(t, p("/api/v1/crypto/devices", map[string]any{"id": "invalid-device-001", "label": "Bad", "encryption": bad, "signing": testPublic(t)}, owner), 400)
	// Plain and encrypted chats are distinct. Neither path can downgrade a secure chat.
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	plain := read[map[string]string](t, r)["id"]
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}, Encrypted: true}, owner)
	want(t, r, 201)
	secure := read[map[string]string](t, r)["id"]
	if secure == plain {
		t.Fatal("secure mode collapsed into plaintext")
	}
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{ou.ID}, Encrypted: true}, member)
	want(t, r, 200)
	if read[map[string]string](t, r)["id"] != secure {
		t.Fatal("secure direct duplicate")
	}
	route := "/api/v1/chats/" + secure
	want(t, p(route+"/messages", sendInput{Body: "plaintext must never persist", ClientID: "cannot-downgrade-01"}, owner), 409)
	want(t, uploadTest(t, h, route+"/files", "plain.txt", "file", "cannot-downgrade-02", "", []byte("plaintext"), owner, testOrigin), 409)
	want(t, g("/api/v1/chats/"+plain+"/devices", owner), 404)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "missing-recipient-01", "senderDeviceId": d1, "envelope": testEnvelope(t, d1)}, owner), 409)
	register(d2, member)
	roster := read[CryptoDirectory](t, g(route+"/devices", owner))
	if len(roster.Members) != 2 || len(roster.Devices) != 2 {
		t.Fatal(roster)
	}
	env := testEnvelope(t, d1, d2)
	input := map[string]any{"clientId": "cipher-test-msg-001", "senderDeviceId": d1, "envelope": env}
	r = p(route+"/encrypted", input, owner)
	want(t, r, 200)
	m := read[Message](t, r)
	if !m.Secure || m.Body != "" || m.SenderDeviceID != d1 || m.EncryptedBytes <= 0 {
		t.Fatal(m)
	}
	r = p(route+"/encrypted", input, owner)
	want(t, r, 200)
	if read[Message](t, r).ID != m.ID {
		t.Fatal("encrypted retry duplicated")
	}
	var stored string
	var content string
	if err := a.db.QueryRow("SELECT m.body,e.envelope FROM messages m JOIN message_ciphertexts e ON e.message_id=m.id WHERE m.id=?", m.ID).Scan(&stored, &content); err != nil || stored != "" || strings.Contains(content, "plaintext") {
		t.Fatal("plaintext stored", err)
	}
	list := read[[]Message](t, g(route+"/messages", member))
	if len(list) != 1 || list[0].Body != "" || !list[0].Secure {
		t.Fatal(list)
	}
	if strings.Contains(string(g(route+"/messages", member).body), env.Ciphertext) {
		t.Fatal("ciphertext unnecessarily listed")
	}
	url := fmt.Sprintf("%s/encrypted/%d", route, m.ID)
	r = g(url, member)
	want(t, r, 200)
	var got envelope
	if e := json.Unmarshal(r.body, &got); e != nil || got.Ciphertext != env.Ciphertext {
		t.Fatal("encrypted response mismatch", e)
	}
	want(t, g(url, nil), 401)
	want(t, g(fmt.Sprintf("/api/v1/chats/%s/encrypted/%d", plain, m.ID), member), 404)
	// Unknown plaintext fields can't be smuggled inside the stored JWE.
	tamper, _ := json.Marshal(env)
	var obj map[string]any
	json.Unmarshal(tamper, &obj)
	obj["plaintext"] = "secret"
	want(t, p(route+"/encrypted", map[string]any{"clientId": "cipher-invalid-0001", "senderDeviceId": d1, "envelope": obj}, owner), 400)
	action := fmt.Sprintf("%s/messages/%d/action", route, m.ID)
	want(t, p(action, map[string]string{"action": "edit", "body": "leak"}, owner), 409)
	want(t, p(action, map[string]any{"action": "react", "emoji": "👍", "active": true}, member), 409)
	register(d3, member)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "new-device-missing-01", "senderDeviceId": d1, "envelope": env}, owner), 409)
	want(t, p("/api/v1/crypto/devices/"+d3+"/revoke", map[string]bool{"confirm": true}, owner), 404)
	want(t, p("/api/v1/crypto/devices/"+d3+"/revoke", map[string]any{"confirm": true, "password": "another example password"}, member), 200)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "new-device-revoked01", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2, d3)}, owner), 409)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "new-device-valid-001", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2)}, owner), 200)
	want(t, p(action, map[string]string{"action": "delete"}, member), 403)
	want(t, p(action, map[string]string{"action": "delete"}, owner), 200)
	want(t, g(url, member), 404)
	var has int
	if e := a.db.QueryRow("SELECT count(*) FROM message_ciphertexts WHERE message_id=? AND envelope IS NOT NULL", m.ID).Scan(&has); e != nil || has != 0 {
		t.Fatal("ciphertext not cleared", has, e)
	}
	// Group membership changes never silently omit an active member's device.
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Encrypted team", Members: []string{"member"}, Encrypted: true}, owner)
	want(t, r, 201)
	group := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	r = p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	r = p("/api/v1/register", credentials{Username: "third", Name: "Third", Password: "third example password", Token: token}, nil)
	want(t, r, 200)
	third := r.cookie
	want(t, p(group+"/members", map[string]string{"action": "add", "username": "third"}, owner), 200)
	want(t, p(group+"/encrypted", map[string]any{"clientId": "group-missing-000001", "senderDeviceId": d1, "envelope": env}, owner), 409)
	d4 := "third-device-00001"
	register(d4, third)
	r = p(group+"/encrypted", map[string]any{"clientId": "group-valid-0000001", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2, d4)}, owner)
	want(t, r, 200)
	groupMessage := read[Message](t, r)
	groupURL := fmt.Sprintf("%s/encrypted/%d", group, groupMessage.ID)
	want(t, g(groupURL, third), 200)
	want(t, p(group+"/members", map[string]string{"action": "remove", "username": "third"}, owner), 200)
	want(t, g(groupURL, third), 404)
	want(t, p(group+"/encrypted", map[string]any{"clientId": "group-removed-00001", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2, d4)}, owner), 409)
	want(t, p(group+"/encrypted", map[string]any{"clientId": "group-after-remove01", "senderDeviceId": d1, "envelope": env}, owner), 200)
	// Removed/disabled members cannot receive future messages; account stays intact.
	want(t, p("/api/v1/admin/users/"+mu.ID+"/action", map[string]string{"action": "disable"}, owner), 200)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "disabled-member-0001", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2)}, owner), 409)
	if roster.Members[0].ID != ou.ID && roster.Members[1].ID != ou.ID {
		t.Fatal("owner missing")
	}
}

func TestEncryptedDefaultsAndFirstOnlyEnrollment(t *testing.T) {
	_, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	d1, d2, d3 := "auto-owner-device-01", "auto-member-device-01", "extra-member-device-01"
	enroll := func(id, password string, firstOnly bool, c *http.Cookie, status int) {
		want(t, p("/api/v1/crypto/devices", map[string]any{
			"id": id, "password": password, "label": "Browser", "firstOnly": firstOnly,
			"encryption": testPublic(t), "signing": testPublic(t),
		}, c), status)
	}
	enroll(d1, "wrong account password", true, owner, 403)
	enroll(d1, "a good example password", true, owner, 200)
	enroll(d2, "another example password", true, member, 200)

	// Raw omitted mode is the new default, distinct from legacy plaintext.
	plain := read[map[string]string](t, p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}}, owner))["id"]
	want(t, p("/api/v1/chats/"+plain+"/messages", sendInput{Body: "prior readable history", ClientID: "legacy-clear-message01"}, owner), 200)
	r := p("/api/v1/chats", map[string]any{"kind": "direct", "members": []string{mu.ID}}, owner)
	want(t, r, 201)
	secure := read[map[string]string](t, r)["id"]
	if secure == plain {
		t.Fatal("default silently reopened plaintext")
	}
	route := "/api/v1/chats/" + secure
	d := read[CryptoDirectory](t, g(route+"/devices", owner))
	if !d.FirstContact || len(d.Devices) != 2 {
		t.Fatalf("default roster missing first-contact mode: %+v", d)
	}
	want(t, p(route+"/messages", sendInput{Body: "must refuse clear message", ClientID: "default-clear-message01"}, owner), 409)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "default-encrypted-01", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2)}, owner), 200)
	r = p("/api/v1/chats", map[string]any{"kind": "direct", "members": []string{ou.ID}}, member)
	want(t, r, 200)
	if read[map[string]string](t, r)["id"] != secure {
		t.Fatal("default direct room duplicated")
	}

	// Explicit strict encrypted creation still requires independently verified
	// identities on the client; revisiting it using the new default must not
	// weaken it. Creating a group without either option defaults to first contact.
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Strict", Members: []string{mu.ID}, Encrypted: true}, owner)
	want(t, r, 201)
	strict := read[map[string]string](t, r)["id"]
	if read[CryptoDirectory](t, g("/api/v1/chats/"+strict+"/devices", owner)).FirstContact {
		t.Fatal("strict policy automatically weakened")
	}
	r = p("/api/v1/chats", map[string]any{"kind": "group", "title": "Auto", "members": []string{mu.ID}}, owner)
	want(t, r, 201)
	autoGroup := read[map[string]string](t, r)["id"]
	if !read[CryptoDirectory](t, g("/api/v1/chats/"+autoGroup+"/devices", owner)).FirstContact {
		t.Fatal("new group missing default encryption")
	}

	enroll(d3, "another example password", true, member, 409)
	enroll(d3, "another example password", false, member, 200)
	want(t, p(route+"/encrypted", map[string]any{"clientId": "stale-recipient-list01", "senderDeviceId": d1, "envelope": testEnvelope(t, d1, d2)}, owner), 409)
	want(t, p("/api/v1/crypto/devices/"+d2+"/revoke", map[string]any{"confirm": true, "password": "another example password"}, member), 200)
	want(t, p("/api/v1/crypto/devices/"+d3+"/revoke", map[string]any{"confirm": true, "password": "another example password"}, member), 200)
	enroll("new-after-revocation-01", "another example password", true, member, 409)
}

func TestDirectIdentityPoliciesRemainSeparate(t *testing.T) {
	for _, first := range []bool{false, true} {
		name := "strict-first"
		if first {
			name = "automatic-first"
		}
		t.Run(name, func(t *testing.T) {
			_, h, owner, member, ou, mu := adminFixture(t)
			create := func(c *http.Cookie, peer string, automatic bool, status int) string {
				r := do(t, h, "POST", "/api/v1/chats", map[string]any{"kind": "direct", "members": []string{peer}, "encrypted": true, "firstContact": automatic}, c, testOrigin)
				want(t, r, status)
				return read[map[string]string](t, r)["id"]
			}
			policy := func(id string) bool {
				return read[CryptoDirectory](t, do(t, h, "GET", "/api/v1/chats/"+id+"/devices", nil, owner, "")).FirstContact
			}
			a := create(owner, mu.ID, first, 201)
			b := create(owner, mu.ID, !first, 201)
			if a == b || policy(a) != first || policy(b) == first {
				t.Fatal("requested direct silently reused or weakened a different policy")
			}
			if create(member, ou.ID, first, 200) != a || create(member, ou.ID, !first, 200) != b {
				t.Fatal("repeat direct creation duplicated or mixed policy")
			}
		})
	}
}
