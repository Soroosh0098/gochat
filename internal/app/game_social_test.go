package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSpectateRematchAndStats(t *testing.T) {
	_, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	register := func(name string) *http.Cookie {
		r := p("/api/v1/invites", map[string]string{}, owner)
		want(t, r, 201)
		r = p("/api/v1/register", credentials{Username: name, Name: name, Password: "example password here", Token: read[map[string]any](t, r)["token"].(string)}, nil)
		want(t, r, 200)
		return r.cookie
	}
	viewer, outsider := register("viewer"), register("outsider")
	r := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Game group", Members: []string{"member", "viewer"}}, owner)
	want(t, r, 201)
	chat := read[map[string]string](t, r)["id"]
	base := "/api/v1/chats/" + chat
	r = p(base+"/games", map[string]any{"kind": "poker", "players": []string{mu.ID}, "allowSpectators": true}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/games/" + id
	want(t, g(route, viewer), 404)
	want(t, g(route, outsider), 404)
	want(t, p(route+"/action", map[string]any{"revision": 1, "action": "accept"}, member), 200)
	live := read[GameRoom](t, g(route, owner))
	if live.Turn < 0 || !live.WatchAllowed || live.Spectator {
		t.Fatal(live)
	}
	watch := read[GameRoom](t, g(route, viewer))
	if !watch.Spectator || watch.Seat != -1 || !watch.WatchAllowed {
		t.Fatal(watch)
	}
	raw, _ := json.Marshal(watch.View)
	if strings.Contains(string(raw), `"hand":`) || strings.Contains(string(raw), `"cards":`) || !strings.Contains(string(raw), `"legal":[]`) {
		t.Fatal("spectator leak", string(raw))
	}
	list := read[[]GameRoom](t, g(base+"/watchable-games", viewer))
	if len(list) != 1 || list[0].ID != id {
		t.Fatal(list)
	}
	want(t, g(base+"/watchable-games", outsider), 404)
	inv := read[[]Message](t, g(base+"/messages", viewer))[0].GameInvite
	if !inv.Watchable || inv.Invited || inv.RoomID != id {
		t.Fatal(inv)
	}
	want(t, p(route+"/action", map[string]any{"revision": 2, "action": "resign"}, viewer), 404)
	want(t, p(route+"/spectators", map[string]bool{"allow": false}, member), 403)
	want(t, p(route+"/spectators", map[string]bool{"allow": false}, owner), 200)
	want(t, g(route, viewer), 404)
	inv = read[[]Message](t, g(base+"/messages", viewer))[0].GameInvite
	if inv.Watchable || inv.RoomID != "" {
		t.Fatal(inv)
	}
	// A two-player resignation is a finished match and contributes a win/loss.
	r = p(base+"/games", map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner)
	want(t, r, 201)
	id = read[map[string]string](t, r)["id"]
	route = "/api/v1/games/" + id
	want(t, p(route+"/rematch", map[string]any{}, owner), 409)
	want(t, p(route+"/action", map[string]any{"revision": 1, "action": "accept"}, member), 200)
	want(t, p(route+"/action", map[string]any{"revision": 2, "action": "resign"}, member), 200)
	stats := read[[]map[string]any](t, g("/api/v1/games/stats", owner))
	if len(stats) != 1 || stats[0]["wins"] != float64(1) || stats[0]["played"] != float64(1) {
		t.Fatal(stats)
	}
	stats = read[[]map[string]any](t, g("/api/v1/games/stats", member))
	if len(stats) != 1 || stats[0]["losses"] != float64(1) {
		t.Fatal(stats)
	}
	if len(read[[]map[string]any](t, g("/api/v1/games/stats", viewer))) != 0 {
		t.Fatal("watcher counted as player")
	}
	want(t, p(route+"/rematch", map[string]any{}, viewer), 404)
	r = p(route+"/rematch", map[string]any{}, member)
	want(t, r, 201)
	next := read[map[string]string](t, r)["id"]
	r = p(route+"/rematch", map[string]any{}, owner)
	want(t, r, 200)
	if read[map[string]string](t, r)["id"] != next {
		t.Fatal("duplicated rematch")
	}
	rematch := read[GameRoom](t, g("/api/v1/games/"+next, member))
	if rematch.Status != "invited" || rematch.Creator != mu.ID || !rematch.Players[0].Accepted || rematch.WatchAllowed {
		t.Fatal(rematch)
	}
}
