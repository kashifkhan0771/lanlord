// Package web holds the browser UI. It is plain HTML, CSS and JS with no build
// step, embedded into the binary so Lanlord ships as one file.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static is the UI root, served at "/".
var Static, _ = fs.Sub(files, "static")
