package app

import (
	"net/http"
	"net/url"
	"testing"
)

func TestPrivateUserDiscovery(t *testing.T) {
	_, h, owner, member, ou, mu := adminFixture(t)
	get := func(q string, c *http.Cookie) []Person {
		r := do(t, h, "GET", "/api/v1/users?q="+url.QueryEscape(q), nil, c, "")
		want(t, r, 200)
		return read[[]Person](t, r)
	}
	for _, q := range []string{"", "owner", "Own", ou.ID[:10], ou.ID + "x", mu.ID} {
		if len(get(q, member)) != 0 {
			t.Fatalf("ordinary directory leaked for %q", q)
		}
	}
	if found := get(ou.ID, member); len(found) != 1 || found[0].ID != ou.ID {
		t.Fatal("exact ID lookup", found)
	}
	if found := get("", owner); len(found) != 1 || found[0].ID != mu.ID {
		t.Fatal("owner directory", found)
	}
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	want(t, p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"owner"}}, member), 400)
	want(t, p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{ou.ID}}, member), 201)
	r := p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	r = p("/api/v1/register", credentials{Username: "another", Name: "Another", Password: "another example password", Token: token}, nil)
	want(t, r, 200)
	third := read[User](t, r)
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Private", Members: []string{ou.ID}}, member)
	want(t, r, 201)
	path := "/api/v1/chats/" + read[map[string]string](t, r)["id"] + "/members"
	want(t, p(path, map[string]string{"action": "add", "username": "another"}, member), 400)
	want(t, p(path, map[string]string{"action": "add", "username": third.ID}, member), 200)
	want(t, p(path, map[string]string{"action": "remove", "username": third.ID}, member), 200)
	want(t, p("/api/v1/admin/users/"+ou.ID+"/action", map[string]string{"action": "disable"}, member), 403)
}
