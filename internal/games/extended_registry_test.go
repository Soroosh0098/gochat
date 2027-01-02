package games

import (
	"encoding/json"
	"testing"
)

func TestExtendedRegistryAndSpectatorPrivacy(t *testing.T) {
	cases := []struct {
		kind     string
		min, max int
		secret   []string
	}{
		{"chess", 2, 2, []string{"positionCounts"}}, {"checkers", 2, 2, []string{"positionCounts"}},
		{"battleship", 2, 2, []string{"ownShips", "fleets", "nextShip"}},
		{"dots", 2, 4, []string{}}, {"ludo", 2, 4, []string{}},
		{"dominoes", 2, 4, []string{"hand", "hands", "deck"}},
		{"mafia", 6, 12, []string{"role", "roles", "revealedRoles", "teammates", "investigation", "myChoice", "night", "dayVotes"}},
		{"pictionary", 3, 10, []string{"word", "lastAnswer", "deck", "prompt"}},
		{"quiz", 2, 8, []string{"ownChoice", "choices", "chosen", "questionIds", "optionOrders", "correct"}},
		{"scattergories", 2, 8, []string{"own", "answers", "disputes", "letters"}},
	}
	for _, c := range cases {
		t.Run(c.kind, func(t *testing.T) {
			lo, hi := Limits(c.kind)
			if lo != c.min || hi != c.max {
				t.Fatalf("limits: %d..%d", lo, hi)
			}
			if _, e := New(c.kind, lo-1); e == nil {
				t.Fatal("too few accepted")
			}
			if _, e := New(c.kind, hi+1); e == nil {
				t.Fatal("too many accepted")
			}
			for _, n := range []int{lo, hi} {
				r, e := New(c.kind, n)
				if e != nil {
					t.Fatal(e)
				}
				view, e := SpectatorView(c.kind, r.State)
				if e != nil {
					t.Fatal(e)
				}
				for _, k := range c.secret {
					if _, present := view[k]; present {
						t.Fatalf("private field %s leaked", k)
					}
				}
				if len(view["legal"].([]Action)) != 0 {
					t.Fatal("spectator got legal actions")
				}
				moved := false
				for seat := 0; seat < n; seat++ {
					own, e := View(c.kind, r.State, seat)
					if e != nil {
						t.Fatal(e)
					}
					b, e := json.Marshal(own)
					if e != nil {
						t.Fatal(e)
					}
					var v struct {
						Legal []Action `json:"legal"`
					}
					if e = json.Unmarshal(b, &v); e != nil {
						t.Fatal(e)
					}
					for _, a := range v.Legal {
						// Some engines use legal as a family of actions with payload required.
						if _, e = Move(c.kind, r.State, seat, a); e == nil {
							moved = true
							break
						}
					}
					if moved {
						break
					}
				}
				if !moved && c.kind != "scattergories" {
					t.Fatal("no registry legal move accepted")
				}
			}
		})
	}
}

func TestExtendedSpectatorAfterPrivateSubmissions(t *testing.T) {
	check := func(kind string, r Result, hidden ...string) {
		t.Helper()
		v, e := SpectatorView(kind, r.State)
		if e != nil {
			t.Fatal(e)
		}
		for _, key := range hidden {
			if _, ok := v[key]; ok {
				t.Fatalf("%s leaked %s", kind, key)
			}
		}
	}
	mustNew := func(kind string, n int) Result {
		t.Helper()
		r, e := New(kind, n)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	mustMove := func(kind string, r Result, seat int, a Action) Result {
		t.Helper()
		v, e := Move(kind, r.State, seat, a)
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		return v
	}
	r := mustNew("quiz", 2)
	r = mustMove("quiz", r, 0, Action{Kind: "answer", To: 1})
	check("quiz", r, "ownChoice", "choices", "chosen", "correct")
	r = mustMove("quiz", r, 1, Action{Kind: "answer", To: 2})
	check("quiz", r, "ownChoice", "choices", "chosen")
	r = mustNew("scattergories", 2)
	answers, _ := json.Marshal(make([]string, len(scatterCategories)))
	for i := 0; i < 2; i++ {
		r = mustMove("scattergories", r, i, Action{Kind: "submit", Card: string(answers)})
		check("scattergories", r, "own", "answers", "disputes")
	}
	r = mustNew("battleship", 2)
	r = mustMove("battleship", r, 0, Action{Kind: "random"})
	check("battleship", r, "ownShips", "fleets", "nextShip")
	r = mustNew("pictionary", 3)
	var state pictureState
	if e := json.Unmarshal(r.State, &state); e != nil {
		t.Fatal(e)
	}
	r = mustMove("pictionary", r, state.Drawer, Action{Kind: "pass"})
	check("pictionary", r, "word", "lastAnswer", "deck", "prompt")
}
