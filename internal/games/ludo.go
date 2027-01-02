package games

import "encoding/json"

// GoChat Ludo: four pawns, a six leaves the yard, and a six or capture earns
// another roll. Safe squares permit stacking; ordinary squares cannot have
// two friendly pawns. There are no blocking rules. Each pawn must arrive at
// its final home square by exact roll. First to finish all four wins.
const ludoFinish = 56

type ludoCapture struct {
	Seat  int `json:"seat"`
	Piece int `json:"piece"`
}

type ludoState struct {
	Pieces    [][]int       `json:"pieces"`
	Offsets   []int         `json:"offsets"`
	Turn      int           `json:"turn"`
	Die       int           `json:"die"`
	Rolled    bool          `json:"rolled"`
	LastSeat  int           `json:"lastSeat"`
	LastPiece int           `json:"lastPiece"`
	LastFrom  int           `json:"lastFrom"`
	LastTo    int           `json:"lastTo"`
	Captured  []ludoCapture `json:"captured"`
	Winner    int           `json:"winner"`
}

type ludoPublic struct {
	ludoState
	Legal []Action `json:"legal"`
}

func ludoOffsets(n int) []int {
	offsets := make([]int, n)
	step := 13
	if n == 2 {
		step = 26
	}
	for i := range offsets {
		offsets[i] = i * step
	}
	return offsets
}

func ludoSquare(s ludoState, seat, progress int) int {
	if progress < 0 || progress > 50 {
		return -1
	}
	return (s.Offsets[seat] + progress) % 52
}

func ludoSafe(square int) bool {
	switch square {
	case 0, 8, 13, 21, 26, 34, 39, 47:
		return true
	}
	return false
}

func newLudo(n int) (Result, error) {
	if n < 2 || n > 4 {
		return Result{}, ErrMove
	}
	s := ludoState{
		Pieces: make([][]int, n), Offsets: ludoOffsets(n), Turn: randomN(n),
		LastSeat: -1, LastPiece: -1, LastFrom: -1, LastTo: -1,
		Captured: []ludoCapture{}, Winner: -1,
	}
	for i := range s.Pieces {
		s.Pieces[i] = []int{-1, -1, -1, -1}
	}
	return ludoResult(s, nil)
}

func ludoDecode(raw []byte) (ludoState, error) {
	var s ludoState
	n := 0
	if json.Unmarshal(raw, &s) == nil {
		n = len(s.Pieces)
	}
	if n < 2 || n > 4 || len(s.Offsets) != n ||
		s.Turn < -1 || s.Turn >= n || s.Die < 0 || s.Die > 6 ||
		s.Winner < -1 || s.Winner >= n || (s.Winner >= 0) != (s.Turn < 0) ||
		(s.Rolled && (s.Die < 1 || s.Turn < 0)) ||
		s.LastSeat < -1 || s.LastSeat >= n || s.LastPiece < -1 || s.LastPiece > 3 ||
		s.LastFrom < -1 || s.LastFrom > ludoFinish || s.LastTo < -1 || s.LastTo > ludoFinish {
		return ludoState{}, ErrMove
	}
	expected := ludoOffsets(n)
	occupancy := map[int]bool{}
	for i, positions := range s.Pieces {
		if len(positions) != 4 || s.Offsets[i] != expected[i] {
			return ludoState{}, ErrMove
		}
		finished := 0
		lane := map[int]bool{}
		for _, p := range positions {
			if p < -1 || p > ludoFinish {
				return ludoState{}, ErrMove
			}
			if p == ludoFinish {
				finished++
			}
			if p >= 51 && p < ludoFinish {
				if lane[p] {
					return ludoState{}, ErrMove
				}
				lane[p] = true
			}
			sq := ludoSquare(s, i, p)
			if sq >= 0 && !ludoSafe(sq) {
				if occupancy[sq] {
					return ludoState{}, ErrMove
				}
				occupancy[sq] = true
			}
		}
		if (finished == 4) != (s.Winner == i) {
			return ludoState{}, ErrMove
		}
	}
	for _, c := range s.Captured {
		if c.Seat < 0 || c.Seat >= n || c.Piece < 0 || c.Piece > 3 {
			return ludoState{}, ErrMove
		}
	}
	return s, nil
}

