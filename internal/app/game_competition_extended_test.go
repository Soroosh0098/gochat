package app

import (
	"github.com/Soroosh0098/gochat/internal/games"
	"testing"
)

func TestCompetitionExtendedGamesAndPrivateScoring(t *testing.T) {
	f := newCompTest(t)
	owner := f.cookies[f.ids[0]]
	// New games use the same validated two-player registry; Mafia cannot enroll.
	f.post(f.base+"/tournaments", map[string]any{"kind": "mafia", "title": "Wrong size", "players": []string{f.ids[1]}}, owner, 400)
	f.post(f.base+"/matchmaking", map[string]any{"action": "join", "kind": "mafia"}, owner, 400)
	create := func(kind string) (string, tournamentMatch, string) {
		r := f.post(f.base+"/tournaments", map[string]any{"kind": kind, "title": "Extended cup", "players": []string{f.ids[1]}, "shareScore": true}, owner, 201)
		id := read[map[string]string](t, r)["id"]
		f.tourAction(id, f.ids[1], "accept", false, 200)
		f.tourAction(id, f.ids[0], "start", false, 200)
		m := f.tour(id, f.ids[0]).Matches[0]
		room := f.acceptMatch(id, m)
		f.get("/api/v1/games/"+room, f.viewer, 404)
		f.get("/api/v1/games/"+room, f.outsider, 404)
		f.post("/api/v1/games/"+room+"/spectators", map[string]bool{"allow": true}, owner, 409)
		return id, m, room
	}
	id, m, room := create("chess")
	if !f.room(room, m.PlayerA).Tournament {
		t.Fatal("missing tournament scope")
	}
	// Fool's mate: white f2-f3; black e7-e5; white g2-g4; black Qd8-h4.
	moves := [][2]int{{53, 45}, {12, 28}, {54, 38}, {3, 39}}
	players := []string{m.PlayerA, m.PlayerB}
	for i, s := range moves {
		f.roomAction(room, players[i%2], "move", games.Action{Kind: "move", From: s[0], To: s[1]}, 200)
	}
	tour := f.tour(id, f.ids[0])
	if tour.Status != "finished" || tour.Champion != m.PlayerB {
		t.Fatal(tour)
	}
	f.post("/api/v1/games/"+room+"/rematch", map[string]any{}, owner, 409)
	scores := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200))
	if len(scores) != 1 || scores[0].ID != f.ids[0] || scores[0].Played != 1 {
		t.Fatal(scores)
	}
	f.get(f.base+"/game-leaderboard", f.outsider, 404)
	f.tourAction(id, f.ids[0], "hide-score", false, 200)
	if scores := read[[]competitionScore](t, f.get(f.base+"/game-leaderboard", f.viewer, 200)); len(scores) != 0 {
		t.Fatal(scores)
	}
	_, q, quizRoom := create("quiz")
	f.roomAction(quizRoom, q.PlayerA, "move", games.Action{Kind: "answer", To: 1}, 200)
	one := f.room(quizRoom, q.PlayerA).View.(map[string]any)
	two := f.room(quizRoom, q.PlayerB).View.(map[string]any)
	if one["ownChoice"] != float64(1) || two["ownChoice"] != nil || two["chosen"] != nil || two["correct"] != nil {
		t.Fatal("quiz private choice leakage", one, two)
	}
	f.get("/api/v1/games/"+quizRoom, f.viewer, 404)
}
