package app

import (
	"encoding/json"
	"github.com/Soroosh0098/gochat/internal/games"
	"net/http"
	"strings"
	"testing"
)

func TestGameInvitationPermissionsAndMove(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := p("/api/v1/invites", map[string]string{}, owner)
	want(t, r, 201)
	token := read[map[string]any](t, r)["token"].(string)
	r = p("/api/v1/register", credentials{Username: "third", Name: "Third", Password: "third example password", Token: token}, nil)
	want(t, r, 200)
	third := r.cookie
	tu := read[User](t, r)
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner)
	want(t, r, 201)
	chat := read[map[string]string](t, r)["id"]
	base := "/api/v1/chats/" + chat + "/games"
	want(t, p(base, map[string]any{"kind": "tic-tac-toe", "players": []string{tu.ID}}, owner), 400)
	want(t, p(base, map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, third), 404)
	want(t, p(base, map[string]any{"kind": "hokm", "players": []string{mu.ID}}, owner), 400)
	want(t, do(t, h, "POST", base, map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner, "https://external.invalid"), 403)
	r = p(base, map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/games/" + id
	list := read[[]GameRoom](t, g("/api/v1/games", member))
	if len(list) != 1 || list[0].ID != id || list[0].View != nil || list[0].Seat != 1 || list[0].Players[1].Accepted || !list[0].Players[0].Accepted {
		t.Fatal(list)
	}
	want(t, g(route, third), 404)
	want(t, g(route, nil), 401)
	if len(read[[]GameRoom](t, g("/api/v1/games", third))) != 0 {
		t.Fatal("outsider list leak")
	}
	act := func(rev int64, control string, move games.Action, c *http.Cookie) requestResult {
		return p(route+"/action", map[string]any{"revision": rev, "action": control, "move": move}, c)
	}
	want(t, act(1, "move", games.Action{Kind: "place", To: 0}, owner), 409)
	want(t, act(1, "accept", games.Action{}, third), 404)
	want(t, act(1, "accept", games.Action{}, member), 200)
	current := read[GameRoom](t, g(route, owner))
	if current.Status != "active" || current.Revision != 2 || current.View == nil {
		t.Fatal(current)
	}
	if current.Players[0].ID != ou.ID || current.Players[1].ID != mu.ID {
		t.Fatal("seat order")
	}
	view := current.View.(map[string]any)
	turn := int(view["turn"].(float64))
	players := []*http.Cookie{owner, member}
	want(t, act(1, "move", games.Action{Kind: "place", To: 0}, players[turn]), 409)
	want(t, act(2, "move", games.Action{Kind: "place", To: 0}, players[1-turn]), 400)
	want(t, act(2, "move", games.Action{Kind: "place", To: 99}, players[turn]), 400)
	for i, cell := range []int{0, 3, 1, 4, 2} {
		want(t, act(int64(i)+2, "move", games.Action{Kind: "place", To: cell}, players[(turn+i)%2]), 200)
	}
	current = read[GameRoom](t, g(route, member))
	if current.Status != "finished" || len(current.Winners) != 1 || current.Winners[0] != turn {
		t.Fatal(current)
	}
	want(t, act(current.Revision, "move", games.Action{Kind: "place", To: 8}, owner), 409)
	var persisted string
	if e := a.db.QueryRow("SELECT status FROM game_rooms WHERE id=?", id).Scan(&persisted); e != nil || persisted != "finished" {
		t.Fatal(persisted, e)
	}
	// Both players get only their own cards, and membership removal revokes access.
	r = p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Game Team", Members: []string{"member", "third"}}, owner)
	want(t, r, 201)
	chat = read[map[string]string](t, r)["id"]
	r = p("/api/v1/chats/"+chat+"/games", map[string]any{"kind": "haft", "players": []string{mu.ID, tu.ID}}, owner)
	want(t, r, 201)
	id = read[map[string]string](t, r)["id"]
	route = "/api/v1/games/" + id
	want(t, act(1, "accept", games.Action{}, member), 200)
	want(t, act(2, "accept", games.Action{}, third), 200)
	one := read[GameRoom](t, g(route, owner))
	two := read[GameRoom](t, g(route, member))
	for _, room := range []GameRoom{one, two} {
		v := room.View.(map[string]any)
		if len(v["hand"].([]any)) != 7 || v["hands"] != nil || v["deck"] != nil || v["discard"] != nil {
			t.Fatal(v)
		}
	}
	j, _ := json.Marshal(one.View)
	for _, card := range two.View.(map[string]any)["hand"].([]any) {
		if strings.Contains(string(j), "\""+card.(string)+"\"") {
			t.Fatal("other player's hand leaked")
		}
	}
	want(t, p("/api/v1/chats/"+chat+"/members", map[string]string{"action": "remove", "username": "third"}, owner), 200)
	want(t, g(route, third), 404)
	want(t, act(3, "move", games.Action{Kind: "draw"}, owner), 409)
	want(t, act(3, "cancel", games.Action{}, owner), 200)
}
