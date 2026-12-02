//go:build !wasm

package wllama

import (
	_ "embed"

	"webtyp.com/artifacts"
	"webtyp.com/js"
)

//go:embed assets/wllama.js
var wllamaJS string

// RenderJS is the sitec producer (zero-value safe on &Engine{}) that emits the pinned
// wllama ES module as a standalone file (/public/wllama.js, never bundled into /script.js).
func (*Engine) RenderJS() []*js.Script {
	return []*js.Script{
		{
			Name:    "wllama.js",
			Content: wllamaJS,
			Module:  true,
		},
	}
}

// ArtifactSources declares the pinned wllama.wasm binary for sitec so it is copied on disk
// into /artifacts/wllama-wasm.<Version>.wasm with SHA-256 verification and zero bytes in
// the server binary.
func (*Engine) ArtifactSources() []artifacts.Source {
	return []artifacts.Source{
		{
			ID:      WasmArtifactID,
			Version: Version,
			File:    "assets/wllama.wasm",
		},
	}
}
