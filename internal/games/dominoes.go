package games

import (
	"encoding/json"
	"fmt"
	"strings"
)

// GoChat double-six draw Dominoes. Seven tiles each, no money or stakes;
// play a matching end, otherwise draw until playable or pass with empty stock.
// First empty hand or lowest pips on everyone passing wins a round. Each winner
// receives total pips in losing hands. First score >= 50, or highest score
// after 12 rounds, wins the match; equal top scores share the victory.
const dominoTarget = 50
const dominoMaxRounds = 12

type dominoTile struct {
	A int `json:"a"`
	B int `json:"b"`
}

type dominoState struct {
	Hands        [][]string   `json:"hands"`
	Stock        []string     `json:"stock"`
	Chain        []dominoTile `json:"chain"`
	Turn         int          `json:"turn"`
	Passes       int          `json:"passes"`
	Scores       []int        `json:"scores"`
	Phase        string       `json:"phase"`
	Round        int          `json:"round"`
	RoundWinners []int        `json:"roundWinners"`
	RoundPoints  []int        `json:"roundPoints"`
	LastSeat     int          `json:"lastSeat"`
	LastTile     string       `json:"lastTile"`
	LastSide     string       `json:"lastSide"`
	LastAction   string       `json:"lastAction"`
	Winners      []int        `json:"winners"`
}

type dominoPublic struct {
	Hand         []string     `json:"hand"`
	Counts       []int        `json:"counts"`
	Chain        []dominoTile `json:"chain"`
	Left         int          `json:"left"`
	Right        int          `json:"right"`
	Stock        int          `json:"stock"`
	Turn         int          `json:"turn"`
	Passes       int          `json:"passes"`
	Scores       []int        `json:"scores"`
	Phase        string       `json:"phase"`
	Round        int          `json:"round"`
	RoundWinners []int        `json:"roundWinners"`
	RoundPoints  []int        `json:"roundPoints"`
	TargetScore  int          `json:"targetScore"`
	LastSeat     int          `json:"lastSeat"`
	LastTile     string       `json:"lastTile"`
	LastSide     string       `json:"lastSide"`
	LastAction   string       `json:"lastAction"`
	Winners      []int        `json:"winners"`
	Legal        []Action     `json:"legal"`
}

