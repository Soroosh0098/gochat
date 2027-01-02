package games

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"testing"
)

func pokerTestView(t *testing.T, raw []byte, seat int) pokerView {
	t.Helper()
	v, err := viewPoker(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	return v.(pokerView)
}

func pokerTestMove(t *testing.T, raw []byte, seat int, a Action) Result {
	t.Helper()
	r, err := movePoker(raw, seat, a)
	if err != nil {
		var s pokerState
		_ = json.Unmarshal(raw, &s)
		t.Fatalf("seat %d, action %+v: %v; phase=%s turn=%d", seat, a, err, s.Phase, s.Turn)
	}
	return r
}

func pokerTestReject(t *testing.T, raw []byte, seat int, a Action) {
	t.Helper()
	if _, err := movePoker(raw, seat, a); !errors.Is(err, ErrMove) {
		t.Fatalf("illegal action accepted: seat=%d action=%+v err=%v", seat, a, err)
	}
}

func pokerTestState(t *testing.T, stacks ...int) Result {
	t.Helper()
	s := pokerState{Dealer: 0, Players: make([]pokerPlayer, len(stacks))}
	for i, stack := range stacks {
		s.Players[i].Stack = stack
	}
	win, err := s.beginHand()
	if err != nil {
		t.Fatal(err)
	}
	r, err := pokerResult(&s, win)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPokerBlindsPrivateCardsAndStreets(t *testing.T) {
	if _, err := New("poker", 1); !errors.Is(err, ErrMove) {
		t.Fatal("one-player poker allowed")
	}
	if _, err := New("poker", 6); !errors.Is(err, ErrMove) {
		t.Fatal("six-player poker allowed")
	}
	r := pokerTestState(t, 200, 200)
	v := pokerTestView(t, r.State, 0)
	if v.Dealer != 0 || v.SmallBlindSeat != 0 || v.BigBlindSeat != 1 || v.LastAction != nil ||
		v.Turn != 0 || v.Phase != "preflop" || v.Pot != 15 || v.CurrentBet != 10 ||
		v.Players[0].Stack != 195 || v.Players[0].Bet != 5 || v.Players[1].Stack != 190 ||
		v.ToCall != 5 || v.MinRaiseTo != 20 || v.MaxRaiseTo != 200 || len(v.Hand) != 2 {
		t.Fatalf("wrong heads-up opening: %+v", v)
	}
	other := pokerTestView(t, r.State, 1)
	if len(other.Hand) != 2 || len(other.Legal) != 0 {
		t.Fatal("out-of-turn legal actions or missing hole cards")
	}
	for _, card := range v.Hand {
		for _, c := range other.Hand {
			if card == c {
				t.Fatal("duplicate deal")
			}
		}
	}
	raw, _ := json.Marshal(v)
	var public map[string]any
	if e := json.Unmarshal(raw, &public); e != nil {
		t.Fatal(e)
	}
	for _, forbidden := range []string{"deck", "burned", "lastResult"} {
		if _, ok := public[forbidden]; ok {
			t.Fatalf("before showdown exposed %s", forbidden)
		}
	}
	for _, item := range public["players"].([]any) {
		if _, ok := item.(map[string]any)["cards"]; ok {
			t.Fatal("other player's private hole cards exposed")
		}
	}
	if _, err := View("poker", r.State, 2); !errors.Is(err, ErrMove) {
		t.Fatal("outsider got private view")
	}
	pokerTestReject(t, r.State, 0, Action{Kind: "check"})
	pokerTestReject(t, r.State, 1, Action{Kind: "call"})
	pokerTestReject(t, r.State, 0, Action{Kind: "next"})
	pokerTestReject(t, r.State, 0, Action{Kind: "raise", To: 19})
	pokerTestReject(t, r.State, 0, Action{Kind: "raise", To: 201})
	pokerTestReject(t, r.State, 0, Action{Kind: "raise", To: -1})
	r = pokerTestMove(t, r.State, 0, Action{Kind: "call"})
	v = pokerTestView(t, r.State, 1)
	if v.Turn != 1 || v.Pot != 20 || v.ToCall != 0 || v.LastAction == nil ||
		v.LastAction.Seat != 0 || v.LastAction.Kind != "call" || v.LastAction.Amount != 5 || v.LastAction.To != 10 {
		t.Fatal("big blind did not get option")
	}
	r = pokerTestMove(t, r.State, 1, Action{Kind: "check"})
	for _, street := range []struct {
		phase string
		cards int
	}{{"flop", 3}, {"turn", 4}, {"river", 5}} {
		v = pokerTestView(t, r.State, 1)
		if v.Phase != street.phase || len(v.Community) != street.cards || v.Turn != 1 || v.CurrentBet != 0 || v.Pot != 20 || v.LastResult != nil {
			t.Fatalf("wrong board/turn at %s: %+v", street.phase, v)
		}
		r = pokerTestMove(t, r.State, 1, Action{Kind: "check"})
		r = pokerTestMove(t, r.State, 0, Action{Kind: "check"})
	}
	v = pokerTestView(t, r.State, 0)
	if v.Phase != "between" || v.Turn != -1 || v.Pot != 0 || v.LastResult == nil ||
		v.LastResult.Reason != "showdown" || len(v.LastResult.Reveals) != 2 ||
		v.LastResult.Reveals[0].Seat != 0 || v.LastResult.Reveals[1].Seat != 1 ||
		v.Players[0].Stack+v.Players[1].Stack != 400 {
		t.Fatalf("wrong completed hand: %+v last=%+v", v, v.LastResult)
	}
	pokerTestReject(t, r.State, 0, Action{Kind: "fold"})
	r = pokerTestMove(t, r.State, 1, Action{Kind: "next"})
	v = pokerTestView(t, r.State, 0)
	if v.HandNumber != 2 || v.Dealer != 1 || v.Turn != 1 || v.Phase != "preflop" || v.LastResult != nil || v.LastAction != nil {
		t.Fatalf("wrong next hand: %+v", v)
	}
}

func TestPokerFivePlayersAndFoldPrivacy(t *testing.T) {
	r := pokerTestState(t, 200, 200, 200, 200, 200)
	v := pokerTestView(t, r.State, 0)
	if v.Turn != 3 || v.Players[1].Bet != 5 || v.Players[2].Bet != 10 || len(v.Players) != 5 {
		t.Fatalf("wrong five-player table: %+v", v)
	}
	for _, seat := range []int{3, 4, 0, 1} {
		r = pokerTestMove(t, r.State, seat, Action{Kind: "fold"})
	}
	v = pokerTestView(t, r.State, 0)
	if v.Phase != "between" || v.LastResult.Reason != "fold" ||
		len(v.LastResult.Reveals) != 0 || !reflect.DeepEqual(v.LastResult.Winners, []int{2}) ||
		v.LastResult.Pot != 15 || v.Players[2].Stack != 205 || v.Players[1].Stack != 195 {
		t.Fatalf("wrong fold settlement: %+v last=%+v", v, v.LastResult)
	}
	// The folder only sees their own dealt cards, never the winner's.
	if len(v.Hand) != 2 || len(v.LastResult.Reveals) != 0 {
		t.Fatal("folded conclusion exposed another card")
	}
}

func TestPokerShortAllInRules(t *testing.T) {
	r := pokerTestState(t, 200, 40, 360, 200)
	r = pokerTestMove(t, r.State, 3, Action{Kind: "raise", To: 30})
	r = pokerTestMove(t, r.State, 0, Action{Kind: "call"})
	r = pokerTestMove(t, r.State, 1, Action{Kind: "all-in"})
	v := pokerTestView(t, r.State, 2)
	if v.Turn != 2 || v.CurrentBet != 40 || v.MinRaiseTo != 60 || !v.CanRaise || !v.Players[1].AllIn {
		t.Fatalf("wrong short all-in raise: %+v", v)
	}
	r = pokerTestMove(t, r.State, 2, Action{Kind: "call"})
	v = pokerTestView(t, r.State, 3)
	if v.Turn != 3 || v.ToCall != 10 || v.CanRaise {
		t.Fatalf("short all-in illegally reopened raise: %+v", v)
	}
	pokerTestReject(t, r.State, 3, Action{Kind: "raise", To: 60})
	pokerTestReject(t, r.State, 3, Action{Kind: "all-in"})
	r = pokerTestMove(t, r.State, 3, Action{Kind: "call"})
	r = pokerTestMove(t, r.State, 0, Action{Kind: "call"})
	v = pokerTestView(t, r.State, 0)
	if v.Phase != "flop" || v.Pot != 160 || !v.Players[1].AllIn {
		t.Fatal("wrong all-in progression")
	}

	// Two short all-ins total one full raise (20 points), reopening action.
	r = pokerTestState(t, 40, 50, 510, 200, 200)
	r = pokerTestMove(t, r.State, 3, Action{Kind: "raise", To: 30})
	r = pokerTestMove(t, r.State, 4, Action{Kind: "call"})
	r = pokerTestMove(t, r.State, 0, Action{Kind: "all-in"})
	r = pokerTestMove(t, r.State, 1, Action{Kind: "all-in"})
	r = pokerTestMove(t, r.State, 2, Action{Kind: "call"})
	v = pokerTestView(t, r.State, 3)
	if !v.CanRaise || v.MinRaiseTo != 70 || v.CurrentBet != 50 || v.ToCall != 20 {
		t.Fatalf("cumulative short all-ins did not reopen action: %+v", v)
	}
	_ = pokerTestMove(t, r.State, 3, Action{Kind: "raise", To: 70})
}

func TestPokerShortBlindAutoRunout(t *testing.T) {
	for _, stacks := range [][]int{{395, 5}, {3, 397}} {
		r := pokerTestState(t, stacks...)
		v := pokerTestView(t, r.State, 0)
		if len(v.Community) != 5 || v.Turn != -1 || v.LastResult == nil ||
			v.LastResult.Reason != "showdown" || v.Players[0].Stack+v.Players[1].Stack != 400 {
			t.Fatalf("short blind was not automatically settled: %+v", v)
		}
	}
}

func TestPokerHandRanking(t *testing.T) {
	// In ascending category strength.
	matches := []struct {
		category string
		cards    []string
	}{
		{"high-card", []string{"AS", "KD", "QC", "9H", "7D"}},
		{"one-pair", []string{"2S", "2H", "AC", "9H", "7D"}},
		{"two-pair", []string{"2S", "2H", "AC", "AD", "7D"}},
		{"three-of-a-kind", []string{"2S", "2H", "2C", "AD", "7D"}},
		{"straight", []string{"AS", "2H", "3C", "4D", "5H"}},
		{"flush", []string{"AS", "KS", "QS", "9S", "7S"}},
		{"full-house", []string{"2S", "2H", "2C", "AD", "AH"}},
		{"four-of-a-kind", []string{"2S", "2H", "2C", "2D", "7D"}},
		{"straight-flush", []string{"2S", "3S", "4S", "5S", "6S"}},
	}
	best := -1
	for _, m := range matches {
		value, category := pokerFive(m.cards)
		if category != m.category || value <= best {
			t.Fatalf("%s evaluated to %s (%d; previous %d)", m.category, category, value, best)
		}
		best = value
	}
	// Five-high straight loses to six-high, and identical seven-card best
	// board ranks are ties independently of suit.
	a, _ := pokerFive([]string{"AS", "2H", "3C", "4D", "5H"})
	b, _ := pokerFive([]string{"6S", "2H", "3C", "4D", "5H"})
	if a >= b {
		t.Fatal("wheel must rank five high")
	}
	a, c := pokerSeven([]string{"AH", "AD", "AC", "KH", "KD", "KC", "2D"})
	b, _ = pokerSeven([]string{"KH", "KD", "KC", "QH", "QD", "QC", "2D"})
	if c != "full-house" || a <= b {
		t.Fatal("two triples select best full house")
	}
	board := []string{"10S", "JS", "QS", "KS", "AS"}
	a, c = pokerSeven(append(append([]string{}, board...), "2H", "3D"))
	b, _ = pokerSeven(append(append([]string{}, board...), "AH", "AD"))
	if c != "straight-flush" || a != b {
		t.Fatal("board-only royal flush is a tie")
	}
}

func TestPokerSidePotsRefundsAndOddSplit(t *testing.T) {
	s := pokerState{
		Phase: "river", HandNumber: 1, Dealer: 0,
		Community: []string{"2H", "3D", "7C", "9S", "JS"},
		Players: []pokerPlayer{
			{Stack: 175, Committed: 25, Cards: []string{"JH", "JD"}},
			{Stack: 125, Committed: 75, Cards: []string{"9H", "9D"}},
			{Stack: 100, Committed: 100, Cards: []string{"AH", "KD"}},
			{Stack: 100, Committed: 100, Folded: true, Cards: []string{"QH", "QD"}},
		},
	}
	winners, err := s.settle(true)
	if err != nil || winners != nil || !reflect.DeepEqual(s.LastResult.Payouts, []int{100, 150, 50, 0}) ||
		!reflect.DeepEqual(s.LastResult.Winners, []int{0, 1, 2}) || len(s.LastResult.Reveals) != 3 {
		t.Fatalf("wrong side-pot settlement: %+v err=%v", s.LastResult, err)
	}
	for _, r := range s.LastResult.Reveals {
		if r.Seat == 3 {
			t.Fatal("folded cards revealed")
		}
	}

	s = pokerState{
		Phase: "river", HandNumber: 1, Dealer: 0,
		Community: []string{"2C", "3D", "4S", "9C", "KD"},
		Players: []pokerPlayer{
			{Stack: 197, Committed: 3, Cards: []string{"KH", "QD"}},
			{Stack: 197, Committed: 3, Cards: []string{"AS", "5H"}},
			{Stack: 197, Committed: 3, Cards: []string{"AH", "5S"}},
		},
	}
	_, err = s.settle(true)
	if err != nil || !reflect.DeepEqual(s.LastResult.Payouts, []int{0, 5, 4}) ||
		!reflect.DeepEqual(s.LastResult.Winners, []int{1, 2}) {
		t.Fatalf("wrong odd-chip split: %+v err=%v", s.LastResult, err)
	}

	s = pokerState{
		Phase: "river", HandNumber: 1, Dealer: 0,
		Community: []string{"2C", "3D", "4S", "9C", "KD"},
		Players: []pokerPlayer{
			{Stack: 180, Committed: 20, Cards: []string{"KH", "QD"}},
			{Stack: 190, Committed: 10, Cards: []string{"AS", "5H"}},
		},
	}
	_, err = s.settle(true)
	if err != nil || !reflect.DeepEqual(s.LastResult.Payouts, []int{10, 20}) ||
		!reflect.DeepEqual(s.LastResult.Winners, []int{1}) {
		t.Fatalf("wrong uncalled refund: %+v err=%v", s.LastResult, err)
	}
}

func TestPokerCompleteMatches(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for n := 2; n <= 5; n++ {
		for round := 0; round < 30; round++ {
			r, e := newPoker(n)
			if e != nil {
				t.Fatal(e)
			}
			for step := 0; step < 10000; step++ {
				s, err := readPoker(r.State, 0)
				if err != nil {
					t.Fatalf("invalid server state in match n=%d i=%d step=%d: %v", n, round, step, err)
				}
				if r.Winners != nil {
					best := -1
					var want []int
					for i, p := range s.Players {
						if p.Stack > best {
							best, want = p.Stack, nil
						}
						if p.Stack == best {
							want = append(want, i)
						}
					}
					if s.Phase != "finished" || !reflect.DeepEqual(r.Winners, want) ||
						(s.HandNumber != pokerMaxHands && s.funded() != 1) {
						t.Fatalf("wrong tournament result: %+v want=%+v", r.Winners, want)
					}
					break
				}
				seat := s.Turn
				if s.Phase == "between" {
					seat = s.nextSeat(s.Dealer, func(p pokerPlayer) bool { return p.Stack > 0 })
				}
				v := pokerTestView(t, r.State, seat)
				if len(v.Legal) == 0 {
					t.Fatal("active seat has no legal actions")
				}
				a := v.Legal[rng.Intn(len(v.Legal))]
				// Mix raises, short all-ins, calls, checks and folds, including
				// arbitrary valid full-raise sizes rather than only the minimum.
				if a.Kind == "raise" {
					a.To += rng.Intn(v.MaxRaiseTo - a.To + 1)
				}
				r = pokerTestMove(t, r.State, seat, a)
			}
			if r.Winners == nil {
				t.Fatalf("tournament failed to terminate n=%d round=%d", n, round)
			}
		}
	}
}

func TestPokerRegistryAndEliminatedSeat(t *testing.T) {
	r, err := New("poker", 5)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		v, err := View("poker", r.State, i)
		if err != nil || len(v.(pokerView).Hand) != 2 {
			t.Fatalf("registry view seat %d: %v", i, err)
		}
	}
	v := pokerTestView(t, r.State, 0)
	if _, err := Move("poker", r.State, v.Turn, Action{Kind: "fold"}); err != nil {
		t.Fatalf("registry move: %v", err)
	}

	r = pokerTestState(t, 300, 300, 0)
	v = pokerTestView(t, r.State, 2)
	if !v.Players[2].Out || len(v.Hand) != 0 || len(v.Legal) != 0 ||
		v.SmallBlindSeat != 0 || v.BigBlindSeat != 1 || v.Turn != 0 {
		t.Fatalf("eliminated seat incorrectly dealt or active: %+v", v)
	}
	r = pokerTestMove(t, r.State, 0, Action{Kind: "fold"})
	pokerTestReject(t, r.State, 2, Action{Kind: "next"})
	r = pokerTestMove(t, r.State, 1, Action{Kind: "next"})
	v = pokerTestView(t, r.State, 2)
	if v.Dealer != 1 || v.SmallBlindSeat != 1 || v.BigBlindSeat != 0 ||
		v.Turn != 1 || !v.Players[2].Out || len(v.Hand) != 0 {
		t.Fatalf("heads-up rotation through eliminated seat: %+v", v)
	}
}
