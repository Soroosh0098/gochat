package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/Soroosh0098/gochat/internal/games"
)

type compTest struct {
	t        *testing.T
	a        *App
	h        http.Handler
	ids      []string
	cookies  map[string]*http.Cookie
	chat     string
	base     string
	outsider *http.Cookie
	viewer   *http.Cookie
}

func newCompTest(t *testing.T) compTest {
	t.Helper()
	a, h, owner, member, ou, mu := adminFixture(t)
	f := compTest{t: t, a: a, h: h, ids: []string{ou.ID, mu.ID}, cookies: map[string]*http.Cookie{ou.ID: owner, mu.ID: member}}
	register := func(name string) (string, *http.Cookie) {
		r := f.post("/api/v1/invites", map[string]string{}, owner, 201)
		token := read[map[string]any](t, r)["token"].(string)
		r = f.post("/api/v1/register", credentials{Username: name, Name: name, Password: "example password here", Token: token}, nil, 200)
		return read[User](t, r).ID, r.cookie
	}
	for _, name := range []string{"third", "fourth"} {
		id, c := register(name)
		f.ids = append(f.ids, id)
		f.cookies[id] = c
	}
	_, f.viewer = register("viewer")
	_, f.outsider = register("outsider")
	r := f.post("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Friend group", Members: []string{"member", "third", "fourth", "viewer"}}, owner, 201)
	f.chat = read[map[string]string](t, r)["id"]
	f.base = "/api/v1/chats/" + f.chat
	return f
}
func (f compTest) post(path string, data any, c *http.Cookie, status int) requestResult {
	f.t.Helper()
	r := do(f.t, f.h, "POST", path, data, c, testOrigin)
	want(f.t, r, status)
	return r
}
func (f compTest) get(path string, c *http.Cookie, status int) requestResult {
	f.t.Helper()
	r := do(f.t, f.h, "GET", path, nil, c, "")
	want(f.t, r, status)
	return r
}
func (f compTest) tour(id, user string) tournament {
	f.t.Helper()
	return read[tournament](f.t, f.get(f.base+"/tournaments/"+id, f.cookies[user], 200))
}
func (f compTest) tourAction(id, user, action string, share bool, status int) {
	f.t.Helper()
	v := f.tour(id, user)
	f.post(f.base+"/tournaments/"+id+"/action", map[string]any{"revision": v.Revision, "action": action, "shareScore": share}, f.cookies[user], status)
}
func (f compTest) room(id, user string) GameRoom {
	f.t.Helper()
	return read[GameRoom](f.t, f.get("/api/v1/games/"+id, f.cookies[user], 200))
}
func (f compTest) roomAction(id, user, action string, move games.Action, status int) {
	f.t.Helper()
	r := f.room(id, user)
	f.post("/api/v1/games/"+id+"/action", map[string]any{"revision": r.Revision, "action": action, "move": move}, f.cookies[user], status)
}
func (f compTest) create(n int, share bool) string {
	f.t.Helper()
	r := f.post(f.base+"/tournaments", map[string]any{"kind": "tic-tac-toe", "title": "Friendly cup", "players": f.ids[1:n], "shareScore": share}, f.cookies[f.ids[0]], 201)
	return read[map[string]string](f.t, r)["id"]
}
func (f compTest) gameID(id string, m tournamentMatch) string {
	f.t.Helper()
	for _, own := range f.tour(id, m.PlayerA).Matches {
		if own.Round == m.Round && own.Slot == m.Slot {
			return own.GameID
		}
	}
	f.t.Fatal("missing match")
	return ""
}
func (f compTest) acceptMatch(id string, m tournamentMatch) string {
	f.t.Helper()
	room := f.gameID(id, m)
	if room == "" {
		f.t.Fatal("missing room ID")
	}
	f.roomAction(room, m.PlayerA, "accept", games.Action{}, 200)
	f.roomAction(room, m.PlayerB, "accept", games.Action{}, 200)
	return room
}

