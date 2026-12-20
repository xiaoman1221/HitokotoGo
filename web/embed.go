// Package web exposes the Vite production build embedded into the Go binary.
package web

import (
	"embed"
	"io/fs"
)

// dist always contains .gitkeep in a clean checkout, so the package compiles
// before the first frontend build. `all:` also includes dot files.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the embedded frontend root (dist/index.html, dist/assets/...).
func Dist() fs.FS {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic("embedded frontend is unavailable: " + err.Error())
	}
	return root
}
