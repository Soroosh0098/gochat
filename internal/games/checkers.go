package games

import (
	"encoding/base64"
	"encoding/json"
)

const (
	checkerMan  = 1
	checkerKing = 2
)

// English draughts / American checkers on the 8x8 board. Coordinates share
// Chess's a8=0,h1=63 convention. Men move and capture forward; short kings
// move and capture in both directions. Any capture is mandatory, but unlike
// international draughts there is no longest-capture mandate. A man that
// reaches the crown row ends its turn, including via a capture.
type checkersState struct {
	Board          [64]int        `json:"board"`
	Turn           int            `json:"turn"`
	ForcedFrom     int            `json:"forcedFrom"`
	Ply            int            `json:"ply"`
	QuietPlies     int            `json:"quietPlies"`
	LastFrom       int            `json:"lastFrom"`
	LastTo         int            `json:"lastTo"`
	LastCaptured   int            `json:"lastCaptured"`
	Captured       [2]int         `json:"captured"`
	PositionCounts map[string]int `json:"positionCounts"`
	DrawOffer      int            `json:"drawOffer"`
	OfferPly       int            `json:"offerPly"`
	Winner         int            `json:"winner"`
	Reason         string         `json:"reason"`
}
type checkersView struct {
	Board        [64]int  `json:"board"`
	Turn         int      `json:"turn"`
	ForcedFrom   int      `json:"forcedFrom"`
	Ply          int      `json:"ply"`
	QuietPlies   int      `json:"quietPlies"`
	LastFrom     int      `json:"lastFrom"`
	LastTo       int      `json:"lastTo"`
	LastCaptured int      `json:"lastCaptured"`
	Captured     [2]int   `json:"captured"`
	DrawOffer    int      `json:"drawOffer"`
	Winner       int      `json:"winner"`
	Reason       string   `json:"reason"`
	Repetitions  int      `json:"repetitions"`
	Legal        []Action `json:"legal"`
}

func checkerDark(square int) bool { return square >= 0 && square < 64 && (square/8+square%8)%2 == 1 }
func checkerJumps(s checkersState, from int) []Action {
	var out []Action
	if !checkerDark(from) {
		return out
	}
	sign := chessSign(s.Turn)
	p := s.Board[from] * sign
	if p != checkerMan && p != checkerKing {
		return out
	}
	r, c := from/8, from%8
	for _, dr := range []int{-1, 1} {
		if p == checkerMan && dr != -sign {
			continue
		}
		for _, dc := range []int{-1, 1} {
			mid, to := chessSquare(r+dr, c+dc), chessSquare(r+2*dr, c+2*dc)
			if mid >= 0 && to >= 0 && s.Board[mid]*sign < 0 && s.Board[to] == 0 {
				out = append(out, Action{Kind: "move", From: from, To: to})
			}
		}
	}
	return out
}
func checkerMoves(s checkersState) []Action {
	if s.ForcedFrom >= 0 {
		return checkerJumps(s, s.ForcedFrom)
	}
	var captures []Action
	for from, p := range s.Board {
		if p*chessSign(s.Turn) > 0 {
			captures = append(captures, checkerJumps(s, from)...)
		}
	}
	if len(captures) > 0 {
		return captures
	}
	sign := chessSign(s.Turn)
	var out []Action
	for from, p := range s.Board {
		if p*sign <= 0 {
			continue
		}
		r, c := from/8, from%8
		for _, dr := range []int{-1, 1} {
			if chessAbs(p) == checkerMan && dr != -sign {
				continue
			}
			for _, dc := range []int{-1, 1} {
				to := chessSquare(r+dr, c+dc)
				if to >= 0 && s.Board[to] == 0 {
					out = append(out, Action{Kind: "move", From: from, To: to})
				}
			}
		}
	}
	return out
}
func checkerKey(s checkersState) string {
	var key [65]byte
	for i, p := range s.Board {
		key[i] = byte(p + 2)
	}
	key[64] = byte(s.Turn)
	return base64.RawStdEncoding.EncodeToString(key[:])
}
func checkerRecord(s *checkersState, reset bool) {
	// A capture or forward man move can never lead back to a prior board.
	if reset {
		s.PositionCounts = make(map[string]int)
	}
	s.PositionCounts[checkerKey(*s)]++
}
func checkerOutcome(s *checkersState, winner int, reason string) {
	s.Winner, s.Reason, s.DrawOffer = winner, reason, -1
}
func checkerAdjudicate(s *checkersState) {
	if len(checkerMoves(*s)) == 0 {
		checkerOutcome(s, 1-s.Turn, "no_moves")
		return
	}
	if s.PositionCounts[checkerKey(*s)] >= 3 {
		checkerOutcome(s, -1, "threefold_repetition")
		return
	}
	if s.QuietPlies >= 80 {
		checkerOutcome(s, -1, "forty_moves")
	}
}

