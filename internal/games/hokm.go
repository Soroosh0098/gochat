package games

import (
	"encoding/json"
	"sort"
)

// Hokm is a four-player Persian trick-taking game with fixed opposite-seat
// partnerships (0+2 and 1+3). Seats proceed clockwise in increasing order.
// The randomly chosen first hakim sees five cards and chooses trump; the
// remaining cards are then dealt. Aces rank high. A player must follow the
// led suit when possible; highest trump wins, otherwise highest led suit.
// The first partnership to take seven tricks wins the hand; a 7–0 shutout
// (kot) is worth two points to the hakim partnership or three to its rivals.
// Other wins are worth one point. If the hakim's partnership loses, the
// next clockwise player becomes hakim. Seven match points wins the game.
// No stakes, doubling or money are involved.
type hokmPlayed struct {
	Seat int    `json:"seat"`
	Card string `json:"card"`
}

type hokmHandResult struct {
	Winner int    `json:"winner"`
	Points int    `json:"points"`
	Tricks [2]int `json:"tricks"`
}

type hokmState struct {
	Phase           string          `json:"phase"`
	Turn            int             `json:"turn"`
	Hakem           int             `json:"hakem"`
	HandNumber      int             `json:"handNumber"`
	Trump           string          `json:"trump"`
	Hands           [4][]string     `json:"hands"`
	Deck            []string        `json:"deck"`
	Trick           []hokmPlayed    `json:"trick"`
	LastTrick       []hokmPlayed    `json:"lastTrick"`
	LastTrickWinner int             `json:"lastTrickWinner"`
	Tricks          [2]int          `json:"tricks"`
	Scores          [2]int          `json:"scores"`
	LastHand        *hokmHandResult `json:"lastHand,omitempty"`
}

// Construct a separate public type rather than marshaling/redacting the
// private state. Only the requesting player's own cards appear in it.
type hokmView struct {
	Phase           string          `json:"phase"`
	Turn            int             `json:"turn"`
	Hakem           int             `json:"hakem"`
	HandNumber      int             `json:"handNumber"`
	Trump           string          `json:"trump"`
	Hand            []string        `json:"hand"`
	Counts          [4]int          `json:"counts"`
	Trick           []hokmPlayed    `json:"trick"`
	LastTrick       []hokmPlayed    `json:"lastTrick"`
	LastTrickWinner int             `json:"lastTrickWinner"`
	Tricks          [2]int          `json:"tricks"`
	Scores          [2]int          `json:"scores"`
	LastHand        *hokmHandResult `json:"lastHand,omitempty"`
	Legal           []Action        `json:"legal"`
}

var hokmSuits = [...]string{"S", "H", "D", "C"}
var hokmRanks = [...]string{"2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K", "A"}

func hokmDeck() []string {
	deck := make([]string, 0, 52)
	for _, s := range hokmSuits {
		for _, r := range hokmRanks {
			deck = append(deck, r+s)
		}
	}
	shuffle(deck)
	return deck
}

func hokmSuit(card string) string {
	if len(card) < 2 {
		return ""
	}
	return card[len(card)-1:]
}

func hokmRank(card string) int {
	if len(card) < 2 {
		return -1
	}
	for i, r := range hokmRanks {
		if card[:len(card)-1] == r {
			return i
		}
	}
	return -1
}

func hokmValidSuit(s string) bool {
	for _, suit := range hokmSuits {
		if s == suit {
			return true
		}
	}
	return false
}

func hokmSort(hand []string) {
	suitOrder := func(s string) int {
		for i, suit := range hokmSuits {
			if s == suit {
				return i
			}
		}
		return len(hokmSuits)
	}
	sort.Slice(hand, func(i, j int) bool {
		a, b := hokmSuit(hand[i]), hokmSuit(hand[j])
		if a != b {
			return suitOrder(a) < suitOrder(b)
		}
		return hokmRank(hand[i]) > hokmRank(hand[j])
	})
}

