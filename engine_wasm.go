//go:build wasm

package wllama

import (
	"syscall/js"

	"webtyp.com/await"
	"webtyp.com/context"
	"webtyp.com/fmt"
)

func defaultBackend() runtimeBackend {
	return &wasmBackend{}
}

type wasmBackend struct {
	instance js.Value
	webgpu   bool
}

func (b *wasmBackend) load(_ *context.Context, cfg Config) error {
	// Dynamically import the vendored ES module ("/wllama.js").
	importFn := js.Global().Get("Function").New("u", "return import(u)")
	mod, err := await.Promise(importFn.Invoke(cfg.ScriptURL))
	if err != nil {
		return fmt.Errf("wllama failed to import runtime script: %w", err)
	}

	wllamaCtor := mod.Get("Wllama")
	if !wllamaCtor.Truthy() {
		return fmt.Err("wllama module did not export Wllama")
	}

	paths := js.Global().Get("Object").New()
	paths.Set("default", cfg.WasmURL)

	w := wllamaCtor.New(paths)

	if fn := w.Get("isSupportWebGPU"); fn.Type() == js.TypeFunction {
		b.webgpu = w.Call("isSupportWebGPU").Bool()
	}

	params := js.Global().Get("Object").New()
	params.Set("useCache", true)
	params.Set("reasoning", false)
	params.Set("n_ctx", cfg.ContextTokens)

	var progressFn js.Func
	if cfg.OnProgress != nil {
		progressFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
			if len(args) == 0 {
				return nil
			}
			p := args[0]
			var loaded, total int64
			if v := p.Get("loaded"); v.Type() == js.TypeNumber {
				loaded = int64(v.Float())
			}
			if v := p.Get("total"); v.Type() == js.TypeNumber {
				total = int64(v.Float())
			}
			cfg.OnProgress(DownloadProgress{LoadedBytes: loaded, TotalBytes: total})
			return nil
		})
		defer progressFn.Release()
		params.Set("progressCallback", progressFn)
	}

	if _, err := await.Promise(w.Call("loadModelFromUrl", cfg.Model.URL, params)); err != nil {
		return fmt.Errf("wllama failed to load model: %w", err)
	}

	b.instance = w
	return nil
}

func (b *wasmBackend) systemOne(_ *context.Context, payloadJSON string) (string, error) {
	jsonObj := js.Global().Get("JSON")
	arg := jsonObj.Call("parse", payloadJSON)
	res, err := await.Promise(b.instance.Call("createSystemOne", arg))
	if err != nil {
		return "", fmt.Errf("wllama decision failed: %w", err)
	}
	return jsonObj.Call("stringify", res).String(), nil
}

func (b *wasmBackend) chatCompletion(_ *context.Context, payloadJSON string) (string, error) {
	jsonObj := js.Global().Get("JSON")
	arg := jsonObj.Call("parse", payloadJSON)
	res, err := await.Promise(b.instance.Call("createChatCompletion", arg))
	if err != nil {
		return "", fmt.Errf("wllama generation failed: %w", err)
	}
	return jsonObj.Call("stringify", res).String(), nil
}

func (b *wasmBackend) usesWebGPU() bool {
	return b.webgpu
}

func (b *wasmBackend) close() error {
	if !b.instance.Truthy() {
		return nil
	}
	_, err := await.Promise(b.instance.Call("exit"))
	b.instance = js.Undefined()
	return err
}
