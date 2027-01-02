package games

import (
	"encoding/json"
	"strings"
	"testing"
)

func mafiaFixture(t *testing.T) Result {
	t.Helper()
	r, e := newMafia(6)
	if e != nil {
		t.Fatal(e)
	}
	s, e := mafiaDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	s.Roles = []string{"mafia", "mafia", "doctor", "detective", "town", "town"}
	r, e = mafiaResult(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func mafiaTake(t *testing.T, r Result, seat int, a Action) Result {
	t.Helper()
	r, e := moveMafia(r.State, seat, a)
	if e != nil {
		t.Fatalf("seat %d, %v: %v", seat, a, e)
	}
	return r
}
func mafiaRead(t *testing.T, r Result, seat int) mafiaView {
	t.Helper()
	v, e := viewMafia(r.State, seat)
	if e != nil {
		t.Fatal(e)
	}
	return v.(mafiaView)
}
func TestMafiaPrivateNightAndProtectedTarget(t *testing.T) {
	r := mafiaFixture(t)
	if v := mafiaRead(t, r, 0); v.Role != "mafia" || len(v.Teammates) != 1 || v.Teammates[0] != 1 {
		t.Fatal(v)
	}
	for _, seat := range []int{2, 3, 4, 5, -1} {
		v := mafiaRead(t, r, seat)
		if len(v.Teammates) != 0 || len(v.Investigation) != 0 || v.Turn != -1 || len(v.RevealedRoles) != 0 {
			t.Fatal(v)
		}
		if seat == -1 && (v.Role != "" || len(v.Legal) != 0) {
			t.Fatal(v)
		}
	}
	if _, e := moveMafia(r.State, 4, Action{Kind: "night-vote", To: 5}); e == nil {
		t.Fatal("town night action allowed")
	}
	if _, e := moveMafia(r.State, 0, Action{Kind: "night-vote", To: 1}); e == nil {
		t.Fatal("mafia attacked ally")
	}
	r = mafiaTake(t, r, 0, Action{Kind: "night-vote", To: 4})
	if _, e := moveMafia(r.State, 0, Action{Kind: "night-vote", To: 5}); e == nil {
		t.Fatal("duplicate vote")
	}
	if v := mafiaRead(t, r, 1); v.MyChoice != nil {
		t.Fatal("other voter's choice leaked")
	}
	r = mafiaTake(t, r, 1, Action{Kind: "night-vote", To: 4})
	r = mafiaTake(t, r, 2, Action{Kind: "protect", To: 4})
	r = mafiaTake(t, r, 3, Action{Kind: "investigate", To: 0})
	v := mafiaRead(t, r, 3)
	if v.Phase != "discussion" || v.LastEvent.Eliminated != -1 || len(v.Investigation) != 1 || !v.Investigation[0].Mafia || len(v.LastEvent.Tally) != 0 {
		t.Fatal(v)
	}
	for _, seat := range []int{0, 1, 2, 4, 5, -1} {
		v = mafiaRead(t, r, seat)
		if len(v.Investigation) != 0 || len(v.LastEvent.Tally) != 0 {
			t.Fatal("night leaked", v)
		}
	}
	r = mafiaTake(t, r, 4, Action{Kind: "say", Card: "I suspect seat one."})
	for i := 0; i < 4; i++ {
		r = mafiaTake(t, r, i, Action{Kind: "ready"})
	}
	if v = mafiaRead(t, r, 0); v.Phase != "vote" || len(v.Discussion) != 1 {
		t.Fatal(v)
	}
	for i := 0; i < 6; i++ {
		target := 0
		if i == 0 {
			target = 1
		}
		r = mafiaTake(t, r, i, Action{Kind: "day-vote", To: target})
	}
	v = mafiaRead(t, r, 0)
	if v.Alive[0] || v.Round != 2 || v.Phase != "night" || v.LastEvent.Eliminated != 0 || v.LastEvent.Tally[0] != 5 || len(v.Legal) != 0 {
		t.Fatal(v)
	}
	if _, e := moveMafia(r.State, 0, Action{Kind: "night-vote", To: 4}); e == nil {
		t.Fatal("eliminated voter allowed")
	}
}
func TestMafiaTeamVictoryAndPublicPrivacy(t *testing.T) {
	r := mafiaFixture(t)
	for _, x := range []struct {
		seat int
		a    Action
	}{{0, Action{Kind: "night-vote", To: 4}}, {1, Action{Kind: "night-vote", To: 4}}, {2, Action{Kind: "protect", To: 5}}, {3, Action{Kind: "investigate", To: 1}}} {
		r = mafiaTake(t, r, x.seat, x.a)
	}
	for _, seat := range []int{0, 1, 2} {
		r = mafiaTake(t, r, seat, Action{Kind: "ready"})
	}
	for _, seat := range []int{0, 1, 2, 3, 5} {
		target := 5
		if seat == 5 {
			target = 2
		}
		r = mafiaTake(t, r, seat, Action{Kind: "day-vote", To: target})
	}
	if len(r.Winners) != 2 || r.Winners[0] != 0 || r.Winners[1] != 1 {
		t.Fatal(r.Winners)
	}
	v := mafiaRead(t, r, 2)
	if v.Phase != "finished" || v.WinningTeam != "mafia" || len(v.RevealedRoles) != 6 {
		t.Fatal(v)
	}
	public := mafiaRead(t, r, -1)
	wire, _ := json.Marshal(public)
	for _, k := range []string{"\"role\"", "teammates", "investigation", "revealedRoles", "myChoice"} {
		if strings.Contains(string(wire), k) {
			t.Fatalf("spectator leaked %s: %s", k, wire)
		}
	}
}
func TestMafiaMaximumPlayersAndValidFlow(t *testing.T) {
	for i := 0; i < 15; i++ {
		r, e := newMafia(12)
		if e != nil {
			t.Fatal(e)
		}
		for step := 0; step < 1200 && r.Winners == nil; step++ {
			s, e := mafiaDecode(r.State)
			if e != nil {
				t.Fatal(e)
			}
			moved := false
			for seat := range s.Roles {
				legal := []Action{}
				for _, a := range mafiaLegal(s, seat) {
					if a.Kind != "say" {
						legal = append(legal, a)
					}
				}
				if len(legal) > 0 {
					r = mafiaTake(t, r, seat, legal[randomN(len(legal))])
					moved = true
				}
				if moved {
					break
				}
			}
			if !moved {
				t.Fatal("no progress", s.Phase)
			}
		}
		if r.Winners == nil {
			t.Fatal("match failed to finish")
		}
	}
}
