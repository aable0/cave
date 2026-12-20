// Package frontend embeds the built web UI (frontend/dist) into the Go
// binary. The directive lives here because //go:embed patterns cannot
// contain "..", so cmd/server cannot reach frontend/dist itself.
package frontend

import (
	"embed"
	"io/fs"
)

// "all:" keeps the tracked dist/.gitkeep placeholder embeddable, so the
// package compiles on a fresh clone before `make build-frontend` has run.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the Vite build output rooted at dist/, so index.html sits at
// the top level. Without a frontend build it holds only the placeholder.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // unreachable: "dist" is a valid path inside the embed
	}
	return sub
}
