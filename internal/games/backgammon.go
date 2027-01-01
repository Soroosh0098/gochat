package games

import (
	"encoding/json"
	"strconv"
)

// Backgammon uses fixed physical point numbers 1 through 24 for both players.
// Positive checkers belong to seat 0, moving downward; negative checkers
// belong to seat 1, moving upward. From=0 means enter from the bar; To=25
// means bear off. Dice are generated on the server. No wagering or cube.
type backgammonState struct {
	Points       [24]int `json:"points"`
	Bar          [2]int  `json:"bar"`
	Off          [2]int  `json:"off"`
	Turn         int     `json:"turn"`
	Dice         []int   `json:"dice"`
	Rolled       []int   `json:"rolled"`
	LastRoll     []int   `json:"lastRoll"`
	LastRollSeat int     `json:"lastRollSeat"`
	Winner       int     `json:"winner"`
}

type backgammonView struct {
	backgammonState
	Legal []Action `json:"legal"`
}

type bgCandidate struct {
	From, To, Die int
}

func bgSign(seat int) int {
	if seat == 0 {
		return 1
	}
	return -1
}

func bgHome(seat, p int) bool {
	return seat == 0 && p >= 1 && p <= 6 || seat == 1 && p >= 19 && p <= 24
}

func bgDistance(seat, p int) int {
	if seat == 0 {
		return p
	}
	return 25 - p
}

func bgCanBear(s backgammonState, seat int) bool {
	if s.Bar[seat] != 0 {
		return false
	}
	sign := bgSign(seat)
	for i, v := range s.Points {
		if v*sign > 0 && !bgHome(seat, i+1) {
			return false
		}
	}
	return true
}

// bgRawMoves enforces movement, home-board, blocked-point and bar rules for a
// single die, without the global obligation to use as many dice as possible.
func bgRawMoves(s backgammonState, seat, die int) []bgCandidate {
	var out []bgCandidate
	sign := bgSign(seat)
	open := func(p int) bool { return p >= 1 && p <= 24 && s.Points[p-1]*sign >= -1 }
	if s.Bar[seat] > 0 {
		p := 25 - die
		if seat == 1 {
			p = die
		}
		if open(p) {
			out = append(out, bgCandidate{0, p, die})
		}
		return out
	}
	canBear := bgCanBear(s, seat)
	farthest := 0
	if canBear {
		for i, v := range s.Points {
			if v*sign > 0 {
				farthest = max(farthest, bgDistance(seat, i+1))
			}
		}
	}
	for i, v := range s.Points {
		if v*sign <= 0 {
			continue
		}
		from := i + 1
		to := from - sign*die
		if open(to) {
			out = append(out, bgCandidate{from, to, die})
		} else if canBear && (to <= 0 || to > 24) {
			d := bgDistance(seat, from)
			// Exact bear-off is legal, or an oversized die may remove the
			// checker farthest from the bear-off boundary only.
			if die == d || (die > d && d == farthest) {
				out = append(out, bgCandidate{from, 25, die})
			}
		}
	}
	return out
}

func bgRemoveDie(dice []int, die int) []int {
	out := make([]int, 0, len(dice)-1)
	removed := false
	for _, d := range dice {
		if d == die && !removed {
			removed = true
			continue
		}
		out = append(out, d)
	}
	return out
}

// bgApply assumes a raw move already validated. Copies of arrays are value
// types, so searching continuations never mutates the original board.
func bgApply(s backgammonState, seat int, m bgCandidate) backgammonState {
	sign := bgSign(seat)
	if m.From == 0 {
		s.Bar[seat]--
	} else {
		s.Points[m.From-1] -= sign
	}
	if m.To == 25 {
		s.Off[seat]++
	} else {
		target := &s.Points[m.To-1]
		if *target == -sign {
			*target = 0
			s.Bar[1-seat]++
		}
		*target += sign
	}
	s.Dice = bgRemoveDie(s.Dice, m.Die)
	return s
}

