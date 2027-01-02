package app

import (
	"github.com/Soroosh0098/gochat/internal/games"
	"net/http"
	"testing"
)

func TestCompetitionDirectBlockAndSharedGroupPolicy(t *testing.T) {
	f := newCompTest(t)
	owner, member := f.cookies[f.ids[0]], f.cookies[f.ids[1]]
	direct := read[map[string]string](t, f.post("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{f.ids[1]}}, owner, 201))["id"]
	base := "/api/v1/chats/" + direct
	join := map[string]any{"action": "join", "kind": "chess"}
	cup := map[string]any{"kind": "chess", "title": "Direct cup", "players": []string{f.ids[1]}}
	id := read[map[string]string](t, f.post(base+"/tournaments", cup, owner, 201))["id"]
	path := base + "/tournaments/" + id
	f.post(base+"/matchmaking", join, owner, 200)
	ordinary := read[map[string]string](t, f.post(base+"/games", map[string]any{"kind": "chess", "players": []string{f.ids[1]}}, owner, 201))["id"]
	f.roomAction(ordinary, f.ids[1], "accept", games.Action{}, 200)
	f.post(base+"/safety", map[string]any{"action": "block", "confirm": true}, member, 200)
	for _, c := range []*http.Cookie{owner, member} {
		f.post(base+"/matchmaking", join, c, 403)
	}
	f.post(base+"/tournaments", cup, owner, 403)
	f.post(base+"/games", map[string]any{"kind": "chess", "players": []string{f.ids[1]}}, owner, 403)
	f.post(path+"/action", map[string]any{"revision": 1, "action": "accept"}, member, 403)
	f.post(path+"/action", map[string]any{"revision": 1, "action": "start"}, owner, 403)
	f.post(path+"/action", map[string]any{"revision": 1, "action": "resume"}, owner, 403)
	f.post("/api/v1/games/"+ordinary+"/spectators", map[string]bool{"allow": true}, owner, 403)
	f.post("/api/v1/games/"+ordinary+"/spectators", map[string]bool{"allow": false}, owner, 200)
	f.roomAction(ordinary, f.ids[0], "move", games.Action{Kind: "move", From: 52, To: 36}, 403)
	f.roomAction(ordinary, f.ids[0], "resign", games.Action{}, 200)
	f.post("/api/v1/games/"+ordinary+"/rematch", map[string]any{}, owner, 403)
	f.post(base+"/matchmaking", map[string]string{"action": "leave"}, owner, 200)
	// Group interaction remains possible even for a blocked direct pair.
	f.post(f.base+"/matchmaking", join, owner, 200)
	f.post(f.base+"/matchmaking", join, member, 200)
	f.post(f.base+"/tournaments", cup, owner, 201)
	// Restored direct contact permits starting original cup; blocking again keeps
	// the assigned game read-only and rejects new spectators.
	f.post("/api/v1/safety/blocked/"+f.ids[0]+"/remove", map[string]bool{"confirm": true}, member, 200)
	f.post(path+"/action", map[string]any{"revision": 1, "action": "accept"}, member, 200)
	f.post(path+"/action", map[string]any{"revision": 2, "action": "start"}, owner, 200)
	tour := read[tournament](t, f.get(path, owner, 200))
	room := tour.Matches[0].GameID
	if room == "" {
		t.Fatal("missing assigned room")
	}
	f.post(base+"/safety", map[string]any{"action": "block", "confirm": true}, member, 200)
	f.roomAction(room, f.ids[0], "accept", games.Action{}, 403)
	f.roomAction(room, f.ids[1], "accept", games.Action{}, 403)
	f.post(path+"/action", map[string]any{"revision": tour.Revision, "action": "show-score"}, owner, 403)
	f.post(path+"/action", map[string]any{"revision": tour.Revision, "action": "cancel"}, owner, 200)
}
