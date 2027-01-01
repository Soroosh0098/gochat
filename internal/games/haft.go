package games

import (
	"encoding/json"
	"strings"
)

// Haft Khabis (Seven Evil), GoChat's explicit 2–4-player variant:
//   - Deal seven cards each. Turn order initially increases by seat; the starting
//     discard has no special effect. Only the server can shuffle or draw cards.
//   - Match the current suit or discard's rank; a jack is wild and requires a
//     new suit (H, D, C or S). A seven adds two cards to the next player's
//     penalty. While a penalty is pending, only another seven (any suit) or
//     drawing the entire accumulated penalty is permitted.
//   - Ace skips the next player. Ten reverses direction (and in a two-player
//     match also skips the opponent). Drawing one voluntarily ends the turn;
//     a penalty draw likewise ends the turn and resets the penalty.
//   - First legal play that empties one's hand wins immediately; there is no
//     last-card declaration, scoring hand, stake, or gambling.
//   - Recycle old discards, preserving the top. If fewer cards remain than a
//     required draw, draw all available cards and end the turn.
type haftState struct {
	Hands       [][]string `json:"hands"`
	Deck        []string   `json:"deck"`
	Discard     []string   `json:"discard"`
	Turn        int        `json:"turn"`
	Suit        string     `json:"suit"`
	PendingDraw int        `json:"pendingDraw"`
	Direction   int        `json:"direction"`
	Finished    bool       `json:"finished"`
}

type haftView struct {
	Hand        []string `json:"hand"`
	Counts      []int    `json:"counts"`
	Turn        int      `json:"turn"`
	Top         string   `json:"top"`
	Suit        string   `json:"suit"`
	PendingDraw int      `json:"pendingDraw"`
	Direction   int      `json:"direction"`
	DrawPile    int      `json:"drawPile"`
	Legal       []Action `json:"legal"`
}

const haftSuits = "HDCS"

func haftRank(c string) string    { return c[:len(c)-1] }
func haftSuit(c string) string    { return c[len(c)-1:] }
func haftValidSuit(s string) bool { return len(s) == 1 && strings.Contains(haftSuits, s) }

func haftValidCard(c string) bool {
	if len(c) < 2 || len(c) > 3 || !haftValidSuit(haftSuit(c)) {
		return false
	}
	switch haftRank(c) {
	case "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K":
		return true
	}
	return false
}

func haftTop(s haftState) string { return s.Discard[len(s.Discard)-1] }

func newHaft(n int) (Result, error) {
	if n < 2 || n > 4 {
		return Result{}, ErrMove
	}
	deck := make([]string, 0, 52)
	for _, suit := range haftSuits {
		for _, rank := range []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"} {
			deck = append(deck, rank+string(suit))
		}
	}
	shuffle(deck)
	s := haftState{Hands: make([][]string, n), Turn: randomN(n), Direction: 1}
	for i := 0; i < n; i++ {
		s.Hands[i] = append([]string(nil), deck[:7]...)
		deck = deck[7:]
	}
	s.Discard = []string{deck[len(deck)-1]}
	s.Deck = deck[:len(deck)-1]
	s.Suit = haftSuit(haftTop(s))
	return haftResult(s, nil)
}

func haftResult(s haftState, winners []int) (Result, error) {
	if winners != nil {
		s.Finished = true
	}
	raw, err := json.Marshal(s)
	return Result{State: raw, Winners: winners}, err
}

func haftDecode(raw []byte) (haftState, error) {
	var s haftState
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	n := len(s.Hands)
	if n < 2 || n > 4 || s.Turn < 0 || s.Turn >= n || len(s.Discard) == 0 ||
		!haftValidSuit(s.Suit) || (s.Direction != 1 && s.Direction != -1) ||
		s.PendingDraw < 0 || s.PendingDraw > 8 || s.PendingDraw%2 != 0 {
		return s, ErrMove
	}
	// Persistent engine state is server-owned; still reject malformed card data
	// instead of panicking on a damaged/unsupported state after a restart.
	seen := make(map[string]bool, 52)
	check := func(cards []string) bool {
		for _, c := range cards {
			if !haftValidCard(c) || seen[c] {
				return false
			}
			seen[c] = true
		}
		return true
	}
	for i, h := range s.Hands {
		if (len(h) == 0 && (!s.Finished || i != s.Turn)) || !check(h) {
			return s, ErrMove
		}
	}
	if !check(s.Deck) || !check(s.Discard) || len(seen) != 52 ||
		(s.Finished && len(s.Hands[s.Turn]) != 0) {
		return s, ErrMove
	}
	if s.PendingDraw > 0 && haftRank(haftTop(s)) != "7" {
		return s, ErrMove
	}
	if haftRank(haftTop(s)) != "J" && haftSuit(haftTop(s)) != s.Suit {
		return s, ErrMove
	}
	return s, nil
}

