// Package web holds the files embedded in the binary.
// The placeholder page lives in dist/. A later Preact build replaces that
// directory; this package stays the embed point.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS is the static site, rooted at dist/.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
