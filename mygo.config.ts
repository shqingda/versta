import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Versta",
  slug: "versta",
  identifier: "com.shqingda.versta",
  version: "0.1.0",
  copyright: "© 2026 Qingda Shang",
  main: "./cmd/versta",
  out: "build",

  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "web/dist",
  bindings: "web/src/mygo.ts",

  macos: {
    minimumSystemVersion: "13.0",
    infoPlist: { LSApplicationCategoryType: "public.app-category.developer-tools" },
  },
  updates: {
    publicKey: "TRLJA+/611JIjHwoz9R0DWsIdhtWCqcbwCOG9ITf6Q0=",
    github: "shqingda/versta",
    privateKey: "~/Library/Application Support/mygo/update-keys/mygo-update.key",
  },
  i18n: { dir: "locales", source: "zh-Hans" },
});
