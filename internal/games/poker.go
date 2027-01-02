package games

import (
	"encoding/json"
	"sort"
)

// GoChat Texas Hold'em is a purely recreational 2–5 player tournament with
// nonredeemable points, no purchases, prizes, deposits, withdrawals or stakes.
// Every player begins with 200 points. Fixed 5/10 blinds; dealer rotates to
// the next player with a stack. Twelve hands maximum, or one stack remains.
// During a hand, all raises are no-limit: the requested amount is the total
// street contribution (not an increment). The minimum full raise is the
// current bet plus the last full raise, initially the big blind. Short
// all-in increases are allowed, but do not reopen raising for a player who
// already acted unless that player's cumulative increase reaches a full raise.
// A short big blind still sets the nominal 10-point preflop bet.
// Uncalled excess returns to its contributor; side pots include folded
// contributions but are awarded only to eligible live hands. Split-pot odd
// points go clockwise from the dealer, starting with the next seat.
// At showdown only non-folded hands are exposed. A hand ending by folds does
// not expose any cards. A player with points may begin the next hand.

const (
	pokerStartStack = 200
	pokerSmallBlind = 5
	pokerBigBlind   = 10
	pokerMaxHands   = 12
)

type pokerPlayer struct {
	Stack     int      `json:"stack"`
	Bet       int      `json:"bet"`
	Committed int      `json:"committed"`
	Folded    bool     `json:"folded"`
	Out       bool     `json:"out"`
	Cards     []string `json:"cards"`
	ActedAt   int      `json:"actedAt"` // last amount faced; -1 before acting
}

type pokerReveal struct {
	Seat     int      `json:"seat"`
	Cards    []string `json:"cards"`
	Category string   `json:"category"`
}

type pokerHandResult struct {
	Reason     string        `json:"reason"`
	Pot        int           `json:"pot"`
	Payouts    []int         `json:"payouts"`
	Winners    []int         `json:"winners"`
	Reveals    []pokerReveal `json:"reveals"`
	HandNumber int           `json:"handNumber"`
}

// Public event metadata only; never records cards or deck information.
type pokerLastAction struct {
	Seat   int    `json:"seat"`
	Kind   string `json:"kind"`
	Amount int    `json:"amount"`
	To     int    `json:"to"`
}
type pokerState struct {
	Phase          string           `json:"phase"`
	Turn           int              `json:"turn"`
	Dealer         int              `json:"dealer"`
	SmallBlindSeat int              `json:"smallBlindSeat"`
	BigBlindSeat   int              `json:"bigBlindSeat"`
	LastAction     *pokerLastAction `json:"lastAction,omitempty"`
	HandNumber     int              `json:"handNumber"`
	Deck           []string         `json:"deck"`
	Community      []string         `json:"community"`
	Burned         []string         `json:"burned"`
	Players        []pokerPlayer    `json:"players"`
	CurrentBet     int              `json:"currentBet"`
	LastFullRaise  int              `json:"lastFullRaise"`
	LastResult     *pokerHandResult `json:"lastResult,omitempty"`
}

type pokerPlayerView struct {
	Seat      int  `json:"seat"`
	Stack     int  `json:"stack"`
	Bet       int  `json:"bet"`
	Committed int  `json:"committed"`
	Folded    bool `json:"folded"`
	AllIn     bool `json:"allIn"`
	Out       bool `json:"out"`
}

type pokerView struct {
	Phase          string            `json:"phase"`
	Turn           int               `json:"turn"`
	Dealer         int               `json:"dealer"`
	SmallBlindSeat int               `json:"smallBlindSeat"`
	BigBlindSeat   int               `json:"bigBlindSeat"`
	LastAction     *pokerLastAction  `json:"lastAction,omitempty"`
	HandNumber     int               `json:"handNumber"`
	MaxHands       int               `json:"maxHands"`
	SmallBlind     int               `json:"smallBlind"`
	BigBlind       int               `json:"bigBlind"`
	Community      []string          `json:"community"`
	Hand           []string          `json:"hand"`
	Players        []pokerPlayerView `json:"players"`
	Pot            int               `json:"pot"`
	CurrentBet     int               `json:"currentBet"`
	ToCall         int               `json:"toCall"`
	MinRaiseTo     int               `json:"minRaiseTo"`
	MaxRaiseTo     int               `json:"maxRaiseTo"`
	CanRaise       bool              `json:"canRaise"`
	Legal          []Action          `json:"legal"`
	LastResult     *pokerHandResult  `json:"lastResult,omitempty"`
}