// Applies exactly one legal move or jump. With a forced continuation Turn
// is unchanged so clients cannot move another piece or end the jump early.
func checkerApply(s checkersState, a Action) checkersState {
	seat, sign := s.Turn, chessSign(s.Turn)
	p := s.Board[a.From]
	wasMan := chessAbs(p) == checkerMan
	wasCapture := chessAbs(a.To/8-a.From/8) == 2
	s.LastFrom, s.LastTo, s.LastCaptured = a.From, a.To, -1
	s.Board[a.From], s.Board[a.To] = 0, p
	if wasCapture {
		mid := (a.From + a.To) / 2
		s.Board[mid] = 0
		s.LastCaptured = mid
		s.Captured[seat]++
	}
	promoted := wasMan && (seat == 0 && a.To/8 == 0 || seat == 1 && a.To/8 == 7)
	if promoted {
		s.Board[a.To] = sign * checkerKing
	}
	if s.DrawOffer == 1-seat {
		s.DrawOffer = -1
	}
	s.Ply++
	if wasCapture && !promoted && len(checkerJumps(s, a.To)) > 0 {
		s.ForcedFrom = a.To
		// Irreversible capture: history and king-only draw counter restart.
		s.QuietPlies = 0
		s.PositionCounts = map[string]int{}
		return s
	}
	s.ForcedFrom = -1
	s.Turn = 1 - seat
	if wasCapture || wasMan {
		s.QuietPlies = 0
	} else {
		s.QuietPlies++
	}
	checkerRecord(&s, wasCapture || wasMan)
	checkerAdjudicate(&s)
	return s
}
func checkerResult(s checkersState) (Result, error) {
	raw, err := json.Marshal(s)
	r := Result{State: raw}
	if s.Reason != "" {
		r.Winners = []int{}
		if s.Winner >= 0 {
			r.Winners = append(r.Winners, s.Winner)
		}
	}
	return r, err
}
func newCheckers(n int) (Result, error) {
	if n != 2 {
		return Result{}, ErrMove
	}
	s := checkersState{ForcedFrom: -1, LastFrom: -1, LastTo: -1, LastCaptured: -1, DrawOffer: -1, OfferPly: -1, Winner: -1, PositionCounts: map[string]int{}}
	for i := range s.Board {
		if checkerDark(i) {
			if i/8 < 3 {
				s.Board[i] = -checkerMan
			} else if i/8 >= 5 {
				s.Board[i] = checkerMan
			}
		}
	}
	checkerRecord(&s, false)
	return checkerResult(s)
}
func checkerDecode(raw []byte) (checkersState, error) {
	var s checkersState
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	if s.Turn < 0 || s.Turn > 1 || s.ForcedFrom < -1 || s.ForcedFrom >= 64 || s.Ply < 0 || s.QuietPlies < 0 || s.DrawOffer < -1 || s.DrawOffer > 1 || s.Winner < -1 || s.Winner > 1 || s.PositionCounts == nil {
		return s, ErrMove
	}
	count := [2]int{}
	for i, p := range s.Board {
		if p < -checkerKing || p > checkerKing || p != 0 && !checkerDark(i) {
			return s, ErrMove
		}
		seat := 0
		if p < 0 {
			seat = 1
		}
		if p != 0 {
			count[seat]++
		}
		if p == checkerMan && i/8 == 0 || p == -checkerMan && i/8 == 7 {
			return s, ErrMove
		}
	}
	for i, n := range count {
		if n > 12 || s.Captured[1-i] < 0 || s.Captured[1-i]+n != 12 {
			return s, ErrMove
		}
	}
	if s.ForcedFrom >= 0 && (s.Board[s.ForcedFrom]*chessSign(s.Turn) <= 0 || len(checkerJumps(s, s.ForcedFrom)) == 0) {
		return s, ErrMove
	}
	return s, nil
}
func moveCheckers(raw []byte, seat int, a Action) (Result, error) {
	s, err := checkerDecode(raw)
	if err != nil || seat < 0 || seat > 1 || s.Reason != "" {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "offer_draw":
		if seat != s.Turn || s.ForcedFrom >= 0 || s.DrawOffer != -1 || s.OfferPly == s.Ply || !chessControl(a) {
			return Result{}, ErrMove
		}
		s.DrawOffer, s.OfferPly = seat, s.Ply
	case "accept_draw", "decline_draw":
		if s.DrawOffer != 1-seat || !chessControl(a) {
			return Result{}, ErrMove
		}
		if a.Kind == "accept_draw" {
			checkerOutcome(&s, -1, "agreed_draw")
		} else {
			s.DrawOffer = -1
		}
	case "move":
		if seat != s.Turn || a.Card != "" || a.Suit != "" {
			return Result{}, ErrMove
		}
		found := false
		for _, m := range checkerMoves(s) {
			if m.From == a.From && m.To == a.To {
				found = true
				break
			}
		}
		if !found {
			return Result{}, ErrMove
		}
		s = checkerApply(s, a)
	default:
		return Result{}, ErrMove
	}
	return checkerResult(s)
}
func viewCheckers(raw []byte, seat int) (any, error) {
	s, err := checkerDecode(raw)
	if err != nil || seat < 0 || seat > 1 {
		return nil, ErrMove
	}
	v := checkersView{Board: s.Board, Turn: s.Turn, ForcedFrom: s.ForcedFrom, Ply: s.Ply, QuietPlies: s.QuietPlies, LastFrom: s.LastFrom, LastTo: s.LastTo, LastCaptured: s.LastCaptured, Captured: s.Captured, DrawOffer: s.DrawOffer, Winner: s.Winner, Reason: s.Reason, Repetitions: s.PositionCounts[checkerKey(s)], Legal: []Action{}}
	if s.Reason != "" {
		return v, nil
	}
	if seat == s.Turn {
		v.Legal = append(v.Legal, checkerMoves(s)...)
		if s.ForcedFrom < 0 && s.DrawOffer == -1 && s.OfferPly != s.Ply {
			v.Legal = append(v.Legal, Action{Kind: "offer_draw"})
		}
	}
	if s.DrawOffer == 1-seat {
		v.Legal = append(v.Legal, Action{Kind: "accept_draw"}, Action{Kind: "decline_draw"})
	}
	return v, nil
}
