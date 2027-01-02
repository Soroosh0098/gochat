package app

import (
	"net/http"
	"testing"
)

func TestExplicitHTTPMode(t *testing.T) {
	origin := "http://gochat.lan:8080"
	cfg := Config{DataDir: t.TempDir(), Origin: origin, SetupToken: testSecret}
	if a, e := Open(cfg); e == nil {
		a.Close()
		t.Fatal("non-loopback HTTP silently accepted")
	}
	cfg.AllowHTTP = true
	a, e := Open(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	h := a.Handler(nil)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, origin)
	}
	r := p("/api/v1/setup", credentials{Username: "owner", Name: "Owner", Password: "a good example password", Token: testSecret}, nil)
	want(t, r, 200)
	if r.cookie.Secure || !r.cookie.HttpOnly || r.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("unexpected cookie flags")
	}
	owner := r.cookie
	token := read[map[string]any](t, p("/api/v1/invites", map[string]string{}, owner))["token"].(string)
	r = p("/api/v1/register", credentials{Username: "member", Name: "Member", Password: "a second good example password", Token: token}, nil)
	want(t, r, 200)
	u := read[User](t, r)
	want(t, p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{u.ID}, Encrypted: true}, owner), 400)
	want(t, p("/api/v1/chats", map[string]any{"kind": "direct", "members": []string{u.ID}}, owner), 400)
	want(t, p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{u.ID}}, owner), 409)
	want(t, p("/api/v1/chats", chatInput{Kind: "group", Title: "Team", Members: []string{u.ID}, Encrypted: true}, owner), 400)
	want(t, do(t, h, "POST", "/api/v1/chats", map[string]any{"kind": "direct", "members": []string{u.ID}}, owner, "http://evil.lan"), 403)
}