func pokerActivePhase(phase string) bool {
	return phase == "preflop" || phase == "flop" || phase == "turn" || phase == "river"
}

func pokerParticipant(p pokerPlayer) bool { return !p.Out && !p.Folded }
func pokerCanAct(p pokerPlayer) bool      { return pokerParticipant(p) && p.Stack > 0 }

func (s *pokerState) nextSeat(after int, f func(pokerPlayer) bool) int {
	for i := 1; i <= len(s.Players); i++ {
		seat := (after + i) % len(s.Players)
		if f(s.Players[seat]) {
			return seat
		}
	}
	return -1
}

func (s *pokerState) funded() int {
	n := 0
	for _, p := range s.Players {
		if p.Stack > 0 {
			n++
		}
	}
	return n
}

func (s *pokerState) live() int {
	n := 0
	for _, p := range s.Players {
		if pokerParticipant(p) {
			n++
		}
	}
	return n
}

func (s *pokerState) actors() int {
	n := 0
	for _, p := range s.Players {
		if pokerCanAct(p) {
			n++
		}
	}
	return n
}

func (s *pokerState) pay(seat, amount int) {
	p := &s.Players[seat]
	if amount > p.Stack {
		amount = p.Stack
	}
	p.Stack -= amount
	p.Bet += amount
	p.Committed += amount
}

func (s *pokerState) draw() string {
	c := s.Deck[len(s.Deck)-1]
	s.Deck = s.Deck[:len(s.Deck)-1]
	return c
}

func (s *pokerState) beginHand() ([]int, error) {
	if s.HandNumber > 0 {
		s.Dealer = s.nextSeat(s.Dealer, func(p pokerPlayer) bool { return p.Stack > 0 })
	}
	s.HandNumber++
	s.Phase = "preflop"
	s.Turn = -1
	s.Community = []string{}
	s.Burned = []string{}
	s.LastResult = nil
	s.LastAction = nil
	s.CurrentBet = pokerBigBlind
	s.LastFullRaise = pokerBigBlind
	// The same unbiased cryptographic shuffle used for the other card games.
	s.Deck = hokmDeck()
	for i := range s.Players {
		stack := s.Players[i].Stack
		s.Players[i] = pokerPlayer{Stack: stack, Out: stack == 0, ActedAt: -1, Cards: []string{}}
	}
	for round := 0; round < 2; round++ {
		for i := 1; i <= len(s.Players); i++ {
			seat := (s.Dealer + i) % len(s.Players)
			if !s.Players[seat].Out {
				s.Players[seat].Cards = append(s.Players[seat].Cards, s.draw())
			}
		}
	}
	sb := s.nextSeat(s.Dealer, pokerParticipant)
	if s.funded() == 2 {
		sb = s.Dealer // heads-up dealer is the small blind
	}
	bb := s.nextSeat(sb, pokerParticipant)
	s.SmallBlindSeat, s.BigBlindSeat = sb, bb
	s.pay(sb, pokerSmallBlind)
	s.pay(bb, pokerBigBlind)
	return s.progress(bb)
}

func newPoker(n int) (Result, error) {
	if n < 2 || n > 5 {
		return Result{}, ErrMove
	}
	s := pokerState{Dealer: randomN(n), Players: make([]pokerPlayer, n)}
	for i := range s.Players {
		s.Players[i].Stack = pokerStartStack
	}
	winners, err := s.beginHand()
	if err != nil {
		return Result{}, err
	}
	return pokerResult(&s, winners)
}

