package app

import (
	"database/sql"
	"net/http"
	"time"
)

func (a *App) watchableGames(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("id")
	if !a.member(w, r, u, id) {
		return
	}
	rows, err := a.db.QueryContext(r.Context(), watchSelect+" AND r.conversation_id=? ORDER BY CASE r.status WHEN 'active' THEN 0 ELSE 1 END,r.updated_at DESC LIMIT 30", u.ID, id)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []GameRoom{}
	for rows.Next() {
		g, e := scanGame(rows)
		if e != nil {
			a.internal(w, e)
			return
		}
		out = append(out, g)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
func (a *App) setSpectators(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct {
		Allow bool `json:"allow"`
	}
	if !decode(w, r, &v) {
		return
	}
	id := r.PathValue("game")
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	g, err := scanGame(tx.QueryRow(gameSelect+" AND r.id=?", u.ID, id))
	if err == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if g.Creator != u.ID {
		fail(w, 403, "forbidden")
		return
	}
	if g.Status == "cancelled" {
		fail(w, 409, "invalid_game_action")
		return
	}
	// Tournament participation consents to the bracket, not public spectators.
	if v.Allow {
		if !a.allowDirectContact(w, r, tx, g.Chat, u.ID) {
			return
		}
		var tied int
		if err = tx.QueryRow("SELECT count(*) FROM game_tournament_match_games WHERE game_id=?", id).Scan(&tied); err != nil {
			a.internal(w, err)
			return
		}
		if tied != 0 {
			fail(w, 409, "invalid_game_action")
			return
		}
	}
	if _, err = tx.Exec("INSERT INTO game_room_options(game_id,allow_spectators) VALUES(?,?) ON CONFLICT(game_id) DO UPDATE SET allow_spectators=excluded.allow_spectators", id, v.Allow); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("UPDATE game_rooms SET revision=revision+1,updated_at=? WHERE id=?", time.Now().UnixMilli(), id); err != nil {
		a.internal(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", g.Chat); err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	a.notifyMembers(r.Context(), g.Chat)
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) rematchGame(w http.ResponseWriter, r *http.Request, u User, _ string) {
	var v struct{}
	if !decode(w, r, &v) {
		return
	}
	if !a.limitKey("rematch:"+u.ID, 30, time.Hour) {
		fail(w, 429, "try_again")
		return
	}
	g, err := scanGame(a.db.QueryRowContext(r.Context(), gameSelect+" AND r.id=?", u.ID, r.PathValue("game")))
	if err == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if g.Tournament || (g.Status != "finished" && g.Status != "cancelled") {
		fail(w, 409, "invalid_game_action")
		return
	}
	if g.Seat < 0 || g.Seat >= len(g.Players) {
		fail(w, 409, "invalid_game_action")
		return
	}
	ids := make([]string, 0, len(g.Players))
	for i := range g.Players {
		p := g.Players[(g.Seat+i)%len(g.Players)]
		if !p.Available {
			fail(w, 409, "invalid_game_players")
			return
		}
		ids = append(ids, p.ID)
	}
	a.newGameRoom(w, r, u, g.Chat, g.Kind, ids, false, g.ID)
}
func (a *App) gameStats(w http.ResponseWriter, r *http.Request, u User, _ string) {
	type stat struct {
		Kind   string `json:"kind"`
		Played int    `json:"played"`
		Wins   int    `json:"wins"`
		Draws  int    `json:"draws"`
		Losses int    `json:"losses"`
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT r.kind,count(*),COALESCE(sum(CASE WHEN EXISTS(SELECT 1 FROM json_each(r.winners) WHERE value=p.seat) THEN 1 ELSE 0 END),0),COALESCE(sum(CASE WHEN json_array_length(r.winners)=0 THEN 1 ELSE 0 END),0) FROM game_rooms r JOIN game_players p ON p.game_id=r.id JOIN members m ON m.conversation_id=r.conversation_id AND m.user_id=p.user_id WHERE p.user_id=? AND r.status='finished' GROUP BY r.kind ORDER BY r.kind`, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []stat{}
	for rows.Next() {
		var v stat
		if err = rows.Scan(&v.Kind, &v.Played, &v.Wins, &v.Draws); err != nil {
			a.internal(w, err)
			return
		}
		v.Losses = v.Played - v.Wins - v.Draws
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
