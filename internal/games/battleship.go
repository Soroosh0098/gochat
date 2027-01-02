package games

import "encoding/json"

// Battleship is a board-only, two-player naval guessing game. Both players
// independently place five ships (lengths 5,4,3,3,2) on a 10×10 board. Ships
// may touch but must not overlap. On each turn fire at one unknown square;
// hits, misses and sunk ships become public, and the turn alternates even on
// hits. The first player to sink the other fleet wins.
const battleSide = 10
const battleCells = battleSide * battleSide

var battleLengths = [...]int{5, 4, 3, 3, 2}

type battleShot struct {
	Seat    int    `json:"seat"`
	Cell    int    `json:"cell"`
	Outcome string `json:"outcome"`
	Sunk    int    `json:"sunk,omitempty"`
}

type battleState struct {
	Phase    string              `json:"phase"`
	Turn     int                 `json:"turn"`
	Fleets   [2][][]int          `json:"fleets"`
	Ready    [2]bool             `json:"ready"`
	Shots    [2][battleCells]int `json:"shots"` // by target seat: 0 unknown, 1 miss, 2 hit, 3 sunk
	LastShot *battleShot         `json:"lastShot,omitempty"`
	Winner   int                 `json:"winner"`
}

type battleView struct {
	Phase     string              `json:"phase"`
	Turn      int                 `json:"turn"`
	Width     int                 `json:"width"`
	Height    int                 `json:"height"`
	Ready     [2]bool             `json:"ready"`
	Shots     [2][battleCells]int `json:"shots"`
	Remaining [2]int              `json:"remaining"`
	OwnShips  [][]int             `json:"ownShips"`
	NextShip  int                 `json:"nextShip"`
	LastShot  *battleShot         `json:"lastShot,omitempty"`
	Winner    int                 `json:"winner"`
	Legal     []Action            `json:"legal"`
}

func battleDirection(from, to, length int) []int {
	if from < 0 || from >= battleCells || to < from || to >= battleCells || length < 2 {
		return nil
	}
	step := 0
	if to-from == length-1 && from/battleSide == to/battleSide {
		step = 1
	} else if to-from == (length-1)*battleSide && from%battleSide == to%battleSide {
		step = battleSide
	} else {
		return nil
	}
	out := make([]int, length)
	for i := range out {
		out[i] = from + step*i
	}
	return out
}

func battleOccupancy(ships [][]int) [battleCells]bool {
	var occupied [battleCells]bool
	for _, ship := range ships {
		for _, c := range ship {
			occupied[c] = true
		}
	}
	return occupied
}

func battleFits(occupied [battleCells]bool, cells []int) bool {
	if cells == nil {
		return false
	}
	for _, c := range cells {
		if occupied[c] {
			return false
		}
	}
	return true
}

func battlePlaceActions(ships [][]int) []Action {
	out := []Action{}
	if len(ships) >= len(battleLengths) {
		return out
	}
	occupied := battleOccupancy(ships)
	length := battleLengths[len(ships)]
	for from := 0; from < battleCells; from++ {
		for _, step := range []int{1, battleSide} {
			to := from + (length-1)*step
			if battleFits(occupied, battleDirection(from, to, length)) {
				out = append(out, Action{Kind: "place", From: from, To: to})
			}
		}
	}
	return out
}

func battleShipSunk(ship []int, shots [battleCells]int) bool {
	for _, cell := range ship {
		if shots[cell] != 2 && shots[cell] != 3 {
			return false
		}
	}
	return true
}

func (s battleState) remaining(seat int) int {
	if s.Phase == "placement" {
		return len(battleLengths)
	}
	n := 0
	for _, ship := range s.Fleets[seat] {
		if !battleShipSunk(ship, s.Shots[seat]) {
			n++
		}
	}
	return n
}

func readBattleship(raw []byte, seat int) (*battleState, error) {
	var s battleState
	if seat < 0 || seat > 1 || json.Unmarshal(raw, &s) != nil {
		return nil, ErrMove
	}
	for target, ships := range s.Fleets {
		if len(ships) > len(battleLengths) || (s.Ready[target] && len(ships) != len(battleLengths)) {
			return nil, ErrMove
		}
		var occ [battleCells]bool
		for i, ship := range ships {
			if len(ship) != battleLengths[i] {
				return nil, ErrMove
			}
			expected := battleDirection(ship[0], ship[len(ship)-1], len(ship))
			if !battleFits(occ, expected) {
				return nil, ErrMove
			}
			for j, c := range ship {
				if c != expected[j] {
					return nil, ErrMove
				}
				occ[c] = true
			}
			sunk := battleShipSunk(ship, s.Shots[target])
			for _, c := range ship {
				if (sunk && s.Shots[target][c] != 3) || (!sunk && s.Shots[target][c] == 3) {
					return nil, ErrMove
				}
			}
		}
		for c, shot := range s.Shots[target] {
			if shot < 0 || shot > 3 || (shot == 1 && occ[c]) || (shot >= 2 && !occ[c]) ||
				(s.Phase == "placement" && shot != 0) {
				return nil, ErrMove
			}
		}
	}
	switch s.Phase {
	case "placement":
		if s.Turn != -1 || s.Winner != -1 || (s.Ready[0] && s.Ready[1]) || s.LastShot != nil {
			return nil, ErrMove
		}
	case "play":
		if s.Turn < 0 || s.Turn > 1 || s.Winner != -1 || !s.Ready[0] || !s.Ready[1] ||
			s.remaining(0) == 0 || s.remaining(1) == 0 {
			return nil, ErrMove
		}
	case "finished":
		if s.Turn != -1 || s.Winner < 0 || s.Winner > 1 || !s.Ready[0] || !s.Ready[1] ||
			s.remaining(1-s.Winner) != 0 || s.remaining(s.Winner) == 0 {
			return nil, ErrMove
		}
	default:
		return nil, ErrMove
	}
	if shot := s.LastShot; shot != nil {
		if shot.Seat < 0 || shot.Seat > 1 || shot.Cell < 0 || shot.Cell >= battleCells {
			return nil, ErrMove
		}
		actual := s.Shots[1-shot.Seat][shot.Cell]
		if (shot.Outcome == "miss" && actual != 1) || (shot.Outcome == "hit" && actual != 2) ||
			(shot.Outcome == "sunk" && (actual != 3 || shot.Sunk < 2 || shot.Sunk > 5)) ||
			(shot.Outcome != "miss" && shot.Outcome != "hit" && shot.Outcome != "sunk") {
			return nil, ErrMove
		}
	}
	return &s, nil
}

