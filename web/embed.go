package web

import (
	"embed"
	"io/fs"
)

//go:embed all:out
var static embed.FS

func Assets() fs.FS {
	f, err := fs.Sub(static, "out")
	if err != nil {
		panic(err)
	}
	return f
}
