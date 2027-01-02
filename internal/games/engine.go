package games

import "encoding/json"

// Limits identifies the permitted number of human players.
func Limits(kind string) (min, max int) {
	switch kind {
	case "chess":
		return 2, 2
	case "checkers":
		return 2, 2
	case "battleship":
		return 2, 2
	case "dots":
		return 2, 4
	case "ludo":
		return 2, 4
	case "dominoes":
		return 2, 4
	case "mafia":
		return 6, 12
	case "pictionary":
		return 3, 10
	case "quiz":
		return 2, 8
	case "scattergories":
		return 2, 8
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
	case "chess":
		return newChess(n)
	case "checkers":
		return newCheckers(n)
	case "battleship":
		return newBattleship(n)
	case "dots":
		return newDots(n)
	case "ludo":
		return newLudo(n)
	case "dominoes":
		return newDominoes(n)
	case "mafia":
		return newMafia(n)
	case "pictionary":
		return newPictionary(n)
	case "quiz":
		return newQuiz(n)
	case "scattergories":
		return newScattergories(n)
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
	case "chess":
		return moveChess(raw, seat, a)
	case "checkers":
		return moveCheckers(raw, seat, a)
	case "battleship":
		return moveBattleship(raw, seat, a)
	case "dots":
		return moveDots(raw, seat, a)
	case "ludo":
		return moveLudo(raw, seat, a)
	case "dominoes":
		return moveDominoes(raw, seat, a)
	case "mafia":
		return moveMafia(raw, seat, a)
	case "pictionary":
		return movePictionary(raw, seat, a)
	case "quiz":
		return moveQuiz(raw, seat, a)
	case "scattergories":
		return moveScattergories(raw, seat, a)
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
	case "chess":
		return viewChess(raw, seat)
	case "checkers":
		return viewCheckers(raw, seat)
	case "battleship":
		return viewBattleship(raw, seat)
	case "dots":
		return viewDots(raw, seat)
	case "ludo":
		return viewLudo(raw, seat)
	case "dominoes":
		return viewDominoes(raw, seat)
	case "mafia":
		return viewMafia(raw, seat)
	case "pictionary":
		return viewPictionary(raw, seat)
	case "quiz":
		return viewQuiz(raw, seat)
	case "scattergories":
		return viewScattergories(raw, seat)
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
	case "chess":
		keys = append(keys, "board", "halfmove", "fullmove", "ply", "lastFrom", "lastTo", "lastCard", "captured", "drawOffer", "winner", "reason", "inCheck", "kingSquare", "repetitions")
	case "checkers":
		keys = append(keys, "board", "forcedFrom", "ply", "quietPlies", "lastFrom", "lastTo", "lastCaptured", "captured", "drawOffer", "winner", "reason", "repetitions")
	case "battleship":
		keys = append(keys, "phase", "width", "height", "ready", "shots", "remaining", "lastShot", "winner")
	case "dots":
		keys = append(keys, "size", "edges", "boxes", "scores", "lastEdge", "claimed")
	case "ludo":
		keys = append(keys, "pieces", "offsets", "die", "rolled", "lastSeat", "lastPiece", "lastFrom", "lastTo", "captured", "winner")
	case "dominoes":
		keys = append(keys, "counts", "chain", "left", "right", "stock", "passes", "scores", "phase", "round", "roundWinners", "roundPoints", "targetScore", "lastSeat", "lastTile", "lastSide", "lastAction", "winners")
	case "mafia":
		keys = append(keys, "phase", "round", "alive", "readyCount", "voteCount", "discussion", "lastEvent", "winningTeam")
	case "pictionary":
		keys = append(keys, "phase", "round", "totalRounds", "drawer", "score", "strokes", "guesses", "deadline", "serverNow", "wordLength", "category", "lastResultPublic")
	case "quiz":
		keys = append(keys, "phase", "round", "maxRounds", "deadline", "serverNow", "category", "question", "options", "submitted", "ready", "scores", "correct", "explanation", "roundScores")
	case "scattergories":
		keys = append(keys, "phase", "round", "maxRounds", "letter", "categories", "deadline", "serverNow", "submitted", "reviews", "ready", "scores", "roundScores", "rejections")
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
