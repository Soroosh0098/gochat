package games

import (
	"encoding/json"
	"reflect"
	"testing"
)

func dominoFixture(t *testing.T, hands [][]string, chain []dominoTile, turn int, scores []int, stock bool) dominoState {
	t.Helper()
	n := len(hands)
	s := dominoState{Hands: hands, Chain: chain, Turn: turn, Scores: scores, Phase: "playing", Round: 1, LastSeat: -1, RoundWinners: []int{}, RoundPoints: []int{}, Winners: []int{}}
	used := map[string]bool{}
	for _, h := range hands {
		for _, c := range h {
			used[c] = true
		}
	}
	for _, tile := range chain {
		used[dominoCode(tile.A, tile.B)] = true
	}
	for _, c := range dominoDeck() {
		if !used[c] {
			if stock {
				s.Stock = append(s.Stock, c)
			} else {
				s.Hands[n-1] = append(s.Hands[n-1], c)
			}
		}
	}
	return s
}
func dominoRaw(t *testing.T, s dominoState) []byte {
	t.Helper()
	b, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestDominoesInitialPrivacy(t *testing.T) {
	for n := 2; n <= 4; n++ {
		r, e := newDominoes(n)
		if e != nil {
			t.Fatal(e)
		}
		s, e := dominoDecode(r.State)
		if e != nil || len(s.Stock) != 28-n*7 {
			t.Fatal(s, e)
		}
		for i := 0; i < n; i++ {
			v, e := viewDominoes(r.State, i)
			if e != nil {
				t.Fatal(e)
			}
			p := v.(dominoPublic)
			if !reflect.DeepEqual(p.Hand, s.Hands[i]) || len(p.Counts) != n || p.Stock != 28-n*7 || p.Left != -1 || p.Right != -1 {
				t.Fatal(p)
			}
			if i != s.Turn && len(p.Legal) > 0 {
				t.Fatal("out of turn")
			}
			raw, _ := json.Marshal(p)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(raw, &fields)
			if fields["hands"] != nil || string(fields["stock"]) == "" || fields["deck"] != nil {
				t.Fatal("hidden field", string(raw))
			}
		}
	}
}
func TestDominoesOrientationAndDraw(t *testing.T) {
	s := dominoFixture(t, [][]string{{"0-3", "5-5"}, {"2-2", "4-4"}}, []dominoTile{{3, 1}}, 0, []int{0, 0}, true)
	raw := dominoRaw(t, s)
	if _, e := moveDominoes(raw, 0, Action{Kind: "draw"}); e == nil {
		t.Fatal("draw despite legal match")
	}
	if _, e := moveDominoes(raw, 0, Action{Kind: "play", Card: "0-3", Suit: "right"}); e == nil {
		t.Fatal("wrong end")
	}
	r, e := moveDominoes(raw, 0, Action{Kind: "play", Card: "0-3", Suit: "left"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || !reflect.DeepEqual(s.Chain, []dominoTile{{0, 3}, {3, 1}}) || s.Turn != 1 {
		t.Fatal(s, e)
	}
	if _, e := moveDominoes(r.State, 1, Action{Kind: "pass"}); e == nil {
		t.Fatal("passed with stock")
	}
	oldStock := len(s.Stock)
	oldHand := len(s.Hands[1])
	r, e = moveDominoes(r.State, 1, Action{Kind: "draw"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || len(s.Stock) != oldStock-1 || len(s.Hands[1]) != oldHand+1 || s.Turn != 1 {
		t.Fatal(s, e)
	}
}
func TestDominoesScoreAndNextRound(t *testing.T) {
	s := dominoFixture(t, [][]string{{"0-1"}, {"5-6", "6-6"}}, []dominoTile{{1, 2}}, 0, []int{0, 0}, true)
	r, e := moveDominoes(dominoRaw(t, s), 0, Action{Kind: "play", Card: "0-1", Suit: "left"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || s.Phase != "round-end" || s.Scores[0] != 23 || !reflect.DeepEqual(s.RoundWinners, []int{0}) || r.Winners != nil {
		t.Fatal(s, e)
	}
	if _, e := moveDominoes(r.State, 1, Action{Kind: "next-round"}); e == nil {
		t.Fatal("incorrect starter")
	}
	r, e = moveDominoes(r.State, 0, Action{Kind: "next-round"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || s.Round != 2 || s.Scores[0] != 23 || len(s.Hands[0]) != 7 || len(s.Chain) != 0 {
		t.Fatal(s, e)
	}
	s = dominoFixture(t, [][]string{{"0-1"}, {"5-6", "6-6"}}, []dominoTile{{1, 2}}, 0, []int{40, 0}, true)
	r, e = moveDominoes(dominoRaw(t, s), 0, Action{Kind: "play", Card: "0-1", Suit: "left"})
	if e != nil || !reflect.DeepEqual(r.Winners, []int{0}) {
		t.Fatal(r.Winners, e)
	}
}
func TestDominoesPlayThrough(t *testing.T) {
	for n := 2; n <= 4; n++ {
		r, e := newDominoes(n)
		if e != nil {
			t.Fatal(e)
		}
		for step := 0; step < 3000 && r.Winners == nil; step++ {
			s, e := dominoDecode(r.State)
			if e != nil {
				t.Fatal(e)
			}
			v, e := viewDominoes(r.State, s.Turn)
			if e != nil {
				t.Fatal(e)
			}
			actions := v.(dominoPublic).Legal
			if len(actions) == 0 {
				t.Fatal("dead end", s)
			}
			raw, _ := json.Marshal(s)
			reconnected, e := viewDominoes(raw, s.Turn)
			if e != nil || !reflect.DeepEqual(v, reconnected) {
				t.Fatal("reconnect mismatch")
			}
			r, e = moveDominoes(r.State, s.Turn, actions[0])
			if e != nil {
				t.Fatal(e)
			}
		}
		if len(r.Winners) == 0 {
			t.Fatal("no winner", n)
		}
	}
}

func TestDominoesBlockedRoundScoring(t *testing.T) {
	// All seven zero tiles lie on a closed chain; neither hand can match
	// either end, and the stock is empty. The blocked round must end after
	// exactly one consecutive pass from each player.
	chain := []dominoTile{{0, 0}, {0, 1}, {1, 2}, {2, 0}, {0, 3}, {3, 4}, {4, 0}, {0, 5}, {5, 6}, {6, 0}}
	s := dominoFixture(t, [][]string{{"1-1"}, {"2-2"}}, chain, 0, []int{0, 0}, false)
	wantPoints := dominoPips(s.Hands[1])
	r, e := moveDominoes(dominoRaw(t, s), 0, Action{Kind: "pass"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || s.Turn != 1 || s.Passes != 1 || s.Phase != "playing" {
		t.Fatal(s, e)
	}
	r, e = moveDominoes(r.State, 1, Action{Kind: "pass"})
	if e != nil {
		t.Fatal(e)
	}
	s, e = dominoDecode(r.State)
	if e != nil || s.Scores[0] != wantPoints || !reflect.DeepEqual(s.RoundWinners, []int{0}) || s.RoundPoints[0] != 2 || s.RoundPoints[1] != wantPoints {
		t.Fatal(s, e)
	}
}
