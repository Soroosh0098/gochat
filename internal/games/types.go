package games

import (
	"crypto/rand"
	"errors"
	"math/big"
)

var ErrMove = errors.New("invalid_move")

// Action is a request from an authenticated participant. All values are checked by the engine.
type Action struct {
	Kind string `json:"kind"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Card string `json:"card"`
	Suit string `json:"suit"`
}

// Result records the opaque full server state and the terminal player seats. Nil winners means ongoing;
// an empty non-nil winners slice denotes a draw. Engines never rely on client-provided randomness.
type Result struct {
	State   []byte
	Winners []int
}

func randomN(n int) int {
	if n <= 0 {
		panic("invalid random range")
	}
	x, e := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if e != nil {
		panic(e)
	}
	return int(x.Int64())
}

func shuffle[T any](xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := randomN(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}
