//go:build !production

// Package webui serves the built frontend (Vite output, frontend/dist).
//
// Two build modes, selected by the `production` build tag:
//
//	dev  (default)    — Assets() returns nil; the server serves
//	                    frontend/dist from the working directory (the repo
//	                    root), so a Vite rebuild is picked up without
//	                    recompiling the Go binary. See this file.
//	prod (production) — frontend/dist is staged into internal/webui/dist by
//	                    the build script and go:embed'd, so a release ships
//	                    as a single self-contained binary (matching how the
//	                    librespot cdylib is embedded). See webui_embed.go.
package webui

import "io/fs"

// Embedded reports whether the frontend is baked into the binary.
const Embedded = false

// Assets returns nil in dev builds; the caller serves the on-disk tree.
func Assets() fs.FS { return nil }
