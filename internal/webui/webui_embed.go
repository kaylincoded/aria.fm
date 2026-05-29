//go:build production

package webui

import (
	"embed"
	"io/fs"
)

// distFS holds the built frontend baked into the binary at compile time. The
// build script stages frontend/dist into internal/webui/dist (a .gitignored
// path) before `go build -tags production`; that copy is a compile-time
// go:embed dependency, so a production build requires it to be present —
// scripts/package-electron.sh does this automatically.
//
//go:embed all:dist
var distFS embed.FS

// Embedded reports whether the frontend is baked into the binary.
const Embedded = true

// Assets returns the embedded frontend rooted at dist/.
func Assets() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		// Unreachable unless the embed directive and Sub root drift apart.
		panic("webui: sub dist: " + err.Error())
	}
	return sub
}
