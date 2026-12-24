package main

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo"
)

//go:embed all:dist
var embeddedDist embed.FS

func init() {
	if sub, err := fs.Sub(embeddedDist, "dist"); err == nil {
		mygo.SetFrontend(sub)
	}
}