func (s *hokmState) beginHand() {
	s.HandNumber++
	s.Phase = "trump"
	s.Turn = s.Hakem
	s.Trump = ""
	s.Hands = [4][]string{}
	s.Deck = hokmDeck()
	s.Trick = []hokmPlayed{}
	s.LastTrick = []hokmPlayed{}
	s.LastTrickWinner = -1
	s.Tricks = [2]int{}
	s.deal(s.Hakem, 5)
}

func (s *hokmState) deal(seat, n int) {
	s.Hands[seat] = append(s.Hands[seat], s.Deck[:n]...)
	s.Deck = s.Deck[n:]
	hokmSort(s.Hands[seat])
}

func hokmResult(s *hokmState, winners []int) (Result, error) {
	data, err := json.Marshal(s)
	return Result{State: data, Winners: winners}, err
}

func newHokm(n int) (Result, error) {
	if n != 4 {
		return Result{}, ErrMove
	}
	s := hokmState{Hakem: randomN(4)}
	s.beginHand()
	return hokmResult(&s, nil)
}

func readHokm(raw []byte, seat int) (*hokmState, error) {
	var s hokmState
	if seat < 0 || seat >= 4 || json.Unmarshal(raw, &s) != nil ||
		s.Hakem < 0 || s.Hakem >= 4 || s.HandNumber < 1 ||
		len(s.Trick) > 3 || len(s.LastTrick) > 4 {
		return nil, ErrMove
	}
	switch s.Phase {
	case "trump":
		if s.Turn != s.Hakem || len(s.Deck) != 47 || len(s.Hands[s.Hakem]) != 5 || s.Trump != "" {
			return nil, ErrMove
		}
		for i := range s.Hands {
			if i != s.Hakem && len(s.Hands[i]) != 0 {
				return nil, ErrMove
			}
		}
	case "play":
		if s.Turn < 0 || s.Turn >= 4 || !hokmValidSuit(s.Trump) {
			return nil, ErrMove
		}
	case "finished":
		if s.Turn != -1 || (s.Scores[0] < 7 && s.Scores[1] < 7) {
			return nil, ErrMove
		}
	default:
		return nil, ErrMove
	}
	// Persisted state is server-owned; validate its remaining cards and counters
	// as well, so future incompatible/damaged records fail closed.
	seen := make(map[string]bool, 52)
	validCard := func(c string) bool {
		if seen[c] || !hokmValidSuit(hokmSuit(c)) || hokmRank(c) < 0 {
			return false
		}
		seen[c] = true
		return true
	}
	for _, hand := range s.Hands {
		if len(hand) > 13 {
			return nil, ErrMove
		}
		for _, c := range hand {
			if !validCard(c) {
				return nil, ErrMove
			}
		}
	}
	for _, c := range s.Deck {
		if !validCard(c) {
			return nil, ErrMove
		}
	}
	for _, trick := range [][]hokmPlayed{s.Trick, s.LastTrick} {
		for _, c := range trick {
			if c.Seat < 0 || c.Seat >= 4 || !validCard(c.Card) {
				return nil, ErrMove
			}
		}
	}
	for i := 0; i < 2; i++ {
		if s.Tricks[i] < 0 || s.Tricks[i] > 7 || s.Scores[i] < 0 || s.Scores[i] > 9 {
			return nil, ErrMove
		}
	}
	return &s, nil
}

func (s *hokmState) legal(seat int) []Action {
	out := []Action{}
	if seat != s.Turn || s.Phase == "finished" {
		return out
	}
	if s.Phase == "trump" {
		for _, suit := range hokmSuits {
			out = append(out, Action{Kind: "trump", Suit: suit})
		}
		return out
	}
	led := ""
	if len(s.Trick) != 0 {
		led = hokmSuit(s.Trick[0].Card)
	}
	hasLed := false
	for _, c := range s.Hands[seat] {
		if led != "" && hokmSuit(c) == led {
			hasLed = true
			break
		}
	}
	for _, c := range s.Hands[seat] {
		if !hasLed || hokmSuit(c) == led {
			out = append(out, Action{Kind: "play", Card: c})
		}
	}
	return out
}