func pokerResult(s *pokerState, winners []int) (Result, error) {
	raw, err := json.Marshal(s)
	return Result{State: raw, Winners: winners}, err
}

func readPoker(raw []byte, seat int) (*pokerState, error) {
	var s pokerState
	if json.Unmarshal(raw, &s) != nil || len(s.Players) < 2 || len(s.Players) > 5 ||
		seat < 0 || seat >= len(s.Players) || s.Dealer < 0 || s.Dealer >= len(s.Players) ||
		s.HandNumber < 1 || s.HandNumber > pokerMaxHands || s.CurrentBet < 0 ||
		s.SmallBlindSeat < 0 || s.SmallBlindSeat >= len(s.Players) ||
		s.BigBlindSeat < 0 || s.BigBlindSeat >= len(s.Players) ||
		s.SmallBlindSeat == s.BigBlindSeat ||
		s.CurrentBet > pokerStartStack*len(s.Players) || s.LastFullRaise < pokerBigBlind ||
		s.LastFullRaise > pokerStartStack*len(s.Players) {
		return nil, ErrMove
	}
	active := pokerActivePhase(s.Phase)
	nCommunity := map[string]int{"preflop": 0, "flop": 3, "turn": 4, "river": 5}
	if active {
		if s.Turn < 0 || s.Turn >= len(s.Players) || !pokerCanAct(s.Players[s.Turn]) ||
			len(s.Community) != nCommunity[s.Phase] || s.LastResult != nil {
			return nil, ErrMove
		}
	} else if (s.Phase != "between" && s.Phase != "finished") || s.Turn != -1 ||
		s.LastResult == nil || s.LastResult.HandNumber != s.HandNumber || s.CurrentBet != 0 ||
		(len(s.Community) != 0 && len(s.Community) != 3 && len(s.Community) != 4 && len(s.Community) != 5) {
		return nil, ErrMove
	}
	seen := map[string]bool{}
	check := func(cards []string) bool {
		for _, c := range cards {
			if seen[c] || hokmRank(c) < 0 || !hokmValidSuit(hokmSuit(c)) {
				return false
			}
			seen[c] = true
		}
		return true
	}
	if !check(s.Deck) || !check(s.Community) || !check(s.Burned) {
		return nil, ErrMove
	}
	total := 0
	for _, p := range s.Players {
		if p.Stack < 0 || p.Stack > pokerStartStack*len(s.Players) ||
			p.Committed < 0 || p.Committed > pokerStartStack*len(s.Players) ||
			p.Bet < 0 || p.Bet > p.Committed ||
			p.Bet > s.CurrentBet || p.ActedAt < -1 || p.ActedAt > pokerStartStack*len(s.Players) ||
			(!active && (p.Committed != 0 || p.Bet != 0)) ||
			(p.Out && (p.Stack != 0 || p.Committed != 0 || len(p.Cards) != 0)) ||
			(!p.Out && len(p.Cards) != 2) ||
			!check(p.Cards) {
			return nil, ErrMove
		}
		total += p.Stack + p.Committed
		if total > pokerStartStack*len(s.Players) {
			return nil, ErrMove
		}
	}
	if total != pokerStartStack*len(s.Players) || len(seen) != 52 || s.live() < 1 {
		return nil, ErrMove
	}
	return &s, nil
}

func (s *pokerState) pot() int {
	pot := 0
	for _, p := range s.Players {
		pot += p.Committed
	}
	return pot
}

func (s *pokerState) toCall(seat int) int {
	if !pokerActivePhase(s.Phase) || !pokerCanAct(s.Players[seat]) {
		return 0
	}
	return min(s.CurrentBet-s.Players[seat].Bet, s.Players[seat].Stack)
}

