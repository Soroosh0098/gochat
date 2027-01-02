package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestGameInviteTimelineAndPrivacy(t *testing.T) {
	a, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	register := func(username string) *http.Cookie {
		r := p("/api/v1/invites", map[string]string{}, owner)
		want(t, r, 201)
		r = p("/api/v1/register", credentials{Username: username, Name: username, Password: "example password here", Token: read[map[string]any](t, r)["token"].(string)}, nil)
		want(t, r, 200)
		return r.cookie
	}
	third, outsider := register("third"), register("outsider")
	r := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Invites group", Members: []string{"member", "third"}}, owner)
	want(t, r, 201)
	chat := read[map[string]string](t, r)["id"]
	base := "/api/v1/chats/" + chat
	// New game posts one timeline event, delivered to participants and group members only.
	r = p(base+"/games", map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	roomPath := "/api/v1/games/" + id
	list := read[[]Message](t, g(base+"/messages", member))
	if len(list) != 1 || list[0].GameInvite == nil || list[0].Body != "" || list[0].Secure {
		t.Fatal(list)
	}
	event := list[0]
	info := event.GameInvite
	if info.RoomID != id || info.Kind != "tic-tac-toe" || info.Status != "invited" || info.Accepted != 1 || info.Total != 2 || !info.Invited || info.MyAccepted || len(info.Players) != 2 {
		t.Fatal(info)
	}
	// A member not selected sees no room ID, participant names, or game state.
	result := g(base+"/messages", third)
	want(t, result, 200)
	generic := read[[]Message](t, result)
	gi := generic[0].GameInvite
	if gi == nil || gi.RoomID != "" || gi.Invited || len(gi.Players) != 0 || gi.Total != 2 || strings.Contains(string(result.body), id) {
		t.Fatalf("nonplayer leak: %s", result.body)
	}
	want(t, g(roomPath, third), 404)
	want(t, g(base+"/messages", outsider), 404)
	want(t, p(roomPath+"/action", map[string]any{"action": "accept", "revision": 1}, third), 404)
	want(t, p(fmt.Sprintf("%s/messages/%d/action", base, event.ID), map[string]string{"action": "edit", "body": "fake plaintext"}, owner), 409)
	want(t, p(base+"/messages", sendInput{Body: "invalid reply to invite", ClientID: "game-reply-test001", ReplyTo: event.ID}, member), 409)
	want(t, p(roomPath+"/action", map[string]any{"action": "accept", "revision": 1}, member), 200)
	list = read[[]Message](t, g(base+"/messages?after=0", member))
	if len(list) != 1 || list[0].GameInvite.Status != "active" || list[0].GameInvite.Accepted != 2 || !list[0].GameInvite.MyAccepted {
		t.Fatal(list)
	}
	// Invitation is a normal paginated timeline record; one-sided delete hides it,
	// even if the room's status changes, while peer retains it.
	want(t, p(base+"/delete", map[string]string{"scope": "self"}, member), 200)
	want(t, p(roomPath+"/action", map[string]any{"action": "resign", "revision": 2}, member), 200)
	if list = read[[]Message](t, g(base+"/messages", member)); len(list) != 0 {
		t.Fatal("invite resurfaced", list)
	}
	if list = read[[]Message](t, g(base+"/messages", owner)); len(list) != 1 || list[0].GameInvite.Status != "finished" {
		t.Fatal(list)
	}
	// Encrypted conversations post safe, explicit metadata only, not plaintext.
	r = p("/api/v1/chats", chatInput{Kind: "direct", Members: []string{"member"}, Encrypted: true}, owner)
	want(t, r, 201)
	encChat := read[map[string]string](t, r)["id"]
	enc := "/api/v1/chats/" + encChat
	r = p(enc+"/games", map[string]any{"kind": "tic-tac-toe", "players": []string{mu.ID}}, owner)
	want(t, r, 201)
	encRoom := read[map[string]string](t, r)["id"]
	list = read[[]Message](t, g(enc+"/messages", member))
	if len(list) != 1 || list[0].Body != "" || list[0].Secure || list[0].GameInvite.RoomID != encRoom {
		t.Fatal(list)
	}
	var body string
	if err := a.db.QueryRow("SELECT body FROM messages WHERE id=?", list[0].ID).Scan(&body); err != nil || body != "" {
		t.Fatal("nonempty encrypted timeline event", err, body)
	}
	want(t, p(enc+"/messages", sendInput{Body: "plaintext", ClientID: "game-enc-plaintext01"}, owner), 409)
	want(t, p(enc+"/delete", map[string]string{"scope": "both"}, member), 200)
	want(t, g("/api/v1/games/"+encRoom, owner), 404)
	want(t, g(enc+"/messages", owner), 404)
}
