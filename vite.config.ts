import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  root: "web",
  plugins: [react()],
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
