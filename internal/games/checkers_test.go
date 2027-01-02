package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func checkerFixture(t *testing.T, turn int, pieces map[string]int) checkersState {
	t.Helper()
	s := checkersState{Turn: turn, ForcedFrom: -1, LastFrom: -1, LastTo: -1, LastCaptured: -1, Winner: -1, DrawOffer: -1, OfferPly: -1, PositionCounts: map[string]int{}, Captured: [2]int{12, 12}}
	for k, p := range pieces {
		i := chessCoordinate(k)
		if !checkerDark(i) {
			t.Fatalf("invalid checkers square %s", k)
		}
		s.Board[i] = p
		if p > 0 {
			s.Captured[1]--
		} else {
			s.Captured[0]--
		}
	}
	checkerRecord(&s, false)
	r := checkerStateResult(t, s)
	if _, e := checkerDecode(r.State); e != nil {
		t.Fatalf("invalid fixture: %v", e)
	}
	return s
}
func checkerStateResult(t *testing.T, s checkersState) Result {
	t.Helper()
	r, e := checkerResult(s)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func checkerDo(t *testing.T, r Result, from, to string) Result {
	t.Helper()
	s, e := checkerDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	n, e := moveCheckers(r.State, s.Turn, Action{Kind: "move", From: chessCoordinate(from), To: chessCoordinate(to)})
	if e != nil {
		t.Fatalf("%s to %s: %v", from, to, e)
	}
	return n
}
func checkerHas(s checkersState, from, to string) bool {
	for _, a := range checkerMoves(s) {
		if a.From == chessCoordinate(from) && a.To == chessCoordinate(to) {
			return true
		}
	}
	return false
}
func TestCheckersOpeningWireAndDirection(t *testing.T) {
	if _, err := newCheckers(1); !errors.Is(err, ErrMove) {
		t.Fatal("invalid number accepted")
	}
	r, err := newCheckers(2)
	if err != nil || r.Winners != nil {
		t.Fatal(err)
	}
	s, err := checkerDecode(r.State)
	if err != nil {
		t.Fatal(err)
	}
	white, black := 0, 0
	for i, p := range s.Board {
		if p != 0 && !checkerDark(i) {
			t.Fatal("piece on light square")
		}
		if p > 0 {
			white++
		}
		if p < 0 {
			black++
		}
	}
	if white != 12 || black != 12 || s.Turn != 0 || len(checkerMoves(s)) != 7 {
		t.Fatal(s)
	}
	v, e := viewCheckers(r.State, 0)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	var wire map[string]json.RawMessage
	json.Unmarshal(b, &wire)
	if wire["positionCounts"] != nil || string(wire["turn"]) != "0" || len(v.(checkersView).Legal) != 8 {
		t.Fatal(string(b))
	}
	w, _ := viewCheckers(r.State, 1)
	if len(w.(checkersView).Legal) != 0 {
		t.Fatal("nonturn actions exposed")
	}
	if _, e = moveCheckers(r.State, 1, Action{Kind: "move", From: chessCoordinate("b6"), To: chessCoordinate("a5")}); !errors.Is(e, ErrMove) {
		t.Fatal("wrong turn accepted")
	}
	r = checkerDo(t, r, "a3", "b4")
	s, _ = checkerDecode(r.State)
	if s.Turn != 1 || s.Board[chessCoordinate("b4")] != checkerMan || s.Board[chessCoordinate("a3")] != 0 {
		t.Fatal(s)
	}
	if !checkerHas(s, "b6", "a5") {
		t.Fatal("black forward direction")
	}
}
func TestCheckersForcedCaptureAndContinuation(t *testing.T) {
	s := checkerFixture(t, 0, map[string]int{"c3": 1, "d4": -1, "f6": -1, "a3": 1, "a7": -1})
	if !checkerHas(s, "c3", "e5") || checkerHas(s, "a3", "b4") {
		t.Fatal("mandatory capture not enforced", checkerMoves(s))
	}
	r := checkerStateResult(t, s)
	if _, e := moveCheckers(r.State, 0, Action{Kind: "move", From: chessCoordinate("a3"), To: chessCoordinate("b4")}); !errors.Is(e, ErrMove) {
		t.Fatal("forged quiet move accepted")
	}
	r = checkerDo(t, r, "c3", "e5")
	s, _ = checkerDecode(r.State)
	if s.Turn != 0 || s.ForcedFrom != chessCoordinate("e5") || s.Board[chessCoordinate("d4")] != 0 || s.Captured[0] != 10 {
		t.Fatal(s)
	}
	if len(checkerMoves(s)) != 1 || !checkerHas(s, "e5", "g7") {
		t.Fatal("jump continuation not forced", checkerMoves(s))
	}
	if _, e := moveCheckers(r.State, 0, Action{Kind: "offer_draw"}); !errors.Is(e, ErrMove) {
		t.Fatal("interrupted forced capture with offer")
	}
	r = checkerDo(t, r, "e5", "g7")
	s, _ = checkerDecode(r.State)
	if s.Turn != 1 || s.ForcedFrom != -1 || s.Board[chessCoordinate("f6")] != 0 || s.Captured[0] != 11 || s.Reason != "" {
		t.Fatal(s)
	}
}
func TestCheckersKingCaptureAndCrownStops(t *testing.T) {
	// Freshly crowned man cannot continue backward until its next turn.
	s := checkerFixture(t, 0, map[string]int{"b6": 1, "c7": -1, "e7": -1})
	r := checkerDo(t, checkerStateResult(t, s), "b6", "d8")
	s, _ = checkerDecode(r.State)
	if s.Board[chessCoordinate("d8")] != checkerKing || s.Turn != 1 || s.ForcedFrom != -1 {
		t.Fatal("crowning did not end turn", s)
	}
	// Existing king can capture backwards; men cannot.
	s = checkerFixture(t, 0, map[string]int{"e5": 2, "d4": -1, "b2": -1})
	if len(checkerMoves(s)) != 1 || !checkerHas(s, "e5", "c3") {
		t.Fatal(checkerMoves(s))
	}
	r = checkerDo(t, checkerStateResult(t, s), "e5", "c3")
	s, _ = checkerDecode(r.State)
	if s.ForcedFrom != chessCoordinate("c3") || !checkerHas(s, "c3", "a1") {
		t.Fatal("king backwards chain missed")
	}
	r = checkerDo(t, r, "c3", "a1")
	if !reflect.DeepEqual(r.Winners, []int{0}) {
		t.Fatal("capturing final piece did not win", r.Winners)
	}
	s = checkerFixture(t, 0, map[string]int{"e5": 1, "d4": -1})
	if checkerHas(s, "e5", "c3") {
		t.Fatal("man captured backwards")
	}
}
func TestCheckersNoMovesWinAndBranchChoice(t *testing.T) {
	// Two independent capture routes: English rules permit choosing either
	// starting checker even when one can capture a longer chain.
	s := checkerFixture(t, 0, map[string]int{"a3": 1, "e3": 1, "b4": -1, "f4": -1, "d6": -1})
	if !checkerHas(s, "a3", "c5") || !checkerHas(s, "e3", "g5") {
		t.Fatal("forced longest capture incorrectly applied")
	}
	// Black man at a3 cannot step to b2 or capture onto occupied c1.
	s = checkerFixture(t, 1, map[string]int{"a3": -1, "b2": 1, "c1": 2})
	checkerAdjudicate(&s)
	if s.Reason != "no_moves" || s.Winner != 0 {
		t.Fatal(s)
	}
}
func TestCheckersDrawAgreementRepetitionAndQuietCounter(t *testing.T) {
	r, _ := newCheckers(2)
	r, e := moveCheckers(r.State, 0, Action{Kind: "offer_draw"})
	if e != nil {
		t.Fatal(e)
	}
	v, _ := viewCheckers(r.State, 1)
	if !reflect.DeepEqual(v.(checkersView).Legal, []Action{{Kind: "accept_draw"}, {Kind: "decline_draw"}}) {
		t.Fatal(v)
	}
	next, e := moveCheckers(r.State, 1, Action{Kind: "accept_draw"})
	if e != nil || next.Winners == nil || len(next.Winners) != 0 {
		t.Fatal(e)
	}
	s := checkerFixture(t, 0, map[string]int{"a1": 2, "h8": -2})
	r = checkerStateResult(t, s)
	for cycle := 0; cycle < 2; cycle++ {
		for _, m := range [][2]string{{"a1", "b2"}, {"h8", "g7"}, {"b2", "a1"}, {"g7", "h8"}} {
			r = checkerDo(t, r, m[0], m[1])
		}
	}
	s, _ = checkerDecode(r.State)
	if s.Reason != "threefold_repetition" || r.Winners == nil || len(r.Winners) != 0 {
		t.Fatal(s)
	}
	s = checkerFixture(t, 0, map[string]int{"a1": 2, "h8": -2})
	s.QuietPlies = 79
	r = checkerDo(t, checkerStateResult(t, s), "a1", "b2")
	s, _ = checkerDecode(r.State)
	if s.Reason != "forty_moves" || r.Winners == nil {
		t.Fatal(s)
	}
	s = checkerFixture(t, 0, map[string]int{"a3": 1, "h8": -2})
	s.QuietPlies = 79
	r = checkerDo(t, checkerStateResult(t, s), "a3", "b4")
	s, _ = checkerDecode(r.State)
	if s.QuietPlies != 0 || s.Reason != "" {
		t.Fatal("man move failed to reset", s)
	}
}
func TestCheckersCompletedLegalGames(t *testing.T) {
	for n := 0; n < 12; n++ {
		r, e := newCheckers(2)
		if e != nil {
			t.Fatal(e)
		}
		done := false
		for i := 0; i < 2000; i++ {
			s, e := checkerDecode(r.State)
			if e != nil {
				t.Fatal("bad persisted board", e)
			}
			if r.Winners != nil {
				done = true
				break
			}
			legal := checkerMoves(s)
			if len(legal) == 0 {
				t.Fatal("blocked but live")
			}
			r, e = moveCheckers(r.State, s.Turn, legal[(n+i)%len(legal)])
			if e != nil {
				t.Fatal("advertised illegal move", e)
			}
		}
		if !done {
			t.Fatal("test game never ended")
		}
	}
}
