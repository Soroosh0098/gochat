package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Soroosh0098/gochat/internal/games"
)

const competitionQueueTTL = 15 * time.Minute
const competitionMaxAttempts = 6

var errCompetitionUnavailable = errors.New("competition_unavailable")
var errCompetitionLimit = errors.New("competition_limit")

func competitionTwoPlayers(kind string) bool {
	min, max := games.Limits(kind)
	return min > 0 && min <= 2 && max >= 2
}

func competitionAvailable(ctx context.Context, tx *sql.Tx, chat, user string) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM members m WHERE m.conversation_id=? AND m.user_id=? AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=m.user_id)`, chat, user).Scan(&n)
	return n == 1, err
}

func competitionEligible(ctx context.Context, tx *sql.Tx, chat string, users []string) error {
	seen := map[string]bool{}
	for _, id := range users {
		if id == "" || seen[id] {
			return errCompetitionUnavailable
		}
		seen[id] = true
		available, err := competitionAvailable(ctx, tx, chat, id)
		if err != nil {
			return err
		}
		if !available {
			return errCompetitionUnavailable
		}
		var active int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM game_rooms g JOIN game_players p ON p.game_id=g.id WHERE p.user_id=? AND g.status IN ('invited','active')`, id).Scan(&active); err != nil {
			return err
		}
		if active >= 20 {
			return errCompetitionLimit
		}
	}
	return nil
}

// Competition-generated game rooms are normal authenticated, non-spectatable
// invitation rooms. Matchmaking explicitly opts in to the first acceptance;
// tournament participants accept their particular assigned match independently.
// No new engine, private messages, game moves, or automatic accept by strangers.
func competitionInsertGame(ctx context.Context, tx *sql.Tx, chat, kind, creator string, users []string, firstAccepted, timeline bool) (string, error) {
	if !competitionTwoPlayers(kind) || len(users) != 2 {
		return "", errCompetitionUnavailable
	}
	// Recheck at the room-creation boundary, including bracket advancement.
	blocked, err := directRestricted(ctx, tx, chat, users[0])
	if err != nil {
		return "", err
	}
	if blocked {
		return "", errCompetitionUnavailable
	}
	if err := competitionEligible(ctx, tx, chat, users); err != nil {
		return "", err
	}
	id, err := randomToken(18)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, `INSERT INTO game_rooms(id,conversation_id,kind,creator_id,status,created_at,updated_at) VALUES(?,?,?,?,'invited',?,?)`, id, chat, kind, creator, now, now); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO game_room_options(game_id,allow_spectators) VALUES(?,0)`, id); err != nil {
		return "", err
	}
	for i, user := range users {
		if _, err = tx.ExecContext(ctx, `INSERT INTO game_players(game_id,user_id,seat,accepted) VALUES(?,?,?,?)`, id, user, i, firstAccepted && i == 0); err != nil {
			return "", err
		}
	}
	if timeline {
		// Explicit matchmaking opt-in may generate a normal game invitation.
		// The message body is intentionally blank, also in encrypted chats.
		token, err := randomToken(18)
		if err != nil {
			return "", err
		}
		ev, err := tx.ExecContext(ctx, `INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,'',?)`, chat, creator, "game-event:"+token, now)
		if err != nil {
			return "", err
		}
		mid, err := ev.LastInsertId()
		if err != nil {
			return "", err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO game_invitation_messages(message_id,game_id) VALUES(?,?)`, mid, id); err != nil {
			return "", err
		}
	}
	return id, nil
}

type competitionQueue struct {
	Status    string `json:"status"`
	Kind      string `json:"kind,omitempty"`
	GameID    string `json:"gameId,omitempty"`
	ExpiresAt int64  `json:"expiresAt,omitempty"`
}

