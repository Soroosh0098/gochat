package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func hokmTestState(t *testing.T, raw []byte) hokmState {
	t.Helper()
	var s hokmState
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func hokmTestRaw(t *testing.T, s hokmState) []byte {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func hokmTestView(t *testing.T, raw []byte, seat int) hokmView {
	t.Helper()
	v, err := viewHokm(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	return v.(hokmView)
}

func hokmTestMove(t *testing.T, raw []byte, seat int, a Action) Result {
	t.Helper()
	r, err := moveHokm(raw, seat, a)
	if err != nil {
		t.Fatalf("seat %d, action %+v: %v", seat, a, err)
	}
	return r
}

func hokmTestRejected(t *testing.T, raw []byte, seat int, a Action) {
	t.Helper()
	if _, err := moveHokm(raw, seat, a); !errors.Is(err, ErrMove) {
		t.Fatalf("illegal action accepted: seat %d action %+v: %v", seat, a, err)
	}
}

func TestHokmDealerAndVisibility(t *testing.T) {
	if _, err := newHokm(3); !errors.Is(err, ErrMove) {
		t.Fatal("only four players allowed")
	}
	r, err := newHokm(4)
	if err != nil {
		t.Fatal(err)
	}
	s := hokmTestState(t, r.State)
	if s.Phase != "trump" || s.Turn != s.Hakem || len(s.Hands[s.Hakem]) != 5 || len(s.Deck) != 47 {
		t.Fatalf("wrong first deal: %+v", s)
	}
	for i := 0; i < 4; i++ {
		v := hokmTestView(t, r.State, i)
		if len(v.Hand) != len(s.Hands[i]) || (i != s.Hakem && len(v.Legal) != 0) || (i == s.Hakem && len(v.Legal) != 4) {
			t.Fatalf("wrong initial view for %d: %+v", i, v)
		}
		raw, _ := json.Marshal(v)
		var object map[string]any
		_ = json.Unmarshal(raw, &object)
		if _, ok := object["hands"]; ok {
			t.Fatal("private hands exposed")
		}
		if _, ok := object["deck"]; ok {
			t.Fatal("undealt deck exposed")
		}
	}
	hokmTestRejected(t, r.State, (s.Hakem+1)%4, Action{Kind: "trump", Suit: "S"})
	hokmTestRejected(t, r.State, s.Hakem, Action{Kind: "trump", Suit: "X"})
	r = hokmTestMove(t, r.State, s.Hakem, Action{Kind: "trump", Suit: "H"})
	s = hokmTestState(t, r.State)
	if s.Phase != "play" || s.Trump != "H" || len(s.Deck) != 0 {
		t.Fatal("trump or deck not initialized correctly")
	}
	cards := map[string]bool{}
	for i, hand := range s.Hands {
		if len(hand) != 13 {
			t.Fatalf("seat %d has %d cards", i, len(hand))
		}
		v := hokmTestView(t, r.State, i)
		if !reflect.DeepEqual(v.Hand, hand) || v.Counts != [4]int{13, 13, 13, 13} {
			t.Fatal("wrong visible hand or counts")
		}
		for _, c := range hand {
			if cards[c] || hokmRank(c) < 0 || !hokmValidSuit(hokmSuit(c)) {
				t.Fatalf("invalid or duplicate card %s", c)
			}
			cards[c] = true
		}
	}
	if len(cards) != 52 {
		t.Fatal("incomplete deck")
	}
	if _, err := viewHokm(r.State, -1); !errors.Is(err, ErrMove) {
		t.Fatal("invalid seats must not receive private data")
	}
}

func TestHokmFollowSuitAndTrump(t *testing.T) {
	s := hokmState{
		Phase: "play", Turn: 0, Hakem: 0, HandNumber: 1, Trump: "S",
		Hands: [4][]string{{"QH", "3D"}, {"2H", "AS"}, {"3S", "KD"}, {"AH", "4S"}},
	}
	r := hokmTestMove(t, hokmTestRaw(t, s), 0, Action{Kind: "play", Card: "QH"})
	v := hokmTestView(t, r.State, 1)
	if len(v.Legal) != 1 || v.Legal[0].Card != "2H" {
		t.Fatalf("must follow suit: %+v", v.Legal)
	}
	hokmTestRejected(t, r.State, 1, Action{Kind: "play", Card: "AS"})
	hokmTestRejected(t, r.State, 2, Action{Kind: "play", Card: "3S"})
	hokmTestRejected(t, r.State, 1, Action{Kind: "play", Card: "AH"})
	r = hokmTestMove(t, r.State, 1, Action{Kind: "play", Card: "2H"})
	r = hokmTestMove(t, r.State, 2, Action{Kind: "play", Card: "3S"})
	r = hokmTestMove(t, r.State, 3, Action{Kind: "play", Card: "AH"})
	v = hokmTestView(t, r.State, 0)
	if v.Turn != 2 || v.LastTrickWinner != 2 || len(v.LastTrick) != 4 || len(v.Trick) != 0 || v.Tricks != [2]int{1, 0} {
		t.Fatalf("wrong trick award: %+v", v)
	}

	// Without a trump, highest card of the led suit wins even against an ace
	// of another suit; multiple trumps are ordered by rank.
	if got := hokmTrickWinner([]hokmPlayed{{0, "9H"}, {1, "AC"}, {2, "10H"}, {3, "KD"}}, "S"); got != 2 {
		t.Fatalf("wrong led suit winner %d", got)
	}
	if got := hokmTrickWinner([]hokmPlayed{{0, "9H"}, {1, "10S"}, {2, "AS"}, {3, "KS"}}, "S"); got != 2 {
		t.Fatalf("wrong highest trump winner %d", got)
	}
}

func TestHokmHandScoringAndRotation(t *testing.T) {
	for _, tt := range []struct {
		name      string
		hakem     int
		tricks    [2]int
		scores    [2]int
		points    int
		nextHakem int
		terminal  bool
	}{
		{"normal", 0, [2]int{6, 2}, [2]int{0, 0}, 1, 0, false},
		{"hakim kot", 0, [2]int{6, 0}, [2]int{0, 0}, 2, 0, false},
		{"rival kot", 1, [2]int{6, 0}, [2]int{0, 0}, 3, 2, false},
		{"terminal", 1, [2]int{6, 0}, [2]int{5, 0}, 3, 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := hokmState{
				Phase: "play", Turn: 3, Hakem: tt.hakem, HandNumber: 2, Trump: "S",
				Trick:  []hokmPlayed{{0, "AS"}, {1, "2S"}, {2, "3S"}},
				Hands:  [4][]string{nil, nil, nil, {"4S"}},
				Tricks: tt.tricks, Scores: tt.scores,
			}
			r := hokmTestMove(t, hokmTestRaw(t, s), 3, Action{Kind: "play", Card: "4S"})
			v := hokmTestView(t, r.State, 0)
			if v.LastHand == nil || v.LastHand.Winner != 0 || v.LastHand.Points != tt.points || v.Scores[0] != tt.scores[0]+tt.points || v.Hakem != tt.nextHakem {
				t.Fatalf("wrong scoring or rotation: %+v, last=%+v", v, v.LastHand)
			}
			if tt.terminal {
				if !reflect.DeepEqual(r.Winners, []int{0, 2}) || v.Phase != "finished" || v.Turn != -1 || len(v.Legal) != 0 {
					t.Fatalf("wrong final result: %+v", r.Winners)
				}
				hokmTestRejected(t, r.State, 0, Action{Kind: "play", Card: "AS"})
			} else if r.Winners != nil || v.Phase != "trump" || v.HandNumber != 3 || v.Trump != "" || v.Tricks != [2]int{} {
				t.Fatalf("wrong new hand: %+v", v)
			}
		})
	}
}

func TestHokmCompleteMatch(t *testing.T) {
	r, err := newHokm(4)
	if err != nil {
		t.Fatal(err)
	}
	// A match cannot exceed 13 hands (both teams under seven points),
	// at most 52 cards plus one trump selection each.
	for i := 0; i < 13*53; i++ {
		s := hokmTestState(t, r.State)
		if r.Winners != nil {
			if len(r.Winners) != 2 || r.Winners[0]+2 != r.Winners[1] ||
				s.Phase != "finished" || s.Scores[r.Winners[0]%2] < 7 {
				t.Fatal("wrong winning team")
			}
			return
		}
		v := hokmTestView(t, r.State, s.Turn)
		if len(v.Legal) == 0 {
			t.Fatalf("active turn without legal moves, phase=%s", v.Phase)
		}
		r = hokmTestMove(t, r.State, s.Turn, v.Legal[0])
	}
	if len(r.Winners) != 2 {
		t.Fatal("match failed to terminate")
	}
}
