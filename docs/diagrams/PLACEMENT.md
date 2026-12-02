# Placement — `webtyp/wllama`

This diagram shows what `webtyp/wllama` imports, who imports it, and which target (browser vs server) uses each file. Verified against `go.mod` on 2026-12-02.

```mermaid
flowchart TD
    App["app web/browser/main.go<br/>(composition root · browser)"]
    Wllama["webtyp/wllama<br/>(browser runtime + !wasm asset server)"]
    LLM["webtyp/llm<br/>(Decider, Client, TokenCounter · isomorphic)"]
    JSON["webtyp/json + model<br/>(codec · isomorphic)"]
    Await["webtyp/await<br/>(Promise bridge · wasm only)"]
    JS["webtyp/js<br/>(Script emission · !wasm only)"]
    ContextFmt["webtyp/context + fmt<br/>(isomorphic)"]

    App --> Wllama
    Wllama --> LLM
    Wllama --> JSON
    Wllama --> Await
    Wllama --> JS
    Wllama --> ContextFmt
```

1. `wllama.go` and `codec.go` are isomorphic and depend only on `llm`, `json`, `model`, `context`, and `fmt`.
2. `engine_wasm.go` (`//go:build wasm`) uses `syscall/js` and `webtyp/await` to drive the vendored `/wllama.js` module.
3. `js.go` (`//go:build !wasm`) declares the `sitec` producer `(*Engine).RenderJS()` and exposes `WasmBytes()` with zero `net/http` imports, so the 10.8 MB WASM binary never enters the browser JS bundle and the app's own server controls all HTTP headers and security policies.
4. Neither `agent`, `components/assistantpanel`, nor `layout` ever imports `wllama`.
