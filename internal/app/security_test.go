package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSessionRevokeAndInvitationExpiry(t *testing.T) {
	_, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/login", credentials{Username: "owner", Password: "a good example password"}, nil)
	want(t, r, 200)
	second := r.cookie
	r = g("/api/v1/sessions", owner)
	want(t, r, 200)
	rows := read[[]map[string]any](t, r)
	if len(rows) != 2 || strings.Contains(string(r.body), owner.Value) || strings.Contains(string(r.body), digest(owner.Value)) {
		t.Fatal(rows)
	}
	var mine, other string
	for _, row := range rows {
		id := row["id"].(string)
		if row["current"] == true {
			mine = id
		} else {
			other = id
		}
	}
	if mine == "" || other == "" || mine == other {
		t.Fatal(rows)
	}
	want(t, p("/api/v1/sessions/"+other+"/revoke", map[string]bool{"confirm": true}, member), 404)
	want(t, p("/api/v1/sessions/"+mine+"/revoke", map[string]bool{"confirm": true}, owner), 400)
	want(t, p("/api/v1/sessions/"+other+"/revoke", map[string]bool{"confirm": false}, owner), 400)
	want(t, p("/api/v1/sessions/"+other+"/revoke", map[string]bool{"confirm": true}, owner), 200)
	want(t, g("/api/v1/me", second), 401)
	want(t, g("/api/v1/me", owner), 200)
	want(t, p("/api/v1/invites", map[string]int{"hours": 169}, owner), 400)
	r = p("/api/v1/invites", map[string]int{"hours": 1}, owner)
	want(t, r, 201)
	expiry := read[map[string]any](t, r)["expiresAt"].(float64)
	if expiry < float64(time.Now().Add(59*time.Minute).Unix()) || expiry > float64(time.Now().Add(61*time.Minute).Unix()) {
		t.Fatal(expiry)
	}
}
func TestDeviceReauthenticationAndRateLimit(t *testing.T) {
	a, h, owner, member, ou, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	id := "security-device-0001"
	route := "/api/v1/crypto/devices"
	key := map[string]any{"id": id, "label": "First", "encryption": testPublic(t), "signing": testPublic(t)}
	want(t, p(route, key, owner), 400)
	key["password"] = "wrong password"
	want(t, p(route, key, owner), 403)
	if len(read[[]CryptoDevice](t, g(route, owner))) != 0 {
		t.Fatal("unconfirmed device registered")
	}
	key["password"] = "a good example password"
	want(t, p(route, key, owner), 200)
	delete(key, "password")
	want(t, p(route, key, owner), 200)
	want(t, p(route+"/"+id+"/rename", map[string]string{"label": "Changed"}, member), 404)
	want(t, p(route+"/"+id+"/rename", map[string]string{"label": "Changed"}, owner), 200)
	devices := read[[]CryptoDevice](t, g(route, owner))
	if len(devices) != 1 || devices[0].Label != "Changed" || !devices[0].Active {
		t.Fatal(devices)
	}
	want(t, p(route+"/"+id+"/revoke", map[string]bool{"confirm": true}, owner), 400)
	want(t, p(route+"/"+id+"/revoke", map[string]any{"confirm": true, "password": "wrong"}, owner), 403)
	want(t, p(route+"/"+id+"/revoke", map[string]any{"confirm": true, "password": "a good example password"}, owner), 200)
	want(t, p(route, key, owner), 409)
	for i := 0; i < 120; i++ {
		want(t, g("/api/v1/users?q="+ou.ID, member), 200)
	}
	want(t, g("/api/v1/users?q="+ou.ID, member), 429)
	// Account-scoped throttling never blocks another user's directory lookup.
	want(t, g("/api/v1/users?q=", owner), 200)
	if !a.limitKey("different-account", 1, time.Minute) || a.limitKey("different-account", 1, time.Minute) {
		t.Fatal("incorrect rate state")
	}
}
