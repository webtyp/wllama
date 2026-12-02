# webtyp/wllama
<img src="docs/img/badges.svg">

Browser GGUF language-model runtime wrapping pinned [`@wllama/wllama`](https://www.npmjs.com/package/@wllama/wllama) v4.0.0 ([upstream repository](https://github.com/ngxson/wllama), `llama.cpp` over WebGPU with automatic CPU WASM SIMD fallback) and implementing [`webtyp/llm`](https://github.com/webtyp/llm)'s `Decider`, `Client`, and `TokenCounter` contracts.

## Why This Exists

Running an AI assistant directly in the user's browser keeps private form data on the device. Without a typed Go wrapper over a pinned runtime, every app would hand-write JS glue, drift across CDN versions, and bypass `webtyp/llm` contracts.

- **Without this:** ad-hoc JS scripts, unpinned CDN URLs, no `llm.Decider`/`llm.Client` compatibility.
- **With this:** one pinned v4.0.0 asset bundle ([assets/wllama.js](assets/wllama.js) + [assets/wllama.wasm](assets/wllama.wasm), vendored from [`@wllama/wllama` 4.0.0](https://registry.npmjs.org/@wllama/wllama/-/wllama-4.0.0.tgz): `package/esm/index.min.js`, `package/esm/wasm/wllama.wasm`, and [assets/LICENSE](assets/LICENSE)), automatic WebGPU/CPU selection, OPFS cache with progress callbacks, and drop-in `llm.Decider` + `llm.Client` compliance.

## Before You Start

- Go 1.24+ (host tests and demo server).
- A browser with WebGPU or WASM SIMD (COOP/COEP headers enable multi-threaded WASM; the standalone demo sets them automatically).
- A GGUF model URL (for development, Hugging Face; for production, served by your app).

## Step-by-Step Guide

### Step 1: Run the host test suite

Goal: verify JSON codec, `Decide`/`Generate` contracts, and vendored asset serving without a browser.

```bash
go test ./...
```

Expected result: all tests pass in milliseconds (`ok webtyp.com/wllama`).

### Step 2: Run the standalone WebMCP demo

Goal: test `wllama` v4.0.0 in Chrome with fake `service_catalog.specialty.*` WebMCP tools.

```bash
go run ./cmd/demo
```

Expected result: `wllama v4.0.0 demo listening on http://127.0.0.1:8095`. Open it in Chrome, load a GGUF model, and send a prompt.

### Step 3: Wire `Engine` into a browser app

Goal: instantiate `wllama.Engine` as `llm.Decider` and `llm.Client`.

```go
package main

import (
	"webtyp.com/context"
	"webtyp.com/fmt"
	"webtyp.com/wllama"
)

func main() {
	eng, err := wllama.NewEngine(wllama.Config{
		Model: wllama.ModelSource{URL: "https://example.com/model.gguf"},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := eng.Load(context.Background()); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("ready:", eng.Ready())
}
```

Expected result: downloads the GGUF model once into browser cache and prints `ready: true`.

## Documentation Map

| Order | Document | What question it answers & when to read it |
|---|---|---|
| 1 | [wllama.go](wllama.go) | Exported types (`Config`, `Engine`, `ModelSource`, `DownloadProgress`) and `llm` contract methods |
| 2 | [js.go](js.go) | Pinned v4.0.0 `sitec` producers (`RenderJS` standalone `/wllama.js` + `ArtifactSources` `/artifacts/wllama-wasm.4.0.0.wasm`) |
| 3 | [docs/diagrams/PLACEMENT.md](docs/diagrams/PLACEMENT.md) | Where `wllama` sits in the webtyp dependency graph |
