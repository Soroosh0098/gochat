package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBandwidthConditionalMetadataAndRanges(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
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
	r := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner)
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
	r = encryptedFixtureSend(t, a, h, base, owner, "bandwidth-msg-0001", 0)
	want(t, r, 200)
	m := read[Message](t, r)
	r = encryptedFixtureSend(t, a, h, base, owner, "bandwidth-msg-0002", 0)
	want(t, r, 200)
	delta := get(fmt.Sprintf("%s/messages?after=%d", base, m.ID), member, nil)
	if delta.Code != 200 || strings.Contains(delta.Body.String(), "bandwidth-msg-0001") || !strings.Contains(delta.Body.String(), "bandwidth-msg-0002") {
		t.Fatal(delta.Body)
	}
	next := get("/api/v1/chats", member, map[string]string{"If-None-Match": tag})
	if next.Code != 200 || next.Header().Get("ETag") == tag {
		t.Fatal("metadata failed to update")
	}
	payload := []byte("abcdefghijklmnop")
	file := legacyFixtureFile(t, a, h, base, owner, "bandwidth-file-0001", "", "range.txt", "application/octet-stream", "file", payload)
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
	// Encrypted envelopes use the same range semantics and remain ciphertext.
	enc := base
	r = encryptedFixtureSend(t, a, h, enc, owner, "bandwidth-encrypted01", 0)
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
