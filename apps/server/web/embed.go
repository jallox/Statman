package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var FS embed.FS

func Dist() (fs.FS, error) {
	return fs.Sub(FS, "dist")
}
