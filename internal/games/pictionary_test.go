package games

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func pictureRead(t *testing.T, r Result, seat int) pictureView {
	t.Helper()
	v, e := viewPictionary(r.State, seat)
	if e != nil {
		t.Fatal(e)
	}
	return v.(pictureView)
}
func pictureTake(t *testing.T, r Result, seat int, a Action) Result {
	t.Helper()
	r, e := movePictionary(r.State, seat, a)
	if e != nil {
		t.Fatalf("%v %v", a, e)
	}
	return r
}
func TestPictionarySecretDrawingAndScoring(t *testing.T) {
	r, e := newPictionary(3)
	if e != nil {
		t.Fatal(e)
	}
	v := pictureRead(t, r, 0)
	drawer := v.Drawer
	guesser := (drawer + 1) % 3
	secret := pictureRead(t, r, drawer).Word
	if secret == nil {
		t.Fatal("no drawer prompt")
	}
	for _, seat := range []int{guesser, (drawer + 2) % 3, -1} {
		v = pictureRead(t, r, seat)
		if v.Word != nil || v.LastAnswer != nil {
			t.Fatal("secret leaked")
		}
	}
	draw := Action{Kind: "draw", Card: `[{"color":"#1f2937","width":7,"points":[[12,34],[1000,0],[900,500]]}]`}
	if _, e = movePictionary(r.State, guesser, draw); e == nil {
		t.Fatal("non-drawer drew")
	}
	for _, raw := range []string{`[]`, `[{"color":"red","width":7,"points":[[1,2]]}]`, `[{"color":"#1f2937","width":7,"points":[[null,1]]}]`, `[{"color":"#1f2937","width":7,"points":[[1]]}]`, `[{"color":"#1f2937","width":7,"points":[[1,2,3]]}]`, `[{"color":"#1f2937","width":7,"points":[[-1,2]]}]`, `[{"color":"#1f2937","width":7,"points":[[1,1001]]}]`, `[{"color":"#1f2937","width":7,"points":[[1,2]],"evil":true}]`, `[{"color":"#1f2937","width":7,"points":[[1,2]]}]{}`} {
		if _, e = movePictionary(r.State, drawer, Action{Kind: "draw", Card: raw}); e == nil {
			t.Fatal("invalid drawing accepted", raw)
		}
	}
	r = pictureTake(t, r, drawer, draw)
	if v = pictureRead(t, r, guesser); len(v.Strokes) != 1 || v.Strokes[0].Points[1][0] != 1000 {
		t.Fatal(v)
	}
	r = pictureTake(t, r, drawer, Action{Kind: "undo"})
	if len(pictureRead(t, r, guesser).Strokes) != 0 {
		t.Fatal("undo")
	}
	r = pictureTake(t, r, drawer, draw)
	r = pictureTake(t, r, drawer, Action{Kind: "clear"})
	if _, e = movePictionary(r.State, drawer, Action{Kind: "guess", Card: secret.EN}); e == nil {
		t.Fatal("drawer guessed")
	}
	r = pictureTake(t, r, guesser, Action{Kind: "guess", Card: "Not the answer 987"})
	r = pictureTake(t, r, guesser, Action{Kind: "guess", Card: "  " + strings.ToUpper(secret.EN) + " "})
	v = pictureRead(t, r, guesser)
	if v.Phase != "review" || v.Score[guesser] != 2 || v.Score[drawer] != 1 || v.LastAnswer == nil || len(v.Guesses) != 1 || v.LastResultPublic.Guesser != guesser {
		t.Fatal(v)
	}
	public := pictureRead(t, r, -1)
	wire, _ := json.Marshal(public)
	if public.LastAnswer != nil || strings.Contains(string(wire), "\"word\"") || strings.Contains(string(wire), "\"lastAnswer\"") {
		t.Fatalf("secret in spectator result %s", wire)
	}
	r = pictureTake(t, r, guesser, Action{Kind: "next"})
	v = pictureRead(t, r, guesser)
	if v.Round != 2 || v.Drawer != (drawer+1)%3 || len(v.Guesses) != 0 || v.Word == nil || v.Word.EN == secret.EN {
		t.Fatal(v)
	}
}
func TestPictionaryExpiryBoundsAndFinish(t *testing.T) {
	r, e := newPictionary(10)
	if e != nil {
		t.Fatal(e)
	}
	v := pictureRead(t, r, 0)
	if _, e = movePictionary(r.State, (v.Drawer+1)%10, Action{Kind: "skip"}); e == nil {
		t.Fatal("premature skip")
	}
	s, e := pictureDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	s.Deadline = time.Now().Add(-time.Second).UnixMilli()
	r, e = pictureResultState(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	r = pictureTake(t, r, (v.Drawer+1)%10, Action{Kind: "skip"})
	if v = pictureRead(t, r, 0); !v.LastResultPublic.Passed || v.Phase != "review" {
		t.Fatal(v)
	}
	r = pictureTake(t, r, 0, Action{Kind: "next"})
	v = pictureRead(t, r, 0)
	for i := 0; i < 72; i++ {
		r = pictureTake(t, r, v.Drawer, Action{Kind: "draw", Card: `[{"color":"#ffffff","width":14,"points":[[10,20]]}]`})
	}
	if _, e = movePictionary(r.State, v.Drawer, Action{Kind: "draw", Card: `[{"color":"#ffffff","width":14,"points":[[10,20]]}]`}); e == nil {
		t.Fatal("stroke cap exceeded")
	}
	for r.Winners == nil {
		v = pictureRead(t, r, 0)
		if v.Phase == "drawing" {
			r = pictureTake(t, r, v.Drawer, Action{Kind: "pass"})
		} else if v.Phase == "review" {
			r = pictureTake(t, r, 0, Action{Kind: "next"})
		} else {
			t.Fatal(v.Phase)
		}
	}
	if v = pictureRead(t, r, 0); v.Round != 20 || v.Phase != "finished" || len(r.Winners) != 10 {
		t.Fatal(v)
	}
	if !pictureCorrect(picturePrompt{EN: "Turtle", FA: "لاک پشت"}, "لاک‌پشت") || !pictureCorrect(picturePrompt{EN: "Key", FA: "کلید"}, "كليد") {
		t.Fatal("Persian normalization")
	}
}