func (s *pokerState) raiseRange(seat int) (minTo, maxTo int, canRaise bool) {
	p := s.Players[seat]
	if !pokerActivePhase(s.Phase) || s.Turn != seat || !pokerCanAct(p) {
		return 0, 0, false
	}
	minTo = s.CurrentBet + s.LastFullRaise
	maxTo = p.Bet + p.Stack
	canRaise = s.actors() >= 2 && maxTo > s.CurrentBet &&
		(p.ActedAt < 0 || s.CurrentBet-p.ActedAt >= s.LastFullRaise)
	return
}

func (s *pokerState) legal(seat int) []Action {
	out := []Action{}
	p := s.Players[seat]
	if s.Phase == "between" && p.Stack > 0 {
		return append(out, Action{Kind: "next"})
	}
	if !pokerActivePhase(s.Phase) || s.Turn != seat || !pokerCanAct(p) {
		return out
	}
	out = append(out, Action{Kind: "fold"})
	if s.toCall(seat) == 0 {
		out = append(out, Action{Kind: "check"})
	} else {
		out = append(out, Action{Kind: "call"})
	}
	minTo, maxTo, canRaise := s.raiseRange(seat)
	if canRaise && maxTo >= minTo {
		out = append(out, Action{Kind: "raise", To: minTo})
	}
	if canRaise || (s.toCall(seat) == p.Stack && p.Stack > 0) {
		out = append(out, Action{Kind: "all-in"})
	}
	return out
}

// Advance past actors who are already all-in, folded, or have made their
// current decision. A lone funded actor must still respond to a pending
// opponent wager, but need not make meaningless checks against all-ins.
func (s *pokerState) progress(after int) ([]int, error) {
	for {
		if s.live() == 1 {
			return s.settle(false)
		}
		actors := s.actors()
		if actors <= 1 {
			// With nobody else able to bet, the nominal blind cannot force
			// anyone to match chips that no opponent actually wagered.
			actual := 0
			for _, p := range s.Players {
				actual = max(actual, p.Bet)
			}
			s.CurrentBet = actual
		}
		seat := s.nextSeat(after, func(p pokerPlayer) bool {
			return pokerCanAct(p) && (p.Bet < s.CurrentBet || (actors >= 2 && p.ActedAt < 0))
		})
		if seat >= 0 {
			s.Turn = seat
			return nil, nil
		}
		if s.Phase == "river" {
			return s.settle(true)
		}
		n := 1
		switch s.Phase {
		case "preflop":
			s.Phase = "flop"
			n = 3
		case "flop":
			s.Phase = "turn"
		case "turn":
			s.Phase = "river"
		default:
			return nil, ErrMove
		}
		s.Burned = append(s.Burned, s.draw())
		for i := 0; i < n; i++ {
			s.Community = append(s.Community, s.draw())
		}
		s.CurrentBet = 0
		s.LastFullRaise = pokerBigBlind
		for i := range s.Players {
			s.Players[i].Bet = 0
			s.Players[i].ActedAt = -1
		}
		after = s.Dealer
	}
}

func movePoker(raw []byte, seat int, a Action) (Result, error) {
	s, err := readPoker(raw, seat)
	if err != nil || a.Card != "" || a.Suit != "" || a.From != 0 || (a.Kind != "raise" && a.To != 0) {
		return Result{}, ErrMove
	}
	allowed := false
	for _, move := range s.legal(seat) {
		if move.Kind == a.Kind {
			if a.Kind != "raise" {
				allowed = true
			} else {
				minTo, maxTo, canRaise := s.raiseRange(seat)
				allowed = canRaise && a.To >= minTo && a.To <= maxTo
			}
			break
		}
	}
	if !allowed {
		return Result{}, ErrMove
	}
	if a.Kind == "next" {
		winners, err := s.beginHand()
		if err != nil {
			return Result{}, err
		}
		return pokerResult(s, winners)
	}
	p := &s.Players[seat]
	beforeBet := p.Bet
	switch a.Kind {
	case "fold":
		p.Folded = true
	case "check":
	case "call":
		s.pay(seat, s.toCall(seat))
	case "raise", "all-in":
		target := a.To
		if a.Kind == "all-in" {
			target = p.Bet + p.Stack
		}
		s.pay(seat, target-p.Bet)
		if p.Bet > s.CurrentBet {
			if increase := p.Bet - s.CurrentBet; increase >= s.LastFullRaise {
				s.LastFullRaise = increase
			}
			s.CurrentBet = p.Bet
		}
	default:
		return Result{}, ErrMove
	}
	p.ActedAt = s.CurrentBet
	s.LastAction = &pokerLastAction{Seat: seat, Kind: a.Kind, Amount: p.Bet - beforeBet, To: p.Bet}
	winners, err := s.progress(seat)
	if err != nil {
		return Result{}, err
	}
	return pokerResult(s, winners)
}

