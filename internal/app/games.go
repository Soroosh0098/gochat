package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Soroosh0098/gochat/internal/games"
)

type GamePlayer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Username  string `json:"username"`
	Seat      int    `json:"seat"`
	Accepted  bool   `json:"accepted"`
	Available bool   `json:"available"`
}
type GameRoom struct {
	DirectRestricted bool         `json:"directRestricted"`
	Muted            bool         `json:"muted"`
	Spectator        bool         `json:"spectator"`
	WatchAllowed     bool         `json:"watchAllowed"`
	Tournament       bool         `json:"tournament"`
	Turn             int          `json:"turn"`
	ID               string       `json:"id"`
	Chat             string       `json:"chat"`
	Title            string       `json:"title"`
	Kind             string       `json:"kind"`
	Creator          string       `json:"creator"`
	Status           string       `json:"status"`
	Revision         int64        `json:"revision"`
	UpdatedAt        int64        `json:"updatedAt"`
	Seat             int          `json:"seat"`
	Players          []GamePlayer `json:"players"`
	Winners          []int        `json:"winners"`
	View             any          `json:"view,omitempty"`
}

const gameProjection = `SELECT r.id,r.conversation_id,CASE WHEN c.kind='group' THEN c.title ELSE COALESCE((SELECT u.name FROM members other JOIN users u ON u.id=other.user_id WHERE other.conversation_id=c.id AND other.user_id<>m.user_id LIMIT 1),'Direct chat') END,r.kind,r.creator_id,r.status,r.revision,r.updated_at,COALESCE(p.seat,-1),COALESCE(r.winners,'null'),
 COALESCE((SELECT json_group_array(json_object('id',y.user_id,'name',y.name,'username',y.username,'seat',y.seat,'accepted',json(CASE WHEN y.accepted=1 THEN 'true' ELSE 'false' END),'available',json(CASE WHEN y.available=1 THEN 'true' ELSE 'false' END))) FROM
 (SELECT gp.user_id,u.name,u.username,gp.seat,gp.accepted,EXISTS(SELECT 1 FROM members peer WHERE peer.conversation_id=r.conversation_id AND peer.user_id=gp.user_id) AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=gp.user_id) AS available FROM game_players gp JOIN users u ON u.id=gp.user_id WHERE gp.game_id=r.id ORDER BY gp.seat) y),'[]'),
 p.user_id IS NULL,COALESCE(o.allow_spectators,0)=1,CASE WHEN r.status='active' AND json_valid(CAST(r.state AS TEXT)) THEN COALESCE(json_extract(CAST(r.state AS TEXT),'$.turn'),CASE WHEN r.kind='pictionary' AND json_extract(CAST(r.state AS TEXT),'$.phase')='drawing' THEN json_extract(CAST(r.state AS TEXT),'$.drawer') ELSE -1 END,-1) ELSE -1 END,
 (COALESCE((SELECT notifications FROM member_chat_preferences WHERE conversation_id=c.id AND user_id=m.user_id),'all')<>'all' OR (c.kind='direct' AND EXISTS(SELECT 1 FROM members peer JOIN user_blocks b ON ((b.blocker_id=m.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=m.user_id)) WHERE peer.conversation_id=c.id AND peer.user_id<>m.user_id))),
 (c.kind='direct' AND EXISTS(SELECT 1 FROM members peer JOIN user_blocks b ON ((b.blocker_id=m.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=m.user_id)) WHERE peer.conversation_id=c.id AND peer.user_id<>m.user_id)),EXISTS(SELECT 1 FROM game_tournament_match_games gt WHERE gt.game_id=r.id)
 FROM game_rooms r JOIN conversations c ON c.id=r.conversation_id JOIN members m ON m.conversation_id=r.conversation_id LEFT JOIN game_players p ON p.game_id=r.id AND p.user_id=m.user_id LEFT JOIN game_room_options o ON o.game_id=r.id WHERE m.user_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id)`
const gameSelect = gameProjection + ` AND p.user_id IS NOT NULL`
const watchSelect = gameProjection + ` AND p.user_id IS NULL AND o.allow_spectators=1 AND r.status IN ('active','finished') AND NOT EXISTS(SELECT 1 FROM game_tournament_match_games gt WHERE gt.game_id=r.id)`

