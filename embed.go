// Package kept holds assets that must be embedded from the repository root,
// because go:embed cannot reach outside its own package directory.
package kept

import "embed"

// Web is the built frontend (Vite writes into ./web).
//
//go:embed web
var Web embed.FS
