package games

import (
	"encoding/json"
)

type gridState struct {
	Width   int   `json:"width"`
	Height  int   `json:"height"`
	Need    int   `json:"need"`
	Cells   []int `json:"cells"`
	Turn    int   `json:"turn"`
	Last    int   `json:"last"`
	Winning []int `json:"winning"`
}
type gridView struct {
	gridState
	Legal []Action `json:"legal"`
}

func newGrid(n, w, h, need int) (Result, error) {
	if n != 2 {
		return Result{}, ErrMove
	}
	s := gridState{Width: w, Height: h, Need: need, Cells: make([]int, w*h), Turn: randomN(2), Last: -1}
	for i := range s.Cells {
		s.Cells[i] = -1
	}
	return gridResult(s, nil)
}
func gridResult(s gridState, winners []int) (Result, error) {
	b, e := json.Marshal(s)
	return Result{State: b, Winners: winners}, e
}
func gridLegal(s gridState) []Action {
	out := []Action{}
	if s.Turn < 0 {
		return out
	}
	if s.Need == 4 {
		for c := 0; c < s.Width; c++ {
			if s.Cells[c] == -1 {
				out = append(out, Action{Kind: "drop", To: c})
			}
		}
	} else {
		for i, v := range s.Cells {
			if v == -1 {
				out = append(out, Action{Kind: "place", To: i})
			}
		}
	}
	return out
}
func moveGrid(raw []byte, seat int, a Action) (Result, error) {
	var s gridState
	if json.Unmarshal(raw, &s) != nil || s.Turn != seat || s.Turn < 0 {
		return Result{}, ErrMove
	}
	pos := -1
	if s.Need == 4 && a.Kind == "drop" && a.To >= 0 && a.To < s.Width && s.Cells[a.To] == -1 {
		for r := s.Height - 1; r >= 0; r-- {
			i := r*s.Width + a.To
			if s.Cells[i] == -1 {
				pos = i
				break
			}
		}
	}
	if s.Need == 3 && a.Kind == "place" && a.To >= 0 && a.To < len(s.Cells) && s.Cells[a.To] == -1 {
		pos = a.To
	}
	if pos < 0 {
		return Result{}, ErrMove
	}
	s.Cells[pos] = seat
	s.Last = pos
	row, col := pos/s.Width, pos%s.Width
	for _, axis := range [][2]int{{0, 1}, {1, 0}, {1, 1}, {1, -1}} {
		chain := []int{pos}
		for _, sign := range []int{-1, 1} {
			for step := 1; ; step++ {
				r, c := row+axis[0]*sign*step, col+axis[1]*sign*step
				if r < 0 || r >= s.Height || c < 0 || c >= s.Width || s.Cells[r*s.Width+c] != seat {
					break
				}
				chain = append(chain, r*s.Width+c)
			}
		}
		if len(chain) >= s.Need {
			s.Winning = chain
			s.Turn = -1
			return gridResult(s, []int{seat})
		}
	}
	full := true
	for _, v := range s.Cells {
		if v == -1 {
			full = false
			break
		}
	}
	if full {
		s.Turn = -1
		return gridResult(s, []int{})
	}
	s.Turn = 1 - seat
	return gridResult(s, nil)
}
func viewGrid(raw []byte, seat int) (any, error) {
	var s gridState
	if json.Unmarshal(raw, &s) != nil {
		return nil, ErrMove
	}
	legal := []Action{}
	if seat == s.Turn {
		legal = gridLegal(s)
	}
	return gridView{s, legal}, nil
}

var snakesLinks = map[int]int{4: 14, 9: 31, 20: 38, 28: 84, 40: 59, 51: 67, 63: 81, 71: 91, 17: 7, 54: 34, 62: 19, 64: 60, 87: 24, 93: 73, 95: 75, 99: 78}

type snakeState struct {
	Positions []int `json:"positions"`
	Turn      int   `json:"turn"`
	Die       int   `json:"die"`
	LastSeat  int   `json:"lastSeat"`
	Landed    int   `json:"landed"`
}
type snakeView struct {
	snakeState
	Links map[int]int `json:"links"`
	Legal []Action    `json:"legal"`
}

func newSnakes(n int) (Result, error) {
	if n < 2 || n > 5 {
		return Result{}, ErrMove
	}
	s := snakeState{Positions: make([]int, n), Turn: randomN(n), LastSeat: -1}
	return snakeResult(s, nil)
}
func snakeResult(s snakeState, winners []int) (Result, error) {
	b, e := json.Marshal(s)
	return Result{State: b, Winners: winners}, e
}

// Decode persisted state before checking the requesting seat. The board remains
// identical across old and new games; only the number of seats may grow.
func decodeSnakes(raw []byte) (snakeState, error) {
	var s snakeState
	if json.Unmarshal(raw, &s) != nil || len(s.Positions) < 2 || len(s.Positions) > 5 ||
		s.Turn < -1 || s.Turn >= len(s.Positions) || s.LastSeat < -1 || s.LastSeat >= len(s.Positions) ||
		s.Die < 0 || s.Die > 6 || s.Landed < 0 || s.Landed > 106 {
		return snakeState{}, ErrMove
	}
	for _, p := range s.Positions {
		if p < 0 || p > 100 || (p == 100 && s.Turn >= 0) {
			return snakeState{}, ErrMove
		}
	}
	return s, nil
}
func moveSnakes(raw []byte, seat int, a Action) (Result, error) {
	s, err := decodeSnakes(raw)
	if err != nil || seat < 0 || seat >= len(s.Positions) || s.Turn != seat || a.Kind != "roll" {
		return Result{}, ErrMove
	}
	s.Die = randomN(6) + 1
	s.LastSeat = seat
	dest := s.Positions[seat] + s.Die
	s.Landed = dest
	if dest <= 100 {
		if linked, ok := snakesLinks[dest]; ok {
			dest = linked
		}
		s.Positions[seat] = dest
	}
	if s.Positions[seat] == 100 {
		s.Turn = -1
		return snakeResult(s, []int{seat})
	}
	// Exact roll to 100; no extra turns on a six.
	s.Turn = (seat + 1) % len(s.Positions)
	return snakeResult(s, nil)
}
func viewSnakes(raw []byte, seat int) (any, error) {
	s, err := decodeSnakes(raw)
	if err != nil || seat < 0 || seat >= len(s.Positions) {
		return nil, ErrMove
	}
	legal := []Action{}
	if s.Turn == seat {
		legal = append(legal, Action{Kind: "roll"})
	}
	return snakeView{s, snakesLinks, legal}, nil
}