func TestCompetitionScopedMatchmaking(t *testing.T) {
	f := newCompTest(t)
	owner, member := f.cookies[f.ids[0]], f.cookies[f.ids[1]]
	base := f.base + "/matchmaking"
	f.get(base, nil, 401)
	f.get(base, f.outsider, 404)
	f.post(base, map[string]string{"action": "join", "kind": "tic-tac-toe"}, f.outsider, 404)
	f.post(base, map[string]string{"action": "join", "kind": "hokm"}, owner, 400)
	q := read[competitionQueue](t, f.post(base, map[string]string{"action": "join", "kind": "tic-tac-toe"}, owner, 200))
	if q.Status != "waiting" || q.ExpiresAt <= time.Now().UnixMilli() || q.GameID != "" {
		t.Fatal(q)
	}
	if v := read[competitionQueue](t, f.get(base, member, 200)); v.Status != "idle" {
		t.Fatal("other queue leaked", v)
	}
	f.post(base, map[string]string{"action": "leave"}, owner, 200)
	if v := read[competitionQueue](t, f.get(base, owner, 200)); v.Status != "idle" {
		t.Fatal(v)
	}
	f.post(base, map[string]string{"action": "join", "kind": "tic-tac-toe"}, owner, 200)
	if _, e := f.a.db.Exec("UPDATE game_matchmaking SET expires_at=0 WHERE user_id=?", f.ids[0]); e != nil {
		t.Fatal(e)
	}
	q = read[competitionQueue](t, f.post(base, map[string]string{"action": "join", "kind": "tic-tac-toe"}, member, 200))
	if q.Status != "waiting" {
		t.Fatal("expired queue matched", q)
	}
	q = read[competitionQueue](t, f.post(base, map[string]string{"action": "join", "kind": "tic-tac-toe"}, owner, 200))
	if q.Status != "matched" || q.GameID == "" {
		t.Fatal(q)
	}
	other := read[competitionQueue](t, f.get(base, member, 200))
	if other.GameID != q.GameID {
		t.Fatal(other, q)
	}
	again := read[competitionQueue](t, f.post(base, map[string]string{"action": "join", "kind": "connect-four"}, owner, 200))
	if again.GameID != q.GameID {
		t.Fatal("replaced active match")
	}
	f.post(base, map[string]string{"action": "leave"}, owner, 409)
	room := f.room(q.GameID, f.ids[1])
	if room.WatchAllowed || room.Status != "invited" || room.Players[1].Accepted {
		t.Fatal(room)
	}
	f.get("/api/v1/games/"+q.GameID, f.viewer, 404)
	f.roomAction(q.GameID, f.ids[1], "accept", games.Action{}, 200)
	f.roomAction(q.GameID, f.ids[1], "resign", games.Action{}, 200)
	if v := read[competitionQueue](t, f.get(base, member, 200)); v.Status != "idle" {
		t.Fatal(v)
	}
	if scores := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200)); len(scores) != 0 {
		t.Fatal("private/queue score leaked", scores)
	}
	f.get(f.base+"/game-leaderboard", f.outsider, 404)
}