func queueSnapshot(ctx context.Context, tx *sql.Tx, chat, user string, now int64) (competitionQueue, error) {
	var q competitionQueue
	var gameID sql.NullString
	var gameStatus sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT q.kind,q.expires_at,q.game_id,g.status FROM game_matchmaking q LEFT JOIN game_rooms g ON g.id=q.game_id WHERE q.conversation_id=? AND q.user_id=?`, chat, user).Scan(&q.Kind, &q.ExpiresAt, &gameID, &gameStatus)
	if err == sql.ErrNoRows {
		return competitionQueue{Status: "idle"}, nil
	}
	if err != nil {
		return q, err
	}
	if gameID.Valid && (gameStatus.String == "invited" || gameStatus.String == "active") {
		q.Status, q.GameID, q.ExpiresAt = "matched", gameID.String, 0
		return q, nil
	}
	if !gameID.Valid && q.ExpiresAt > now {
		q.Status = "waiting"
		return q, nil
	}
	return competitionQueue{Status: "idle"}, nil
}

func (a *App) gameQueueStatus(w http.ResponseWriter, r *http.Request, u User, _ string) {
	chat := r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	ok, err := competitionAvailable(r.Context(), tx, chat, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	q, err := queueSnapshot(r.Context(), tx, chat, u.ID, time.Now().UnixMilli())
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, q)
}

func (a *App) gameQueueAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat := r.Context(), r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	if !a.limitKey("competition-queue:"+u.ID, 30, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	var v struct {
		Action string `json:"action"`
		Kind   string `json:"kind,omitempty"`
	}
	if !decode(w, r, &v) {
		return
	}
	if (v.Action != "join" && v.Action != "leave") || (v.Action == "join" && !competitionTwoPlayers(v.Kind)) {
		fail(w, 400, "invalid_game_players")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback()
	if v.Action == "join" && !a.allowDirectContact(w, r, tx, chat, u.ID) {
		return
	}
	ok, err := competitionAvailable(ctx, tx, chat, u.ID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	now := time.Now().UnixMilli()
	q, err := queueSnapshot(ctx, tx, chat, u.ID, now)
	if err != nil {
		a.internal(w, err)
		return
	}
	if v.Action == "leave" {
		if q.Status == "matched" {
			fail(w, 409, "game_changed")
			return
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM game_matchmaking WHERE conversation_id=? AND user_id=?`, chat, u.ID); err != nil {
			a.internal(w, err)
			return
		}
		if err = tx.Commit(); err != nil {
			a.internal(w, err)
			return
		}
		reply(w, 200, competitionQueue{Status: "idle"})
		return
	}
	if q.Status == "matched" {
		reply(w, 200, q)
		return
	}
	if err = competitionEligible(ctx, tx, chat, []string{u.ID}); err != nil {
		if errors.Is(err, errCompetitionLimit) {
			fail(w, 409, "game_limit")
		} else if errors.Is(err, errCompetitionUnavailable) {
			fail(w, 404, "not_found")
		} else {
			a.internal(w, err)
		}
		return
	}
	// Expired or completed queue rows are never offered for a new match.
	if _, err = tx.ExecContext(ctx, `DELETE FROM game_matchmaking WHERE conversation_id=? AND ((game_id IS NULL AND expires_at<=?) OR game_id IN (SELECT id FROM game_rooms WHERE status IN ('finished','cancelled')))`, chat, now); err != nil {
		a.internal(w, err)
		return
	}
	var waiting int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM game_matchmaking WHERE user_id=? AND game_id IS NULL AND expires_at>?`, u.ID, now).Scan(&waiting); err != nil {
		a.internal(w, err)
		return
	}
	if waiting >= 5 && q.Status != "waiting" {
		fail(w, 409, "game_limit")
		return
	}
	expires := now + competitionQueueTTL.Milliseconds()
	if _, err = tx.ExecContext(ctx, `INSERT INTO game_matchmaking(conversation_id,user_id,kind,queued_at,expires_at,game_id) VALUES(?,?,?,?,?,NULL)
 ON CONFLICT(conversation_id,user_id) DO UPDATE SET kind=excluded.kind,queued_at=CASE WHEN game_matchmaking.kind=excluded.kind THEN game_matchmaking.queued_at ELSE excluded.queued_at END,expires_at=excluded.expires_at,game_id=NULL`, chat, u.ID, v.Kind, now, expires); err != nil {
		a.internal(w, err)
		return
	}
	var opponent string
	err = tx.QueryRowContext(ctx, `SELECT q.user_id FROM game_matchmaking q JOIN members m ON m.conversation_id=q.conversation_id AND m.user_id=q.user_id
 WHERE q.conversation_id=? AND q.kind=? AND q.user_id<>? AND q.game_id IS NULL AND q.expires_at>? AND
 NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=q.user_id) AND
 (SELECT count(*) FROM game_rooms g JOIN game_players p ON p.game_id=g.id WHERE p.user_id=q.user_id AND g.status IN ('invited','active'))<20
 ORDER BY q.queued_at,q.user_id LIMIT 1`, chat, v.Kind, u.ID, now).Scan(&opponent)
	result := competitionQueue{Status: "waiting", Kind: v.Kind, ExpiresAt: expires}
	if err == nil {
		id, e := competitionInsertGame(ctx, tx, chat, v.Kind, u.ID, []string{u.ID, opponent}, true, true)
		if e != nil {
			a.internal(w, e)
			return
		}
		if _, e = tx.ExecContext(ctx, `UPDATE game_matchmaking SET game_id=?,expires_at=? WHERE conversation_id=? AND user_id IN (?,?)`, id, now, chat, u.ID, opponent); e != nil {
			a.internal(w, e)
			return
		}
		result = competitionQueue{Status: "matched", Kind: v.Kind, GameID: id}
	} else if err != sql.ErrNoRows {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.internal(w, err)
		return
	}
	if opponent != "" {
		a.notifyMembers(ctx, chat)
	}
	reply(w, 200, result)
}

type tournamentPlayer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Position  int    `json:"position"`
	Accepted  bool   `json:"accepted"`
	ShowScore bool   `json:"showScore"`
	Available bool   `json:"available"`
}
type tournamentMatch struct {
	Round    int    `json:"round"`
	Slot     int    `json:"slot"`
	PlayerA  string `json:"playerA,omitempty"`
	PlayerB  string `json:"playerB,omitempty"`
	Winner   string `json:"winner,omitempty"`
	Status   string `json:"status"`
	GameID   string `json:"gameId,omitempty"`
	Draws    int    `json:"draws"`
	Attempts int    `json:"attempts"`
}
type tournament struct {
	ID         string             `json:"id"`
	Chat       string             `json:"chat"`
	Organizer  string             `json:"organizer"`
	Title      string             `json:"title"`
	Kind       string             `json:"kind"`
	Status     string             `json:"status"`
	Seats      int                `json:"seats"`
	RoundCount int                `json:"roundCount"`
	Champion   string             `json:"champion,omitempty"`
	Reason     string             `json:"reason,omitempty"`
	Revision   int64              `json:"revision"`
	UpdatedAt  int64              `json:"updatedAt"`
	Players    []tournamentPlayer `json:"players"`
	Matches    []tournamentMatch  `json:"matches"`
}

const tournamentColumns = `t.id,t.conversation_id,t.organizer_id,t.title,t.kind,t.status,t.seats,t.round_count,COALESCE(t.champion_id,''),t.reason,t.revision,t.updated_at`
const tournamentScope = ` FROM game_tournaments t JOIN game_tournament_players self ON self.tournament_id=t.id AND self.user_id=? JOIN members mem ON mem.conversation_id=t.conversation_id AND mem.user_id=self.user_id WHERE t.conversation_id=? AND NOT EXISTS(SELECT 1 FROM account_state acc WHERE acc.user_id=self.user_id)`

func scanTournament(row scanner) (t tournament, e error) {
	e = row.Scan(&t.ID, &t.Chat, &t.Organizer, &t.Title, &t.Kind, &t.Status, &t.Seats, &t.RoundCount, &t.Champion, &t.Reason, &t.Revision, &t.UpdatedAt)
	t.Players = []tournamentPlayer{}
	t.Matches = []tournamentMatch{}
	return
}
func hydrateTournamentPlayers(ctx context.Context, tx *sql.Tx, t *tournament) error {
	rows, e := tx.QueryContext(ctx, `SELECT p.user_id,CASE WHEN EXISTS(SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=p.user_id) AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=p.user_id) THEN u.name ELSE '' END,p.position,p.accepted,p.show_score,EXISTS(SELECT 1 FROM members m WHERE m.conversation_id=? AND m.user_id=p.user_id) AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=p.user_id) FROM game_tournament_players p JOIN users u ON u.id=p.user_id WHERE p.tournament_id=? ORDER BY p.position`, t.Chat, t.Chat, t.ID)
	if e != nil {
		return e
	}
	for rows.Next() {
		var p tournamentPlayer
		if e = rows.Scan(&p.ID, &p.Name, &p.Position, &p.Accepted, &p.ShowScore, &p.Available); e != nil {
			rows.Close()
			return e
		}
		t.Players = append(t.Players, p)
	}
	e = rows.Err()
	rows.Close()
	return e
}
func hydrateTournament(ctx context.Context, tx *sql.Tx, t *tournament) error {
	if e := hydrateTournamentPlayers(ctx, tx, t); e != nil {
		return e
	}
	rows, e := tx.QueryContext(ctx, `SELECT round,slot,COALESCE(player_a,''),COALESCE(player_b,''),COALESCE(winner_id,''),status,COALESCE(game_id,''),draws,attempts FROM game_tournament_matches WHERE tournament_id=? ORDER BY round,slot`, t.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var m tournamentMatch
		if e = rows.Scan(&m.Round, &m.Slot, &m.PlayerA, &m.PlayerB, &m.Winner, &m.Status, &m.GameID, &m.Draws, &m.Attempts); e != nil {
			return e
		}
		t.Matches = append(t.Matches, m)
	}
	return rows.Err()
}
func competitionRedact(t *tournament, viewer string) {
	for i := range t.Players {
		if t.Players[i].ID != viewer {
			t.Players[i].ShowScore = false
		}
	}
	for i := range t.Matches {
		m := &t.Matches[i]
		if m.PlayerA != viewer && m.PlayerB != viewer {
			m.GameID = ""
		}
	}
}
func scopedTournament(ctx context.Context, tx *sql.Tx, chat, user, id string) (t tournament, e error) {
	t, e = scanTournament(tx.QueryRowContext(ctx, "SELECT "+tournamentColumns+tournamentScope+" AND t.id=?", user, chat, id))
	if e != nil {
		return
	}
	e = hydrateTournament(ctx, tx, &t)
	return
}
func (a *App) listTournaments(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat := r.Context(), r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "SELECT "+tournamentColumns+tournamentScope+` ORDER BY CASE t.status WHEN 'invited' THEN 0 WHEN 'active' THEN 1 ELSE 2 END,t.updated_at DESC LIMIT 50`, u.ID, chat)
	if e != nil {
		a.internal(w, e)
		return
	}
	out := []tournament{}
	for rows.Next() {
		t, e := scanTournament(rows)
		if e != nil {
			rows.Close()
			a.internal(w, e)
			return
		}
		out = append(out, t)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		a.internal(w, e)
		return
	}
	for i := range out {
		if e = hydrateTournamentPlayers(ctx, tx, &out[i]); e != nil {
			a.internal(w, e)
			return
		}
		competitionRedact(&out[i], u.ID)
	}
	reply(w, 200, out)
}
func (a *App) getTournament(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat := r.Context(), r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	t, e := scopedTournament(ctx, tx, chat, u.ID, r.PathValue("tournament"))
	if e == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	competitionRedact(&t, u.ID)
	reply(w, 200, t)
}
func (a *App) createTournament(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat := r.Context(), r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	if !a.limitKey("tournament-create:"+u.ID, 10, time.Hour) {
		fail(w, 429, "try_again")
		return
	}
	var v struct {
		Title      string   `json:"title"`
		Kind       string   `json:"kind"`
		Players    []string `json:"players"`
		ShareScore bool     `json:"shareScore"`
	}
	if !decode(w, r, &v) {
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	n := len(v.Players) + 1
	if v.Title == "" || utf8.RuneCountInString(v.Title) > 60 || (n != 2 && n != 4 && n != 8) || !competitionTwoPlayers(v.Kind) {
		fail(w, 400, "invalid_game_players")
		return
	}
	rounds := 1
	if n == 4 {
		rounds = 2
	} else if n == 8 {
		rounds = 3
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	if !a.allowDirectContact(w, r, tx, chat, u.ID) {
		return
	}
	ids := append([]string{u.ID}, v.Players...)
	if e = competitionEligible(ctx, tx, chat, ids); e != nil {
		if errors.Is(e, errCompetitionUnavailable) {
			fail(w, 400, "invalid_game_players")
		} else if errors.Is(e, errCompetitionLimit) {
			fail(w, 409, "game_limit")
		} else {
			a.internal(w, e)
		}
		return
	}
	var active int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM game_tournaments WHERE conversation_id=? AND status IN ('invited','active')`, chat).Scan(&active); e != nil {
		a.internal(w, e)
		return
	}
	if active >= 8 {
		fail(w, 409, "game_limit")
		return
	}
	for _, user := range ids {
		if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM game_tournaments t JOIN game_tournament_players p ON p.tournament_id=t.id WHERE p.user_id=? AND t.status IN ('invited','active')`, user).Scan(&active); e != nil {
			a.internal(w, e)
			return
		}
		if active >= 5 {
			fail(w, 409, "game_limit")
			return
		}
	}
	id, e := randomToken(18)
	if e != nil {
		a.internal(w, e)
		return
	}
	now := time.Now().UnixMilli()
	if _, e = tx.ExecContext(ctx, `INSERT INTO game_tournaments(id,conversation_id,organizer_id,title,kind,status,seats,round_count,created_at,updated_at) VALUES(?,?,?,?,?,'invited',?,?,?,?)`, id, chat, u.ID, v.Title, v.Kind, n, rounds, now, now); e != nil {
		a.internal(w, e)
		return
	}
	for i, user := range ids {
		if _, e = tx.ExecContext(ctx, `INSERT INTO game_tournament_players(tournament_id,user_id,position,accepted,show_score) VALUES(?,?,?,?,?)`, id, user, i, i == 0, i == 0 && v.ShareScore); e != nil {
			a.internal(w, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	for _, id := range ids {
		a.hub.notify(id)
	}
	reply(w, 201, map[string]string{"id": id})
}

func competitionShuffle(ids []string) error {
	for i := len(ids) - 1; i > 0; i-- {
		j, e := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if e != nil {
			return e
		}
		k := int(j.Int64())
		ids[i], ids[k] = ids[k], ids[i]
	}
	return nil
}
func bumpTournament(ctx context.Context, tx *sql.Tx, id string) error {
	_, e := tx.ExecContext(ctx, `UPDATE game_tournaments SET revision=revision+1,updated_at=? WHERE id=?`, time.Now().UnixMilli(), id)
	return e
}
func competitionCancelRooms(ctx context.Context, tx *sql.Tx, id string) error {
	now := time.Now().UnixMilli()
	if _, e := tx.ExecContext(ctx, `UPDATE game_rooms SET status='cancelled',winners=NULL,revision=revision+1,updated_at=? WHERE status IN ('active','invited') AND id IN (SELECT game_id FROM game_tournament_match_games WHERE tournament_id=?)`, now, id); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status='cancelled' WHERE tournament_id=? AND status NOT IN ('won','draw')`, id)
	return e
}
func competitionEnd(ctx context.Context, tx *sql.Tx, id, status, reason string, champion any) error {
	if status == "cancelled" || reason == "draw_limit" || reason == "attempt_limit" {
		if e := competitionCancelRooms(ctx, tx, id); e != nil {
			return e
		}
	}
	_, e := tx.ExecContext(ctx, `UPDATE game_tournaments SET status=?,reason=?,champion_id=? WHERE id=?`, status, reason, champion, id)
	return e
}

