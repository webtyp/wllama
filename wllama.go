// Package wllama wraps the pinned @wllama/wllama browser runtime (llama.cpp GGUF over WebGPU or
// CPU WASM SIMD) and implements webtyp.com/llm's Decider, Client, and TokenCounter contracts.
//
// Design: https://github.com/webtyp/docs/blob/main/BROWSER_ASSISTANT_DESIGN.md
package wllama

import (
	"webtyp.com/context"
	"webtyp.com/fmt"
	"webtyp.com/llm"
)

const (
	// Version is the pinned @wllama/wllama release vendored in assets/.
	Version = "4.0.0"
	// ScriptPath is the default URL where the vendored standalone ES module is served.
	ScriptPath = "/wllama.js"
	// WasmArtifactID is the artifacts.Source ID of the vendored wllama.wasm binary.
	WasmArtifactID = "wllama-wasm"
	// WasmPath is the default URL where sitec serves the vendored WASM artifact.
	WasmPath = "/artifacts/" + WasmArtifactID + "." + Version + ".wasm"

	defaultContextTokens = 4096
)

var (
	// ErrModelURLRequired is returned when Config.Model.URL is empty.
	ErrModelURLRequired = fmt.Err("wllama requires a model URL to download or load from cache")
	// ErrNotLoaded is returned when Decide or Generate is called before Load succeeds.
	ErrNotLoaded = fmt.Err("wllama model is not loaded yet; call Load first")
	// ErrQuestionOptions is returned when a Decide question has fewer than 2 or more than 10 options.
	ErrQuestionOptions = fmt.Err("wllama Decide requires between 2 and 10 options")
	// ErrBrowserOnly is returned when running browser inference outside WebAssembly.
	ErrBrowserOnly = fmt.Err("wllama inference runs only in the browser")
	// ErrInvalidResponse is returned when wllama returns malformed JSON.
	ErrInvalidResponse = fmt.Err("wllama returned an unreadable response")
)

// ModelSource identifies the GGUF file to download once and keep cached on the device.
type ModelSource struct {
	URL      string // URL of the GGUF file (Hugging Face in dev/lab; served by the app in production)
	CacheKey string // stable identifier in the device cache; defaults to URL when empty
}

// DownloadProgress reports how many bytes of the GGUF file have been downloaded so far.
type DownloadProgress struct {
	LoadedBytes int64
	TotalBytes  int64
}

// Config configures a browser Engine.
type Config struct {
	Model         ModelSource
	ScriptURL     string // optional; defaults to ScriptPath ("/wllama.js")
	WasmURL       string // optional; defaults to WasmPath ("/wllama.wasm")
	ContextTokens int    // optional; defaults to 4096
	OnProgress    func(DownloadProgress)
}

// runtimeBackend abstracts the JS bridge so Engine logic can be tested natively without a browser.
type runtimeBackend interface {
	load(ctx *context.Context, cfg Config) error
	systemOne(ctx *context.Context, payloadJSON string) (string, error)
	chatCompletion(ctx *context.Context, payloadJSON string) (string, error)
	usesWebGPU() bool
	close() error
}

// Engine runs one GGUF model in the browser (WebGPU when available, CPU WASM SIMD otherwise)
// and implements llm.Decider, llm.Client, and llm.TokenCounter.
//
// Example:
//
//	eng, err := wllama.NewEngine(wllama.Config{Model: wllama.ModelSource{URL: modelURL}})
type Engine struct {
	cfg     Config
	backend runtimeBackend
	loaded  bool
}

var (
	_ llm.Decider      = (*Engine)(nil)
	_ llm.Client       = (*Engine)(nil)
	_ llm.TokenCounter = (*Engine)(nil)
)

// NewEngine validates cfg and returns an Engine ready to Load.
func NewEngine(cfg Config) (*Engine, error) {
	if fmt.TrimSpace(cfg.Model.URL) == "" {
		return nil, ErrModelURLRequired
	}
	if cfg.Model.CacheKey == "" {
		cfg.Model.CacheKey = cfg.Model.URL
	}
	if cfg.ScriptURL == "" {
		cfg.ScriptURL = ScriptPath
	}
	if cfg.WasmURL == "" {
		cfg.WasmURL = WasmPath
	}
	if cfg.ContextTokens <= 0 {
		cfg.ContextTokens = defaultContextTokens
	}
	return &Engine{
		cfg:     cfg,
		backend: defaultBackend(),
	}, nil
}

// Load downloads the model once (reporting progress via Config.OnProgress), keeps it in the
// browser cache, and initializes WebGPU or CPU WASM SIMD automatically.
func (e *Engine) Load(ctx *context.Context) error {
	if e.loaded {
		return nil
	}
	if err := e.backend.load(ctx, e.cfg); err != nil {
		return err
	}
	e.loaded = true
	return nil
}

// Ready reports whether the model is loaded and ready for Decide and Generate calls.
func (e *Engine) Ready() bool {
	return e.loaded
}

// UsesWebGPU reports whether the loaded runtime is using WebGPU acceleration.
func (e *Engine) UsesWebGPU() bool {
	if !e.loaded {
		return false
	}
	return e.backend.usesWebGPU()
}

// Close unloads the model and frees browser memory.
func (e *Engine) Close() error {
	e.loaded = false
	return e.backend.close()
}

// Decide answers a closed multiple-choice question using wllama's createSystemOne API.
func (e *Engine) Decide(ctx *context.Context, q llm.Question) (llm.Decision, error) {
	if !e.loaded {
		return llm.Decision{}, ErrNotLoaded
	}
	if len(q.Options) < 2 || len(q.Options) > 10 {
		return llm.Decision{}, ErrQuestionOptions
	}
	payload, err := encodeSystemOne(q)
	if err != nil {
		return llm.Decision{}, err
	}
	raw, err := e.backend.systemOne(ctx, payload)
	if err != nil {
		return llm.Decision{}, err
	}
	return decodeSystemOne(raw, len(q.Options))
}

// Generate produces one completion using wllama's createChatCompletion API with thinking disabled
// and optional JSON Schema constraint (req.ResponseSchema).
func (e *Engine) Generate(ctx *context.Context, req llm.Request) (llm.Response, error) {
	if !e.loaded {
		return llm.Response{}, ErrNotLoaded
	}
	payload, err := encodeChatCompletion(req)
	if err != nil {
		return llm.Response{}, err
	}
	raw, err := e.backend.chatCompletion(ctx, payload)
	if err != nil {
		return llm.Response{}, err
	}
	return decodeChatCompletion(raw)
}

// CountTokens returns a synchronous token estimate for budget calculations.
func (e *Engine) CountTokens(text string) int {
	if len(text) == 0 {
		return 0
	}
	n := (len(text) + 3) / 4
	if n < 1 {
		return 1
	}
	return n
}
