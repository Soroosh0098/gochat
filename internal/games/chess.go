package games

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Chess coordinates are row-major a8=0 through h1=63. Positive pieces belong
// to White (seat 0); negative pieces to Black (seat 1). The client is only
// asked to choose from server-derived legal moves, never to supply a board.
const (
	chessPawn = iota + 1
	chessKnight
	chessBishop
	chessRook
	chessQueen
	chessKing
)
const (
	chessWhiteShort = 1 << iota
	chessWhiteLong
	chessBlackShort
	chessBlackLong
)

type chessState struct {
	Board       [64]int        `json:"board"`
	Turn        int            `json:"turn"`
	Castling    int            `json:"castling"`
	EnPassant   int            `json:"enPassant"`
	Halfmove    int            `json:"halfmove"`
	Fullmove    int            `json:"fullmove"`
	Ply         int            `json:"ply"`
	LastFrom    int            `json:"lastFrom"`
	LastTo      int            `json:"lastTo"`
	LastCard    string         `json:"lastCard,omitempty"`
	Captured    [2][6]int      `json:"captured"`
	Repetitions map[string]int `json:"-"` // serialized separately by storage wrapper
	DrawOffer   int            `json:"drawOffer"`
	OfferPly    int            `json:"offerPly"`
	Winner      int            `json:"winner"`
	Reason      string         `json:"reason"`
}

type chessStorage struct {
	chessState
	PositionCounts map[string]int `json:"positionCounts"`
}

type chessView struct {
	Board       [64]int   `json:"board"`
	Turn        int       `json:"turn"`
	Halfmove    int       `json:"halfmove"`
	Fullmove    int       `json:"fullmove"`
	Ply         int       `json:"ply"`
	LastFrom    int       `json:"lastFrom"`
	LastTo      int       `json:"lastTo"`
	LastCard    string    `json:"lastCard,omitempty"`
	Captured    [2][6]int `json:"captured"`
	DrawOffer   int       `json:"drawOffer"`
	Winner      int       `json:"winner"`
	Reason      string    `json:"reason"`
	InCheck     bool      `json:"inCheck"`
	KingSquare  int       `json:"kingSquare"`
	Repetitions int       `json:"repetitions"`
	Legal       []Action  `json:"legal"`
}

func chessSign(seat int) int {
	if seat == 0 {
		return 1
	}
	return -1
}
func chessAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func chessSquare(r, c int) int {
	if r < 0 || r >= 8 || c < 0 || c >= 8 {
		return -1
	}
	return r*8 + c
}
func chessKingSquare(board [64]int, seat int) int {
	for i, p := range board {
		if p == chessSign(seat)*chessKing {
			return i
		}
	}
	return -1
}

