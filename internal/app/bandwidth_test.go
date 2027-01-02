package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBandwidthConditionalMetadataAndRanges(t *testing.T) {
	_, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	get := func(path string, c *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if c != nil {
			req.AddCookie(c)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	chat := read[map[string]string](t, r)["id"]
	base := "/api/v1/chats/" + chat
	list := get("/api/v1/chats", member, nil)
	tag := list.Header().Get("ETag")
	if list.Code != 200 || tag == "" || !strings.Contains(list.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(list.Code, list.Header())
	}
	same := get("/api/v1/chats", member, map[string]string{"If-None-Match": tag})
	if same.Code != 304 || same.Body.Len() != 0 {
		t.Fatal(same.Code, same.Body)
	}
	if other := get("/api/v1/chats", owner, map[string]string{"If-None-Match": tag}); other.Code != 200 || other.Header().Get("ETag") == tag {
		t.Fatal("cross-account reused validator")
	}
	if noAuth := get("/api/v1/chats", nil, map[string]string{"If-None-Match": tag}); noAuth.Code != 401 {
		t.Fatal(noAuth.Code)
	}
	// New message changes metadata; an append-only after cursor returns delta.
	r = p(base+"/messages", sendInput{Body: "first", ClientID: "bandwidth-msg-0001"}, owner)
	want(t, r, 200)
	m := read[Message](t, r)
	r = p(base+"/messages", sendInput{Body: "second", ClientID: "bandwidth-msg-0002"}, owner)
	want(t, r, 200)
	delta := get(fmt.Sprintf("%s/messages?after=%d", base, m.ID), member, nil)
	if delta.Code != 200 || strings.Contains(delta.Body.String(), "\"body\":\"first\"") || !strings.Contains(delta.Body.String(), "\"body\":\"second\"") {
		t.Fatal(delta.Body)
	}
	next := get("/api/v1/chats", member, map[string]string{"If-None-Match": tag})
	if next.Code != 200 || next.Header().Get("ETag") == tag {
		t.Fatal("metadata failed to update")
	}
	payload := []byte("abcdefghijklmnop")
	r = uploadTest(t, h, base+"/files", "range.txt", "file", "bandwidth-file-0001", "", payload, owner, testOrigin)
	want(t, r, 200)
	file := read[Message](t, r)
	path := base + "/attachments/" + file.Attachment.ID
	full := get(path, member, nil)
	if full.Code != 200 || full.Body.String() != string(payload) {
		t.Fatal(full.Code, full.Body)
	}
	validator := full.Header().Get("ETag")
	if validator == "" || !strings.Contains(full.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(full.Header())
	}
	partial := get(path, member, map[string]string{"Range": "bytes=5-9", "If-Range": validator})
	if partial.Code != 206 || partial.Body.String() != "fghij" || partial.Header().Get("Content-Range") != "bytes 5-9/16" {
		t.Fatal(partial.Code, partial.Body, partial.Header())
	}
	fallback := get(path, member, map[string]string{"Range": "bytes=5-", "If-Range": "\"stale\""})
	if fallback.Code != 200 || fallback.Body.String() != string(payload) {
		t.Fatal("stale validator must restart", fallback.Code)
	}
	if get(path, nil, map[string]string{"Range": "bytes=5-", "If-Range": validator}).Code != 401 {
		t.Fatal("range unauthorized")
	}
	want(t, p(base+"/delete", map[string]string{"scope": "self"}, member), 200)
	if get(path, member, map[string]string{"Range": "bytes=5-", "If-Range": validator}).Code != 404 {
		t.Fatal("cleared range allowed")
	}
	// Encrypted envelopes use exactly the same range semantics, but remain ciphertext.
	for _, x := range []struct {
		id, password string
		c            *http.Cookie
	}{{"owner-device-00001", "a good example password", owner}, {"member-device-0001", "another example password", member}} {
		want(t, p("/api/v1/crypto/devices", map[string]any{"id": x.id, "password": x.password, "label": "Device", "encryption": testPublic(t), "signing": testPublic(t)}, x.c), 200)
	}
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{mu.ID}, Encrypted: true}, owner)
	want(t, r, 201)
	enc := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	r = p(enc+"/encrypted", map[string]any{"clientId": "bandwidth-encrypted01", "senderDeviceId": "owner-device-00001", "envelope": testEnvelope(t, "owner-device-00001", "member-device-0001")}, owner)
	want(t, r, 200)
	encrypted := read[Message](t, r)
	wire := fmt.Sprintf("%s/encrypted/%d", enc, encrypted.ID)
	full = get(wire, member, nil)
	tag = full.Header().Get("ETag")
	if full.Code != 200 || tag == "" || int64(full.Body.Len()) != encrypted.EncryptedBytes {
		t.Fatal(full.Code, full.Header())
	}
	partial = get(wire, member, map[string]string{"Range": "bytes=7-", "If-Range": tag})
	if partial.Code != 206 || partial.Body.String() != full.Body.String()[7:] {
		t.Fatal(partial.Code, partial.Body)
	}
	want(t, p(enc+"/delete", map[string]string{"scope": "self"}, member), 200)
	if get(wire, member, map[string]string{"Range": "bytes=7-", "If-Range": tag}).Code != 404 {
		t.Fatal("cleared ciphertext range allowed")
	}
}
