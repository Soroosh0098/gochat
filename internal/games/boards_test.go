package games

import (
	"encoding/json"
	"testing"
)

func TestGridRules(t *testing.T) {
	for _, kind := range []string{"tic-tac-toe", "connect-four"} {
		res, e := New(kind, 2)
		if e != nil {
			t.Fatal(e)
		}
		var s gridState
		_ = json.Unmarshal(res.State, &s)
		first := s.Turn
		if _, e = Move(kind, res.State, 1-first, Action{Kind: "place", To: 0}); e == nil {
			t.Fatal("out of turn")
		}
		if kind == "tic-tac-toe" {
			for i, cell := range []int{0, 3, 1, 4, 2} {
				res, e = Move(kind, res.State, (first+i)%2, Action{Kind: "place", To: cell})
				if e != nil {
					t.Fatal(e)
				}
			}
		} else {
			for i, col := range []int{0, 1, 0, 1, 0, 1, 0} {
				res, e = Move(kind, res.State, (first+i)%2, Action{Kind: "drop", To: col})
				if e != nil {
					t.Fatal(e)
				}
			}
		}
		if len(res.Winners) != 1 || res.Winners[0] != first {
			t.Fatal("winner", kind, res.Winners)
		}
		if _, e = Move(kind, res.State, 1-first, Action{Kind: "drop", To: 1}); e == nil {
			t.Fatal("after win")
		}
	}
	r, _ := New("tic-tac-toe", 2)
	var s gridState
	_ = json.Unmarshal(r.State, &s)
	first := s.Turn
	for i, cell := range []int{0, 1, 2, 4, 3, 5, 7, 6, 8} {
		var e error
		r, e = Move("tic-tac-toe", r.State, (first+i)%2, Action{Kind: "place", To: cell})
		if e != nil {
			t.Fatal(e)
		}
	}
	if r.Winners == nil || len(r.Winners) != 0 {
		t.Fatal("draw not represented")
	}
}
func TestSnakesRules(t *testing.T) {
	for n := 2; n <= 4; n++ {
		res, e := New("snakes", n)
		if e != nil {
			t.Fatal(e)
		}
		for round := 0; round < 20000 && res.Winners == nil; round++ {
			var prev snakeState
			_ = json.Unmarshal(res.State, &prev)
			if _, e = Move("snakes", res.State, (prev.Turn+1)%n, Action{Kind: "roll"}); e == nil {
				t.Fatal("out of turn")
			}
			res, e = Move("snakes", res.State, prev.Turn, Action{Kind: "roll", To: 100})
			if e != nil {
				t.Fatal(e)
			}
			var s snakeState
			_ = json.Unmarshal(res.State, &s)
			if s.Die < 1 || s.Die > 6 {
				t.Fatal("bad die")
			}
			for i, p := range s.Positions {
				if i != prev.Turn && p != prev.Positions[i] {
					t.Fatal("other player moved")
				}
				if p < 0 || p > 100 {
					t.Fatal("out of bounds")
				}
			}
		}
		if len(res.Winners) != 1 {
			t.Fatal("game did not complete")
		}
	}
}