func scanGame(row scanner) (GameRoom, error) {
	var g GameRoom
	var win, players string
	dest := []any{&g.ID, &g.Chat, &g.Title, &g.Kind, &g.Creator, &g.Status, &g.Revision, &g.UpdatedAt, &g.Seat, &win, &players, &g.Spectator, &g.WatchAllowed, &g.Turn, &g.Muted, &g.DirectRestricted, &g.Tournament}
	e := row.Scan(dest...)
	if e != nil {
		return g, e
	}
	if e = json.Unmarshal([]byte(win), &g.Winners); e != nil {
		return g, e
	}
	e = json.Unmarshal([]byte(players), &g.Players)
	return g, e
}
func (a *App) listGames(w http.ResponseWriter, r *http.Request, u User, _ string) {
	// Open invitations/active games first, then recent finished games.
	rows, e := a.db.QueryContext(r.Context(), gameSelect+` ORDER BY CASE r.status WHEN 'invited' THEN 0 WHEN 'active' THEN 1 ELSE 2 END,r.updated_at DESC LIMIT 100`, u.ID)
	if e != nil {
		a.internal(w, e)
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
	if e = rows.Err(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, out)
}
func (a *App) getGame(w http.ResponseWriter, r *http.Request, u User, _ string) {
	id := r.PathValue("game")
	// A repeatable snapshot keeps the visible revision and private state aligned.
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	g, e := scanGame(tx.QueryRow(gameSelect+" AND r.id=?", u.ID, id))
	if e == sql.ErrNoRows {
		g, e = scanGame(tx.QueryRow(watchSelect+" AND r.id=?", u.ID, id))
	}
	if e == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	var raw []byte
	if e = tx.QueryRow("SELECT state FROM game_rooms WHERE id=?", id).Scan(&raw); e != nil {
		a.internal(w, e)
		return
	}
	if len(raw) > 0 {
		if g.Spectator {
			g.View, e = games.SpectatorView(g.Kind, raw)
		} else {
			g.View, e = games.View(g.Kind, raw, g.Seat)
		}
		if e != nil {
			a.internal(w, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, g)
}
func (a *App) createGame(w http.ResponseWriter, r *http.Request, u User, _ string) {
	chat := r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	if !a.limit(r, "game-create:"+u.ID, 30, time.Hour) {
		fail(w, 429, "try_again")
		return
	}
	var v struct {
		Kind            string   `json:"kind"`
		Players         []string `json:"players"`
		AllowSpectators bool     `json:"allowSpectators,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	min, max := games.Limits(v.Kind)
	n := len(v.Players) + 1
	if min == 0 || n < min || n > max {
		fail(w, 400, "invalid_game_players")
		return
	}
	a.newGameRoom(w, r, u, chat, v.Kind, append([]string{u.ID}, v.Players...), v.AllowSpectators, "")
}
func (a *App) newGameRoom(w http.ResponseWriter, r *http.Request, u User, chat, kind string, ids []string, allow bool, source string) {
	id, e := randomToken(18)
	if e != nil {
		a.internal(w, e)
		return
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	if !a.allowDirectContact(w, r, tx, chat, u.ID) {
		return
	}
	if source != "" {
		var active int
		if err := tx.QueryRow("SELECT 1 FROM members WHERE conversation_id=? AND user_id=?", chat, u.ID).Scan(&active); err != nil {
			if err == sql.ErrNoRows {
				fail(w, 404, "not_found")
			} else {
				a.internal(w, err)
			}
			return
		}
		var existing string
		err := tx.QueryRow("SELECT game_id FROM game_room_options WHERE rematch_of=?", source).Scan(&existing)
		if err == nil {
			reply(w, 200, map[string]string{"id": existing})
			return
		}
		if err != sql.ErrNoRows {
			a.internal(w, err)
			return
		}
	}
	seen := map[string]bool{}
	for _, p := range ids {
		if seen[p] {
			fail(w, 400, "invalid_game_players")
			return
		}
		seen[p] = true
		var ok int
		e = tx.QueryRow(`SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id)`, chat, p).Scan(&ok)
		if e == sql.ErrNoRows {
			fail(w, 400, "invalid_game_players")
			return
		}
		if e != nil {
			a.internal(w, e)
			return
		}
		var active int
		if e = tx.QueryRow(`SELECT count(*) FROM game_rooms r JOIN game_players p ON p.game_id=r.id WHERE p.user_id=? AND r.status IN ('active','invited')`, p).Scan(&active); e != nil {
			a.internal(w, e)
			return
		}
		if active >= 20 {
			fail(w, 409, "game_limit")
			return
		}
	}
	now := time.Now().UnixMilli()
	if _, e = tx.Exec("INSERT INTO game_rooms(id,conversation_id,kind,creator_id,status,created_at,updated_at) VALUES(?,?,?,?,'invited',?,?)", id, chat, kind, u.ID, now, now); e != nil {
		a.internal(w, e)
		return
	}
	var rematch any
	if source != "" {
		rematch = source
	}
	if _, e = tx.Exec("INSERT INTO game_room_options(game_id,allow_spectators,rematch_of) VALUES(?,?,?)", id, allow, rematch); e != nil {
		a.internal(w, e)
		return
	}
	for seat, p := range ids {
		if _, e = tx.Exec("INSERT INTO game_players(game_id,user_id,seat,accepted) VALUES(?,?,?,?)", id, p, seat, seat == 0); e != nil {
			a.internal(w, e)
			return
		}
	}
	// Link an immutable, server-owned timeline event to the game. A blank
	// message body is deliberate even in encrypted chats; no plaintext is sent
	// through their protected message endpoint.
	// Do not expose the room ID indirectly through the ordinary clientId field.
	eventToken, e := randomToken(18)
	if e != nil {
		a.internal(w, e)
		return
	}
	event, e := tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,'',?)", chat, u.ID, "game-event:"+eventToken, now)
	if e != nil {
		a.internal(w, e)
		return
	}
	eventID, e := event.LastInsertId()
	if e != nil {
		a.internal(w, e)
		return
	}
	if _, e = tx.Exec("INSERT INTO game_invitation_messages(message_id,game_id) VALUES(?,?)", eventID, id); e != nil {
		a.internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	a.notifyMembers(r.Context(), chat)
	reply(w, 201, map[string]string{"id": id})
}
func (a *App) gameAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	if !a.limit(r, "game-action:"+u.ID, 180, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	id := r.PathValue("game")
	var v struct {
		Revision int64        `json:"revision"`
		Action   string       `json:"action"`
		Move     games.Action `json:"move,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	g, e := scanGame(tx.QueryRow(gameSelect+" AND r.id=?", u.ID, id))
	if e == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	if (v.Action == "accept" || v.Action == "move") && !a.allowDirectContact(w, r, tx, g.Chat, u.ID) {
		return
	}
	if g.Revision != v.Revision {
		fail(w, 409, "game_changed")
		return
	}
	var raw []byte
	if e = tx.QueryRow("SELECT state FROM game_rooms WHERE id=?", id).Scan(&raw); e != nil {
		a.internal(w, e)
		return
	}
	status := g.Status
	var wins []int
	unavailable := false
	for _, p := range g.Players {
		if !p.Available {
			unavailable = true
		}
	}
	switch v.Action {
	case "accept":
		if status != "invited" || g.Players[g.Seat].Accepted || unavailable {
			fail(w, 409, "invalid_game_action")
			return
		}
		if _, e = tx.Exec("UPDATE game_players SET accepted=1 WHERE game_id=? AND user_id=?", id, u.ID); e != nil {
			a.internal(w, e)
			return
		}
		remaining := 0
		if e = tx.QueryRow("SELECT count(*) FROM game_players WHERE game_id=? AND accepted=0", id).Scan(&remaining); e != nil {
			a.internal(w, e)
			return
		}
		if remaining == 0 {
			res, e := games.New(g.Kind, len(g.Players))
			if e != nil {
				a.internal(w, e)
				return
			}
			raw = res.State
			status = "active"
		}
	case "decline":
		if status != "invited" || g.Creator == u.ID {
			fail(w, 409, "invalid_game_action")
			return
		}
		status = "cancelled"
	case "cancel":
		if status != "invited" && status != "active" {
			fail(w, 409, "invalid_game_action")
			return
		}
		if !unavailable && !(status == "invited" && g.Creator == u.ID) {
			fail(w, 403, "forbidden")
			return
		}
		status = "cancelled"
	case "resign":
		if status != "active" {
			fail(w, 409, "invalid_game_action")
			return
		}
		if len(g.Players) == 2 || g.Kind == "hokm" {
			status = "finished"
			wins = []int{}
			for _, p := range g.Players {
				if (g.Kind == "hokm" && p.Seat%2 != g.Seat%2) || (len(g.Players) == 2 && p.Seat != g.Seat) {
					wins = append(wins, p.Seat)
				}
			}
		} else {
			status = "cancelled"
		}
	case "move":
		if status != "active" || unavailable {
			fail(w, 409, "invalid_game_action")
			return
		}
		res, e := games.Move(g.Kind, raw, g.Seat, v.Move)
		if e != nil {
			fail(w, 400, "invalid_move")
			return
		}
		raw = res.State
		if res.Winners != nil {
			status = "finished"
			wins = res.Winners
		}
	default:
		fail(w, 400, "invalid_game_action")
		return
	}
	winnerJSON, e := json.Marshal(wins)
	if e != nil {
		a.internal(w, e)
		return
	}
	res, e := tx.Exec("UPDATE game_rooms SET state=?,status=?,winners=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?", raw, status, string(winnerJSON), time.Now().UnixMilli(), id, g.Revision)
	if e != nil {
		a.internal(w, e)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		fail(w, 409, "game_changed")
		return
	}
	if e = competitionGameTerminal(r.Context(), tx, g, status, v.Action, u.ID, wins, unavailable); e != nil {
		a.internal(w, e)
		return
	}
	// Acceptance/status changes affect the invitation visible to chat members.
	// Ordinary gameplay moves do not invalidate message pages or broadcast to
	// nonparticipants.
	timelineChanged := status != g.Status || v.Action == "accept"
	if timelineChanged {
		if _, e = tx.Exec("INSERT INTO conversation_revisions(conversation_id,revision) VALUES(?,1) ON CONFLICT(conversation_id) DO UPDATE SET revision=revision+1", g.Chat); e != nil {
			a.internal(w, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	if timelineChanged {
		a.notifyMembers(r.Context(), g.Chat)
	} else {
		for _, p := range g.Players {
			a.hub.notify(p.ID)
		}
	}
	reply(w, 200, map[string]bool{"ok": true})
}