func ludoResult(s ludoState, winners []int) (Result, error) {
	if s.Captured == nil {
		s.Captured = []ludoCapture{}
	}
	b, e := json.Marshal(s)
	return Result{State: b, Winners: winners}, e
}

func ludoMoves(s ludoState, seat int) []Action {
	out := []Action{}
	if seat != s.Turn || s.Turn < 0 || !s.Rolled {
		return out
	}
	for i, p := range s.Pieces[seat] {
		if p == ludoFinish || (p < 0 && s.Die != 6) {
			continue
		}
		dest := p + s.Die
		if p < 0 {
			dest = 0
		}
		if dest > ludoFinish {
			continue
		}
		blocked := false
		// Friendly pawns cannot share ordinary track/home-lane squares;
		// multiple pawns may share a safe square or the final home.
		if dest != ludoFinish && !ludoSafe(ludoSquare(s, seat, dest)) {
			for j, other := range s.Pieces[seat] {
				if i != j && other == dest {
					blocked = true
					break
				}
			}
		}
		if !blocked {
			out = append(out, Action{Kind: "move", From: i, To: dest})
		}
	}
	return out
}

func ludoLegal(s ludoState, seat int) []Action {
	if s.Turn >= 0 && seat == s.Turn {
		if !s.Rolled {
			return []Action{{Kind: "roll"}}
		}
		return ludoMoves(s, seat)
	}
	return []Action{}
}

func ludoAdvance(s *ludoState, extra bool) {
	s.Rolled = false
	if !extra {
		s.Turn = (s.Turn + 1) % len(s.Pieces)
	}
}

func ludoRoll(s *ludoState, die int) {
	s.Die = die
	s.Rolled = true
	s.LastSeat = s.Turn
	s.LastPiece, s.LastFrom, s.LastTo = -1, -1, -1
	s.Captured = []ludoCapture{}
	if len(ludoMoves(*s, s.Turn)) == 0 {
		ludoAdvance(s, s.Die == 6)
	}
}

func moveLudo(raw []byte, seat int, a Action) (Result, error) {
	s, err := ludoDecode(raw)
	if err != nil || seat < 0 || seat >= len(s.Pieces) {
		return Result{}, ErrMove
	}
	legal := false
	for _, action := range ludoLegal(s, seat) {
		if action == a {
			legal = true
			break
		}
	}
	if !legal {
		return Result{}, ErrMove
	}
	if a.Kind == "roll" {
		ludoRoll(&s, randomN(6)+1)
		return ludoResult(s, nil)
	}
	s.LastSeat, s.LastPiece, s.LastFrom, s.LastTo = seat, a.From, s.Pieces[seat][a.From], a.To
	s.Captured = []ludoCapture{}
	s.Pieces[seat][a.From] = a.To
	target := ludoSquare(s, seat, a.To)
	if target >= 0 && !ludoSafe(target) {
		for opponent, positions := range s.Pieces {
			if opponent == seat {
				continue
			}
			for piece, p := range positions {
				if ludoSquare(s, opponent, p) == target {
					s.Pieces[opponent][piece] = -1
					s.Captured = append(s.Captured, ludoCapture{Seat: opponent, Piece: piece})
				}
			}
		}
	}
	finished := true
	for _, p := range s.Pieces[seat] {
		if p != ludoFinish {
			finished = false
			break
		}
	}
	if finished {
		s.Turn, s.Winner, s.Rolled = -1, seat, false
		return ludoResult(s, []int{seat})
	}
	ludoAdvance(&s, s.Die == 6 || len(s.Captured) > 0)
	return ludoResult(s, nil)
}

func viewLudo(raw []byte, seat int) (any, error) {
	s, err := ludoDecode(raw)
	if err != nil || seat < 0 || seat >= len(s.Pieces) {
		return nil, ErrMove
	}
	return ludoPublic{s, ludoLegal(s, seat)}, nil
}