func bgCandidates(s backgammonState, seat int) []bgCandidate {
	var seen [7]bool
	var out []bgCandidate
	for _, d := range s.Dice {
		if !seen[d] {
			seen[d] = true
			out = append(out, bgRawMoves(s, seat, d)...)
		}
	}
	return out
}

// Maximum dice consumption is a global obligation, not just a local rule.
// Search all legal continuations (up to four dice, only on doubles).
type bgMemoKey struct {
	Points [24]int
	Bar    [2]int
	Off    [2]int
	Dice   [7]uint8
}

func bgMemo(s backgammonState) bgMemoKey {
	key := bgMemoKey{Points: s.Points, Bar: s.Bar, Off: s.Off}
	for _, d := range s.Dice {
		key.Dice[d]++
	}
	return key
}

func bgMaxMoves(s backgammonState, seat int, memo map[bgMemoKey]int) int {
	if len(s.Dice) == 0 || s.Off[seat] == 15 {
		return 0
	}
	key := bgMemo(s)
	if v, ok := memo[key]; ok {
		return v
	}
	best := 0
	for _, m := range bgCandidates(s, seat) {
		best = max(best, 1+bgMaxMoves(bgApply(s, seat, m), seat, memo))
		if best == len(s.Dice) {
			break // All remaining dice can legally be played.
		}
	}
	memo[key] = best
	return best
}

func bgLegalMoves(s backgammonState) []bgCandidate {
	if s.Winner >= 0 || len(s.Dice) == 0 {
		return nil
	}
	memo := make(map[bgMemoKey]int)
	best := 0
	var out []bgCandidate
	for _, m := range bgCandidates(s, s.Turn) {
		n := 1 + bgMaxMoves(bgApply(s, s.Turn, m), s.Turn, memo)
		if n > best {
			out = out[:0]
			best = n
		}
		if n == best {
			out = append(out, m)
		}
	}
	// If neither ordering uses both distinct dice, play the larger die if
	// legally possible. This also applies if the move ends the game.
	if best == 1 && len(s.Dice) == 2 && s.Dice[0] != s.Dice[1] {
		high := 0
		for _, m := range out {
			high = max(high, m.Die)
		}
		qualified := out[:0]
		for _, m := range out {
			if m.Die == high {
				qualified = append(qualified, m)
			}
		}
		out = qualified
	}
	return out
}

func bgAdvance(s *backgammonState) {
	s.Turn = 1 - s.Turn
	s.Dice = []int{}
	s.Rolled = []int{}
}

func bgRoll(s *backgammonState, d1, d2 int) {
	s.LastRoll = []int{d1, d2}
	s.LastRollSeat = s.Turn
	s.Rolled = []int{d1, d2}
	if d1 == d2 {
		s.Rolled = append(s.Rolled, d1, d1)
	}
	s.Dice = append([]int{}, s.Rolled...)
	// Passing is mandatory, and automatic, when there is no legal move.
	if len(bgLegalMoves(*s)) == 0 {
		bgAdvance(s)
	}
}

func bgResult(s backgammonState) (Result, error) {
	// Keep empty arrays rather than nulls for simple clients.
	if s.Dice == nil {
		s.Dice = []int{}
	}
	if s.Rolled == nil {
		s.Rolled = []int{}
	}
	if s.LastRoll == nil {
		s.LastRoll = []int{}
	}
	raw, err := json.Marshal(s)
	r := Result{State: raw}
	if s.Winner >= 0 {
		r.Winners = []int{s.Winner}
	}
	return r, err
}

func newBackgammon(n int) (Result, error) {
	if n != 2 {
		return Result{}, ErrMove
	}
	s := backgammonState{Winner: -1, LastRollSeat: -1}
	s.Points[24-1], s.Points[13-1], s.Points[8-1], s.Points[6-1] = 2, 5, 3, 5
	s.Points[1-1], s.Points[12-1], s.Points[17-1], s.Points[19-1] = -2, -5, -3, -5
	// Standard opening roll-off: both roll one die, re-roll ties, and the
	// higher roller starts using both opening dice.
	d0, d1 := randomN(6)+1, randomN(6)+1
	for d0 == d1 {
		d0, d1 = randomN(6)+1, randomN(6)+1
	}
	if d1 > d0 {
		s.Turn = 1
	}
	bgRoll(&s, d0, d1)
	return bgResult(s)
}

