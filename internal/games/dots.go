package games

import "encoding/json"

// Dots and Boxes: a 6×6 dot lattice encloses 25 boxes. Two to four players
// connect one adjacent pair per action. Closing any new box awards it to the
// acting player, who plays again; otherwise the turn advances. Once every
// box is claimed, highest score wins (equal highest scores are a draw).
const dotsSize = 5 // boxes along one dimension
const dotsEdgeHalf = dotsSize * (dotsSize + 1)
const dotsEdgeCount = dotsEdgeHalf * 2
const dotsBoxCount = dotsSize * dotsSize

type dotsState struct {
	Size     int   `json:"size"`
	Turn     int   `json:"turn"`
	Edges    []int `json:"edges"` // horizontal row-major, then vertical row-major; -1 unclaimed
	Boxes    []int `json:"boxes"` // -1 unclaimed; otherwise player seat
	Scores   []int `json:"scores"`
	LastEdge int   `json:"lastEdge"`
	Claimed  []int `json:"claimed"`
}

type dotsView struct {
	dotsState
	Legal []Action `json:"legal"`
}

func dotsBoxEdges(box int) [4]int {
	r, c := box/dotsSize, box%dotsSize
	return [4]int{r*dotsSize + c, (r+1)*dotsSize + c,
		dotsEdgeHalf + r*(dotsSize+1) + c, dotsEdgeHalf + r*(dotsSize+1) + c + 1}
}

func (s dotsState) closed(box int) bool {
	for _, e := range dotsBoxEdges(box) {
		if s.Edges[e] < 0 {
			return false
		}
	}
	return true
}

func dotsResult(s *dotsState, winners []int) (Result, error) {
	data, err := json.Marshal(s)
	return Result{State: data, Winners: winners}, err
}

func newDots(n int) (Result, error) {
	if n < 2 || n > 4 {
		return Result{}, ErrMove
	}
	s := dotsState{Size: dotsSize, Turn: randomN(n), Edges: make([]int, dotsEdgeCount),
		Boxes: make([]int, dotsBoxCount), Scores: make([]int, n), LastEdge: -1, Claimed: []int{}}
	for i := range s.Edges {
		s.Edges[i] = -1
	}
	for i := range s.Boxes {
		s.Boxes[i] = -1
	}
	return dotsResult(&s, nil)
}

func readDots(raw []byte, seat int) (*dotsState, error) {
	var s dotsState
	if json.Unmarshal(raw, &s) != nil || len(s.Scores) < 2 || len(s.Scores) > 4 ||
		seat < 0 || seat >= len(s.Scores) || s.Size != dotsSize ||
		s.Turn < -1 || s.Turn >= len(s.Scores) || s.LastEdge < -1 || s.LastEdge >= dotsEdgeCount ||
		len(s.Edges) != dotsEdgeCount || len(s.Boxes) != dotsBoxCount || len(s.Claimed) > 2 {
		return nil, ErrMove
	}
	scores := make([]int, len(s.Scores))
	drawn := 0
	for _, e := range s.Edges {
		if e < -1 || e >= len(s.Scores) {
			return nil, ErrMove
		}
		if e >= 0 {
			drawn++
		}
	}
	for i, p := range s.Boxes {
		if p < -1 || p >= len(s.Scores) || (p >= 0) != s.closed(i) {
			return nil, ErrMove
		}
		if p >= 0 {
			scores[p]++
		}
	}
	for i := range scores {
		if scores[i] != s.Scores[i] {
			return nil, ErrMove
		}
	}
	if (drawn == dotsEdgeCount) != (s.Turn == -1) || (drawn == 0) != (s.LastEdge == -1) ||
		(s.LastEdge >= 0 && s.Edges[s.LastEdge] < 0) {
		return nil, ErrMove
	}
	seen := map[int]bool{}
	for _, b := range s.Claimed {
		if b < 0 || b >= dotsBoxCount || s.LastEdge < 0 || s.Boxes[b] != s.Edges[s.LastEdge] || seen[b] {
			return nil, ErrMove
		}
		seen[b] = true
		adjacent := false
		for _, edge := range dotsBoxEdges(b) {
			adjacent = adjacent || edge == s.LastEdge
		}
		if !adjacent {
			return nil, ErrMove
		}
	}
	return &s, nil
}

func (s *dotsState) legal(seat int) []Action {
	out := []Action{}
	if s.Turn == seat {
		for i, owner := range s.Edges {
			if owner == -1 {
				out = append(out, Action{Kind: "edge", To: i})
			}
		}
	}
	return out
}

func moveDots(raw []byte, seat int, a Action) (Result, error) {
	s, err := readDots(raw, seat)
	if err != nil || a.Kind != "edge" || a.From != 0 || a.Card != "" || a.Suit != "" ||
		s.Turn != seat || a.To < 0 || a.To >= dotsEdgeCount || s.Edges[a.To] != -1 {
		return Result{}, ErrMove
	}
	s.Edges[a.To] = seat
	s.LastEdge = a.To
	s.Claimed = []int{}
	for i, owner := range s.Boxes {
		if owner == -1 && s.closed(i) {
			s.Boxes[i] = seat
			s.Scores[seat]++
			s.Claimed = append(s.Claimed, i)
		}
	}
	for _, owner := range s.Boxes {
		if owner < 0 {
			if len(s.Claimed) == 0 {
				s.Turn = (seat + 1) % len(s.Scores)
			}
			return dotsResult(s, nil)
		}
	}
	s.Turn = -1
	best := -1
	winners := []int{}
	for i, score := range s.Scores {
		if score > best {
			best = score
			winners = []int{i}
		} else if score == best {
			winners = append(winners, i)
		}
	}
	if len(winners) != 1 {
		winners = []int{}
	}
	return dotsResult(s, winners)
}

func viewDots(raw []byte, seat int) (any, error) {
	s, err := readDots(raw, seat)
	if err != nil {
		return nil, err
	}
	return dotsView{*s, s.legal(seat)}, nil
}
