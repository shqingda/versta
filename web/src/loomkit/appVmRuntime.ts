import { QuickJSFFI } from "@jitl/quickjs-wasmfile-release-sync/ffi";
import loadModule from "@jitl/quickjs-wasmfile-release-sync/emscripten-module";
import wasmURL from "@jitl/quickjs-wasmfile-release-sync/wasm?url&inline";
import { newQuickJSWASMModuleFromVariant, newVariant } from "quickjs-emscripten-core";
import { appLimits, within, type AppRequest } from "./appVmLimits";

// An inline Worker has a blob: URL. Always supply local bytes rather than
// resolving an adjacent wasm file relative to that URL in the desktop shell.
function compile() {
  if (!wasmURL.startsWith("data:") || !wasmURL.includes(";base64,")) throw Error("Missing embedded runtime");
  const binary = atob(wasmURL.slice(wasmURL.indexOf(",") + 1));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return WebAssembly.compile(bytes);
}

// Keep only compiled instructions in a warm worker. Every event gets its own
// WebAssembly instance, linear memory, QuickJS runtime and JS global object.
let compiled: Promise<WebAssembly.Module> | undefined;
async function moduleForRender() {
  const wasmModule = await (compiled ??= compile());
  const variant = newVariant({
    type: "sync",
    importFFI: async () => QuickJSFFI,
    importModuleLoader: async () => loadModule,
  }, {
    wasmModule,
    wasmMemory: new WebAssembly.Memory({ initial: 256, maximum: 256 }),
  });
  return newQuickJSWASMModuleFromVariant(variant);
}

/** No host objects, callbacks or module loader are installed on the guest runtime. */
export async function evaluateApp(request: AppRequest): Promise<string | null> {
  if (!within(request?.source, appLimits.source) || !within(request?.input, appLimits.input)) return null;
  try {
    const module = await moduleForRender();
    const vm = module.newContext();
    try {
      vm.runtime.setMemoryLimit(appLimits.heap);
      vm.runtime.setMaxStackSize(appLimits.stack);
      const deadline = performance.now() + appLimits.evaluation;
      vm.runtime.setInterruptHandler(() => performance.now() >= deadline);
      // Compile the function body inside QuickJS. User text cannot close the
      // wrapper. Capture the serializer before user code can replace it.
      const result = vm.evalCode(`(() => {
        const { state, event, inputs, project } = JSON.parse(${JSON.stringify(request.input)});
        const serialize = JSON.stringify;
        const render = Function("state", "event", "inputs", "project", ${JSON.stringify('"use strict";\n' + request.source)});
        const output = serialize(render(state, event, inputs, project));
        return typeof output === "string" && output.length <= ${appLimits.output} ? output : null;
      })()`, "app.js", { type: "global", strict: true });
      try {
        if (result.error || vm.typeof(result.value) !== "string") return null;
        const json = vm.getString(result.value);
        return within(json, appLimits.output) ? json : null;
      } finally {
        result.dispose();
      }
    } finally {
      vm.dispose();
    }
  } catch {
    return null;
  }
}