func battleResult(s *battleState, winners []int) (Result, error) {
	data, err := json.Marshal(s)
	return Result{State: data, Winners: winners}, err
}

func newBattleship(n int) (Result, error) {
	if n != 2 {
		return Result{}, ErrMove
	}
	s := battleState{Phase: "placement", Turn: -1, Winner: -1}
	return battleResult(&s, nil)
}

func (s *battleState) legal(seat int) []Action {
	out := []Action{}
	if s.Phase == "placement" && !s.Ready[seat] {
		out = append(out, Action{Kind: "random"})
		if len(s.Fleets[seat]) > 0 {
			out = append(out, Action{Kind: "reset"}, Action{Kind: "undo"})
		}
		if len(s.Fleets[seat]) == len(battleLengths) {
			return append(out, Action{Kind: "ready"})
		}
		return append(out, battlePlaceActions(s.Fleets[seat])...)
	}
	if s.Phase == "play" && s.Turn == seat {
		for i, shot := range s.Shots[1-seat] {
			if shot == 0 {
				out = append(out, Action{Kind: "fire", To: i})
			}
		}
	}
	return out
}

func moveBattleship(raw []byte, seat int, a Action) (Result, error) {
	s, err := readBattleship(raw, seat)
	if err != nil {
		return Result{}, err
	}
	valid := false
	for _, action := range s.legal(seat) {
		if action == a {
			valid = true
			break
		}
	}
	if !valid {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "place":
		n := len(s.Fleets[seat])
		s.Fleets[seat] = append(s.Fleets[seat], battleDirection(a.From, a.To, battleLengths[n]))
	case "undo":
		s.Fleets[seat] = s.Fleets[seat][:len(s.Fleets[seat])-1]
	case "reset":
		s.Fleets[seat] = nil
	case "random":
		// Choose a valid location for each ship server-side. If a pathological
		// arrangement blocks a later ship, restart; a randomized nonoverlapping
		// fallback prevents an unbounded request without exposing a fixed layout.
		var ships [][]int
		for attempt := 0; attempt < 30; attempt++ {
			ships = nil
			for i, length := range battleLengths {
				options := battlePlaceActions(ships)
				if len(options) == 0 {
					break
				}
				chosen := options[randomN(len(options))]
				ships = append(ships, battleDirection(chosen.From, chosen.To, length))
				if i == len(battleLengths)-1 {
					break
				}
			}
			if len(ships) == len(battleLengths) {
				break
			}
		}
		if len(ships) != len(battleLengths) {
			ships = nil
			lines := make([]int, battleSide)
			for i := range lines {
				lines[i] = i
			}
			shuffle(lines)
			vertical := randomN(2) == 1
			for i, length := range battleLengths {
				start := randomN(battleSide - length + 1)
				from, step := lines[i]*battleSide+start, 1
				if vertical {
					from, step = start*battleSide+lines[i], battleSide
				}
				ships = append(ships, battleDirection(from, from+(length-1)*step, length))
			}
		}
		s.Fleets[seat] = ships
	case "ready":
		s.Ready[seat] = true
		if s.Ready[0] && s.Ready[1] {
			s.Phase = "play"
			s.Turn = randomN(2)
		}
	case "fire":
		target := 1 - seat
		cell := a.To
		shot := battleShot{Seat: seat, Cell: cell, Outcome: "miss"}
		s.Shots[target][cell] = 1
		for _, ship := range s.Fleets[target] {
			found := false
			for _, c := range ship {
				if c == cell {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			s.Shots[target][cell] = 2
			shot.Outcome = "hit"
			if battleShipSunk(ship, s.Shots[target]) {
				for _, c := range ship {
					s.Shots[target][c] = 3
				}
				shot.Outcome = "sunk"
				shot.Sunk = len(ship)
			}
			break
		}
		s.LastShot = &shot
		if s.remaining(target) == 0 {
			s.Phase, s.Turn, s.Winner = "finished", -1, seat
			return battleResult(s, []int{seat})
		}
		s.Turn = target
	default:
		return Result{}, ErrMove
	}
	return battleResult(s, nil)
}

func viewBattleship(raw []byte, seat int) (any, error) {
	s, err := readBattleship(raw, seat)
	if err != nil {
		return nil, err
	}
	next := 0
	if !s.Ready[seat] && len(s.Fleets[seat]) < len(battleLengths) {
		next = battleLengths[len(s.Fleets[seat])]
	}
	return battleView{
		Phase: s.Phase, Turn: s.Turn, Width: battleSide, Height: battleSide, Ready: s.Ready,
		Shots: s.Shots, Remaining: [2]int{s.remaining(0), s.remaining(1)},
		OwnShips: append([][]int{}, s.Fleets[seat]...), NextShip: next,
		LastShot: s.LastShot, Winner: s.Winner, Legal: s.legal(seat),
	}, nil
}
