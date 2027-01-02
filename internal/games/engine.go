package games

import "encoding/json"

// Limits identifies the permitted number of human players.
func Limits(kind string) (min, max int) {
	switch kind {
	case "tic-tac-toe", "connect-four", "backgammon":
		return 2, 2
	case "snakes", "haft", "poker":
		return 2, 5
	case "hokm":
		return 4, 4
	}
	return 0, 0
}
func New(kind string, n int) (Result, error) {
	min, max := Limits(kind)
	if min == 0 || n < min || n > max {
		return Result{}, ErrMove
	}
	switch kind {
	case "tic-tac-toe":
		return newGrid(n, 3, 3, 3)
	case "connect-four":
		return newGrid(n, 7, 6, 4)
	case "snakes":
		return newSnakes(n)
	case "backgammon":
		return newBackgammon(n)
	case "hokm":
		return newHokm(n)
	case "haft":
		return newHaft(n)
	case "poker":
		return newPoker(n)
	}
	return Result{}, ErrMove
}
func Move(kind string, raw []byte, seat int, a Action) (Result, error) {
	switch kind {
	case "tic-tac-toe", "connect-four":
		return moveGrid(raw, seat, a)
	case "snakes":
		return moveSnakes(raw, seat, a)
	case "backgammon":
		return moveBackgammon(raw, seat, a)
	case "hokm":
		return moveHokm(raw, seat, a)
	case "haft":
		return moveHaft(raw, seat, a)
	case "poker":
		return movePoker(raw, seat, a)
	}
	return Result{}, ErrMove
}
func View(kind string, raw []byte, seat int) (any, error) {
	switch kind {
	case "tic-tac-toe", "connect-four":
		return viewGrid(raw, seat)
	case "snakes":
		return viewSnakes(raw, seat)
	case "backgammon":
		return viewBackgammon(raw, seat)
	case "hokm":
		return viewHokm(raw, seat)
	case "haft":
		return viewHaft(raw, seat)
	case "poker":
		return viewPoker(raw, seat)
	}
	return nil, ErrMove
}

// SpectatorView returns only explicitly public board information. It never
// returns the seat's legal actions, card hand, undealt deck or private cards.
func SpectatorView(kind string, raw []byte) (map[string]any, error) {
	view, err := View(kind, raw, 0)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if err = json.Unmarshal(encoded, &values); err != nil {
		return nil, err
	}
	keys := []string{"turn"}
	switch kind {
	case "tic-tac-toe", "connect-four":
		keys = append(keys, "width", "height", "cells", "winning", "last")
	case "snakes":
		keys = append(keys, "positions", "links", "die", "lastSeat", "landed")
	case "backgammon":
		keys = append(keys, "points", "bar", "off", "dice", "rolled", "lastRoll", "lastRollSeat", "winner")
	case "hokm":
		keys = append(keys, "counts", "phase", "hakem", "handNumber", "trump", "trick", "lastTrick", "lastTrickWinner", "tricks", "scores", "lastHand")
	case "haft":
		keys = append(keys, "counts", "top", "suit", "pendingDraw", "direction", "drawPile")
	case "poker":
		keys = append(keys, "phase", "dealer", "handNumber", "maxHands", "smallBlind", "bigBlind", "smallBlindSeat", "bigBlindSeat", "lastAction", "community", "players", "pot", "currentBet")
	default:
		return nil, ErrMove
	}
	out := map[string]any{"legal": []Action{}}
	for _, key := range keys {
		if val, ok := values[key]; ok {
			out[key] = val
		}
	}
	return out, nil
}