func viewPoker(raw []byte, seat int) (any, error) {
	s, err := readPoker(raw, seat)
	if err != nil {
		return nil, err
	}
	minTo, maxTo, canRaise := s.raiseRange(seat)
	v := pokerView{
		Phase: s.Phase, Turn: s.Turn, Dealer: s.Dealer, HandNumber: s.HandNumber,
		MaxHands: pokerMaxHands, SmallBlind: pokerSmallBlind, BigBlind: pokerBigBlind,
		SmallBlindSeat: s.SmallBlindSeat, BigBlindSeat: s.BigBlindSeat, LastAction: s.LastAction,
		Community: append([]string{}, s.Community...), Hand: append([]string{}, s.Players[seat].Cards...),
		Players: make([]pokerPlayerView, 0, len(s.Players)),
		Pot:     s.pot(), CurrentBet: s.CurrentBet, ToCall: s.toCall(seat),
		MinRaiseTo: minTo, MaxRaiseTo: maxTo, CanRaise: canRaise,
		Legal: s.legal(seat), LastResult: s.LastResult,
	}
	for i, p := range s.Players {
		active := pokerActivePhase(s.Phase)
		v.Players = append(v.Players, pokerPlayerView{
			Seat: i, Stack: p.Stack, Bet: p.Bet, Committed: p.Committed,
			Folded: p.Folded, AllIn: active && pokerParticipant(p) && p.Stack == 0,
			Out: p.Out || (!active && p.Stack == 0),
		})
	}
	return v, nil
}

// Values compare lexicographically by category then decisive ranks; base 15
// packs this into a single integer. Aces rank 14, except the wheel straight.
func pokerRankValue(c string) int { return hokmRank(c) + 2 }

var pokerCategories = [...]string{
	"high-card", "one-pair", "two-pair", "three-of-a-kind", "straight",
	"flush", "full-house", "four-of-a-kind", "straight-flush",
}

func pokerFive(cards []string) (value int, category string) {
	var counts [15]int
	flush := true
	for _, c := range cards {
		counts[pokerRankValue(c)]++
		flush = flush && hokmSuit(c) == hokmSuit(cards[0])
	}
	straight := 0
	for high := 14; high >= 6; high-- {
		if counts[high] > 0 && counts[high-1] > 0 && counts[high-2] > 0 &&
			counts[high-3] > 0 && counts[high-4] > 0 {
			straight = high
			break
		}
	}
	if straight == 0 && counts[14] > 0 && counts[5] > 0 && counts[4] > 0 &&
		counts[3] > 0 && counts[2] > 0 {
		straight = 5
	}
	var singles, pairs, triples, quads []int
	for r := 14; r >= 2; r-- {
		switch counts[r] {
		case 1:
			singles = append(singles, r)
		case 2:
			pairs = append(pairs, r)
		case 3:
			triples = append(triples, r)
		case 4:
			quads = append(quads, r)
		}
	}
	makeValue := func(kind int, ranks ...int) (int, string) {
		value := kind
		for i := 0; i < 5; i++ {
			value *= 15
			if i < len(ranks) {
				value += ranks[i]
			}
		}
		return value, pokerCategories[kind]
	}
	switch {
	case flush && straight > 0:
		return makeValue(8, straight)
	case len(quads) == 1:
		return makeValue(7, quads[0], singles[0])
	case len(triples) == 1 && len(pairs) == 1:
		return makeValue(6, triples[0], pairs[0])
	case flush:
		return makeValue(5, singles...)
	case straight > 0:
		return makeValue(4, straight)
	case len(triples) == 1:
		return makeValue(3, append(triples, singles...)...)
	case len(pairs) == 2:
		return makeValue(2, append(pairs, singles...)...)
	case len(pairs) == 1:
		return makeValue(1, append(pairs, singles...)...)
	default:
		return makeValue(0, singles...)
	}
}

