package games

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
