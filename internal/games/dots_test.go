package games

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"testing"
)

func dotsTestView(t *testing.T, raw []byte, seat int) dotsView {
	t.Helper()
	v, err := viewDots(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	return v.(dotsView)
}

func dotsTestMove(t *testing.T, raw []byte, seat, edge int) Result {
	t.Helper()
	r, err := moveDots(raw, seat, Action{Kind: "edge", To: edge})
	if err != nil {
		t.Fatalf("seat %d, edge %d: %v", seat, edge, err)
	}
	return r
}

func TestDotsClaimExtraTurnAndValidation(t *testing.T) {
	r, err := newDots(4)
	if err != nil {
		t.Fatal(err)
	}
	v := dotsTestView(t, r.State, 0)
	if v.Size != dotsSize || len(v.Edges) != dotsEdgeCount || len(v.Boxes) != dotsBoxCount ||
		len(v.Scores) != 4 || v.Turn < 0 || v.Turn > 3 {
		t.Fatal("invalid board")
	}
	serialized, e := json.Marshal(v)
	var public map[string]any
	if e != nil || json.Unmarshal(serialized, &public) != nil || public["size"] != float64(dotsSize) || public["legal"] == nil {
		t.Fatalf("public state was not flattened: %s", serialized)
	}
	if _, e := moveDots(r.State, (v.Turn+1)%4, Action{Kind: "edge", To: 0}); !errors.Is(e, ErrMove) {
		t.Fatal("wrong player accepted")
	}
	if _, e := moveDots(r.State, v.Turn, Action{Kind: "edge", To: -1}); !errors.Is(e, ErrMove) {
		t.Fatal("invalid edge accepted")
	}
	for i, edge := range dotsBoxEdges(0) {
		seat := v.Turn
		r = dotsTestMove(t, r.State, seat, edge)
		v = dotsTestView(t, r.State, 0)
		if i < 3 {
			if v.Turn != (seat+1)%4 || len(v.Claimed) != 0 {
				t.Fatal("unclosed box should pass turn")
			}
		} else if v.Turn != seat || v.Boxes[0] != seat || v.Scores[seat] != 1 ||
			!reflect.DeepEqual(v.Claimed, []int{0}) {
			t.Fatal("closing a box should retain turn")
		}
	}
	if _, e := moveDots(r.State, v.Turn, Action{Kind: "edge", To: 0}); !errors.Is(e, ErrMove) {
		t.Fatal("duplicate edge accepted")
	}
}

func TestDotsTwoBoxesWithOneMove(t *testing.T) {
	r, _ := newDots(2)
	s, _ := readDots(r.State, 0)
	first, second := dotsBoxEdges(0), dotsBoxEdges(1)
	shared := first[3]
	if shared != second[2] {
		t.Fatal("wrong shared edge")
	}
	for _, edge := range append(first[:], second[:]...) {
		if edge != shared {
			s.Edges[edge] = 0
		}
	}
	s.LastEdge = first[0]
	s.Turn = 1
	raw, _ := json.Marshal(s)
	r = dotsTestMove(t, raw, 1, shared)
	v := dotsTestView(t, r.State, 1)
	if v.Turn != 1 || v.Scores[1] != 2 || !reflect.DeepEqual(v.Claimed, []int{0, 1}) {
		t.Fatal("wrong double-box award")
	}
}

func TestDotsTieAndTerminal(t *testing.T) {
	r, _ := newDots(3)
	s, _ := readDots(r.State, 0)
	for i := range s.Edges {
		s.Edges[i] = 0
	}
	s.Edges[0] = -1
	s.LastEdge = 1
	s.Turn = 1
	for i := 1; i < dotsBoxCount; i++ {
		switch {
		case i <= 9:
			s.Boxes[i] = 0
		case i <= 17:
			s.Boxes[i] = 1
		default:
			s.Boxes[i] = 2
		}
		s.Scores[s.Boxes[i]]++
	}
	raw, _ := json.Marshal(s)
	r = dotsTestMove(t, raw, 1, 0)
	v := dotsTestView(t, r.State, 0)
	if r.Winners == nil || len(r.Winners) != 0 || v.Turn != -1 ||
		!reflect.DeepEqual(v.Scores, []int{9, 9, 7}) || len(v.Legal) != 0 {
		t.Fatalf("tie not detected: %+v winners %+v", v, r.Winners)
	}
}

func TestDotsFullRandomMatches(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for n := 2; n <= 4; n++ {
		for game := 0; game < 20; game++ {
			r, _ := newDots(n)
			for i := 0; i < dotsEdgeCount; i++ {
				v := dotsTestView(t, r.State, 0)
				if v.Turn < 0 {
					t.Fatal("premature end")
				}
				v = dotsTestView(t, r.State, v.Turn)
				choice := v.Legal[rng.Intn(len(v.Legal))]
				r = dotsTestMove(t, r.State, v.Turn, choice.To)
			}
			v := dotsTestView(t, r.State, 0)
			total, high, tied := 0, -1, 0
			for _, p := range v.Scores {
				total += p
				if p > high {
					high, tied = p, 0
				}
				if p == high {
					tied++
				}
			}
			if r.Winners == nil || v.Turn != -1 || total != dotsBoxCount ||
				(tied > 1 && len(r.Winners) != 0) || (tied == 1 && (len(r.Winners) != 1 || v.Scores[r.Winners[0]] != high)) {
				t.Fatalf("invalid result %+v winners %+v", v, r.Winners)
			}
		}
	}
}
