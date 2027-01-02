package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func haftFixture(t *testing.T, hands [][]string, discard []string, turn, direction, penalty int, suit string) haftState {
	t.Helper()
	s := haftState{Hands: hands, Discard: discard, Turn: turn, Direction: direction, PendingDraw: penalty, Suit: suit}
	used := map[string]bool{}
	for _, h := range hands {
		for _, c := range h {
			if used[c] {
				t.Fatal("duplicate fixture card", c)
			}
			used[c] = true
		}
	}
	for _, c := range discard {
		if used[c] {
			t.Fatal("duplicate fixture discard", c)
		}
		used[c] = true
	}
	for _, suit := range haftSuits {
		for _, rank := range []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"} {
			c := rank + string(suit)
			if !used[c] {
				s.Deck = append(s.Deck, c)
			}
		}
	}
	return s
}

func haftRaw(t *testing.T, s haftState) []byte {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func haftMove(t *testing.T, raw []byte, seat int, a Action) (Result, haftState) {
	t.Helper()
	r, err := moveHaft(raw, seat, a)
	if err != nil {
		t.Fatalf("move %d %+v: %v", seat, a, err)
	}
	s, err := haftDecode(r.State)
	if err != nil {
		t.Fatal("invalid result state", err)
	}
	return r, s
}

func haftViewOf(t *testing.T, raw []byte, seat int) haftView {
	t.Helper()
	v, err := viewHaft(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	return v.(haftView)
}

func TestHaftInitialStateAndPrivacy(t *testing.T) {
	for n := 2; n <= 5; n++ {
		r, err := newHaft(n)
		if err != nil || r.Winners != nil {
			t.Fatalf("new %d: %+v %v", n, r, err)
		}
		s, err := haftDecode(r.State)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Deck) != 51-7*n || s.PendingDraw != 0 || s.Direction != 1 || len(s.Discard) != 1 {
			t.Fatal(s)
		}
		for seat := 0; seat < n; seat++ {
			v := haftViewOf(t, r.State, seat)
			if len(v.Hand) != 7 || !reflect.DeepEqual(v.Hand, s.Hands[seat]) || len(v.Counts) != n {
				t.Fatal(v)
			}
			for _, count := range v.Counts {
				if count != 7 {
					t.Fatal(v)
				}
			}
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var public map[string]json.RawMessage
			if err := json.Unmarshal(b, &public); err != nil {
				t.Fatal(err)
			}
			if len(public) != 9 || public["deck"] != nil || public["hands"] != nil || public["discard"] != nil {
				t.Fatal("private state exposed", string(b))
			}
			if seat != s.Turn && len(v.Legal) != 0 {
				t.Fatal("legal actions on wrong turn", v)
			}
		}
	}
	for _, n := range []int{0, 1, 6} {
		if _, err := newHaft(n); !errors.Is(err, ErrMove) {
			t.Fatal("invalid player count", n, err)
		}
	}
}

func TestHaftPenaltyStackAndDraw(t *testing.T) {
	s := haftFixture(t, [][]string{{"7H", "2C"}, {"7S", "3D"}, {"4H", "5S"}}, []string{"6H"}, 0, 1, 0, "H")
	r, s := haftMove(t, haftRaw(t, s), 0, Action{Kind: "play", Card: "7H"})
	if s.PendingDraw != 2 || s.Turn != 1 {
		t.Fatal(s)
	}
	v := haftViewOf(t, r.State, 1)
	if !reflect.DeepEqual(v.Legal, []Action{{Kind: "play", Card: "7S"}, {Kind: "draw"}}) {
		t.Fatal(v.Legal)
	}
	if _, err := moveHaft(r.State, 1, Action{Kind: "play", Card: "3D"}); !errors.Is(err, ErrMove) {
		t.Fatal("ignored pending penalty", err)
	}
	r, s = haftMove(t, r.State, 1, Action{Kind: "play", Card: "7S"})
	if s.PendingDraw != 4 || s.Turn != 2 {
		t.Fatal(s)
	}
	if _, err := moveHaft(r.State, 2, Action{Kind: "play", Card: "5S"}); !errors.Is(err, ErrMove) {
		t.Fatal("matching suit must not bypass penalty", err)
	}
	_, s = haftMove(t, r.State, 2, Action{Kind: "draw"})
	if len(s.Hands[2]) != 6 || s.Turn != 0 || s.PendingDraw != 0 || s.Suit != "S" {
		t.Fatal(s)
	}
}

func TestHaftWildSkipReverseAndWin(t *testing.T) {
	s := haftFixture(t, [][]string{{"AH", "2C"}, {"3H", "4D"}, {"10H", "JD", "QS"}}, []string{"6H"}, 0, 1, 0, "H")
	r, s := haftMove(t, haftRaw(t, s), 0, Action{Kind: "play", Card: "AH"})
	if s.Turn != 2 {
		t.Fatal(s)
	}
	r, s = haftMove(t, r.State, 2, Action{Kind: "play", Card: "10H"})
	if s.Turn != 1 || s.Direction != -1 {
		t.Fatal(s)
	}
	r, s = haftMove(t, r.State, 1, Action{Kind: "play", Card: "3H"})
	if s.Turn != 0 {
		t.Fatal(s)
	}
	r, s = haftMove(t, r.State, 0, Action{Kind: "draw"})
	if len(s.Hands[0]) != 2 || s.Turn != 2 {
		t.Fatal(s)
	}
	v := haftViewOf(t, r.State, 2)
	if len(v.Legal) != 5 {
		t.Fatalf("expected 4 suit choices and draw: %+v", v.Legal)
	}
	for _, a := range []Action{{Kind: "play", Card: "JD"}, {Kind: "play", Card: "JD", Suit: "X"}, {Kind: "play", Card: "JD", Suit: "S", From: 1}, {Kind: "play", Card: "QS"}} {
		if _, err := moveHaft(r.State, 2, a); !errors.Is(err, ErrMove) {
			t.Fatalf("invalid action accepted %+v %v", a, err)
		}
	}
	r, s = haftMove(t, r.State, 2, Action{Kind: "play", Card: "JD", Suit: "S"})
	if s.Suit != "S" || haftTop(s) != "JD" || s.Turn != 1 {
		t.Fatal(s)
	}

	s = haftFixture(t, [][]string{{"2H"}, {"3D"}}, []string{"6H"}, 0, 1, 0, "H")
	r, s = haftMove(t, haftRaw(t, s), 0, Action{Kind: "play", Card: "2H"})
	if !reflect.DeepEqual(r.Winners, []int{0}) || !s.Finished || len(s.Hands[0]) != 0 {
		t.Fatal(r, s)
	}
	if v := haftViewOf(t, r.State, 0); len(v.Hand) != 0 || len(v.Legal) != 0 {
		t.Fatal(v)
	}
	if _, err := moveHaft(r.State, 0, Action{Kind: "draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("terminal match accepted move")
	}
}

func TestHaftTwoPlayerReverseAndSkip(t *testing.T) {
	s := haftFixture(t, [][]string{{"10H", "AH", "3H"}, {"8D"}}, []string{"6H"}, 0, 1, 0, "H")
	r, s := haftMove(t, haftRaw(t, s), 0, Action{Kind: "play", Card: "10H"})
	if s.Turn != 0 || s.Direction != -1 {
		t.Fatal(s)
	}
	r, s = haftMove(t, r.State, 0, Action{Kind: "play", Card: "AH"})
	if s.Turn != 0 {
		t.Fatal(s)
	}
	if _, err := moveHaft(r.State, 1, Action{Kind: "draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("out of turn move accepted", err)
	}
	r, _ = haftMove(t, r.State, 0, Action{Kind: "play", Card: "3H"})
	if !reflect.DeepEqual(r.Winners, []int{0}) {
		t.Fatal(r.Winners)
	}
}

func TestHaftRecyclePenaltyAndScarcity(t *testing.T) {
	// All cards but the top and the two hands are in old discards.
	s := haftFixture(t, [][]string{{"2D"}, {"3D"}}, []string{"7H"}, 0, 1, 4, "H")
	s.Discard = append(append([]string{}, s.Deck...), "7H")
	s.Deck = nil
	_, s = haftMove(t, haftRaw(t, s), 0, Action{Kind: "draw"})
	if len(s.Hands[0]) != 5 || len(s.Discard) != 1 || haftTop(s) != "7H" || len(s.Deck) != 45 || s.Turn != 1 || s.PendingDraw != 0 {
		t.Fatal(s)
	}

	s = haftFixture(t, [][]string{{"2D"}, {"3D"}}, []string{"7H"}, 0, 1, 4, "H")
	s.Hands[1] = append(s.Hands[1], s.Deck[:len(s.Deck)-1]...)
	s.Deck = s.Deck[len(s.Deck)-1:]
	_, s = haftMove(t, haftRaw(t, s), 0, Action{Kind: "draw"})
	if len(s.Hands[0]) != 2 || len(s.Deck) != 0 || s.PendingDraw != 0 || s.Turn != 1 {
		t.Fatal(s)
	}
}

func TestHaftRejectsMalformedState(t *testing.T) {
	s := haftFixture(t, [][]string{{"2D"}, {"3D"}}, []string{"6H"}, 0, 1, 0, "H")
	s.Deck[0] = "2D"
	if _, err := moveHaft(haftRaw(t, s), 0, Action{Kind: "draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("duplicate card accepted", err)
	}
	r, err := newHaft(2)
	if err != nil {
		t.Fatal(err)
	}
	for _, seat := range []int{-1, 2} {
		if _, err := viewHaft(r.State, seat); !errors.Is(err, ErrMove) {
			t.Fatal("invalid viewer accepted", seat, err)
		}
	}
	if _, err := viewHaft([]byte("{}"), 0); err == nil {
		t.Fatal("empty state accepted")
	}
}

func TestHaftPlayThrough(t *testing.T) {
	for n := 2; n <= 5; n++ {
		r, err := newHaft(n)
		if err != nil {
			t.Fatal(err)
		}
		for step := 0; step < 1000 && r.Winners == nil; step++ {
			s, err := haftDecode(r.State)
			if err != nil {
				t.Fatal(err)
			}
			v := haftViewOf(t, r.State, s.Turn)
			if len(v.Legal) == 0 {
				t.Fatal("active seat has no available action")
			}
			r, _ = haftMove(t, r.State, s.Turn, v.Legal[0])
		}
		if len(r.Winners) != 1 {
			t.Fatalf("match with %d players did not finish in 1000 greedy legal turns", n)
		}
	}
}

func TestHaftFivePlayerWrapAndReconnect(t *testing.T) {
	// Seat four reverses across the fifth-to-fourth boundary; penalty
	// stacking then cross the wrap edge in the reversed turn order.
	s := haftFixture(t, [][]string{{"7S", "3D"}, {"7C", "4H"}, {"AH", "5H"}, {"7H", "8D"}, {"10H", "7D", "9S"}}, []string{"6H"}, 4, 1, 0, "H")
	r, s := haftMove(t, haftRaw(t, s), 4, Action{Kind: "play", Card: "10H"})
	if s.Turn != 3 || s.Direction != -1 {
		t.Fatal(s)
	}
	for i, action := range []Action{{Kind: "play", Card: "7H"}, {Kind: "draw"}, {Kind: "play", Card: "7C"}, {Kind: "play", Card: "7S"}, {Kind: "play", Card: "7D"}} {
		seat := (3 - i + 5) % 5
		// View from persisted bytes matches the player to act; all other seats
		// see their own hand only, and cannot submit the action.
		if s.Turn != seat {
			t.Fatalf("turn %d expected %d", s.Turn, seat)
		}
		vBefore := haftViewOf(t, r.State, seat)
		vAfter := haftViewOf(t, haftRaw(t, s), seat)
		if !reflect.DeepEqual(vBefore, vAfter) || len(vAfter.Counts) != 5 {
			t.Fatal("reconnected view differs")
		}
		if _, err := moveHaft(r.State, (seat+1)%5, action); !errors.Is(err, ErrMove) {
			t.Fatal("out of turn move accepted")
		}
		r, s = haftMove(t, r.State, seat, action)
	}
	if s.Turn != 3 || s.PendingDraw != 6 || len(s.Hands[4]) != 1 {
		t.Fatal(s)
	}
	// The last (fifth) seat can win and cannot play after the match ends.
	s = haftFixture(t, [][]string{{"2D"}, {"3D"}, {"4D"}, {"5D"}, {"2H"}}, []string{"6H"}, 4, 1, 0, "H")
	r, s = haftMove(t, haftRaw(t, s), 4, Action{Kind: "play", Card: "2H"})
	if !reflect.DeepEqual(r.Winners, []int{4}) || !s.Finished || len(haftViewOf(t, r.State, 4).Legal) != 0 {
		t.Fatal(r.Winners)
	}
}
