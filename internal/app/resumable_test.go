package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func uploadPartTest(h http.Handler, path string, data []byte, c *http.Cookie) requestResult {
	r := httptest.NewRequest("POST", path, bytes.NewReader(data))
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/octet-stream")
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return requestResult{status: w.Code, body: w.Body.Bytes()}
}
func TestResumableUploadAndDelivery(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	cid := "resumable-test-00001"
	base := route + "/uploads/" + cid
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if e := writer.SetBoundary("gochat-" + cid); e != nil {
		t.Fatal(e)
	}
	writer.WriteField("clientId", cid)
	writer.WriteField("body", "resumable")
	writer.WriteField("kind", "file")
	f, e := writer.CreateFormFile("file", "resume.bin")
	if e != nil {
		t.Fatal(e)
	}
	payload := bytes.Repeat([]byte{0, 1, 2, 3, 4, 5, 6}, 200000)
	f.Write(payload)
	writer.Close()
	data := buf.Bytes()
	sum := sha256.Sum256(data)
	start := map[string]any{"kind": "files", "total": len(data), "digest": hex.EncodeToString(sum[:])}
	want(t, p(base+"/start", start, nil), 401)
	r = p(base+"/start", start, owner)
	want(t, r, 200)
	want(t, uploadPartTest(h, base+"/part?offset=0", data[:uploadChunk], member), 404)
	want(t, uploadPartTest(h, base+"/part?offset=524288", data[:uploadChunk], owner), 409)
	r = uploadPartTest(h, base+"/part?offset=0", data[:uploadChunk], owner)
	want(t, r, 200)
	if read[map[string]int](t, r)["received"] != uploadChunk {
		t.Fatal(r)
	}
	r = p(base+"/start", start, owner)
	want(t, r, 200)
	if read[map[string]any](t, r)["received"] != float64(uploadChunk) {
		t.Fatal(r)
	}
	want(t, uploadPartTest(h, base+"/part?offset=0", data[:uploadChunk], owner), 200)
	changed := append([]byte(nil), data[:uploadChunk]...)
	changed[0] ^= 1
	want(t, uploadPartTest(h, base+"/part?offset=0", changed, owner), 409)
	want(t, p(base+"/finish", nil, owner), 409)
	for off := uploadChunk; off < len(data); off += uploadChunk {
		end := min(off+uploadChunk, len(data))
		want(t, uploadPartTest(h, fmt.Sprintf("%s/part?offset=%d", base, off), data[off:end], owner), 200)
	}
	// No message exists until the complete upload is validated and committed.
	if got := read[[]Message](t, g(route+"/messages", member)); len(got) != 0 {
		t.Fatal(got)
	}
	r = p(base+"/finish", nil, owner)
	want(t, r, 200)
	msg := read[Message](t, r)
	if msg.Attachment == nil || msg.Attachment.Size != int64(len(payload)) {
		t.Fatal(msg)
	}
	r = p(base+"/finish", nil, owner)
	want(t, r, 200)
	if read[Message](t, r).ID != msg.ID {
		t.Fatal("duplicate")
	}
	r = g(route+"/attachments/"+msg.Attachment.ID, member)
	want(t, r, 200)
	if !bytes.Equal(r.body, payload) {
		t.Fatal("corrupt payload")
	}
	var count int
	if e = a.db.QueryRow("SELECT count(*) FROM resumable_parts").Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	list := read[[]Chat](t, g("/api/v1/chats", owner))
	if list[0].DeliveredThrough != 0 {
		t.Fatal(list)
	}
	want(t, p(route+"/delivered", map[string]int64{"through": msg.ID}, member), 200)
	list = read[[]Chat](t, g("/api/v1/chats", owner))
	if list[0].DeliveredThrough != msg.ID || list[0].ReadThrough != 0 {
		t.Fatal(list)
	}
	want(t, p(route+"/read", map[string]int64{"through": msg.ID}, member), 200)
	list = read[[]Chat](t, g("/api/v1/chats", owner))
	if list[0].ReadThrough != msg.ID {
		t.Fatal(list)
	}
	want(t, p(route+"/delete", map[string]string{"scope": "self"}, owner), 200)
	want(t, p(base+"/finish", nil, owner), 404)
}
func TestResumableEncryptedEnvelope(t *testing.T) {
	_, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	d1, d2 := "owner-device-00001", "member-device-0001"
	for i, x := range []string{d1, d2} {
		c := owner
		if i == 1 {
			c = member
		}
		password := "another example password"
		if c == owner {
			password = "a good example password"
		}
		want(t, p("/api/v1/crypto/devices", map[string]any{"password": password, "id": x, "label": "Test", "encryption": testPublic(t), "signing": testPublic(t)}, c), 200)
	}
	r := p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}, Encrypted: true}, owner)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	cid := "encrypted-large-0001"
	base := route + "/uploads/" + cid
	env := testEnvelope(t, d1, d2)
	env.Ciphertext = testEncoded(t, 900000)
	data, e := json.Marshal(map[string]any{"clientId": cid, "senderDeviceId": d1, "envelope": env})
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(data)
	start := map[string]any{"kind": "encrypted", "total": len(data), "digest": hex.EncodeToString(sum[:])}
	want(t, p(base+"/start", start, owner), 200)
	for off := 0; off < len(data); off += uploadChunk {
		end := min(off+uploadChunk, len(data))
		want(t, uploadPartTest(h, fmt.Sprintf("%s/part?offset=%d", base, off), data[off:end], owner), 200)
	}
	r = p(base+"/finish", nil, owner)
	want(t, r, 200)
	m := read[Message](t, r)
	if !m.Secure || m.Body != "" {
		t.Fatal(m)
	}
}
