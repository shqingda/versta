import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  root: "web",
  plugins: [react()],
  worker: {
    plugins: () => [{
      name: "inline-quickjs-wasm",
      enforce: "pre",
      transform(code, id) {
        // appVmRuntime supplies the bytes. Ignore only Emscripten's unused fallback URL.
        if (id.endsWith("/@jitl/quickjs-wasmfile-release-sync/dist/emscripten-module.browser.mjs"))
          return code.replace('new URL("emscripten-module.wasm"', 'new URL(/* @vite-ignore */ "emscripten-module.wasm"');
      },
    }],
  },
  resolve: { dedupe: ["react", "react-dom", "marked"] },
  build: { outDir: "dist", emptyOutDir: true },
  server: {
    // The app loads this address during `mygo dev` (devUrl in mygo.config.ts).
    port: 5173,
    strictPort: true,
    watch: { ignored: ["**/.mygo/**", "**/build/**"] },
  },
  test: { include: ["src/**/*.test.{ts,tsx}", "../packages/ui/src/**/*.test.{ts,tsx}"] },
});