func pokerSeven(cards []string) (int, string) {
	best := -1
	category := ""
	// Enumerate all C(7,5) = 21 five-card selections by exclusion.
	for i := 0; i < len(cards)-1; i++ {
		for j := i + 1; j < len(cards); j++ {
			five := make([]string, 0, 5)
			for k, c := range cards {
				if k != i && k != j {
					five = append(five, c)
				}
			}
			v, c := pokerFive(five)
			if v > best {
				best, category = v, c
			}
		}
	}
	return best, category
}

func (s *pokerState) settle(showdown bool) ([]int, error) {
	n := len(s.Players)
	last := pokerHandResult{
		Reason: "fold", Pot: s.pot(), Payouts: make([]int, n), Winners: []int{},
		Reveals: []pokerReveal{}, HandNumber: s.HandNumber,
	}
	scores := make([]int, n)
	if showdown {
		last.Reason = "showdown"
		if len(s.Community) != 5 {
			return nil, ErrMove
		}
		for i, p := range s.Players {
			if pokerParticipant(p) {
				cards := append(append([]string{}, s.Community...), p.Cards...)
				value, category := pokerSeven(cards)
				scores[i] = value
				last.Reveals = append(last.Reveals, pokerReveal{i, append([]string{}, p.Cards...), category})
			}
		}
	}

	levels := []int{}
	seen := map[int]bool{}
	for _, p := range s.Players {
		if p.Committed > 0 && !seen[p.Committed] {
			seen[p.Committed] = true
			levels = append(levels, p.Committed)
		}
	}
	sort.Ints(levels)
	prior := 0
	won := make([]bool, n)
	for _, level := range levels {
		var contributors, eligible []int
		best := -1
		for i, p := range s.Players {
			if p.Committed >= level {
				contributors = append(contributors, i)
				if pokerParticipant(p) && scores[i] >= best {
					if scores[i] > best {
						eligible = nil
						best = scores[i]
					}
					eligible = append(eligible, i)
				}
			}
		}
		amount := (level - prior) * len(contributors)
		prior = level
		if len(contributors) == 1 {
			// A wager above every other commitment was never called.
			last.Payouts[contributors[0]] += amount
			continue
		}
		if len(eligible) == 0 {
			return nil, ErrMove
		}
		for _, i := range eligible {
			last.Payouts[i] += amount / len(eligible)
			won[i] = true
		}
		rem := amount % len(eligible)
		// Seat order of odd chips is deterministic and rotates with the dealer.
		for step := 1; rem > 0 && step <= n; step++ {
			i := (s.Dealer + step) % n
			for _, winner := range eligible {
				if i == winner {
					last.Payouts[i]++
					rem--
					break
				}
			}
		}
	}
	for i, p := range s.Players {
		if won[i] {
			last.Winners = append(last.Winners, i)
		}
		s.Players[i].Stack = p.Stack + last.Payouts[i]
		s.Players[i].Bet = 0
		s.Players[i].Committed = 0
	}
	s.LastResult = &last
	s.CurrentBet = 0
	s.Turn = -1
	if s.HandNumber >= pokerMaxHands || s.funded() <= 1 {
		s.Phase = "finished"
		best := -1
		winners := []int{}
		for i, p := range s.Players {
			if p.Stack < best {
				continue
			}
			if p.Stack > best {
				best, winners = p.Stack, winners[:0]
			}
			winners = append(winners, i)
		}
		return winners, nil
	}
	s.Phase = "between"
	return nil, nil
}
