package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func bgFixture(points map[int]int, bars [2]int, turn int, dice ...int) backgammonState {
	s := backgammonState{Bar: bars, Turn: turn, Winner: -1, LastRollSeat: -1, Dice: append([]int{}, dice...), Rolled: append([]int{}, dice...), Off: [2]int{15 - bars[0], 15 - bars[1]}}
	for p, v := range points {
		s.Points[p-1] = v
		if v > 0 {
			s.Off[0] -= v
		} else {
			s.Off[1] += v
		}
	}
	return s
}

func bgJSON(t *testing.T, s backgammonState) []byte {
	t.Helper()
	r, err := bgResult(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bgDecode(r.State); err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	return r.State
}

func bgHas(s backgammonState, from, to, die int) bool {
	for _, m := range bgLegalMoves(s) {
		if m == (bgCandidate{from, to, die}) {
			return true
		}
	}
	return false
}

func bgMoveTest(t *testing.T, s backgammonState, a Action) backgammonState {
	t.Helper()
	r, err := moveBackgammon(bgJSON(t, s), s.Turn, a)
	if err != nil {
		t.Fatalf("apply %v: %v", a, err)
	}
	out, err := bgDecode(r.State)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBackgammonOpeningAndView(t *testing.T) {
	if _, err := newBackgammon(3); !errors.Is(err, ErrMove) {
		t.Fatal("only two-player games allowed")
	}
	r, err := newBackgammon(2)
	if err != nil || r.Winners != nil {
		t.Fatalf("initial result: %v %+v", err, r.Winners)
	}
	s, err := bgDecode(r.State)
	if err != nil {
		t.Fatal(err)
	}
	if s.Points[23] != 2 || s.Points[12] != 5 || s.Points[7] != 3 || s.Points[5] != 5 || s.Points[0] != -2 || s.Points[11] != -5 || s.Points[16] != -3 || s.Points[18] != -5 {
		t.Fatalf("wrong opening board: %v", s.Points)
	}
	if len(s.Dice) != 2 || s.Dice[0] == s.Dice[1] || len(s.LastRoll) != 2 || s.Turn == 0 && s.Dice[0] < s.Dice[1] || s.Turn == 1 && s.Dice[1] < s.Dice[0] {
		t.Fatalf("invalid opening roll-off: %+v", s)
	}
	v, err := viewBackgammon(r.State, s.Turn)
	if err != nil || len(v.(backgammonView).Legal) == 0 {
		t.Fatalf("active legal moves unavailable: %v", err)
	}
	b, _ := json.Marshal(v)
	var contract struct {
		Points []int
		Dice   []int
		Turn   int
		Legal  []Action
		Winner int
	}
	if err := json.Unmarshal(b, &contract); err != nil || len(contract.Points) != 24 || len(contract.Dice) != 2 || contract.Winner != -1 || len(contract.Legal) == 0 {
		t.Fatalf("wire contract missing fields: %s (%v)", string(b), err)
	}
	v, err = viewBackgammon(r.State, 1-s.Turn)
	if err != nil || len(v.(backgammonView).Legal) != 0 {
		t.Fatal("not-your-turn legal actions leaked")
	}
	if _, err := moveBackgammon(r.State, 1-s.Turn, Action{Kind: "roll"}); !errors.Is(err, ErrMove) {
		t.Fatal("wrong turn accepted")
	}
	if _, err := moveBackgammon(r.State, s.Turn, Action{Kind: "roll"}); !errors.Is(err, ErrMove) {
		t.Fatal("rolled in middle of turn")
	}
	if _, err := moveBackgammon(r.State, s.Turn, Action{Kind: "move", From: -1, To: 100, Card: "9"}); !errors.Is(err, ErrMove) {
		t.Fatal("out-of-range/forged move accepted")
	}
}

func TestBackgammonBarPriorityHitAndBlockedEntry(t *testing.T) {
	s := bgFixture(map[int]int{13: 1, 24: -1, 23: -2}, [2]int{1, 0}, 0, 1, 2)
	legal := bgLegalMoves(s)
	if !reflect.DeepEqual(legal, []bgCandidate{{0, 24, 1}}) {
		t.Fatalf("bar priority/entry incorrect: %+v", legal)
	}
	out := bgMoveTest(t, s, Action{Kind: "move", From: 0, To: 24, Card: "1"})
	if out.Bar != [2]int{0, 1} || out.Points[23] != 1 || !reflect.DeepEqual(out.Dice, []int{2}) {
		t.Fatalf("hit/entry wasn't applied correctly: %+v", out)
	}
	// Check the reverse direction and bar entrance for seat 1.
	s = bgFixture(map[int]int{1: 1, 2: 2, 12: -1}, [2]int{0, 1}, 1, 1, 2)
	out = bgMoveTest(t, s, Action{Kind: "move", From: 0, To: 1, Card: "1"})
	if out.Bar != [2]int{1, 0} || out.Points[0] != -1 || !bgHas(out, 1, 3, 2) {
		t.Fatalf("reverse hit/entry failed: %+v", out)
	}
}

func TestBackgammonMustUseMaximumDice(t *testing.T) {
	s := bgFixture(map[int]int{8: 1, 6: 1, 5: -2, 3: -2}, [2]int{}, 0, 1, 2)
	if !bgHas(s, 8, 7, 1) || !bgHas(s, 6, 4, 2) {
		t.Fatalf("playable two-die routes excluded: %+v", bgLegalMoves(s))
	}
	if bgHas(s, 8, 6, 2) {
		t.Fatalf("route sacrificing remaining die allowed: %+v", bgLegalMoves(s))
	}
	if _, err := moveBackgammon(bgJSON(t, s), 0, Action{Kind: "move", From: 8, To: 6, Card: "2"}); !errors.Is(err, ErrMove) {
		t.Fatalf("globally illegal move accepted: %v", err)
	}
	out := bgMoveTest(t, s, Action{Kind: "move", From: 8, To: 7, Card: "1"})
	out = bgMoveTest(t, out, Action{Kind: "move", From: 6, To: 4, Card: "2"})
	if out.Turn != 1 || len(out.Dice) != 0 {
		t.Fatalf("turn didn't advance: %+v", out)
	}
}

func TestBackgammonHigherDieWhenOnlyOnePlayable(t *testing.T) {
	s := bgFixture(map[int]int{22: -2}, [2]int{1, 0}, 0, 1, 2)
	if legal := bgLegalMoves(s); !reflect.DeepEqual(legal, []bgCandidate{{0, 23, 2}}) {
		t.Fatalf("higher-die requirement incorrect: %+v", legal)
	}
	out := bgMoveTest(t, s, Action{Kind: "move", From: 0, To: 23, Card: "2"})
	if out.Turn != 1 || len(out.Dice) != 0 {
		t.Fatal("must pass after consuming sole playable die")
	}
	// A blocked higher die doesn't prevent playing the lower one.
	s = bgFixture(map[int]int{23: -2, 22: -2}, [2]int{1, 0}, 0, 1, 2)
	if legal := bgLegalMoves(s); !reflect.DeepEqual(legal, []bgCandidate{{0, 24, 1}}) {
		t.Fatalf("lower die incorrectly rejected: %+v", legal)
	}
}

func TestBackgammonBearOffAndVictory(t *testing.T) {
	s := bgFixture(map[int]int{5: 1, 3: 1, 24: -1}, [2]int{}, 0, 6)
	if legal := bgLegalMoves(s); !reflect.DeepEqual(legal, []bgCandidate{{5, 25, 6}}) {
		t.Fatalf("oversized die incorrectly allows nearer checker: %+v", legal)
	}
	s.Dice, s.Rolled = []int{3}, []int{3}
	if !bgHas(s, 3, 25, 3) || !bgHas(s, 5, 2, 3) {
		t.Fatalf("exact bearoff or home move incorrectly rejected")
	}
	s = bgFixture(map[int]int{5: 1, 7: 1, 24: -1}, [2]int{}, 0, 5)
	if bgHas(s, 5, 25, 5) {
		t.Fatal("bearing off before all checkers home")
	}
	s = bgFixture(map[int]int{20: -1, 22: -1, 1: 1}, [2]int{}, 1, 6)
	if legal := bgLegalMoves(s); !reflect.DeepEqual(legal, []bgCandidate{{20, 25, 6}}) {
		t.Fatalf("seat1 oversized bear-off incorrect: %+v", legal)
	}
	s = bgFixture(map[int]int{1: 1, 24: -1}, [2]int{}, 0, 1, 2)
	r, err := moveBackgammon(bgJSON(t, s), 0, Action{Kind: "move", From: 1, To: 25, Card: "2"})
	if err != nil || !reflect.DeepEqual(r.Winners, []int{0}) {
		t.Fatalf("victory not recognized: %v %+v", err, r.Winners)
	}
	if _, err := moveBackgammon(r.State, 0, Action{Kind: "roll"}); !errors.Is(err, ErrMove) {
		t.Fatal("post-game move accepted")
	}
}

func TestBackgammonDoublesAndForcedPass(t *testing.T) {
	s := bgFixture(map[int]int{8: 1, 24: -1}, [2]int{}, 0)
	bgRoll(&s, 2, 2)
	if !reflect.DeepEqual(s.Dice, []int{2, 2, 2, 2}) || !reflect.DeepEqual(s.Rolled, []int{2, 2, 2, 2}) {
		t.Fatalf("double not expanded: %+v", s)
	}
	for i, from := range []int{8, 6, 4, 2} {
		to := from - 2
		if to == 0 {
			to = 25
		}
		s = bgMoveTest(t, s, Action{Kind: "move", From: from, To: to, Card: "2"})
		if i < 3 && (s.Turn != 0 || len(s.Dice) != 3-i) {
			t.Fatalf("double ended early: %+v", s)
		}
	}
	if s.Winner != 0 || s.Off[0] != 15 {
		t.Fatal("four-play finish incorrect")
	}
	s = bgFixture(map[int]int{24: -2, 23: -2}, [2]int{1, 0}, 0)
	bgRoll(&s, 1, 2)
	if s.Turn != 1 || len(s.Dice) != 0 || len(s.Rolled) != 0 || !reflect.DeepEqual(s.LastRoll, []int{1, 2}) || s.LastRollSeat != 0 {
		t.Fatalf("blocked roll failed to record and pass: %+v", s)
	}
	v, err := viewBackgammon(bgJSON(t, s), 1)
	if err != nil || !reflect.DeepEqual(v.(backgammonView).Legal, []Action{{Kind: "roll"}}) {
		t.Fatalf("next player cannot roll: %+v %v", v, err)
	}
}

func TestBackgammonCompleteLegalGameConservesCheckers(t *testing.T) {
	r, err := newBackgammon(2)
	if err != nil {
		t.Fatal(err)
	}
	for step := 0; step < 3000; step++ {
		s, err := bgDecode(r.State)
		if err != nil {
			t.Fatalf("step %d: corrupted board: %v", step, err)
		}
		if r.Winners != nil {
			if len(r.Winners) != 1 || s.Off[r.Winners[0]] != 15 {
				t.Fatal("invalid game completion")
			}
			return
		}
		v, err := viewBackgammon(r.State, s.Turn)
		if err != nil {
			t.Fatal(err)
		}
		legal := v.(backgammonView).Legal
		if len(legal) == 0 {
			t.Fatalf("unplayable live state: %+v", s)
		}
		// Prefer the move furthest toward the bearoff goal to give this
		// real-roll simulation a consistent race-oriented strategy.
		a := legal[0]
		for _, x := range legal {
			if x.To == 25 || (a.To != 25 && x.To != 0 && bgDistance(s.Turn, x.To) < bgDistance(s.Turn, a.To)) {
				a = x
			}
		}
		r, err = moveBackgammon(r.State, s.Turn, a)
		if err != nil {
			t.Fatalf("step %d: server advertised illegal action %+v: %v", step, a, err)
		}
	}
	t.Fatal("test game did not complete within 3000 legal actions")
}
