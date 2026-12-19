// Package web holds the frontend: HTML templates and static assets.
// They are embedded into the server binary, so the server is a single file.
package web

import (
	"embed"
	"io/fs"
)

//go:embed templates static
var files embed.FS

// Templates returns the html/template sources (layout.html, pages, partials/).
func Templates() fs.FS { return sub("templates") }

// Static returns CSS, JS and images served under /static/.
func Static() fs.FS { return sub("static") }

func sub(dir string) fs.FS {
	f, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // the directories are embedded at build time
	}
	return f
}
