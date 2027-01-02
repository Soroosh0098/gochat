package games

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpectatorViewPublicOnly(t *testing.T) {
	for _, tc := range []struct {
		kind string
		n    int
	}{{"tic-tac-toe", 2}, {"connect-four", 2}, {"backgammon", 2}, {"snakes", 5}, {"hokm", 4}, {"haft", 5}, {"poker", 5}} {
		t.Run(tc.kind, func(t *testing.T) {
			r, e := New(tc.kind, tc.n)
			if e != nil {
				t.Fatal(e)
			}
			view, e := SpectatorView(tc.kind, r.State)
			if e != nil {
				t.Fatal(e)
			}
			b, e := json.Marshal(view)
			if e != nil {
				t.Fatal(e)
			}
			s := string(b)
			for _, secret := range []string{`"hand":`, `"hands":`, `"deck":`, `"cards":`, `"undealt":`, `"discard":`} {
				if strings.Contains(s, secret) {
					t.Fatalf("private field %s in %s", secret, s)
				}
			}
			if !strings.Contains(s, `"legal":[]`) {
				t.Fatal("legal actions exposed", s)
			}
			if !strings.Contains(s, `"turn":`) {
				t.Fatal("no public turn")
			}
		})
	}
}