func haftCanPlay(s haftState, card string) bool {
	if s.PendingDraw > 0 {
		return haftRank(card) == "7"
	}
	return haftSuit(card) == s.Suit || haftRank(card) == haftRank(haftTop(s)) || haftRank(card) == "J"
}

func haftLegal(s haftState, seat int) []Action {
	out := make([]Action, 0, len(s.Hands[seat])+1)
	if s.Finished || s.Turn != seat {
		return out
	}
	for _, card := range s.Hands[seat] {
		if !haftCanPlay(s, card) {
			continue
		}
		if haftRank(card) == "J" {
			for _, suit := range haftSuits {
				out = append(out, Action{Kind: "play", Card: card, Suit: string(suit)})
			}
		} else {
			out = append(out, Action{Kind: "play", Card: card})
		}
	}
	return append(out, Action{Kind: "draw"})
}

func haftNext(s haftState, steps int) int {
	n := len(s.Hands)
	return ((s.Turn+steps*s.Direction)%n + n) % n
}

func haftDraw(s *haftState, seat, count int) {
	for i := 0; i < count; i++ {
		if len(s.Deck) == 0 {
			if len(s.Discard) <= 1 {
				break
			}
			top := haftTop(*s)
			s.Deck = append([]string(nil), s.Discard[:len(s.Discard)-1]...)
			shuffle(s.Deck)
			s.Discard = []string{top}
		}
		card := s.Deck[len(s.Deck)-1]
		s.Deck = s.Deck[:len(s.Deck)-1]
		s.Hands[seat] = append(s.Hands[seat], card)
	}
}

func moveHaft(raw []byte, seat int, a Action) (Result, error) {
	s, err := haftDecode(raw)
	if err != nil {
		return Result{}, err
	}
	if seat < 0 || seat >= len(s.Hands) || s.Finished || seat != s.Turn {
		return Result{}, ErrMove
	}
	// Compare against the canonical list. Do not silently interpret irrelevant
	// fields or accept guessed cards, suits, illegal or out-of-turn actions.
	legal := false
	for _, action := range haftLegal(s, seat) {
		if a == action {
			legal = true
			break
		}
	}
	if !legal {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "draw":
		count := s.PendingDraw
		if count == 0 {
			count = 1
		}
		haftDraw(&s, seat, count)
		s.PendingDraw = 0
		s.Turn = haftNext(s, 1)
	case "play":
		for i, card := range s.Hands[seat] {
			if card == a.Card {
				s.Hands[seat] = append(s.Hands[seat][:i], s.Hands[seat][i+1:]...)
				break
			}
		}
		s.Discard = append(s.Discard, a.Card)
		s.Suit = haftSuit(a.Card)
		if haftRank(a.Card) == "J" {
			s.Suit = a.Suit
		}
		if len(s.Hands[seat]) == 0 {
			// Clear pending penalty because the whole match has ended.
			s.PendingDraw = 0
			return haftResult(s, []int{seat})
		}
		steps := 1
		switch haftRank(a.Card) {
		case "7":
			s.PendingDraw += 2
		case "A":
			steps = 2
		case "10":
			s.Direction = -s.Direction
			if len(s.Hands) == 2 {
				steps = 2
			}
		}
		s.Turn = haftNext(s, steps)
	}
	return haftResult(s, nil)
}

func viewHaft(raw []byte, seat int) (any, error) {
	s, err := haftDecode(raw)
	if err != nil {
		return nil, err
	}
	if seat < 0 || seat >= len(s.Hands) {
		return nil, ErrMove
	}
	v := haftView{
		Hand: append([]string{}, s.Hands[seat]...), Counts: make([]int, len(s.Hands)),
		Turn: s.Turn, Top: haftTop(s), Suit: s.Suit, PendingDraw: s.PendingDraw,
		Direction: s.Direction, DrawPile: len(s.Deck), Legal: haftLegal(s, seat),
	}
	for i := range s.Hands {
		v.Counts[i] = len(s.Hands[i])
	}
	return v, nil
}
