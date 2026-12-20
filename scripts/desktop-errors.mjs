// Run from the repository root on macOS. No production entry point or account is modified.
import { build } from "vite";
import { execFileSync, spawn } from "node:child_process";
import { readFileSync, mkdtempSync, writeFileSync, mkdirSync, rmSync } from "node:fs";
import { resolve, join } from "node:path";
import { tmpdir } from "node:os";
import { createInterface } from "node:readline";
import { once } from "node:events";

const native = process.argv.includes("--native");
const bench = process.argv.includes("--bench");
const dir = mkdtempSync(join(tmpdir(), "versta-errors-"));
const bin = join(dir, "VerstaErrorTest");
try {
  mkdirSync(join(dir, "calc"));
  // Test-only reporting bridge, overlaid at compile time.
  const driver = join(dir, "native.dylib");
  if (native) execFileSync("clang", ["-dynamiclib", "-fobjc-arc", "-framework", "Cocoa", "-framework", "WebKit", "-framework", "Carbon", "scripts/desktop-native.m", "-o", driver]);
  const report = join(dir, "report.go");
  writeFileSync(report, `package view
var TestWindow func(string) bool
var TestMarshal func(View) float64
func (*Versta) WindowTest(action string) bool { return TestWindow(action) }
func (v *Versta) MarshalTest() float64 { return TestMarshal(v.Snapshot()) }
func (*Versta) ReportTest(s string) { println("VERSTA_TEST", s) }
`);
  const main = join(dir, "main.go");
  const source = readFileSync("cmd/versta/main.go", "utf8");
  if (!source.includes("handleClose(w, useDaemon)")) throw Error("Update desktop test overlay");
  writeFileSync(main, source.replace("handleClose(w, useDaemon)", "handleClose(w, true)"));
  const overlay = join(dir, "overlay.json");
  writeFileSync(overlay, JSON.stringify({ Replace: {
    [resolve("view/report_testbridge.go")]: report,
    [resolve("cmd/versta/main.go")]: main,
    [resolve("cmd/versta/testwindow.go")]: resolve("scripts/desktop-window.go.txt"),
  } }));
  execFileSync("go", ["build", "-overlay", overlay, "-o", bin, "./cmd/versta"], { stdio: "inherit", env: { ...process.env, PWD: process.cwd(), GOPROXY: "off" } });
  await build({
    logLevel: "error", build: { outDir: join(dir, "web"), emptyOutDir: true },
    plugins: [{ name: "desktop-test", enforce: "pre", transform(code, id) {
      if (id === resolve("web/src/components/sidebar/SessionRow.tsx"))
        return code.replace("const two =", "globalThis.rowRenders = (globalThis.rowRenders || 0) + 1; const two =");
      if (id === resolve("web/src/state/store.ts") || (id === resolve("web/src/store.ts") && code.includes("function set(")))
        return code + "\nglobalThis.testView = set;";
      if (id === resolve("web/src/main.tsx")) return code + (native ? '\nimport "../../scripts/desktop-native.case.js";' : bench ? '\nimport "../../scripts/desktop-performance.case.js";' : '\nimport "../../scripts/desktop-errors.case.js";');
    } }],
  });
  const started = performance.now();
  const child = spawn(bin, [], { cwd: join(dir, "calc"), env: {
    ...process.env, VERSTA_TEST_DRIVER: native ? driver : "", VERSTA_DEMO: dir, VERSTA_DEMO_MODE: "offline", VERSTA_FRONTEND: join(dir, "web"),
    VERSTA_DEMO_FIXTURE: resolve("ogma/testdata/fixture.mjs"),
  } });
  const samples = [];
  const sample = setInterval(() => {
    try {
      const stats = execFileSync("ps", ["-o", "%cpu=,rss=", "-p", String(child.pid)], { encoding: "utf8" });
      samples.push(stats.trim().split(/\s+/).map(Number));
    } catch { /* exiting */ }
  }, 500);
  let result;
  const timeout = setTimeout(() => child.kill("SIGKILL"), 120000 + Number(process.env.VITE_VERSTA_SOAK_MS || 0));
  const exit = once(child, "exit");
  for await (const line of createInterface({ input: child.stderr })) {
    if (!line.startsWith("VERSTA_TEST ")) continue;
    if (line.endsWith(" READY")) {
      console.log("composer ready ms", Math.round(performance.now() - started));
      continue;
    }
    if (line.includes(" METRIC ")) { console.log(line); continue; }
    result = line.slice(12);
    child.kill("SIGTERM");
  }
  await exit;
  clearInterval(sample);
  clearTimeout(timeout);
  console.log("host CPU %, RSS KiB", JSON.stringify(samples));
  if (result !== "PASS") throw new Error(result || "Desktop test timed out or exited early");
  console.log(native ? "Native desktop PASS" : bench ? "Desktop benchmark PASS" : "Desktop error recovery PASS");
} finally {
  rmSync(dir, { recursive: true, force: true });
}