func TestCompetitionTournamentBracketAndConsent(t *testing.T) {
	f := newCompTest(t)
	owner := f.cookies[f.ids[0]]
	f.post(f.base+"/tournaments", map[string]any{"title": "No", "kind": "tic-tac-toe", "players": []string{f.ids[1], f.ids[2]}}, owner, 400)
	f.post(f.base+"/tournaments", map[string]any{"title": "No", "kind": "hokm", "players": []string{f.ids[1]}}, owner, 400)
	id := f.create(4, true)
	path := f.base + "/tournaments/" + id
	f.get(path, f.viewer, 404)
	f.get(path, f.outsider, 404)
	if list := read[[]tournament](t, f.get(f.base+"/tournaments", f.viewer, 200)); len(list) != 0 {
		t.Fatal("nonparticipant bracket leak")
	}
	f.tourAction(id, f.ids[1], "start", false, 403)
	f.tourAction(id, f.ids[0], "start", false, 409)
	for _, u := range f.ids[1:] {
		f.tourAction(id, u, "accept", false, 200)
	}
	f.post(path+"/action", map[string]any{"revision": 1, "action": "start"}, owner, 409)
	f.tourAction(id, f.ids[0], "start", false, 200)
	v := f.tour(id, f.ids[0])
	if v.Status != "active" || len(v.Matches) != 3 {
		t.Fatal(v)
	}
	for _, m := range v.Matches {
		if m.Round != 1 {
			continue
		}
		if m.PlayerA != f.ids[0] && m.PlayerB != f.ids[0] && m.GameID != "" {
			t.Fatal("other match room leaked")
		}
		room := f.acceptMatch(id, m)
		f.get("/api/v1/games/"+room, f.viewer, 404)
		loser := m.PlayerB
		if loser == f.ids[0] {
			loser = m.PlayerA
		}
		f.roomAction(room, loser, "resign", games.Action{}, 200)
	}
	v = f.tour(id, f.ids[0])
	final := v.Matches[2]
	if final.Round != 2 || final.Status != "playing" || final.PlayerA == "" || final.PlayerB == "" {
		t.Fatal(final)
	}
	room := f.acceptMatch(id, final)
	g := f.room(room, final.PlayerA)
	start := int(g.View.(map[string]any)["turn"].(float64))
	players := []string{final.PlayerA, final.PlayerB}
	for i, cell := range []int{0, 3, 1, 4, 2} {
		f.roomAction(room, players[(start+i)%2], "move", games.Action{Kind: "place", To: cell}, 200)
	}
	v = f.tour(id, f.ids[0])
	if v.Status != "finished" || v.Reason != "completed" || v.Champion != players[start] {
		t.Fatal(v)
	}
	scores := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200))
	if len(scores) != 1 || scores[0].ID != f.ids[0] || scores[0].Played != 2 {
		t.Fatal("non-opted-in scores exposed", scores)
	}
	f.tourAction(id, f.ids[0], "hide-score", false, 200)
	if scores := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200)); len(scores) != 0 {
		t.Fatal("visibility revoke failed", scores)
	}
	f.tourAction(id, v.Champion, "show-score", true, 200)
	if score := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200)); len(score) != 1 || score[0].Championships != 1 || score[0].Wins != 2 {
		t.Fatal(score)
	}
	// Other chats are not a scoreboard aggregate.
	other := read[map[string]string](t, f.post("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner, 201))["id"]
	if scores := read[[]competitionScore](t, f.get("/api/v1/chats/"+other+"/game-leaderboard", owner, 200)); len(scores) != 0 {
		t.Fatal(scores)
	}
}

func TestCompetitionDrawReplayBound(t *testing.T) {
	f := newCompTest(t)
	id := f.create(2, false)
	f.tourAction(id, f.ids[1], "accept", false, 200)
	f.tourAction(id, f.ids[0], "start", false, 200)
	var rooms []string
	for attempt := 0; attempt < 3; attempt++ {
		m := f.tour(id, f.ids[0]).Matches[0]
		room := f.acceptMatch(id, m)
		for _, old := range rooms {
			if old == room {
				t.Fatal("replay reused terminal room")
			}
		}
		rooms = append(rooms, room)
		g := f.room(room, m.PlayerA)
		turn := int(g.View.(map[string]any)["turn"].(float64))
		players := []string{m.PlayerA, m.PlayerB}
		for i, cell := range []int{0, 1, 2, 4, 3, 5, 7, 6, 8} {
			f.roomAction(room, players[(turn+i)%2], "move", games.Action{Kind: "place", To: cell}, 200)
		}
	}
	v := f.tour(id, f.ids[0])
	if v.Status != "finished" || v.Reason != "draw_limit" || v.Champion != "" || v.Matches[0].Draws != 3 || v.Matches[0].Attempts != 3 || v.Matches[0].Status != "draw" {
		t.Fatal(v)
	}
}

func TestCompetitionReconnectBlockedMatch(t *testing.T) {
	f := newCompTest(t)
	owner, other := f.ids[0], f.ids[1]
	id := f.create(2, false)
	f.tourAction(id, other, "accept", false, 200)
	f.tourAction(id, owner, "start", false, 200)
	m := f.tour(id, owner).Matches[0]
	room := f.acceptMatch(id, m)
	g := f.room(room, owner)
	// Tournament room privacy cannot be loosened by the creator.
	f.post("/api/v1/games/"+room+"/spectators", map[string]bool{"allow": true}, f.cookies[owner], 409)
	if g.Status != "active" || !g.Tournament {
		t.Fatal(g)
	}
	// SQLite + the same authenticated sessions survive process restart.
	cfg := f.a.cfg
	if err := f.a.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	f.a, f.h = next, next.Handler(nil)
	recovered := f.tour(id, owner)
	if recovered.Revision == 0 || f.room(room, owner).Revision != g.Revision {
		t.Fatal("room/bracket not recovered")
	}
	// Removing a member makes the match unavailable; canceling because of that
	// pauses it rather than silently awarding an offline/removed player a loss.
	f.post(f.base+"/members", map[string]string{"action": "remove", "username": "member"}, f.cookies[owner], 200)
	f.roomAction(room, owner, "cancel", games.Action{}, 200)
	v := f.tour(id, owner)
	if v.Status != "active" || v.Matches[0].Status != "blocked" || v.Matches[0].Winner != "" {
		t.Fatal(v)
	}
	f.get(f.base+"/tournaments/"+id, f.cookies[other], 404)
	f.tourAction(id, owner, "resume", false, 200) // still blocked
	if f.tour(id, owner).Matches[0].Status != "blocked" {
		t.Fatal("unavailable participant resumed")
	}
	f.post(f.base+"/members", map[string]string{"action": "add", "username": "member"}, f.cookies[owner], 200)
	f.tourAction(id, owner, "resume", false, 200)
	v = f.tour(id, owner)
	if v.Matches[0].Status != "playing" || v.Matches[0].GameID == room || v.Matches[0].Attempts != 2 {
		t.Fatal(v)
	}
	f.tourAction(id, owner, "cancel", false, 200)
	v = f.tour(id, owner)
	if v.Status != "cancelled" || v.Matches[0].Status != "cancelled" {
		t.Fatal(v)
	}
	linked := f.room(v.Matches[0].GameID, owner)
	if linked.Status != "cancelled" {
		t.Fatal("linked active game not cancelled", linked)
	}
}
