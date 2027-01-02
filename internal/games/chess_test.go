package games

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func chessFEN(t *testing.T, fen string) chessState {
	t.Helper()
	fields := strings.Fields(fen)
	if len(fields) != 6 {
		t.Fatal("bad FEN")
	}
	s := chessState{EnPassant: -1, DrawOffer: -1, OfferPly: -1, Winner: -1, LastFrom: -1, LastTo: -1}
	i := 0
	for _, c := range fields[0] {
		if c == '/' {
			continue
		}
		if c >= '1' && c <= '8' {
			i += int(c - '0')
			continue
		}
		p := 0
		switch strings.ToUpper(string(c)) {
		case "P":
			p = chessPawn
		case "N":
			p = chessKnight
		case "B":
			p = chessBishop
		case "R":
			p = chessRook
		case "Q":
			p = chessQueen
		case "K":
			p = chessKing
		}
		if c >= 'a' && c <= 'z' {
			p = -p
		}
		if i >= 64 || p == 0 {
			t.Fatal("bad position", fen)
		}
		s.Board[i] = p
		i++
	}
	if i != 64 {
		t.Fatal("bad FEN length")
	}
	if fields[1] == "b" {
		s.Turn = 1
	}
	if strings.Contains(fields[2], "K") {
		s.Castling |= chessWhiteShort
	}
	if strings.Contains(fields[2], "Q") {
		s.Castling |= chessWhiteLong
	}
	if strings.Contains(fields[2], "k") {
		s.Castling |= chessBlackShort
	}
	if strings.Contains(fields[2], "q") {
		s.Castling |= chessBlackLong
	}
	if fields[3] != "-" {
		s.EnPassant = chessCoordinate(fields[3])
	}
	s.Halfmove, _ = strconv.Atoi(fields[4])
	s.Fullmove, _ = strconv.Atoi(fields[5])
	s.Repetitions = map[string]int{chessKey(s): 1}
	r, e := chessResult(s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = chessDecode(r.State); e != nil {
		t.Fatal("invalid fixture", fen, e)
	}
	return s
}
func chessPerft(s chessState, d int) int {
	if d == 0 {
		return 1
	}
	n := 0
	for _, a := range chessLegalMoves(s) {
		n += chessPerft(chessApply(s, a), d-1)
	}
	return n
}
func chessHas(s chessState, from, to, card string) bool {
	_, ok := chessFindMove(s, Action{From: chessCoordinate(from), To: chessCoordinate(to), Card: card})
	return ok
}
func chessDo(t *testing.T, r Result, from, to, card string) Result {
	t.Helper()
	s, e := chessDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	next, e := moveChess(r.State, s.Turn, Action{Kind: "move", From: chessCoordinate(from), To: chessCoordinate(to), Card: card})
	if e != nil {
		t.Fatalf("move %s%s%s: %v", from, to, card, e)
	}
	return next
}
func chessStateResult(t *testing.T, s chessState) Result {
	t.Helper()
	r, e := chessResult(s)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestChessPerft(t *testing.T) {
	// Canonical position-count regression fixtures exercise all legal move
	// paths, king checks, castling, underpromotion, and en-passant filters.
	for _, tc := range []struct {
		fen    string
		depths []int
	}{
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", []int{20, 400, 8902, 197281}},
		{"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		{"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238}},
		{"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467}},
	} {
		s := chessFEN(t, tc.fen)
		for d, want := range tc.depths {
			if got := chessPerft(s, d+1); got != want {
				t.Fatalf("perft %q depth %d: got %d want %d", tc.fen, d+1, got, want)
			}
		}
	}
}
func TestChessOpeningAndWire(t *testing.T) {
	if _, err := newChess(3); !errors.Is(err, ErrMove) {
		t.Fatal("wrong seat count accepted")
	}
	r, err := newChess(2)
	if err != nil || r.Winners != nil {
		t.Fatal(err)
	}
	s, err := chessDecode(r.State)
	if err != nil {
		t.Fatal(err)
	}
	if s.Turn != 0 || s.Board[chessCoordinate("e1")] != chessKing || s.Board[chessCoordinate("d8")] != -chessQueen || len(chessLegalMoves(s)) != 20 {
		t.Fatal(s)
	}
	v, e := viewChess(r.State, 0)
	if e != nil || len(v.(chessView).Legal) != 21 {
		t.Fatal("missing initial draw/move actions", e)
	}
	other, _ := viewChess(r.State, 1)
	if len(other.(chessView).Legal) != 0 {
		t.Fatal("opponent moves leaked")
	}
	var wire map[string]json.RawMessage
	b, _ := json.Marshal(v)
	json.Unmarshal(b, &wire)
	if len(wire["board"]) < 100 || string(wire["turn"]) != "0" || wire["positionCounts"] != nil {
		t.Fatalf("wire contract/private history: %s", b)
	}
	if _, err = moveChess(r.State, 1, Action{Kind: "move", From: 12, To: 28}); !errors.Is(err, ErrMove) {
		t.Fatal("wrong turn accepted")
	}
	if _, err = moveChess(r.State, 0, Action{Kind: "move", From: 0, To: 999}); !errors.Is(err, ErrMove) {
		t.Fatal("out-of-bounds accepted")
	}
	if _, err = moveChess(r.State, 0, Action{Kind: "move", From: 52, To: 36, Card: "Q"}); !errors.Is(err, ErrMove) {
		t.Fatal("forged promotion")
	}
	r = chessDo(t, r, "e2", "e4", "")
	s, _ = chessDecode(r.State)
	if s.EnPassant != chessCoordinate("e3") || s.Turn != 1 || s.Halfmove != 0 || s.Fullmove != 1 {
		t.Fatal(s)
	}
}
func TestChessCastlingAndRights(t *testing.T) {
	s := chessFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if !chessHas(s, "e1", "g1", "") || !chessHas(s, "e1", "c1", "") {
		t.Fatal("castles missing")
	}
	r := chessDo(t, chessStateResult(t, s), "e1", "g1", "")
	n, _ := chessDecode(r.State)
	if n.Board[chessCoordinate("g1")] != chessKing || n.Board[chessCoordinate("f1")] != chessRook || n.Board[chessCoordinate("h1")] != 0 || n.Castling != chessBlackShort|chessBlackLong {
		t.Fatal(n)
	}
	// A rook attacks f1, so king-side castling through f1 is illegal.
	s = chessFEN(t, "r3k2r/5r2/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if chessHas(s, "e1", "g1", "") || !chessHas(s, "e1", "c1", "") {
		t.Fatal("through-check castle permitted")
	}
	// Capturing an original rook also revokes the opposite side's right.
	s = chessFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	r = chessDo(t, chessStateResult(t, s), "a1", "a8", "")
	n, _ = chessDecode(r.State)
	if n.Castling != chessWhiteShort|chessBlackShort {
		t.Fatal("rook rights survived movement/capture")
	}
}
func TestChessEnPassantAndPinnedKey(t *testing.T) {
	s := chessFEN(t, "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	if !chessHas(s, "e5", "d6", "") {
		t.Fatal("en passant missing")
	}
	r := chessDo(t, chessStateResult(t, s), "e5", "d6", "")
	n, _ := chessDecode(r.State)
	if n.Board[chessCoordinate("d6")] != chessPawn || n.Board[chessCoordinate("d5")] != 0 || n.Captured[0][0] != 1 {
		t.Fatal("en passant not applied")
	}
	// White pawn e5 is pinned by e8 rook, en passant would expose king.
	s = chessFEN(t, "k3r3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	if chessHas(s, "e5", "d6", "") {
		t.Fatal("illegal pinned en passant")
	}
	key := chessKey(s)
	s.EnPassant = -1
	if chessKey(s) != key {
		t.Fatal("uncapturable en passant split repetition")
	}
	s = chessFEN(t, "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	key = chessKey(s)
	s.EnPassant = -1
	if chessKey(s) == key {
		t.Fatal("available en passant failed to change repetition key")
	}
}
func TestChessPromotionCheckmateAndStalemate(t *testing.T) {
	s := chessFEN(t, "4k3/P7/8/8/8/8/8/4K3 w - - 0 1")
	for _, p := range []string{"Q", "R", "B", "N"} {
		if !chessHas(s, "a7", "a8", p) {
			t.Fatalf("promotion %s missing", p)
		}
	}
	if chessHas(s, "a7", "a8", "") || chessHas(s, "a7", "a8", "K") {
		t.Fatal("unselected/invalid promotion accepted")
	}
	r := chessDo(t, chessStateResult(t, s), "a7", "a8", "N")
	n, _ := chessDecode(r.State)
	if n.Board[0] != chessKnight || n.Reason != "insufficient_material" || r.Winners == nil || len(r.Winners) != 0 {
		t.Fatal(n)
	}
	// Fool's mate, through the real request handler.
	r, _ = newChess(2)
	for _, m := range [][2]string{{"f2", "f3"}, {"e7", "e5"}, {"g2", "g4"}, {"d8", "h4"}} {
		r = chessDo(t, r, m[0], m[1], "")
	}
	n, _ = chessDecode(r.State)
	if n.Reason != "checkmate" || !reflect.DeepEqual(r.Winners, []int{1}) || !chessInCheck(n, 0) {
		t.Fatal(n, r.Winners)
	}
	if _, err := moveChess(r.State, 0, Action{Kind: "offer_draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("terminal game modified")
	}
	s = chessFEN(t, "7k/5K2/6Q1/8/8/8/8/8 w - - 0 1")
	// Qg6-f5? Use known stalemate position directly for adjudication.
	s = chessFEN(t, "7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	chessAdjudicate(&s)
	if s.Reason != "stalemate" || s.Winner != -1 || chessInCheck(s, 1) {
		t.Fatal(s)
	}
}
func TestChessDrawClaimsFivefoldAnd75MovePriority(t *testing.T) {
	cycle := [][2]string{{"g1", "f3"}, {"g8", "f6"}, {"f3", "g1"}, {"f6", "g8"}}
	r, _ := newChess(2)
	for i := 0; i < 2; i++ {
		for _, m := range cycle {
			r = chessDo(t, r, m[0], m[1], "")
		}
	}
	s, _ := chessDecode(r.State)
	v, _ := viewChess(r.State, s.Turn)
	if s.Repetitions[chessKey(s)] != 3 || !chessCanClaim(s) || s.Reason != "" {
		t.Fatal("threefold not claimable", s)
	}
	var allowed bool
	for _, a := range v.(chessView).Legal {
		if a == (Action{Kind: "claim_draw"}) {
			allowed = true
		}
	}
	if !allowed {
		t.Fatal("claim not advertised")
	}
	claimed, e := moveChess(r.State, s.Turn, Action{Kind: "claim_draw"})
	if e != nil || claimed.Winners == nil || len(claimed.Winners) != 0 {
		t.Fatal("claim failed", e)
	}
	for i := 0; i < 2; i++ {
		for _, m := range cycle {
			r = chessDo(t, r, m[0], m[1], "")
		}
	}
	s, _ = chessDecode(r.State)
	if s.Reason != "fivefold_repetition" || r.Winners == nil {
		t.Fatal(s)
	}
	// The third occurrence may also be claimed by announcing the move
	// that would produce it, without committing that ordinary move.
	r, _ = newChess(2)
	for _, m := range append(append([][2]string{}, cycle...), cycle[:3]...) {
		r = chessDo(t, r, m[0], m[1], "")
	}
	s, _ = chessDecode(r.State)
	if chessCanClaim(s) {
		t.Fatal("premature claim")
	}
	a := Action{Kind: "claim_draw", From: chessCoordinate("f6"), To: chessCoordinate("g8")}
	v, _ = viewChess(r.State, s.Turn)
	found := false
	for _, legal := range v.(chessView).Legal {
		if legal == a {
			found = true
		}
	}
	if !found {
		t.Fatal("prospective draw claim not provided")
	}
	claimed, e = moveChess(r.State, s.Turn, a)
	if e != nil || claimed.Winners == nil {
		t.Fatal(e)
	}
	s = chessFEN(t, "4k3/8/8/8/8/8/R7/4K3 w - - 99 50")
	r = chessStateResult(t, s)
	claimed, e = moveChess(r.State, 0, Action{Kind: "claim_draw", From: chessCoordinate("a2"), To: chessCoordinate("a3")})
	if e != nil || claimed.Winners == nil {
		t.Fatal("prospective 50-move claim", e)
	}
	s = chessFEN(t, "4k3/8/8/8/8/8/R7/4K3 w - - 149 76")
	r = chessDo(t, chessStateResult(t, s), "a2", "a3", "")
	n, _ := chessDecode(r.State)
	if n.Reason != "seventy_five_moves" || r.Winners == nil {
		t.Fatal(n)
	}
	// Mate takes priority over an automatic 75-move draw.
	s = chessFEN(t, "7k/5K2/6Q1/8/8/8/8/8 w - - 149 76")
	r = chessDo(t, chessStateResult(t, s), "g6", "g7", "")
	n, _ = chessDecode(r.State)
	if n.Reason != "checkmate" || !reflect.DeepEqual(r.Winners, []int{0}) {
		t.Fatal(n)
	}
}
func TestChessDrawAgreementAndDeadMaterial(t *testing.T) {
	r, _ := newChess(2)
	if _, err := moveChess(r.State, 0, Action{Kind: "claim_draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("false claim accepted")
	}
	r, e := moveChess(r.State, 0, Action{Kind: "offer_draw"})
	if e != nil || r.Winners != nil {
		t.Fatal(e)
	}
	v, _ := viewChess(r.State, 1)
	if !reflect.DeepEqual(v.(chessView).Legal, []Action{{Kind: "accept_draw"}, {Kind: "decline_draw"}}) {
		t.Fatal(v)
	}
	if _, err := moveChess(r.State, 0, Action{Kind: "accept_draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("own offer accepted")
	}
	next, e := moveChess(r.State, 1, Action{Kind: "decline_draw"})
	if e != nil {
		t.Fatal(e)
	}
	if _, err := moveChess(next.State, 0, Action{Kind: "offer_draw"}); !errors.Is(err, ErrMove) {
		t.Fatal("draw spam permitted")
	}
	next, e = moveChess(r.State, 1, Action{Kind: "accept_draw"})
	if e != nil || next.Winners == nil || len(next.Winners) != 0 {
		t.Fatal(e)
	}
	for _, fen := range []string{"4k3/8/8/8/8/8/8/4K3 w - - 0 1", "4k3/8/8/8/8/8/8/2B1K3 w - - 0 1", "4k3/8/8/8/5b2/8/8/2B1K3 w - - 0 1"} {
		s := chessFEN(t, fen)
		if !chessDeadMaterial(s) {
			t.Fatal("dead material", fen)
		}
	}
	for _, fen := range []string{"4k3/8/8/8/8/8/8/1NN1K3 w - - 0 1", "4k3/8/8/8/4b3/8/8/2B1K3 w - - 0 1"} {
		s := chessFEN(t, fen)
		if chessDeadMaterial(s) {
			t.Fatal("live material automatically drawn", fen)
		}
	}
}
