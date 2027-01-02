package games

import (
	"encoding/json"
	"reflect"
	"testing"
)

func ludoFixture(t *testing.T, n, seat, die int, positions [][]int) []byte {
	t.Helper()
	r, e := newLudo(n)
	if e != nil {
		t.Fatal(e)
	}
	s, e := ludoDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	if positions != nil {
		s.Pieces = positions
	}
	s.Turn, s.Die, s.Rolled = seat, die, die > 0
	r, e = ludoResult(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	return r.State
}

func TestLudoInitialSeats(t *testing.T) {
	for n := 2; n <= 4; n++ {
		r, e := newLudo(n)
		if e != nil {
			t.Fatal(e)
		}
		s, e := ludoDecode(r.State)
		if e != nil {
			t.Fatal(e)
		}
		if len(s.Pieces) != n || len(s.Offsets) != n || s.Winner != -1 {
			t.Fatal(s)
		}
		for i := 0; i < n; i++ {
			v, e := viewLudo(r.State, i)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(v.(ludoPublic).Pieces[i], []int{-1, -1, -1, -1}) {
				t.Fatal(v)
			}
			if i != s.Turn && len(v.(ludoPublic).Legal) != 0 {
				t.Fatal("out-of-turn actions")
			}
		}
		if _, e := moveLudo(r.State, (s.Turn+1)%n, Action{Kind: "roll"}); e == nil {
			t.Fatal("wrong seat rolled")
		}
	}
	for _, n := range []int{1, 5} {
		if _, e := newLudo(n); e == nil {
			t.Fatal("bad count")
		}
	}
}
func TestLudoEntryCaptureSafeAndFinish(t *testing.T) {
	raw := ludoFixture(t, 2, 0, 6, nil)
	r, e := moveLudo(raw, 0, Action{Kind: "move", From: 0, To: 0})
	if e != nil {
		t.Fatal(e)
	}
	s, e := ludoDecode(r.State)
	if e != nil || s.Pieces[0][0] != 0 || s.Turn != 0 || s.Rolled {
		t.Fatal(s, e)
	}
	// Global square 27 reached by seat zero at progress 27, seat one at 1.
	raw = ludoFixture(t, 2, 0, 1, [][]int{{26, -1, -1, -1}, {1, -1, -1, -1}})
	r, e = moveLudo(raw, 0, Action{Kind: "move", From: 0, To: 27})
	if e != nil {
		t.Fatal(e)
	}
	s, e = ludoDecode(r.State)
	if e != nil || s.Pieces[1][0] != -1 || s.Turn != 0 || len(s.Captured) != 1 {
		t.Fatal(s, e)
	}
	// Shared safe square 26 is safe for both colors.
	raw = ludoFixture(t, 2, 0, 1, [][]int{{25, -1, -1, -1}, {0, -1, -1, -1}})
	r, e = moveLudo(raw, 0, Action{Kind: "move", From: 0, To: 26})
	if e != nil {
		t.Fatal(e)
	}
	s, e = ludoDecode(r.State)
	if e != nil || s.Pieces[1][0] != 0 || s.Turn != 1 || len(s.Captured) != 0 {
		t.Fatal(s, e)
	}
	// Exact finishing move wins, overshoot and invalid piece fail.
	raw = ludoFixture(t, 3, 2, 2, [][]int{{-1, -1, -1, -1}, {-1, -1, -1, -1}, {56, 56, 56, 54}})
	for _, a := range []Action{{Kind: "move", From: 3, To: 57}, {Kind: "move", From: 4, To: 56}, {Kind: "roll"}} {
		if _, e := moveLudo(raw, 2, a); e == nil {
			t.Fatal("illegal move", a)
		}
	}
	r, e = moveLudo(raw, 2, Action{Kind: "move", From: 3, To: 56})
	if e != nil || !reflect.DeepEqual(r.Winners, []int{2}) {
		t.Fatal(r.Winners, e)
	}
	s, e = ludoDecode(r.State)
	if e != nil || s.Turn != -1 || s.Winner != 2 {
		t.Fatal(s, e)
	}
}
func TestLudoPassAndReconnect(t *testing.T) {
	r, _ := newLudo(4)
	s, _ := ludoDecode(r.State)
	s.Turn = 3
	ludoRoll(&s, 4)
	if s.Turn != 0 || s.Rolled {
		t.Fatal("no entry must pass", s)
	}
	ludoRoll(&s, 6)
	if s.Turn != 0 || !s.Rolled || len(ludoLegal(s, 0)) != 4 {
		t.Fatal("six must allow entry", s)
	}
	raw, _ := json.Marshal(s)
	v, e := viewLudo(raw, 0)
	if e != nil {
		t.Fatal(e)
	}
	copyState, _ := ludoDecode(raw)
	raw2, _ := json.Marshal(copyState)
	v2, _ := viewLudo(raw2, 0)
	if !reflect.DeepEqual(v, v2) {
		t.Fatal("view mismatch on reconnect")
	}
}
func TestLudoPlayThrough(t *testing.T) {
	for n := 2; n <= 4; n++ {
		r, _ := newLudo(n)
		for step := 0; step < 6000 && r.Winners == nil; step++ {
			s, e := ludoDecode(r.State)
			if e != nil {
				t.Fatal(e)
			}
			actions := ludoLegal(s, s.Turn)
			if len(actions) == 0 {
				t.Fatal("dead-end", s)
			}
			r, e = moveLudo(r.State, s.Turn, actions[0])
			if e != nil {
				t.Fatal(e)
			}
		}
		if len(r.Winners) != 1 {
			t.Fatal("match did not end", n)
		}
	}
}

func TestLudoFriendlyStackingRules(t *testing.T) {
	raw := ludoFixture(t, 2, 0, 1, [][]int{{0, 1, -1, -1}, {-1, -1, -1, -1}})
	if _, e := moveLudo(raw, 0, Action{Kind: "move", From: 0, To: 1}); e == nil {
		t.Fatal("friendly stack on ordinary square")
	}
	raw = ludoFixture(t, 2, 0, 1, [][]int{{7, 8, -1, -1}, {-1, -1, -1, -1}})
	if _, e := moveLudo(raw, 0, Action{Kind: "move", From: 0, To: 8}); e != nil {
		t.Fatal("friendly stack on safe square", e)
	}
}