// Creates only one room for a given match attempt. A full table or unavailable
// participant blocks the bracket rather than forfeiting someone for disconnecting.
// The explicit Resume action can retry after the participants return.
func competitionStartMatches(ctx context.Context, tx *sql.Tx, t tournament) error {
	rows, e := tx.QueryContext(ctx, `SELECT round,slot,player_a,player_b,draws,attempts FROM game_tournament_matches WHERE tournament_id=? AND status IN ('waiting','blocked') AND player_a IS NOT NULL AND player_b IS NOT NULL ORDER BY round,slot`, t.ID)
	if e != nil {
		return e
	}
	var matches []tournamentMatch
	for rows.Next() {
		var m tournamentMatch
		if e = rows.Scan(&m.Round, &m.Slot, &m.PlayerA, &m.PlayerB, &m.Draws, &m.Attempts); e != nil {
			rows.Close()
			return e
		}
		matches = append(matches, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, m := range matches {
		if m.Attempts >= competitionMaxAttempts {
			return competitionEnd(ctx, tx, t.ID, "finished", "attempt_limit", nil)
		}
		// Tournament creation is already explicitly authorized by the organizer;
		// both players still accept their particular match. No timeline message
		// is written for an automatically advanced bracket.
		room, e := competitionInsertGame(ctx, tx, t.Chat, t.Kind, t.Organizer, []string{m.PlayerA, m.PlayerB}, false, false)
		if errors.Is(e, errCompetitionUnavailable) || errors.Is(e, errCompetitionLimit) {
			if _, e = tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status='blocked',game_id=NULL WHERE tournament_id=? AND round=? AND slot=?`, t.ID, m.Round, m.Slot); e != nil {
				return e
			}
			continue
		}
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO game_tournament_match_games(game_id,tournament_id,round,slot,attempt) VALUES(?,?,?,?,?)`, room, t.ID, m.Round, m.Slot, m.Attempts+1); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status='playing',game_id=?,attempts=attempts+1 WHERE tournament_id=? AND round=? AND slot=?`, room, t.ID, m.Round, m.Slot); e != nil {
			return e
		}
	}
	return nil
}

func (a *App) tournamentAction(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat, id := r.Context(), r.PathValue("id"), r.PathValue("tournament")
	if !a.member(w, r, u, chat) {
		return
	}
	if !a.limitKey("tournament-action:"+u.ID, 60, time.Minute) {
		fail(w, 429, "try_again")
		return
	}
	var v struct {
		Revision   int64  `json:"revision"`
		Action     string `json:"action"`
		ShareScore bool   `json:"shareScore"`
	}
	if !decode(w, r, &v) {
		return
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer tx.Rollback()
	t, e := scopedTournament(ctx, tx, chat, u.ID, id)
	if e == sql.ErrNoRows {
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	if (v.Action == "accept" || v.Action == "start" || v.Action == "resume" || v.Action == "show-score") && !a.allowDirectContact(w, r, tx, chat, u.ID) {
		return
	}
	if t.Revision != v.Revision {
		fail(w, 409, "game_changed")
		return
	}
	var me tournamentPlayer
	allAccepted, allAvailable := true, true
	for _, p := range t.Players {
		if p.ID == u.ID {
			me = p
		}
		allAccepted = allAccepted && p.Accepted
		allAvailable = allAvailable && p.Available
	}
	invalid := func() { fail(w, 409, "invalid_game_action") }
	switch v.Action {
	case "accept":
		if t.Status != "invited" || me.Accepted || !me.Available {
			invalid()
			return
		}
		_, e = tx.ExecContext(ctx, `UPDATE game_tournament_players SET accepted=1,show_score=? WHERE tournament_id=? AND user_id=?`, v.ShareScore, id, u.ID)
	case "decline":
		if t.Status != "invited" || u.ID == t.Organizer || me.Accepted {
			invalid()
			return
		}
		e = competitionEnd(ctx, tx, id, "cancelled", "invitation_declined", nil)
	case "cancel":
		if t.Status != "invited" && t.Status != "active" {
			invalid()
			return
		}
		if u.ID != t.Organizer && allAvailable {
			fail(w, 403, "forbidden")
			return
		}
		e = competitionEnd(ctx, tx, id, "cancelled", "cancelled", nil)
	case "start":
		if u.ID != t.Organizer {
			fail(w, 403, "forbidden")
			return
		}
		if t.Status != "invited" || !allAccepted || !allAvailable {
			invalid()
			return
		}
		ids := make([]string, 0, t.Seats)
		for _, p := range t.Players {
			ids = append(ids, p.ID)
		}
		if e = competitionShuffle(ids); e != nil {
			break
		}
		if _, e = tx.ExecContext(ctx, `UPDATE game_tournaments SET status='active' WHERE id=?`, id); e != nil {
			break
		}
		for round := 1; round <= t.RoundCount && e == nil; round++ {
			for slot := 0; slot < t.Seats>>round; slot++ {
				var one, two any
				if round == 1 {
					one, two = ids[slot*2], ids[slot*2+1]
				}
				_, e = tx.ExecContext(ctx, `INSERT INTO game_tournament_matches(tournament_id,round,slot,player_a,player_b,status) VALUES(?,?,?,?,?,'waiting')`, id, round, slot, one, two)
				if e != nil {
					break
				}
			}
		}
		if e == nil {
			e = competitionStartMatches(ctx, tx, t)
		}
	case "resume":
		if t.Status != "active" || !me.Accepted {
			invalid()
			return
		}
		e = competitionStartMatches(ctx, tx, t)
	case "show-score", "hide-score":
		if !me.Accepted {
			invalid()
			return
		}
		_, e = tx.ExecContext(ctx, `UPDATE game_tournament_players SET show_score=? WHERE tournament_id=? AND user_id=?`, v.Action == "show-score", id, u.ID)
	default:
		fail(w, 400, "invalid_game_action")
		return
	}
	if e != nil {
		a.internal(w, e)
		return
	}
	if e = bumpTournament(ctx, tx, id); e != nil {
		a.internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		a.internal(w, e)
		return
	}
	a.notifyMembers(ctx, chat)
	reply(w, 200, map[string]bool{"ok": true})
}

// Runs in the same transaction as the authenticated authoritative game result.
// A stale revision cannot advance a match twice. Ordinary private games have
// no competition link and never affect the bracket or public scoreboard.
func competitionGameTerminal(ctx context.Context, tx *sql.Tx, g GameRoom, status, action, actor string, wins []int, unavailable bool) error {
	if status != "finished" && status != "cancelled" {
		return nil
	}
	var t tournament
	var m tournamentMatch
	e := tx.QueryRowContext(ctx, `SELECT t.id,t.conversation_id,t.organizer_id,t.kind,t.round_count,t.status,m.round,m.slot,COALESCE(m.player_a,''),COALESCE(m.player_b,''),m.draws,m.attempts
 FROM game_tournament_match_games l JOIN game_tournaments t ON t.id=l.tournament_id JOIN game_tournament_matches m ON m.tournament_id=l.tournament_id AND m.round=l.round AND m.slot=l.slot
 WHERE l.game_id=? AND m.game_id=l.game_id AND m.status='playing'`, g.ID).Scan(&t.ID, &t.Chat, &t.Organizer, &t.Kind, &t.RoundCount, &t.Status, &m.Round, &m.Slot, &m.PlayerA, &m.PlayerB, &m.Draws, &m.Attempts)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if t.Status != "active" {
		return nil
	}
	if t.Chat != g.Chat || len(g.Players) != 2 || g.Players[0].ID != m.PlayerA || g.Players[1].ID != m.PlayerB {
		return errors.New("invalid tournament room link")
	}
	winner := ""
	if status == "finished" && len(wins) == 1 && wins[0] >= 0 && wins[0] < len(g.Players) {
		winner = g.Players[wins[0]].ID
	}
	if status == "cancelled" && (action == "decline" || (action == "cancel" && !unavailable)) {
		if actor == m.PlayerA {
			winner = m.PlayerB
		} else if actor == m.PlayerB {
			winner = m.PlayerA
		}
	}
	if winner == "" {
		if status == "cancelled" {
			if _, e = tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status='blocked',game_id=NULL WHERE tournament_id=? AND round=? AND slot=?`, t.ID, m.Round, m.Slot); e != nil {
				return e
			}
		} else {
			m.Draws++
			next := "waiting"
			if m.Draws >= 3 {
				next = "draw"
			}
			if _, e = tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status=?,draws=?,game_id=CASE WHEN ?='draw' THEN game_id ELSE NULL END WHERE tournament_id=? AND round=? AND slot=?`, next, m.Draws, next, t.ID, m.Round, m.Slot); e != nil {
				return e
			}
			if m.Draws >= 3 {
				if e = competitionEnd(ctx, tx, t.ID, "finished", "draw_limit", nil); e != nil {
					return e
				}
			} else if e = competitionStartMatches(ctx, tx, t); e != nil {
				return e
			}
		}
		return bumpTournament(ctx, tx, t.ID)
	}
	if _, e = tx.ExecContext(ctx, `UPDATE game_tournament_matches SET status='won',winner_id=? WHERE tournament_id=? AND round=? AND slot=?`, winner, t.ID, m.Round, m.Slot); e != nil {
		return e
	}
	if m.Round == t.RoundCount {
		if e = competitionEnd(ctx, tx, t.ID, "finished", "completed", winner); e != nil {
			return e
		}
	} else {
		column := "player_a"
		if m.Slot%2 == 1 {
			column = "player_b"
		}
		if _, e = tx.ExecContext(ctx, "UPDATE game_tournament_matches SET "+column+"=? WHERE tournament_id=? AND round=? AND slot=?", winner, t.ID, m.Round+1, m.Slot/2); e != nil {
			return e
		}
		if e = competitionStartMatches(ctx, tx, t); e != nil {
			return e
		}
	}
	return bumpTournament(ctx, tx, t.ID)
}

type competitionScore struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Played        int    `json:"played"`
	Wins          int    `json:"wins"`
	Championships int    `json:"championships"`
}

func (a *App) competitionLeaderboard(w http.ResponseWriter, r *http.Request, u User, _ string) {
	ctx, chat := r.Context(), r.PathValue("id")
	if !a.member(w, r, u, chat) {
		return
	}
	// Only explicit per-tournament leaderboard opt-in, current chat members,
	// and resolved bracket matches. No regular game histories or private chats.
	rows, e := a.db.QueryContext(ctx, `SELECT u.id,u.name,
 count(m.round),COALESCE(sum(CASE WHEN m.winner_id=u.id THEN 1 ELSE 0 END),0),
 count(DISTINCT CASE WHEN t.champion_id=u.id AND t.status='finished' THEN t.id END)
 FROM game_tournament_players p JOIN game_tournaments t ON t.id=p.tournament_id
 JOIN users u ON u.id=p.user_id JOIN members mbr ON mbr.conversation_id=t.conversation_id AND mbr.user_id=u.id
 LEFT JOIN game_tournament_matches m ON m.tournament_id=t.id AND m.status='won' AND (m.player_a=u.id OR m.player_b=u.id)
 WHERE t.conversation_id=? AND p.accepted=1 AND p.show_score=1 AND t.status IN ('active','finished')
 AND EXISTS(SELECT 1 FROM members self WHERE self.conversation_id=t.conversation_id AND self.user_id=?)
 AND NOT EXISTS(SELECT 1 FROM account_state acc WHERE acc.user_id=u.id)
 GROUP BY u.id,u.name HAVING count(m.round)>0
 ORDER BY 5 DESC,4 DESC,3 DESC,u.name,u.id LIMIT 50`, chat, u.ID)
	if e != nil {
		a.internal(w, e)
		return
	}
	defer rows.Close()
	out := []competitionScore{}
	for rows.Next() {
		var s competitionScore
		if e = rows.Scan(&s.ID, &s.Name, &s.Played, &s.Wins, &s.Championships); e != nil {
			a.internal(w, e)
			return
		}
		out = append(out, s)
	}
	if e = rows.Err(); e != nil {
		a.internal(w, e)
		return
	}
	reply(w, 200, out)
}
