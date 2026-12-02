//go:build !wasm

package wllama

import (
	"strings"
	"testing"

	"webtyp.com/context"
	"webtyp.com/llm"
)

type fakeBackend struct {
	webgpu          bool
	lastSystemOne   string
	lastChatPayload string
	systemOneReply  string
	chatReply       string
	closed          bool
}

func (f *fakeBackend) load(_ *context.Context, cfg Config) error {
	if cfg.OnProgress != nil {
		cfg.OnProgress(DownloadProgress{LoadedBytes: 512, TotalBytes: 1024})
		cfg.OnProgress(DownloadProgress{LoadedBytes: 1024, TotalBytes: 1024})
	}
	return nil
}

func (f *fakeBackend) systemOne(_ *context.Context, payloadJSON string) (string, error) {
	f.lastSystemOne = payloadJSON
	return f.systemOneReply, nil
}

func (f *fakeBackend) chatCompletion(_ *context.Context, payloadJSON string) (string, error) {
	f.lastChatPayload = payloadJSON
	return f.chatReply, nil
}

func (f *fakeBackend) usesWebGPU() bool { return f.webgpu }

func (f *fakeBackend) close() error {
	f.closed = true
	return nil
}

func TestNewEngine_Validation(t *testing.T) {
	if _, err := NewEngine(Config{}); err != ErrModelURLRequired {
		t.Fatalf("expected ErrModelURLRequired, got %v", err)
	}
	eng, err := NewEngine(Config{Model: ModelSource{URL: "https://example.com/model.gguf"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Ready() {
		t.Fatal("engine must not be ready before Load")
	}
	if _, err := eng.Decide(context.Background(), llm.Question{Text: "pick", Options: []string{"a", "b"}}); err != ErrNotLoaded {
		t.Fatalf("expected ErrNotLoaded, got %v", err)
	}
	if _, err := eng.Generate(context.Background(), llm.Request{}); err != ErrNotLoaded {
		t.Fatalf("expected ErrNotLoaded, got %v", err)
	}
}

func TestEngine_Decide(t *testing.T) {
	var progressEvents int
	eng, err := NewEngine(Config{
		Model: ModelSource{URL: "https://example.com/qwen.gguf"},
		OnProgress: func(p DownloadProgress) {
			progressEvents++
		},
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	fb := &fakeBackend{
		webgpu:         true,
		systemOneReply: `{"model":"qwen","answers":{"q":{"type":"choice","choice":"1","confidence":0.92,"probabilities":{"0":0.05,"1":0.92,"2":0.03}}}}`,
	}
	eng.backend = fb

	if err := eng.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !eng.Ready() || !eng.UsesWebGPU() {
		t.Fatal("expected engine ready with WebGPU")
	}
	if progressEvents != 2 {
		t.Fatalf("expected 2 progress events, got %d", progressEvents)
	}

	dec, err := eng.Decide(context.Background(), llm.Question{
		Context: "Cambia el color de Pediatría a verde",
		Text:    "Which tool matches?",
		Options: []string{"create", "update", "delete"},
	})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if dec.Choice != 1 {
		t.Fatalf("want choice 1, got %d", dec.Choice)
	}
	if dec.Confidence < 0.919 || dec.Confidence > 0.921 {
		t.Fatalf("want confidence ~0.92, got %v", dec.Confidence)
	}
	if len(dec.Probs) != 3 || dec.Probs[1] < 0.919 || dec.Probs[1] > 0.921 {
		t.Fatalf("unexpected probs: %#v", dec.Probs)
	}
	if !strings.Contains(fb.lastSystemOne, `"type":"choice"`) || !strings.Contains(fb.lastSystemOne, `"1":"update"`) {
		t.Fatalf("unexpected systemOne payload: %s", fb.lastSystemOne)
	}

	if _, err := eng.Decide(context.Background(), llm.Question{Text: "bad", Options: []string{"only-one"}}); err != ErrQuestionOptions {
		t.Fatalf("expected ErrQuestionOptions, got %v", err)
	}
}

func TestEngine_GenerateWithResponseSchema(t *testing.T) {
	eng, err := NewEngine(Config{Model: ModelSource{URL: "https://example.com/qwen.gguf"}})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	fb := &fakeBackend{
		chatReply: `{"id":"1","object":"chat.completion","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{\"which\":\"Pediatría\",\"tone\":\"verde\"}"}}],"usage":{"prompt_tokens":42,"completion_tokens":11}}`,
	}
	eng.backend = fb
	if err := eng.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}

	resp, err := eng.Generate(context.Background(), llm.Request{
		System:          "Extract arguments as JSON.",
		Messages:        []llm.Message{{Role: llm.RoleUser, Content: "Cambia el color de Pediatría a verde"}},
		ResponseSchema:  `{"type":"object","properties":{"which":{"type":"string"},"tone":{"type":"string"}},"required":["which","tone"]}`,
		MaxOutputTokens: 128,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.StopReason != llm.StopEndTurn {
		t.Fatalf("want StopEndTurn, got %s", resp.StopReason)
	}
	if resp.Text != `{"which":"Pediatría","tone":"verde"}` {
		t.Fatalf("unexpected text: %q", resp.Text)
	}
	if resp.Usage.InputTokens != 42 || resp.Usage.OutputTokens != 11 {
		t.Fatalf("unexpected usage: %#v", resp.Usage)
	}
	if !strings.Contains(fb.lastChatPayload, `"enable_thinking":false`) {
		t.Fatalf("missing enable_thinking:false in payload: %s", fb.lastChatPayload)
	}
	if !strings.Contains(fb.lastChatPayload, `"type":"json_schema"`) {
		t.Fatalf("missing json_schema in payload: %s", fb.lastChatPayload)
	}
}

func TestEngine_GenerateToolCalls(t *testing.T) {
	eng, err := NewEngine(Config{Model: ModelSource{URL: "https://example.com/qwen.gguf"}})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	fb := &fakeBackend{
		chatReply: `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"service_catalog.specialty.delete","arguments":"{\"which\":\"Nutrición\"}"}}]}}],"usage":{"prompt_tokens":20,"completion_tokens":8}}`,
	}
	eng.backend = fb
	if err := eng.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}

	resp, err := eng.Generate(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Borra Nutrición"}},
		Tools: []llm.ToolDef{{
			Name:        "service_catalog.specialty.delete",
			Description: "Delete specialty",
			InputSchema: `{"type":"object","properties":{"which":{"type":"string"}}}`,
		}},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.StopReason != llm.StopToolUse || len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %#v", resp)
	}
	if resp.ToolCalls[0].Name != "service_catalog.specialty.delete" {
		t.Fatalf("unexpected tool name: %q", resp.ToolCalls[0].Name)
	}
	if err := eng.Close(); err != nil || !fb.closed || eng.Ready() {
		t.Fatalf("Close failed: err=%v closed=%v ready=%v", err, fb.closed, eng.Ready())
	}
}

func TestRenderJSAndArtifactSources(t *testing.T) {
	scripts := (&Engine{}).RenderJS()
	if len(scripts) != 1 || scripts[0].Name != "wllama.js" || !scripts[0].Module || len(scripts[0].Content) < 10000 {
		t.Fatalf("unexpected vendored scripts: %d", len(scripts))
	}
	srcs := (&Engine{}).ArtifactSources()
	if len(srcs) != 1 || srcs[0].ID != WasmArtifactID || srcs[0].Version != Version || srcs[0].File != "assets/wllama.wasm" {
		t.Fatalf("unexpected ArtifactSources: %#v", srcs)
	}
}
