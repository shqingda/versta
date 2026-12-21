// Run from the repository root on macOS. No production entry point or account is modified.
import { build } from "vite";
import { execFileSync, spawn } from "node:child_process";
import { readFileSync, mkdtempSync, writeFileSync, mkdirSync, rmSync } from "node:fs";
import { resolve, join } from "node:path";
import { tmpdir } from "node:os";
import { createInterface } from "node:readline";
import { once } from "node:events";

const native = process.argv.includes("--native");
const motion = process.argv.includes("--motion");
// Both need the native driver: a page that follows a 120 Hz display, and a dark system.
const driven = native || !!process.env.VITE_MOTION_UNCAPPED || !!process.env.VERSTA_TEST_DARK;
const bench = process.argv.includes("--bench");
const dir = mkdtempSync(join(tmpdir(), "versta-errors-"));
const bin = join(dir, "VerstaErrorTest");
try {
  // Test-only reporting bridge, overlaid at compile time.
  const driver = join(dir, "native.dylib");
  if (driven) execFileSync("clang", ["-dynamiclib", "-fobjc-arc", "-framework", "Cocoa", "-framework", "WebKit", "-framework", "Carbon", "scripts/desktop-native.m", "-o", driver]);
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
  let entry = source.replace("handleClose(w, useDaemon)", "handleClose(w, true)");
  const quiet = {}; // files whose windows must neither show nor take the focus
  if (process.argv.includes("--background")) {
    if (native) throw Error("Native input needs the foreground");
    const swap = (text, from, to) => {
      if (!text.includes(from)) throw Error("Update background test overlay: " + from);
      return text.replaceAll(from, to);
    };
    const still = text => swap(swap(text, "showWhenPainted(w, w.Show)", "showWhenPainted(w, w.ShowInactive)"),
      "mygo.NewWindow(mygo.WindowOptions{", `mygo.NewWindow(mygo.WindowOptions{Opacity:${Number(process.env.VERSTA_TEST_OPACITY || .01)}, AlwaysOnTop:true, IgnoreMouseEvents:true,`);
    entry = still(swap(entry, "mygo.App.WhenReady", "mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)\nmygo.App.WhenReady"));
    quiet["cmd/versta/desktop.go"] = swap(still(readFileSync("cmd/versta/desktop.go", "utf8")), "settings.Show()\n\t\tsettings.Focus()", "settings.ShowInactive()");
    quiet["cmd/versta/window.go"] = swap(readFileSync("cmd/versta/window.go", "utf8"), "w.Show()\n\t\tw.Focus()", "w.ShowInactive()");
  }
  if (motion && process.env.VITE_MOTION_MINIMUM) {
    entry = entry.replace(/Width:\s+1240,/, "Width: 900,")
      .replace(/Height:\s+800,/, "Height: 600,")
      .replace(/StateKey:\s+"main",/, 'StateKey: "",');
  }
  writeFileSync(main, entry);
  const overlay = join(dir, "overlay.json");
  writeFileSync(overlay, JSON.stringify({ Replace: {
    ...Object.fromEntries(Object.entries(quiet).map(([path, text]) => {
      const file = join(dir, path.replaceAll("/", "_"));
      writeFileSync(file, text);
      return [resolve(path), file];
    })),
    [resolve("view/report_testbridge.go")]: report,
    [resolve("cmd/versta/main.go")]: main,
    [resolve("cmd/versta/testwindow.go")]: resolve("scripts/desktop-window.go.txt"),
  } }));
  execFileSync("go", ["build", "-overlay", overlay, "-o", bin, "./cmd/versta"], { stdio: "inherit", env: { ...process.env, PWD: process.cwd(), GOPROXY: "off" } });
  await build({
    logLevel: "error", build: { outDir: join(dir, "web"), emptyOutDir: true },
    plugins: [{ name: "desktop-test", enforce: "pre",
      transformIndexHtml(html) {
        if (!motion) return html;
        return html.replace("<head>", `<head><script>
          window.bootFrames = [];
          function watch() {
            const bone = document.querySelector(".bone");
            const css = bone && getComputedStyle(bone);
            const state = document.querySelector(".composer textarea:enabled") ? "input" :
              css && css.visibility !== "hidden" && +css.opacity > 0 && bone.offsetWidth ? "bones" : "frame";
            if (window.bootFrames.at(-1)?.[1] !== state)
              window.bootFrames.push([Math.round(performance.now()), state, getComputedStyle(document.documentElement).backgroundColor]);
            if (state !== "input") requestAnimationFrame(watch);
          }
          requestAnimationFrame(watch);
        </script>`);
      },
      transform(code, id) {
      if (motion && id === resolve("web/src/main.tsx")) {
        const delay = Number(process.env.VERSTA_BOOT_MS || 0);
        if (!code.includes("await Promise.all([page, started])")) throw Error("Update motion overlay");
        if (!Number.isFinite(delay) || delay < 0) throw Error("Invalid boot delay");
        return code.replace("await Promise.all([page, started])", `await Promise.all([page, started,
          new Promise(resolve => setTimeout(resolve, Math.max(0, ${delay} - performance.now())))])`) +
          '\nimport "../../scripts/desktop-motion.case.js";';
      }
      if (id === resolve("web/src/components/sidebar/SessionRow.tsx"))
        return code.replace("const two =", "globalThis.rowRenders = (globalThis.rowRenders || 0) + 1; const two =");
      if (id === resolve("web/src/state/store.ts") || (id === resolve("web/src/store.ts") && code.includes("function set(")))
        // While a motion case draws its own views, a real patch must not replace them.
        return code.replace("synchronize(set)", motion || native ? "synchronize(next => { if (!globalThis.testOwnsView) set(next); })" : "synchronize(set)") + "\nglobalThis.testView = set;";
      if (id === resolve("web/src/main.tsx")) return code + (native ? '\nimport "../../scripts/desktop-native.case.js";' : bench ? '\nimport "../../scripts/desktop-performance.case.js";' : '\nimport "../../scripts/desktop-errors.case.js";');
    } }],
  });
  // --repeat=n runs the one build n times, each with its own data unless --same-data, for checks that depend on timing.
  const runs = Number(process.argv.find(arg => arg.startsWith("--repeat="))?.slice(9) || 1);
  let failures = 0;
  for (let n = 0; n < runs; n++) {
  const home = join(dir, process.argv.includes("--same-data") ? "run" : "run" + n);
  mkdirSync(join(home, "calc"), { recursive: true });
  const started = performance.now();
  const child = spawn(bin, [], { cwd: join(home, "calc"), env: {
    ...process.env, VERSTA_TEST_DRIVER: driven ? driver : "", VERSTA_DEMO: home, VERSTA_DEMO_MODE: "offline", VERSTA_FRONTEND: join(dir, "web"),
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
  if (result !== "PASS") {
    const error = result || "Desktop test timed out or exited early (a locked or sleeping display stops the page)";
    if (runs === 1) throw new Error(error);
    failures++;
    console.log("run " + n + " failed: " + error);
    continue;
  }
  console.log(motion ? "Desktop motion PASS" : native ? "Native desktop PASS" : bench ? "Desktop benchmark PASS" : "Desktop error recovery PASS");
  }
  if (failures) throw new Error(failures + " of " + runs + " runs failed");
} finally {
  rmSync(dir, { recursive: true, force: true });
}