func bgDecode(raw []byte) (backgammonState, error) {
	var s backgammonState
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	if s.Turn < 0 || s.Turn > 1 || s.Winner < -1 || s.Winner > 1 || s.LastRollSeat < -1 || s.LastRollSeat > 1 {
		return s, ErrMove
	}
	counts := [2]int{}
	for _, num := range s.Points {
		if num > 15 || num < -15 {
			return s, ErrMove
		}
		if num > 0 {
			counts[0] += num
		} else {
			counts[1] -= num
		}
	}
	for seat := 0; seat < 2; seat++ {
		if s.Bar[seat] < 0 || s.Bar[seat] > 15 || s.Off[seat] < 0 || s.Off[seat] > 15 ||
			counts[seat]+s.Bar[seat]+s.Off[seat] != 15 {
			return s, ErrMove
		}
		if s.Off[seat] == 15 && s.Winner != seat || s.Winner == seat && s.Off[seat] != 15 {
			return s, ErrMove
		}
	}
	if len(s.Dice) > 4 || len(s.Rolled) > 4 || len(s.LastRoll) != 0 && len(s.LastRoll) != 2 {
		return s, ErrMove
	}
	for _, dice := range [][]int{s.Dice, s.Rolled, s.LastRoll} {
		for _, die := range dice {
			if die < 1 || die > 6 {
				return s, ErrMove
			}
		}
	}
	return s, nil
}

func moveBackgammon(raw []byte, seat int, a Action) (Result, error) {
	s, err := bgDecode(raw)
	if err != nil || seat != s.Turn || s.Winner >= 0 {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "roll":
		if len(s.Dice) != 0 || a.From != 0 || a.To != 0 || a.Card != "" || a.Suit != "" {
			return Result{}, ErrMove
		}
		bgRoll(&s, randomN(6)+1, randomN(6)+1)
	case "move":
		var chosen bgCandidate
		found := false
		for _, m := range bgLegalMoves(s) {
			if m.From == a.From && m.To == a.To && (a.Card == "" || a.Card == strconv.Itoa(m.Die)) {
				// Old or minimal clients may omit Card; resolve ambiguous
				// bear-offs using the larger legal die deterministically.
				if !found || m.Die > chosen.Die {
					chosen, found = m, true
				}
			}
		}
		if !found || a.Suit != "" {
			return Result{}, ErrMove
		}
		s = bgApply(s, seat, chosen)
		if s.Off[seat] == 15 {
			s.Winner = seat
		} else if len(s.Dice) == 0 || len(bgLegalMoves(s)) == 0 {
			bgAdvance(&s)
		}
	default:
		return Result{}, ErrMove
	}
	return bgResult(s)
}

func viewBackgammon(raw []byte, seat int) (any, error) {
	s, err := bgDecode(raw)
	if err != nil {
		return nil, err
	}
	if seat < 0 || seat > 1 {
		return nil, ErrMove
	}
	if s.Dice == nil {
		s.Dice = []int{}
	}
	if s.Rolled == nil {
		s.Rolled = []int{}
	}
	if s.LastRoll == nil {
		s.LastRoll = []int{}
	}
	view := backgammonView{backgammonState: s, Legal: []Action{}}
	if s.Turn == seat && s.Winner < 0 {
		if len(s.Dice) == 0 {
			view.Legal = append(view.Legal, Action{Kind: "roll"})
		} else {
			for _, m := range bgLegalMoves(s) {
				view.Legal = append(view.Legal, Action{Kind: "move", From: m.From, To: m.To, Card: strconv.Itoa(m.Die)})
			}
		}
	}
	return view, nil
}