var chessKnightSteps = [8][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
var chessDiagonal = [4][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
var chessStraight = [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

// chessAttacked deliberately ignores the attacking side's own king safety for
// pinned pieces: a square is still attacked for king movement/castling rules.
func chessAttacked(board [64]int, square, by int) bool {
	if square < 0 || square >= 64 {
		return false
	}
	r, c := square/8, square%8
	sign := chessSign(by)
	for _, dc := range []int{-1, 1} {
		from := chessSquare(r+sign, c+dc)
		if from >= 0 && board[from] == sign*chessPawn {
			return true
		}
	}
	for _, d := range chessKnightSteps {
		from := chessSquare(r+d[0], c+d[1])
		if from >= 0 && board[from] == sign*chessKnight {
			return true
		}
	}
	for _, dirs := range []struct {
		steps  [4][2]int
		slider int
	}{
		{chessDiagonal, chessBishop}, {chessStraight, chessRook},
	} {
		for _, d := range dirs.steps {
			for n := 1; n < 8; n++ {
				from := chessSquare(r+n*d[0], c+n*d[1])
				if from < 0 {
					break
				}
				p := board[from]
				if p == 0 {
					continue
				}
				if p == sign*dirs.slider || p == sign*chessQueen || n == 1 && p == sign*chessKing {
					return true
				}
				break
			}
		}
	}
	return false
}
func chessInCheck(s chessState, seat int) bool {
	return chessAttacked(s.Board, chessKingSquare(s.Board, seat), 1-seat)
}

func chessCanCastle(s chessState, long bool) bool {
	seat, sign := s.Turn, chessSign(s.Turn)
	home, right := 60, chessWhiteShort
	if seat == 1 {
		home, right = 4, chessBlackShort
	}
	step, rook := 1, home+3
	if long {
		step, rook = -1, home-4
		right *= 2
	}
	if s.Castling&right == 0 || s.Board[home] != sign*chessKing || s.Board[rook] != sign*chessRook || chessInCheck(s, seat) {
		return false
	}
	for i := home + step; i != rook; i += step {
		if s.Board[i] != 0 {
			return false
		}
	}
	// The traversed square must be safe with the king out of its old
	// square. The final destination is also checked after moving the rook.
	temp := s.Board
	temp[home], temp[home+step] = 0, sign*chessKing
	return !chessAttacked(temp, home+step, 1-seat)
}

func chessPseudo(s chessState) []Action {
	sign := chessSign(s.Turn)
	out := make([]Action, 0, 50)
	add := func(from, to int, pawn bool) {
		if to < 0 || to >= 64 || s.Board[to]*sign > 0 || chessAbs(s.Board[to]) == chessKing {
			return
		}
		if pawn && (to/8 == 0 || to/8 == 7) {
			for _, p := range []string{"Q", "R", "B", "N"} {
				out = append(out, Action{Kind: "move", From: from, To: to, Card: p})
			}
			return
		}
		out = append(out, Action{Kind: "move", From: from, To: to})
	}
	for from, p := range s.Board {
		if p*sign <= 0 {
			continue
		}
		r, c := from/8, from%8
		switch chessAbs(p) {
		case chessPawn:
			to := chessSquare(r-sign, c)
			if to >= 0 && s.Board[to] == 0 {
				add(from, to, true)
				start := 6
				if sign < 0 {
					start = 1
				}
				to2 := chessSquare(r-2*sign, c)
				if r == start && to2 >= 0 && s.Board[to2] == 0 {
					add(from, to2, true)
				}
			}
			for _, dc := range []int{-1, 1} {
				to := chessSquare(r-sign, c+dc)
				if to < 0 {
					continue
				}
				if s.Board[to]*sign < 0 || (to == s.EnPassant && s.Board[to] == 0 && s.Board[to+sign*8] == -sign*chessPawn) {
					add(from, to, true)
				}
			}
		case chessKnight:
			for _, d := range chessKnightSteps {
				add(from, chessSquare(r+d[0], c+d[1]), false)
			}
		case chessBishop, chessRook, chessQueen:
			for _, set := range []struct {
				steps [4][2]int
				kind  int
			}{{chessDiagonal, chessBishop}, {chessStraight, chessRook}} {
				if chessAbs(p) != set.kind && chessAbs(p) != chessQueen {
					continue
				}
				for _, d := range set.steps {
					for n := 1; n < 8; n++ {
						to := chessSquare(r+n*d[0], c+n*d[1])
						if to < 0 {
							break
						}
						add(from, to, false)
						if s.Board[to] != 0 {
							break
						}
					}
				}
			}
		case chessKing:
			for dr := -1; dr <= 1; dr++ {
				for dc := -1; dc <= 1; dc++ {
					if dr != 0 || dc != 0 {
						add(from, chessSquare(r+dr, c+dc), false)
					}
				}
			}
			home := 60
			if sign < 0 {
				home = 4
			}
			if from == home {
				if chessCanCastle(s, false) {
					add(from, home+2, false)
				}
				if chessCanCastle(s, true) {
					add(from, home-2, false)
				}
			}
		}
	}
	return out
}

func chessRookRight(square int) int {
	switch square {
	case 63:
		return chessWhiteShort
	case 56:
		return chessWhiteLong
	case 7:
		return chessBlackShort
	case 0:
		return chessBlackLong
	}
	return 0
}

func chessPromotion(card string) int {
	switch card {
	case "Q":
		return chessQueen
	case "R":
		return chessRook
	case "B":
		return chessBishop
	case "N":
		return chessKnight
	}
	return 0
}

// chessApply is used only for generated pseudo-legal moves. It copies all
// board arrays by value and never mutates the shared repetition table.
func chessApply(s chessState, a Action) chessState {
	seat, sign := s.Turn, chessSign(s.Turn)
	p := s.Board[a.From]
	captureSquare := a.To
	captured := s.Board[a.To]
	oldEP := s.EnPassant
	s.EnPassant = -1
	s.Board[a.From] = 0
	if chessAbs(p) == chessPawn && a.To == oldEP && captured == 0 && a.From%8 != a.To%8 {
		captureSquare = a.To + sign*8
		captured = s.Board[captureSquare]
		s.Board[captureSquare] = 0
	}
	if chessAbs(p) == chessPawn && chessAbs(a.To-a.From) == 16 {
		s.EnPassant = (a.From + a.To) / 2
	}
	s.Board[a.To] = p
	if chessAbs(p) == chessPawn && (a.To/8 == 0 || a.To/8 == 7) {
		s.Board[a.To] = sign * chessPromotion(a.Card)
	}
	if chessAbs(p) == chessKing {
		if seat == 0 {
			s.Castling &^= chessWhiteShort | chessWhiteLong
		} else {
			s.Castling &^= chessBlackShort | chessBlackLong
		}
		if a.To-a.From == 2 {
			s.Board[a.From+3], s.Board[a.From+1] = 0, sign*chessRook
		} else if a.To-a.From == -2 {
			s.Board[a.From-4], s.Board[a.From-1] = 0, sign*chessRook
		}
	}
	if chessAbs(p) == chessRook {
		s.Castling &^= chessRookRight(a.From)
	}
	if chessAbs(captured) == chessRook {
		s.Castling &^= chessRookRight(captureSquare)
	}
	if captured != 0 {
		s.Captured[seat][chessAbs(captured)-1]++
	}
	if captured != 0 || chessAbs(p) == chessPawn {
		s.Halfmove = 0
	} else {
		s.Halfmove++
	}
	if s.DrawOffer == 1-seat {
		s.DrawOffer = -1
	} // opponent moved: implicit decline
	s.LastFrom, s.LastTo, s.LastCard = a.From, a.To, a.Card
	if seat == 1 {
		s.Fullmove++
	}
	s.Ply++
	s.Turn = 1 - seat
	return s
}

func chessLegalMoves(s chessState) []Action {
	var out []Action
	for _, a := range chessPseudo(s) {
		after := chessApply(s, a)
		if !chessInCheck(after, s.Turn) {
			out = append(out, a)
		}
	}
	return out
}

// FIDE repetition requires the same side to move, piece placement, castling
// rights, and *available* en-passant capture. A merely nominal target that
// cannot legally be captured (e.g. pinned pawn) must not split positions.
func chessKey(s chessState) string {
	var b [67]byte
	for i, p := range s.Board {
		b[i] = byte(p + 6)
	}
	b[64], b[65] = byte(s.Turn), byte(s.Castling)
	if s.EnPassant >= 0 {
		for _, a := range chessLegalMoves(s) {
			if a.To == s.EnPassant && chessAbs(s.Board[a.From]) == chessPawn && a.From%8 != a.To%8 && s.Board[a.To] == 0 {
				b[66] = byte(s.EnPassant + 1)
				break
			}
		}
	}
	return base64.RawStdEncoding.EncodeToString(b[:])
}

func chessDeadMaterial(s chessState) bool {
	bishops, knights, squareColor := 0, 0, -1
	for i, p := range s.Board {
		switch chessAbs(p) {
		case 0, chessKing:
		case chessBishop:
			bishops++
			color := (i/8 + i%8) % 2
			if squareColor != -1 && squareColor != color {
				return false
			}
			squareColor = color
		case chessKnight:
			knights++
		default:
			return false
		}
	}
	// K vs K; K+B/N vs K; or all bishops restricted to the same color.
	// K+NN vs K is not automatically dead (cooperative mate is possible).
	return knights == 0 || knights == 1 && bishops == 0
}

func chessIrreversible(prev, next chessState) bool {
	return next.Halfmove == 0 || prev.Castling != next.Castling
}

func chessRecord(s chessState, prev chessState) chessState {
	counts := make(map[string]int)
	if !chessIrreversible(prev, s) {
		for k, v := range prev.Repetitions {
			counts[k] = v
		}
	}
	counts[chessKey(s)]++
	s.Repetitions = counts
	return s
}

func chessOutcome(s *chessState, winner int, reason string) {
	s.Winner, s.Reason, s.DrawOffer = winner, reason, -1
}
func chessAdjudicate(s *chessState) {
	if len(chessLegalMoves(*s)) == 0 {
		if chessInCheck(*s, s.Turn) {
			chessOutcome(s, 1-s.Turn, "checkmate")
		} else {
			chessOutcome(s, -1, "stalemate")
		}
		return
	}
	if chessDeadMaterial(*s) {
		chessOutcome(s, -1, "insufficient_material")
		return
	}
	if s.Repetitions[chessKey(*s)] >= 5 {
		chessOutcome(s, -1, "fivefold_repetition")
		return
	}
	if s.Halfmove >= 150 {
		chessOutcome(s, -1, "seventy_five_moves")
	}
}

func chessCanClaim(s chessState) bool {
	return s.Halfmove >= 100 || s.Repetitions[chessKey(s)] >= 3
}
func chessCanClaimAfter(s chessState, a Action) bool {
	next := chessApply(s, a)
	if next.Halfmove >= 100 {
		return true
	}
	// Irreversible moves cannot return to an earlier repetition position.
	if chessIrreversible(s, next) {
		return false
	}
	return s.Repetitions[chessKey(next)] >= 2
}

func chessResult(s chessState) (Result, error) {
	raw, err := json.Marshal(chessStorage{chessState: s, PositionCounts: s.Repetitions})
	r := Result{State: raw}
	if s.Reason != "" {
		r.Winners = []int{}
		if s.Winner >= 0 {
			r.Winners = append(r.Winners, s.Winner)
		}
	}
	return r, err
}

func newChess(n int) (Result, error) {
	if n != 2 {
		return Result{}, ErrMove
	}
	s := chessState{Castling: 15, EnPassant: -1, Fullmove: 1, LastFrom: -1, LastTo: -1, DrawOffer: -1, OfferPly: -1, Winner: -1}
	row := [8]int{chessRook, chessKnight, chessBishop, chessQueen, chessKing, chessBishop, chessKnight, chessRook}
	for i, p := range row {
		s.Board[i], s.Board[8+i], s.Board[48+i], s.Board[56+i] = -p, -chessPawn, chessPawn, p
	}
	s.Repetitions = map[string]int{chessKey(s): 1}
	return chessResult(s)
}

func chessDecode(raw []byte) (chessState, error) {
	var storage chessStorage
	if err := json.Unmarshal(raw, &storage); err != nil {
		return chessState{}, err
	}
	s := storage.chessState
	s.Repetitions = storage.PositionCounts
	if s.Turn < 0 || s.Turn > 1 || s.Castling < 0 || s.Castling > 15 || s.EnPassant < -1 || s.EnPassant >= 64 || s.Halfmove < 0 || s.Fullmove < 1 || s.Ply < 0 || s.DrawOffer < -1 || s.DrawOffer > 1 || s.Winner < -1 || s.Winner > 1 || len(s.Repetitions) == 0 {
		return s, ErrMove
	}
	if s.EnPassant >= 0 && (s.Turn == 0 && s.EnPassant/8 != 2 || s.Turn == 1 && s.EnPassant/8 != 5 || s.Board[s.EnPassant] != 0) {
		return s, ErrMove
	}
	kings := [2]int{}
	count := [2]int{}
	for i, p := range s.Board {
		if p < -chessKing || p > chessKing {
			return s, ErrMove
		}
		if p == 0 {
			continue
		}
		owner := 0
		if p < 0 {
			owner = 1
		}
		count[owner]++
		if chessAbs(p) == chessKing {
			kings[owner]++
		}
		if chessAbs(p) == chessPawn && (i < 8 || i >= 56) {
			return s, ErrMove
		}
	}
	if kings != [2]int{1, 1} || count[0] > 16 || count[1] > 16 {
		return s, ErrMove
	}
	return s, nil
}

func chessControl(a Action) bool { return a.From == 0 && a.To == 0 && a.Card == "" && a.Suit == "" }
func chessFindMove(s chessState, a Action) (Action, bool) {
	if a.Suit != "" {
		return Action{}, false
	}
	for _, candidate := range chessLegalMoves(s) {
		if candidate.From == a.From && candidate.To == a.To && candidate.Card == a.Card {
			return candidate, true
		}
	}
	return Action{}, false
}

func moveChess(raw []byte, seat int, a Action) (Result, error) {
	s, err := chessDecode(raw)
	if err != nil || seat < 0 || seat > 1 || s.Reason != "" {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "accept_draw", "decline_draw":
		if s.DrawOffer != 1-seat || !chessControl(a) {
			return Result{}, ErrMove
		}
		if a.Kind == "accept_draw" {
			chessOutcome(&s, -1, "agreed_draw")
		} else {
			s.DrawOffer = -1
		}
	case "offer_draw":
		if seat != s.Turn || s.DrawOffer != -1 || s.OfferPly == s.Ply || !chessControl(a) {
			return Result{}, ErrMove
		}
		s.DrawOffer, s.OfferPly = seat, s.Ply
	case "claim_draw":
		if seat != s.Turn || a.Suit != "" {
			return Result{}, ErrMove
		}
		claim := false
		if chessControl(a) {
			claim = chessCanClaim(s)
		} else if m, ok := chessFindMove(s, a); ok {
			claim = chessCanClaimAfter(s, m)
		}
		if !claim {
			return Result{}, ErrMove
		}
		chessOutcome(&s, -1, "claimed_draw")
	case "move":
		if seat != s.Turn {
			return Result{}, ErrMove
		}
		m, ok := chessFindMove(s, a)
		if !ok {
			return Result{}, ErrMove
		}
		prev := s
		s = chessRecord(chessApply(s, m), prev)
		chessAdjudicate(&s)
	default:
		return Result{}, ErrMove
	}
	return chessResult(s)
}

func viewChess(raw []byte, seat int) (any, error) {
	s, err := chessDecode(raw)
	if err != nil || seat < 0 || seat > 1 {
		return nil, ErrMove
	}
	v := chessView{Board: s.Board, Turn: s.Turn, Halfmove: s.Halfmove, Fullmove: s.Fullmove, Ply: s.Ply, LastFrom: s.LastFrom, LastTo: s.LastTo, LastCard: s.LastCard, Captured: s.Captured, DrawOffer: s.DrawOffer, Winner: s.Winner, Reason: s.Reason, InCheck: chessInCheck(s, s.Turn), KingSquare: chessKingSquare(s.Board, s.Turn), Repetitions: s.Repetitions[chessKey(s)], Legal: []Action{}}
	if s.Reason != "" {
		return v, nil
	}
	if seat == s.Turn {
		moves := chessLegalMoves(s)
		v.Legal = append(v.Legal, moves...)
		if s.DrawOffer == -1 && s.OfferPly != s.Ply {
			v.Legal = append(v.Legal, Action{Kind: "offer_draw"})
		}
		if chessCanClaim(s) {
			v.Legal = append(v.Legal, Action{Kind: "claim_draw"})
		} else {
			prospect := s.Halfmove >= 99
			for _, count := range s.Repetitions {
				if count >= 2 {
					prospect = true
					break
				}
			}
			if prospect {
				for _, m := range moves {
					if chessCanClaimAfter(s, m) {
						m.Kind = "claim_draw"
						v.Legal = append(v.Legal, m)
					}
				}
			}
		}
	}
	if s.DrawOffer == 1-seat {
		v.Legal = append(v.Legal, Action{Kind: "accept_draw"}, Action{Kind: "decline_draw"})
	}
	return v, nil
}

// chessCoordinate is useful for engine tests and diagnostics; it is not
// exposed as a network move input, which always uses validated indexes.
func chessCoordinate(s string) int {
	s = strings.ToLower(s)
	if len(s) != 2 || s[0] < 'a' || s[0] > 'h' || s[1] < '1' || s[1] > '8' {
		return -1
	}
	return (8-int(s[1]-'0'))*8 + int(s[0]-'a')
}