func hokmTrickWinner(trick []hokmPlayed, trump string) int {
	led := hokmSuit(trick[0].Card)
	strength := func(card string) int {
		switch suit := hokmSuit(card); {
		case suit == trump:
			return 30 + hokmRank(card)
		case suit == led:
			return 15 + hokmRank(card)
		default:
			return -1
		}
	}
	best := trick[0]
	for _, p := range trick[1:] {
		if strength(p.Card) > strength(best.Card) {
			best = p
		}
	}
	return best.Seat
}

func moveHokm(raw []byte, seat int, a Action) (Result, error) {
	s, err := readHokm(raw, seat)
	if err != nil {
		return Result{}, err
	}
	var legal bool
	for _, move := range s.legal(seat) {
		if move.Kind == a.Kind && move.Card == a.Card && move.Suit == a.Suit && a.From == 0 && a.To == 0 {
			legal = true
			break
		}
	}
	if !legal {
		return Result{}, ErrMove
	}
	if a.Kind == "trump" {
		s.Trump = a.Suit
		for i := 1; i < 4; i++ {
			s.deal((s.Hakem+i)%4, 5)
		}
		for round := 0; round < 2; round++ {
			for i := 0; i < 4; i++ {
				s.deal((s.Hakem+i)%4, 4)
			}
		}
		s.Deck = nil
		s.Phase = "play"
		return hokmResult(s, nil)
	}
	for i, c := range s.Hands[seat] {
		if c == a.Card {
			s.Hands[seat] = append(s.Hands[seat][:i], s.Hands[seat][i+1:]...)
			break
		}
	}
	s.Trick = append(s.Trick, hokmPlayed{Seat: seat, Card: a.Card})
	s.Turn = (seat + 1) % 4
	if len(s.Trick) != 4 {
		return hokmResult(s, nil)
	}
	winner := hokmTrickWinner(s.Trick, s.Trump)
	team := winner % 2
	s.LastTrick = append([]hokmPlayed(nil), s.Trick...)
	s.LastTrickWinner = winner
	s.Trick = []hokmPlayed{}
	s.Tricks[team]++
	s.Turn = winner
	if s.Tricks[team] != 7 {
		return hokmResult(s, nil)
	}

	points := 1
	if s.Tricks[1-team] == 0 {
		points = 2
		if s.Hakem%2 != team {
			points = 3
		}
	}
	s.Scores[team] += points
	s.LastHand = &hokmHandResult{Winner: team, Points: points, Tricks: s.Tricks}
	if s.Scores[team] >= 7 {
		s.Phase = "finished"
		s.Turn = -1
		return hokmResult(s, []int{team, team + 2})
	}
	if s.Hakem%2 != team {
		s.Hakem = (s.Hakem + 1) % 4
	}
	s.beginHand()
	return hokmResult(s, nil)
}

func viewHokm(raw []byte, seat int) (any, error) {
	s, err := readHokm(raw, seat)
	if err != nil {
		return nil, err
	}
	v := hokmView{
		Phase: s.Phase, Turn: s.Turn, Hakem: s.Hakem, HandNumber: s.HandNumber,
		Trump: s.Trump, Hand: append([]string{}, s.Hands[seat]...),
		Trick: append([]hokmPlayed{}, s.Trick...), LastTrick: append([]hokmPlayed{}, s.LastTrick...),
		LastTrickWinner: s.LastTrickWinner, Tricks: s.Tricks, Scores: s.Scores, LastHand: s.LastHand,
		Legal: s.legal(seat),
	}
	for i := range s.Hands {
		v.Counts[i] = len(s.Hands[i])
	}
	return v, nil
}
