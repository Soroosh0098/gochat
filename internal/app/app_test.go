package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const testOrigin = "http://localhost:8080"
const testSecret = "0123456789abcdefghijklmnopqrstuvwxyz"

type requestResult struct {
	status int
	body   []byte
	cookie *http.Cookie
}

func do(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie, origin string) requestResult {
	t.Helper()
	b := new(bytes.Buffer)
	if body != nil {
		if err := json.NewEncoder(b).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, b)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	r := requestResult{status: rec.Code, body: rec.Body.Bytes()}
	if cs := rec.Result().Cookies(); len(cs) > 0 {
		r.cookie = cs[0]
	}
	return r
}
func want(t *testing.T, r requestResult, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d want %d: %s", r.status, status, r.body)
	}
}
func read[T any](t *testing.T, r requestResult) T {
	t.Helper()
	var x T
	if err := json.Unmarshal(r.body, &x); err != nil {
		t.Fatal(err)
	}
	return x
}
func newTest(t *testing.T) (*App, http.Handler) {
	t.Helper()
	a, err := Open(Config{DataDir: t.TempDir(), Origin: testOrigin, SetupToken: testSecret})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, a.Handler(nil)
}
func TestChatLifecycle(t *testing.T) {
	a, h := newTest(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	ownerCred := credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}
	want(t, g("/api/v1/chats", nil), 401)
	want(t, do(t, h, "POST", "/api/v1/setup", ownerCred, nil, "https://other.invalid"), 403)
	bad := ownerCred
	bad.Token = "wrong"
	want(t, p("/api/v1/setup", bad, nil), 400)
	result := p("/api/v1/setup", ownerCred, nil)
	want(t, result, 200)
	owner := result.cookie
	if owner == nil || !owner.HttpOnly || owner.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie missing safeguards")
	}
	want(t, p("/api/v1/setup", ownerCred, nil), 409)
	invite := p("/api/v1/invites", map[string]string{}, owner)
	want(t, invite, 201)
	token := read[map[string]any](t, invite)["token"].(string)
	bobCred := credentials{Username: "bob", Name: "Bob", Password: "another example password", Token: token}
	result = p("/api/v1/register", bobCred, nil)
	want(t, result, 200)
	bob := result.cookie
	other := bobCred
	other.Username = "eve"
	want(t, p("/api/v1/register", other, nil), 400)
	want(t, p("/api/v1/invites", map[string]string{}, bob), 403)
	invite = p("/api/v1/invites", map[string]string{}, owner)
	token = read[map[string]any](t, invite)["token"].(string)
	other.Token = token
	result = p("/api/v1/register", other, nil)
	want(t, result, 200)
	eve := result.cookie
	c := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"bob"}}, owner)
	want(t, c, 201)
	id := read[map[string]string](t, c)["id"]
	c = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{read[User](t, g("/api/v1/me", owner)).ID}}, bob)
	want(t, c, 200)
	if read[map[string]string](t, c)["id"] != id {
		t.Fatal("duplicate direct chat")
	}
	path := "/api/v1/chats/" + id + "/messages"
	want(t, g(path, eve), 404)
	want(t, p(path, sendInput{Body: "not mine", ClientID: "example-client-id-000"}, eve), 404)
	want(t, p("/api/v1/chats/"+id+"/read", map[string]int{"through": 1}, eve), 404)
	const ownerDevice = "lifecycle-owner-device-01"
	const bobDevice = "lifecycle-bob-device-0001"
	for _, d := range []struct {
		id, pw string
		c      *http.Cookie
	}{
		{ownerDevice, ownerCred.Password, owner}, {bobDevice, bobCred.Password, bob},
	} {
		want(t, p("/api/v1/crypto/devices", map[string]any{"id": d.id, "password": d.pw, "label": "Browser", "encryption": testPublic(t), "signing": testPublic(t)}, d.c), 200)
	}
	encPath := "/api/v1/chats/" + id + "/encrypted"
	m := map[string]any{"clientId": "client-example-id-001", "senderDeviceId": ownerDevice, "envelope": testEnvelope(t, ownerDevice, bobDevice)}
	result = p(encPath, m, owner)
	want(t, result, 200)
	one := read[Message](t, result)
	result = p(encPath, m, owner)
	want(t, result, 200)
	if read[Message](t, result).ID != one.ID {
		t.Fatal("retry duplicated encrypted message")
	}
	m["envelope"] = testEnvelope(t, ownerDevice, bobDevice)
	want(t, p(encPath, m, owner), 409)
	got := g(path, bob)
	want(t, got, 200)
	msgs := read[[]Message](t, got)
	if len(msgs) != 1 || !msgs[0].Secure || msgs[0].Body != "" {
		t.Fatalf("messages: %+v", msgs)
	}
	list := read[[]Chat](t, g("/api/v1/chats", bob))
	if len(list) != 1 || list[0].Unread != 1 {
		t.Fatalf("bad unread: %+v", list)
	}
	want(t, p("/api/v1/chats/"+id+"/read", map[string]int64{"through": one.ID}, bob), 200)
	list = read[[]Chat](t, g("/api/v1/chats", bob))
	if list[0].Unread != 0 {
		t.Fatal("unread not cleared")
	}
	group := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Team", Members: []string{"bob", "eve"}}, owner)
	want(t, group, 201)
	if len(read[[]Chat](t, g("/api/v1/chats", eve))) != 1 {
		t.Fatal("group member missing")
	}
	// Browser-origin restrictions on mutating requests apply even with a valid cookie.
	want(t, do(t, h, "POST", encPath, m, bob, "https://other.invalid"), 403)
	// Session revocation and logout.
	second := p("/api/v1/login", bobCred, nil)
	want(t, second, 200)
	want(t, p("/api/v1/sessions/revoke-others", map[string]string{}, bob), 200)
	want(t, g("/api/v1/me", second.cookie), 401)
	want(t, p("/api/v1/logout", map[string]string{}, bob), 200)
	want(t, g("/api/v1/me", bob), 401)
	var raw string
	if err := a.db.QueryRow("SELECT password FROM users WHERE username='owner'").Scan(&raw); err != nil || !strings.HasPrefix(raw, "argon2id-v1$") || strings.Contains(raw, ownerCred.Password) {
		t.Fatal("password not hashed")
	}
	var session string
	if err := a.db.QueryRow("SELECT token_hash FROM sessions LIMIT 1").Scan(&session); err != nil || session == owner.Value {
		t.Fatal("session stored in plaintext")
	}
	if err := os.WriteFile(a.cfg.DataDir+"/testfile", []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestWebSocket(t *testing.T) {
	a, h := newTest(t)
	r := do(t, h, "POST", "/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}, nil, testOrigin)
	want(t, r, 200)
	user := read[User](t, r)
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	headers := http.Header{"Origin": []string{testOrigin}, "Cookie": []string{r.cookie.Name + "=" + r.cookie.Value}}
	// Transport origin host is the test server, but the externally configured origin
	// is validated by our handler before the WebSocket library. Set Host accordingly.
	opts := &websocket.DialOptions{HTTPHeader: headers, Host: "localhost:8080"}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	var event map[string]string
	if err = wsjson.Read(ctx, conn, &event); err != nil || event["type"] != "sync" {
		t.Fatalf("initial sync: %v %v", event, err)
	}
	a.hub.notify(user.ID)
	if err = wsjson.Read(ctx, conn, &event); err != nil {
		t.Fatal(err)
	}
	bad := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": []string{"https://bad.invalid"}, "Cookie": []string{r.cookie.Name + "=" + r.cookie.Value}}}
	if c, response, e := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", bad); e == nil {
		c.CloseNow()
		t.Fatal("cross-origin accepted")
	} else if response == nil || response.StatusCode != 403 {
		t.Fatalf("cross origin response: %v %v", response, e)
	}
}
func TestConfig(t *testing.T) {
	if a, err := Open(Config{DataDir: t.TempDir(), Origin: "https://chat.example.com", SetupToken: testSecret}); err == nil {
		a.Close()
		t.Fatal("accepted insecure public cookies")
	}
	if a, err := Open(Config{DataDir: t.TempDir(), Origin: testOrigin, SetupToken: "short"}); err == nil {
		a.Close()
		t.Fatal("accepted weak setup token")
	}
}
