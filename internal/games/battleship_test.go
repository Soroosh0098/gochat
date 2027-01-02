package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func battleTestView(t *testing.T, raw []byte, seat int) battleView {
	t.Helper()
	v, err := viewBattleship(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	return v.(battleView)
}

func battleTestMove(t *testing.T, raw []byte, seat int, a Action) Result {
	t.Helper()
	r, err := moveBattleship(raw, seat, a)
	if err != nil {
		t.Fatalf("seat %d, move %+v: %v", seat, a, err)
	}
	return r
}

func battleTestReject(t *testing.T, raw []byte, seat int, a Action) {
	t.Helper()
	if _, err := moveBattleship(raw, seat, a); !errors.Is(err, ErrMove) {
		t.Fatalf("invalid action accepted (%d, %+v): %v", seat, a, err)
	}
}

func TestBattleshipPlacementAndPrivacy(t *testing.T) {
	if _, err := newBattleship(3); !errors.Is(err, ErrMove) {
		t.Fatal("only two players allowed")
	}
	r, err := newBattleship(2)
	if err != nil {
		t.Fatal(err)
	}
	v := battleTestView(t, r.State, 0)
	if v.Phase != "placement" || v.Turn != -1 || v.NextShip != 5 || v.Ready != [2]bool{} {
		t.Fatalf("wrong setup %+v", v)
	}
	battleTestReject(t, r.State, 0, Action{Kind: "ready"})
	battleTestReject(t, r.State, 0, Action{Kind: "place", From: 9, To: 13})  // wraps row
	battleTestReject(t, r.State, 0, Action{Kind: "place", From: 40, To: 84}) // diagonal
}

func TestBattleshipCompleteGame(t *testing.T) {
	r, _ := newBattleship(2)
	placements := []Action{
		{Kind: "place", From: 0, To: 4},
		{Kind: "place", From: 10, To: 13},
		{Kind: "place", From: 20, To: 22},
		{Kind: "place", From: 30, To: 32},
		{Kind: "place", From: 40, To: 41},
	}
	r = battleTestMove(t, r.State, 0, placements[0])
	battleTestReject(t, r.State, 0, Action{Kind: "place", From: 2, To: 5})
	battleTestReject(t, r.State, 0, Action{Kind: "place", From: 10, To: 43})
	r = battleTestMove(t, r.State, 0, Action{Kind: "undo"})
	if v := battleTestView(t, r.State, 0); len(v.OwnShips) != 0 || v.NextShip != 5 {
		t.Fatal("undo did not restore ship")
	}
	for _, a := range placements {
		r = battleTestMove(t, r.State, 0, a)
	}
	r = battleTestMove(t, r.State, 1, Action{Kind: "random"})
	r = battleTestMove(t, r.State, 1, Action{Kind: "reset"})
	for _, a := range placements {
		// Different fleet, all shifted ten cells down; no private location
		// should ever appear in the opposing player's view.
		a.From += 10
		a.To += 10
		r = battleTestMove(t, r.State, 1, a)
	}
	v0, v1 := battleTestView(t, r.State, 0), battleTestView(t, r.State, 1)
	if reflect.DeepEqual(v0.OwnShips, v1.OwnShips) || len(v0.OwnShips) != 5 || len(v1.OwnShips) != 5 {
		t.Fatal("private fleet was incorrect")
	}
	if v0.Shots != v1.Shots || v0.Ready != v1.Ready || v0.Remaining != v1.Remaining {
		t.Fatal("public shot information differs")
	}
	raw, _ := json.Marshal(v0)
	var public map[string]any
	_ = json.Unmarshal(raw, &public)
	if _, ok := public["fleets"]; ok {
		t.Fatal("opponent fleet leaked")
	}
	otherRaw, _ := json.Marshal(v1.OwnShips)
	if string(raw) == string(otherRaw) {
		t.Fatal("wrong owner view")
	}
	r = battleTestMove(t, r.State, 0, Action{Kind: "ready"})
	battleTestReject(t, r.State, 0, Action{Kind: "random"})
	battleTestReject(t, r.State, 0, Action{Kind: "undo"})
	battleTestReject(t, r.State, 0, Action{Kind: "fire", To: 1})
	r = battleTestMove(t, r.State, 1, Action{Kind: "ready"})
	v0 = battleTestView(t, r.State, 0)
	if v0.Phase != "play" || v0.Turn < 0 || v0.Turn > 1 {
		t.Fatal("both ready did not start game")
	}
	battleTestReject(t, r.State, 1-v0.Turn, Action{Kind: "fire", To: 0})
	battleTestReject(t, r.State, v0.Turn, Action{Kind: "fire", To: 100})
	targetCells := []int{}
	for _, ship := range v1.OwnShips {
		targetCells = append(targetCells, ship...)
	}
	// Seat 0 hits all 17 opponent ship cells; seat 1 always misses.
	miss := 80
	nextTarget := 0
	for step := 0; step < 40 && r.Winners == nil; step++ {
		v := battleTestView(t, r.State, 0)
		if v.Turn == 0 {
			cell := targetCells[nextTarget]
			r = battleTestMove(t, r.State, 0, Action{Kind: "fire", To: cell})
			nextTarget++
			updated := battleTestView(t, r.State, 0)
			if updated.LastShot.Outcome != "hit" && updated.LastShot.Outcome != "sunk" {
				t.Fatalf("expected hit/sunk: %+v", updated.LastShot)
			}
			if updated.LastShot.Outcome == "sunk" && updated.Shots[1][cell] != 3 {
				t.Fatal("sunk square not marked")
			}
			if r.Winners == nil && updated.Turn != 1 {
				t.Fatal("hits must alternate turns")
			}
		} else {
			r = battleTestMove(t, r.State, 1, Action{Kind: "fire", To: miss})
			miss++
			if v.Turn == 1 && nextTarget > 0 {
				battleTestReject(t, r.State, 0, Action{Kind: "fire", To: targetCells[nextTarget-1]})
			}
		}
	}
	v := battleTestView(t, r.State, 0)
	if !reflect.DeepEqual(r.Winners, []int{0}) || v.Phase != "finished" ||
		v.Winner != 0 || v.Turn != -1 || v.Remaining[1] != 0 || v.Remaining[0] != 5 {
		t.Fatalf("wrong game result %+v winners %+v", v, r.Winners)
	}
	for _, cell := range targetCells {
		if v.Shots[1][cell] != 3 {
			t.Fatal("ship cells not all sunk")
		}
	}
	if len(v.Legal) != 0 {
		t.Fatal("finished match permits another shot")
	}
}

func TestBattleshipRandomFleetIntegrity(t *testing.T) {
	for i := 0; i < 50; i++ {
		r, _ := newBattleship(2)
		r = battleTestMove(t, r.State, 0, Action{Kind: "random"})
		v := battleTestView(t, r.State, 0)
		if len(v.OwnShips) != 5 || v.NextShip != 0 {
			t.Fatal("incomplete random fleet")
		}
		var occ [battleCells]bool
		for j, ship := range v.OwnShips {
			expected := battleDirection(ship[0], ship[len(ship)-1], battleLengths[j])
			if !reflect.DeepEqual(ship, expected) || !battleFits(occ, ship) {
				t.Fatal("invalid random placement")
			}
			for _, c := range ship {
				occ[c] = true
			}
		}
		other := battleTestView(t, r.State, 1)
		if len(other.OwnShips) != 0 || other.Ready[0] || other.NextShip != 5 {
			t.Fatal("random placement leaked to other seat")
		}
	}
}