func dominoCode(a, b int) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d-%d", a, b)
}
func dominoParse(card string) (dominoTile, bool) {
	if len(card) != 3 || card[0] < '0' || card[0] > '6' || card[1] != '-' || card[2] < '0' || card[2] > '6' || card[0] > card[2] {
		return dominoTile{}, false
	}
	return dominoTile{int(card[0] - '0'), int(card[2] - '0')}, true
}
func dominoDeck() []string {
	deck := make([]string, 0, 28)
	for a := 0; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			deck = append(deck, dominoCode(a, b))
		}
	}
	return deck
}
func dominoDeal(n, turn, round int, scores []int) dominoState {
	deck := dominoDeck()
	shuffle(deck)
	s := dominoState{
		Hands: make([][]string, n), Chain: []dominoTile{}, Turn: turn,
		Scores: append([]int(nil), scores...), Phase: "playing", Round: round,
		RoundWinners: []int{}, RoundPoints: []int{}, LastSeat: -1, Winners: []int{},
	}
	for i := range s.Hands {
		s.Hands[i] = append([]string{}, deck[:7]...)
		deck = deck[7:]
	}
	s.Stock = append([]string{}, deck...)
	return s
}
func newDominoes(n int) (Result, error) {
	if n < 2 || n > 4 {
		return Result{}, ErrMove
	}
	s := dominoDeal(n, randomN(n), 1, make([]int, n))
	return dominoResult(s, nil)
}
func dominoResult(s dominoState, winners []int) (Result, error) {
	b, e := json.Marshal(s)
	return Result{State: b, Winners: winners}, e
}
func dominoEnds(s dominoState) (int, int) {
	if len(s.Chain) == 0 {
		return -1, -1
	}
	return s.Chain[0].A, s.Chain[len(s.Chain)-1].B
}
func dominoDecode(raw []byte) (dominoState, error) {
	var s dominoState
	if json.Unmarshal(raw, &s) != nil {
		return dominoState{}, ErrMove
	}
	n := len(s.Hands)
	if n < 2 || n > 4 || len(s.Scores) != n || s.Round < 1 || s.Round > dominoMaxRounds || s.Turn < -1 || s.Turn >= n ||
		s.Passes < 0 || s.Passes > n || s.LastSeat < -1 || s.LastSeat >= n ||
		(s.Phase != "playing" && s.Phase != "round-end" && s.Phase != "finished") ||
		(s.Phase == "finished") != (s.Turn < 0) {
		return dominoState{}, ErrMove
	}
	if s.LastTile != "" {
		if _, ok := dominoParse(s.LastTile); !ok {
			return dominoState{}, ErrMove
		}
	}
	if s.LastSide != "" && s.LastSide != "left" && s.LastSide != "right" {
		return dominoState{}, ErrMove
	}
	seen := map[string]bool{}
	check := func(c string) bool {
		if _, ok := dominoParse(c); !ok || seen[c] {
			return false
		}
		seen[c] = true
		return true
	}
	for i, h := range s.Hands {
		if (s.Phase == "playing" && len(h) == 0) || s.Scores[i] < 0 {
			return dominoState{}, ErrMove
		}
		for _, c := range h {
			if !check(c) {
				return dominoState{}, ErrMove
			}
		}
	}
	for _, c := range s.Stock {
		if !check(c) {
			return dominoState{}, ErrMove
		}
	}
	for i, tile := range s.Chain {
		if tile.A < 0 || tile.A > 6 || tile.B < 0 || tile.B > 6 || !check(dominoCode(tile.A, tile.B)) ||
			(i > 0 && s.Chain[i-1].B != tile.A) {
			return dominoState{}, ErrMove
		}
	}
	if len(seen) != 28 {
		return dominoState{}, ErrMove
	}
	for _, winners := range [][]int{s.Winners, s.RoundWinners} {
		for _, w := range winners {
			if w < 0 || w >= n {
				return dominoState{}, ErrMove
			}
		}
	}
	return s, nil
}
func dominoLegal(s dominoState, seat int) []Action {
	out := []Action{}
	if seat != s.Turn || s.Turn < 0 {
		return out
	}
	if s.Phase == "round-end" {
		return append(out, Action{Kind: "next-round"})
	}
	if s.Phase != "playing" {
		return out
	}
	left, right := dominoEnds(s)
	for _, c := range s.Hands[seat] {
		t, _ := dominoParse(c)
		if left == -1 || t.A == right || t.B == right {
			out = append(out, Action{Kind: "play", Card: c, Suit: "right"})
		}
		if left >= 0 && (t.A == left || t.B == left) {
			out = append(out, Action{Kind: "play", Card: c, Suit: "left"})
		}
	}
	if len(out) == 0 {
		if len(s.Stock) > 0 {
			out = append(out, Action{Kind: "draw"})
		} else {
			out = append(out, Action{Kind: "pass"})
		}
	}
	return out
}
func dominoPips(h []string) int {
	total := 0
	for _, c := range h {
		t, _ := dominoParse(c)
		total += t.A + t.B
	}
	return total
}
func dominoEndRound(s *dominoState, winner int) (Result, error) {
	n := len(s.Hands)
	pips := make([]int, n)
	min := 10000
	for i, h := range s.Hands {
		pips[i] = dominoPips(h)
		if pips[i] < min {
			min = pips[i]
		}
	}
	s.RoundWinners = []int{}
	s.RoundPoints = pips
	if winner >= 0 {
		s.RoundWinners = append(s.RoundWinners, winner)
	} else {
		for i, p := range pips {
			if p == min {
				s.RoundWinners = append(s.RoundWinners, i)
			}
		}
	}
	losers := 0
	for i, p := range pips {
		isWinner := false
		for _, w := range s.RoundWinners {
			if w == i {
				isWinner = true
				break
			}
		}
		if !isWinner {
			losers += p
		}
	}
	for _, w := range s.RoundWinners {
		s.Scores[w] += losers
	}
	highest := 0
	for _, score := range s.Scores {
		if score > highest {
			highest = score
		}
	}
	if highest >= dominoTarget || s.Round >= dominoMaxRounds {
		s.Winners = []int{}
		for i, score := range s.Scores {
			if score == highest {
				s.Winners = append(s.Winners, i)
			}
		}
		s.Phase, s.Turn = "finished", -1
		return dominoResult(*s, s.Winners)
	}
	s.Phase, s.Turn = "round-end", s.RoundWinners[0]
	return dominoResult(*s, nil)
}
func moveDominoes(raw []byte, seat int, a Action) (Result, error) {
	s, e := dominoDecode(raw)
	if e != nil || seat < 0 || seat >= len(s.Hands) {
		return Result{}, ErrMove
	}
	valid := false
	for _, action := range dominoLegal(s, seat) {
		if action == a {
			valid = true
			break
		}
	}
	if !valid {
		return Result{}, ErrMove
	}
	n := len(s.Hands)
	if a.Kind == "next-round" {
		return dominoResult(dominoDeal(n, seat, s.Round+1, s.Scores), nil)
	}
	s.LastSeat, s.LastAction, s.LastTile, s.LastSide = seat, a.Kind, "", ""
	switch a.Kind {
	case "draw":
		// No playable tile exists; draw one from the authoritative shuffled stock.
		s.Hands[seat] = append(s.Hands[seat], s.Stock[len(s.Stock)-1])
		s.Stock = s.Stock[:len(s.Stock)-1]
		s.Passes = 0
	case "pass":
		s.Passes++
		if s.Passes == n {
			return dominoEndRound(&s, -1)
		}
		s.Turn = (seat + 1) % n
	case "play":
		tile, _ := dominoParse(a.Card)
		for i, c := range s.Hands[seat] {
			if c == a.Card {
				s.Hands[seat] = append(s.Hands[seat][:i], s.Hands[seat][i+1:]...)
				break
			}
		}
		left, right := dominoEnds(s)
		if strings.EqualFold(a.Suit, "left") {
			if tile.B != left {
				tile.A, tile.B = tile.B, tile.A
			}
			s.Chain = append([]dominoTile{tile}, s.Chain...)
		} else {
			if right >= 0 && tile.A != right {
				tile.A, tile.B = tile.B, tile.A
			}
			s.Chain = append(s.Chain, tile)
		}
		s.LastTile, s.LastSide = a.Card, a.Suit
		s.Passes = 0
		if len(s.Hands[seat]) == 0 {
			return dominoEndRound(&s, seat)
		}
		s.Turn = (seat + 1) % n
	}
	return dominoResult(s, nil)
}
func viewDominoes(raw []byte, seat int) (any, error) {
	s, e := dominoDecode(raw)
	if e != nil || seat < 0 || seat >= len(s.Hands) {
		return nil, ErrMove
	}
	counts := make([]int, len(s.Hands))
	for i, h := range s.Hands {
		counts[i] = len(h)
	}
	left, right := dominoEnds(s)
	return dominoPublic{
		Hand: append([]string{}, s.Hands[seat]...), Counts: counts, Chain: s.Chain, Left: left, Right: right,
		Stock: len(s.Stock), Turn: s.Turn, Passes: s.Passes, Scores: s.Scores, Phase: s.Phase, Round: s.Round,
		RoundWinners: s.RoundWinners, RoundPoints: s.RoundPoints, TargetScore: dominoTarget, LastSeat: s.LastSeat,
		LastTile: s.LastTile, LastSide: s.LastSide, LastAction: s.LastAction, Winners: s.Winners, Legal: dominoLegal(s, seat),
	}, nil
}
