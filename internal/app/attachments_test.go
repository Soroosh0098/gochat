package app

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func uploadTest(t *testing.T, h http.Handler, route, name, kind, clientId, body string, data []byte, cookie *http.Cookie, origin string) requestResult {
	t.Helper()
	buf := new(bytes.Buffer)
	form := multipart.NewWriter(buf)
	for k, v := range map[string]string{"body": body, "kind": kind, "clientId": clientId} {
		if err := form.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	f, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
	form.Close()
	req := httptest.NewRequest("POST", route, buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Origin", origin)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return requestResult{status: rec.Code, body: rec.Body.Bytes()}
}
func TestAttachmentsAndProfile(t *testing.T) {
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
	payload := []byte("<script>alert('unsafe')</script>")
	upload := func(name, kind, clientId, caption string, data []byte, c *http.Cookie) requestResult {
		return uploadTest(t, h, route+"/files", name, kind, clientId, caption, data, c, testOrigin)
	}
	want(t, upload("test.html", "file", "file-client-000001", "", payload, eve), 404)
	want(t, uploadTest(t, h, route+"/files", "test.html", "file", "file-client-000001", "", payload, bob, "https://external.invalid"), 403)
	r = upload("test.html", "file", "file-client-000001", "", payload, owner)
	want(t, r, 200)
	msg := read[Message](t, r)
	if msg.Attachment == nil || msg.Attachment.Mime != "application/octet-stream" || msg.Attachment.Kind != "file" || msg.Body != "" {
		t.Fatalf("file: %+v", msg)
	}
	want(t, upload("test.html", "file", "file-client-000001", "", payload, owner), 200)
	want(t, upload("test.html", "file", "file-client-000001", "different", payload, owner), 409)
	want(t, p(route+"/messages", sendInput{Body: "text", ClientID: "file-client-000001"}, owner), 409)
	want(t, upload("test.html", "voice", "file-client-000002", "", payload, owner), 415)
	want(t, upload("big.bin", "file", "file-client-000003", "", make([]byte, maxFileSize+1), owner), 413)
	url := route + "/attachments/" + msg.Attachment.ID
	want(t, g(url, eve), 404)
	want(t, g(url, nil), 401)
	req := httptest.NewRequest("GET", url, nil)
	req.AddCookie(bob)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), payload) || rec.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("unsafe file response %d %v", rec.Code, rec.Header())
	}
	req = httptest.NewRequest("GET", url, nil)
	req.AddCookie(bob)
	req.Header.Set("Range", "bytes=0-6")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "<script" {
		t.Fatalf("range %d %s", rec.Code, rec.Body.String())
	}
	if n := len(read[[]Message](t, g(route+"/messages?q=test.html", bob))); n != 1 {
		t.Fatal("filename search", n)
	}
	list := read[[]Chat](t, g("/api/v1/chats", bob))
	if list[0].Preview != "test.html" || list[0].PreviewKind != "file" {
		t.Fatal(list)
	}
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0}
	r = upload("image.png", "file", "file-client-000004", "caption", png, bob)
	want(t, r, 200)
	image := read[Message](t, r)
	if image.Attachment.Kind != "image" {
		t.Fatal(image)
	}
	req = httptest.NewRequest("GET", route+"/attachments/"+image.Attachment.ID, nil)
	req.AddCookie(owner)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatal(rec.Header())
	}
	wave := []byte{'R', 'I', 'F', 'F', 36, 0, 0, 0, 'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}
	r = upload("voice.wav", "voice", "file-client-000005", "", wave, owner)
	want(t, r, 200)
	voice := read[Message](t, r)
	if voice.Attachment.Kind != "voice" || !strings.HasPrefix(voice.Attachment.Mime, "audio/") {
		t.Fatal(voice)
	}
	voiceURL := route + "/attachments/" + voice.Attachment.ID
	req = httptest.NewRequest("GET", voiceURL, nil)
	req.AddCookie(bob)
	req.Header.Set("Range", "bytes=0-1") // iOS uses short probe ranges.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 206 || rec.Header().Get("Content-Type") != "audio/wav" || rec.Header().Get("Accept-Ranges") != "bytes" || rec.Header().Get("Content-Range") != fmt.Sprintf("bytes 0-1/%d", len(wave)) || rec.Body.String() != "RI" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatal("voice range", rec.Code, rec.Header(), rec.Body.String())
	}
	req = httptest.NewRequest("HEAD", voiceURL, nil)
	req.AddCookie(bob)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "audio/wav" || rec.Body.Len() != 0 {
		t.Fatal("voice HEAD", rec.Code, rec.Header())
	}
	req = httptest.NewRequest("GET", voiceURL+"?download=1", nil)
	req.AddCookie(bob)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") || !bytes.Equal(rec.Body.Bytes(), wave) {
		t.Fatal("voice download", rec.Code, rec.Header())
	}
	want(t, g(voiceURL, eve), 404)
	want(t, g(voiceURL, nil), 401)
	// A WAV uploaded as an ordinary file is playable without expanding schema kinds.
	r = upload("audio.wav", "file", "file-client-000006", "", wave, bob)
	want(t, r, 200)
	ordinaryAudio := read[Message](t, r)
	if ordinaryAudio.Attachment.Kind != "file" || ordinaryAudio.Attachment.Mime != "audio/wav" {
		t.Fatal(ordinaryAudio)
	}
	action := fmt.Sprintf("%s/messages/%d/action", route, msg.ID)
	want(t, p(action, map[string]string{"action": "delete"}, bob), 403)
	want(t, p(action, map[string]string{"action": "delete"}, owner), 200)
	want(t, g(url, bob), 404)
	var remaining int
	if err := a.db.QueryRow("SELECT count(*) FROM message_attachments WHERE message_id=? AND content IS NOT NULL", msg.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("deleted attachment bytes retained in live row", remaining, err)
	}
	r = upload("test.html", "file", "file-client-000001", "", payload, owner)
	want(t, r, 200)
	if read[Message](t, r).Attachment != nil {
		t.Fatal("deleted attachment exposed after retry")
	}
	// All profile changes stay with the authenticated user and update shared history.
	r = p("/api/v1/me/profile", map[string]string{"name": "New Owner", "bio": "Hello"}, owner)
	want(t, r, 200)
	if read[User](t, g("/api/v1/me", owner)).Bio != "Hello" {
		t.Fatal("profile not persisted")
	}
	members := read[[]ChatMember](t, g(route+"/members", bob))
	found := false
	for _, m := range members {
		if m.Name == "New Owner" && m.Bio == "Hello" {
			found = true
		}
	}
	if !found {
		t.Fatal(members)
	}
	if read[User](t, g("/api/v1/me", bob)).Name != "bob" {
		t.Fatal("profile overwritten")
	}
	r = p("/api/v1/login", credentials{Username: "owner", Password: "a good example password"}, nil)
	want(t, r, 200)
	if read[User](t, r).Bio != "Hello" {
		t.Fatal("bio not returned at login")
	}
	want(t, p("/api/v1/me/profile", map[string]string{"name": "", "bio": ""}, owner), 400)
	// Prevent accidental data leakage through a different conversation path.
	r = p("/api/v1/chats", chatInput{Kind: "group", Title: "Other", Members: []string{"eve"}}, owner)
	want(t, r, 201)
	other := read[map[string]string](t, r)["id"]
	want(t, g("/api/v1/chats/"+other+"/attachments/"+voice.Attachment.ID, owner), 404)
}
