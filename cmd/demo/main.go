//go:build !wasm

// Command demo runs a standalone local server with COOP/COEP headers serving the pinned
// wllama v4.0.0 runtime and an interactive page that registers fake WebMCP tools
// (service_catalog.specialty.create|read|update|delete) on document.modelContext.
package main

import (
	"log"
	"net/http"
	"os"

	"webtyp.com/wllama"
)

func main() {
	addr := os.Getenv("DEMO_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8095"
	}

	scripts := (&wllama.Engine{}).RenderJS()
	wasmBytes, err := os.ReadFile("assets/wllama.wasm")
	if err != nil {
		log.Fatalf("read assets/wllama.wasm (run from webtyp/wllama root): %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc(wllama.ScriptPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write([]byte(scripts[0].Content))
	})
	mux.HandleFunc(wllama.WasmPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/wasm")
		_, _ = w.Write(wasmBytes)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(demoHTML))
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Required for multi-threaded WASM (SharedArrayBuffer) in wllama v4.
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		mux.ServeHTTP(w, r)
	})

	log.Printf("wllama v%s demo listening on http://%s", wllama.Version, addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}

const demoHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>webtyp/wllama demo (WebMCP + GGUF)</title>
<style>
  body { font-family: system-ui, sans-serif; max-width: 820px; margin: 24px auto; padding: 0 16px; color: #1f2937; }
  .row { display: flex; gap: 8px; margin: 12px 0; }
  input, select, button { font-size: 14px; padding: 8px 10px; }
  input[type=text] { flex: 1; }
  pre { background: #f3f4f6; padding: 12px; border-radius: 8px; overflow: auto; max-height: 360px; }
  .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; background: #e5e7eb; font-size: 12px; }
</style>
</head>
<body>
<h1>webtyp/wllama v4.0.0 — Demo WebMCP</h1>
<p>Registra herramientas falsas en <code>document.modelContext</code> (<code>service_catalog.specialty.create|read|update|delete</code>) y ejecuta <code>createSystemOne</code> + <code>createChatCompletion</code> (<code>json_schema</code>, sin pensamiento).</p>

<div class="row">
  <span id="gpu" class="badge">WebGPU: comprobando…</span>
  <span id="tools-count" class="badge">Herramientas: 0</span>
</div>

<div class="row">
  <input id="model-url" type="text" value="https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf" />
  <button id="load-btn">Cargar modelo</button>
</div>
<div id="progress"></div>

<div class="row">
  <input id="prompt" type="text" placeholder="Ej: Cambia el color de Pediatría a verde" value="Cambia el color de Pediatría a verde" />
  <button id="ask-btn" disabled>Enviar</button>
</div>

<pre id="log"></pre>

<script type="module">
import { Wllama } from '/wllama.js';

// Minimal WebMCP polyfill for standalone demo (D12 seam).
if (!document.modelContext) {
  const registry = new Map();
  const target = new EventTarget();
  document.modelContext = {
    registerTool(tool, opts) {
      registry.set(tool.name, tool);
      target.dispatchEvent(new Event('toolchange'));
      if (opts?.signal) {
        opts.signal.addEventListener('abort', () => {
          registry.delete(tool.name);
          target.dispatchEvent(new Event('toolchange'));
        });
      }
    },
    getTools() { return Array.from(registry.values()); },
    async executeTool(name, input) {
      const t = registry.get(name);
      if (!t) throw new Error('Tool not found: ' + name);
      return await t.execute(input);
    },
    addEventListener: target.addEventListener.bind(target),
  };
}

const specialties = [
  { id: 'sp1', name: 'Pediatría', code: 'pe', color: 'azul' },
  { id: 'sp2', name: 'Nutrición', code: 'nu', color: 'amarillo' },
];

const fakeTools = [
  {
    name: 'service_catalog.specialty.read',
    description: 'List or search specialties.',
    annotations: { readOnlyHint: true, consequentialHint: false },
    inputSchema: { type: 'object', properties: { search: { type: 'string' } } },
    execute: async ({ search }) => specialties.filter(s => !search || s.name.toLowerCase().includes(search.toLowerCase())),
  },
  {
    name: 'service_catalog.specialty.create',
    description: 'Create a new specialty with name, code, and optional color.',
    annotations: { readOnlyHint: false, consequentialHint: false },
    inputSchema: { type: 'object', properties: { name: { type: 'string' }, code: { type: 'string' }, color: { type: 'string' } }, required: ['name', 'code'] },
    execute: async (input) => {
      const rec = { id: 'sp' + (specialties.length + 1), ...input };
      specialties.push(rec);
      return rec;
    },
  },
  {
    name: 'service_catalog.specialty.update',
    description: 'Update an existing specialty (name, code, or color) identified by which.',
    annotations: { readOnlyHint: false, consequentialHint: false },
    inputSchema: { type: 'object', properties: { which: { type: 'string' }, name: { type: 'string' }, color: { type: 'string' } }, required: ['which'] },
    execute: async ({ which, ...patch }) => {
      const hit = specialties.find(s => s.name.toLowerCase().includes((which || '').toLowerCase()));
      if (!hit) return { error: 'not found' };
      Object.assign(hit, patch);
      return hit;
    },
  },
  {
    name: 'service_catalog.specialty.delete',
    description: 'Delete a specialty identified by which.',
    annotations: { readOnlyHint: false, consequentialHint: true },
    inputSchema: { type: 'object', properties: { which: { type: 'string' } }, required: ['which'] },
    execute: async ({ which }) => {
      const idx = specialties.findIndex(s => s.name.toLowerCase().includes((which || '').toLowerCase()));
      if (idx < 0) return { error: 'not found' };
      return specialties.splice(idx, 1)[0];
    },
  },
];

for (const t of fakeTools) document.modelContext.registerTool(t);
document.getElementById('tools-count').textContent = 'Herramientas: ' + document.modelContext.getTools().length;

const logEl = document.getElementById('log');
const log = (msg) => { logEl.textContent += msg + '\n'; logEl.scrollTop = logEl.scrollHeight; };

const wllama = new Wllama({ default: '/artifacts/wllama-wasm.4.0.0.wasm' });
document.getElementById('gpu').textContent = 'WebGPU: ' + (wllama.isSupportWebGPU() ? 'sí' : 'no (CPU WASM)');

document.getElementById('load-btn').onclick = async () => {
  const url = document.getElementById('model-url').value.trim();
  log('Cargando ' + url + ' ...');
  const t0 = performance.now();
  await wllama.loadModelFromUrl(url, {
    useCache: true,
    reasoning: false,
    n_ctx: 4096,
    progressCallback: ({ loaded, total }) => {
      const pct = total ? ((loaded / total) * 100).toFixed(1) : '?';
      document.getElementById('progress').textContent = 'Descarga: ' + pct + '% (' + (loaded / 1e6).toFixed(1) + ' MB)';
    },
  });
  log('Modelo listo en ' + ((performance.now() - t0) / 1000).toFixed(1) + ' s');
  document.getElementById('ask-btn').disabled = false;
};

document.getElementById('ask-btn').onclick = async () => {
  const text = document.getElementById('prompt').value.trim();
  const tools = document.modelContext.getTools();
  const criteria = {};
  tools.forEach((t, i) => { criteria[String(i)] = t.name + ': ' + t.description; });

  const t0 = performance.now();
  const dec = await wllama.createSystemOne({
    state: text,
    questions: { q: { type: 'choice', instructions: 'Select the matching tool for this user request.', criteria } },
  });
  const ans = dec.answers.q;
  const chosen = tools[Number(ans.choice)];
  log('[Decide ' + (performance.now() - t0).toFixed(0) + ' ms] ' + chosen.name + ' (conf=' + ans.confidence.toFixed(2) + ')');

  const t1 = performance.now();
  const gen = await wllama.createChatCompletion({
    messages: [
      { role: 'system', content: 'Return only JSON arguments for tool ' + chosen.name + '.' },
      { role: 'user', content: text },
    ],
    response_format: { type: 'json_schema', json_schema: { name: 'args', schema: chosen.inputSchema, strict: true } },
    chat_template_kwargs: { enable_thinking: false },
    max_tokens: 128,
  });
  const argsText = gen.choices[0].message.content;
  log('[Args ' + (performance.now() - t1).toFixed(0) + ' ms] ' + argsText);

  if (chosen.annotations?.consequentialHint) {
    if (!confirm('¿Confirmas ejecutar ' + chosen.name + ' con ' + argsText + '?')) {
      log('Cancelado por la persona.');
      return;
    }
  }
  const res = await document.modelContext.executeTool(chosen.name, JSON.parse(argsText));
  log('[Result] ' + JSON.stringify(res));
};
</script>
</body>
</html>
`
