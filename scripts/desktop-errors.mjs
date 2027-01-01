// Run from the repository root on macOS. No production entry point or account is modified.
import { randomUUID } from "node:crypto";
import { crc32, deflateSync } from "node:zlib";
import { build } from "vite";
import { execFileSync, spawn } from "node:child_process";
import { readFileSync, mkdtempSync, writeFileSync, mkdirSync, rmSync } from "node:fs";
import { resolve, join } from "node:path";
import { tmpdir } from "node:os";
import { createInterface } from "node:readline";
import { once } from "node:events";

const native = process.argv.includes("--native");
const motion = process.argv.includes("--motion");
// A dark system needs the native driver too.
const preview = process.argv.includes("--preview");
// Long work, told what to do through VERSTA_TEST_CONTROL, a folder. VERSTA_TEST_HOME
// keeps its data, and with VERSTA_TEST_REAL the user's own agents do the work.
const marathon = process.argv.includes("--marathon");
// What the app costs at rest, at work and closed: CPU, wakeups and power by `top`.
const energy = process.argv.includes("--energy");
const control = process.env.VERSTA_TEST_CONTROL;
if (marathon && !control) throw Error("set VERSTA_TEST_CONTROL to a folder for its commands");
const driven = native || energy || preview || marathon || !!process.env.VERSTA_TEST_DARK;
const bench = process.argv.includes("--bench");
const journey = process.argv.includes("--journey");
const checkpoint = process.argv.includes("--checkpoint");
if ((journey || checkpoint) && (process.env.VERSTA_TEST_HOME || process.env.VERSTA_TEST_REAL ||
    driven || motion || bench || journey && checkpoint))
  throw Error("Journey and checkpoint tests each require an isolated offline profile");
const sameData = !journey && process.argv.includes("--same-data");
const scenario = journey ? "journey" : native ? "native" : energy ? "energy" : marathon ? "marathon" :
  preview ? "preview" : bench ? "performance" : "errors";
const soak = bench && Number(process.env.VITE_VERSTA_SOAK_MS) > 0;
const dir = mkdtempSync(join(tmpdir(), "versta-errors-"));
const bin = join(dir, "VerstaErrorTest");
try {
  // Test-only reporting bridge, overlaid at compile time.
  const driver = join(dir, "native.dylib");
  if (driven) execFileSync("clang", ["-dynamiclib", "-fobjc-arc", "-framework", "Cocoa", "-framework", "WebKit", "-framework", "Carbon", "scripts/desktop-native.m", "-o", driver]);
  const report = join(dir, "report.go");
  writeFileSync(report, `package view
import "os"
var TestWindow func(string) bool
var TestMarshal func(View) float64
func (*Versta) WindowTest(action string) bool { return TestWindow(action) }
func (v *Versta) MarshalTest() float64 { return TestMarshal(v.Snapshot()) }
func (*Versta) NextTest() string {
	name := os.Getenv("VERSTA_TEST_CONTROL") + "/next"
	b, err := os.ReadFile(name)
	if err != nil { return "" }
	os.Remove(name)
	return string(b)
}
func (*Versta) ReportTest(s string) { println("VERSTA_TEST", s) }
`);
  const main = join(dir, "main.go");
  const source = readFileSync("cmd/versta/main.go", "utf8");
  if (!source.includes("inBackgroundMode.Store(useDaemon)")) throw Error("Update desktop test overlay");
  let entry = source.replace("inBackgroundMode.Store(useDaemon)", "inBackgroundMode.Store(true)");
  const quiet = {}; // files whose windows must neither show nor take the focus
  if (process.argv.includes("--background")) {
    if (native) throw Error("Native input needs the foreground");
    const swap = (text, from, to) => {
      if (!text.includes(from)) throw Error("Update background test overlay: " + from);
      return text.replaceAll(from, to);
    };
    const still = text => swap(swap(text, "showWhenPainted(w, w.Show,", "showWhenPainted(w, w.ShowInactive,"),
      "mygo.NewWindow(mygo.WindowOptions{", `mygo.NewWindow(mygo.WindowOptions{Opacity:${Number(process.env.VERSTA_TEST_OPACITY || .01)}, AlwaysOnTop:true, IgnoreMouseEvents:true,`);
    entry = still(swap(entry, "mygo.App.WhenReady", "mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)\nmygo.App.WhenReady"));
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
  const restorePanel = sameData && scenario === "errors" && !motion && !checkpoint;
  let resumeSession;
  const projectFixture = preview && !process.env.VERSTA_TEST_HOME;
  await build({
    define: {
      "import.meta.env.VERSTA_TEST_PANEL": JSON.stringify(restorePanel ? randomUUID().replaceAll("-", "") : ""),
      "import.meta.env.VERSTA_TEST_CHECKPOINT": JSON.stringify(checkpoint),
      "import.meta.env.VERSTA_TEST_PROJECT": JSON.stringify(projectFixture),
    },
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
        const started = "await start().catch((err: unknown) => console.error(err));";
        if (!code.includes(started)) throw Error("Update motion overlay");
        if (!Number.isFinite(delay) || delay < 0) throw Error("Invalid boot delay");
        return code.replace(started, started + `
          await new Promise(resolve => setTimeout(resolve, Math.max(0, ${delay} - performance.now())));`) +
          '\nimport "../../scripts/desktop-motion.case.js";';
      }
      if (id === resolve("web/src/components/sidebar/SessionRow.tsx"))
        return code.replace("const context =", "globalThis.rowRenders = (globalThis.rowRenders || 0) + 1; const context =");
      if (id === resolve("web/src/state/store.ts") || (id === resolve("web/src/store.ts") && code.includes("function set(")))
        // While a case draws its own views, a real patch must not replace them.
        return code.replace("synchronize(set)", motion || native || preview ? "synchronize(next => { if (!globalThis.testOwnsView) set(next); })" : "synchronize(set)") + "\nglobalThis.testView = set;";
      if (id === resolve("web/src/main.tsx")) return code + `\nimport "../../scripts/desktop-${scenario}.case.js";`;
    } }],
  });
  // --repeat=n runs the one build n times, each with its own data unless --same-data, for checks that depend on timing.
  const runs = checkpoint ? 2 : Number(process.argv.find(arg => arg.startsWith("--repeat="))?.slice(9) || 1);
  let failures = 0;
  for (let n = 0; n < runs; n++) {
  const home = process.env.VERSTA_TEST_HOME || join(dir, checkpoint || sameData ? "run" : "run" + n);
  mkdirSync(join(home, "calc"), { recursive: true });
  if (journey || projectFixture) {
    // Provide a real HEAD for the review links, only in the throwaway home.
    const git = (...args) => execFileSync("git", ["-c", "core.hooksPath=/dev/null", ...args], { cwd: join(home, "calc") });
    git("init", "-q", "-b", "main");
    if (journey) {
      writeFileSync(join(home, "calc", "queue.ts"), "export const status = 'pending'\n");
      git("add", "queue.ts");
    }
    git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "--no-gpg-sign", "-qm", "Base");
  }
  if (preview) {
    // A page that needs its scripts and the files beside it.
    mkdirSync(join(home, "calc", "design"));
    writeFileSync(join(home, "calc", "design", "index.html"), `<!doctype html><meta charset="utf-8"><title>waiting</title><link rel="stylesheet" href="look.css">
<body><header><h1>Plans</h1><p>Now at VERSION</p></header><main><button id="buy" style="width:200px;height:60px" onclick="receipt.click()">Buy now</button><input id="receipt" type="file" hidden><div id="made"></div></main><div style="height:1400px"></div><footer>End</footer><script src="/app.js"></script></body>`);
    writeFileSync(join(home, "calc", "design", "look.css"), "body{margin:0;font:16px system-ui;background:#fff;color:#222}header{padding:24px;background:#dfe8f7}main{padding:24px}footer{padding:60px;background:rgb(20, 40, 60);color:#fff}");
    writeFileSync(join(home, "calc", "design", "app.js"), `document.getElementById("made").textContent = "made by a script"; document.title = "ran " + document.querySelector("header p").textContent.split(" ").at(-1);`);
    // A page for the agent to try, with things to trip over.
    writeFileSync(join(home, "calc", "shop.html"), `<!doctype html><meta charset="utf-8"><title>Shop</title>
<style>body{margin:0;font:16px system-ui;padding:20px;background:Canvas;color:CanvasText;color-scheme:light dark}.wide{width:600px;background:#89a}label.pick{display:inline-block;padding:8px;border:1px solid}label.pick input{position:absolute;opacity:0}.pick:has(:checked){background:#456;color:#fff}.over{position:relative;width:200px;height:40px}.over i{position:absolute;inset:0;background:#c55}</style>
<h1>Shop</h1><p>Pick <b>one</b> size.</p><div class="wide">banner</div>
<form id="f"><label class="pick"><input type="radio" name="size" value="s" required>Small</label><label class="pick"><input type="radio" name="size" value="l">Large</label>
<label>Name <input name="who" required></label><select name="bean" aria-label="Bean"><option>House</option><option>Dark roast</option></select><button>Order</button></form>
<div class="over"><button id="under">Under</button><i class="lid"></i></div><button disabled>Off</button><a href="https://example.com/">Away</a>
<p id="out"></p><p hidden>secret</p><img src="missing.png" alt="Cup">
<script>f.onsubmit = e => { e.preventDefault(); const d = new FormData(f); out.textContent = "Ordered " + [d.get("size"), d.get("who"), d.get("bean")].join(", "); console.error("late", { code: 7 }); };
document.cookie = "a=1"; out.textContent = "ready";</script>`);
    // A wide picture: a gray PNG of 1600×400.
    const chunk = (name, data) => {
      const body = Buffer.concat([Buffer.from(name), data]), out = Buffer.alloc(body.length + 8);
      out.writeUInt32BE(data.length); body.copy(out, 4); out.writeUInt32BE(crc32(body), body.length + 4);
      return out;
    };
    const size = Buffer.alloc(13); size.writeUInt32BE(1600); size.writeUInt32BE(400, 4); size[8] = 8;
    writeFileSync(join(home, "calc", "wide.png"), Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"),
      chunk("IHDR", size), chunk("IDAT", deflateSync(Buffer.alloc(1601 * 400, 120))), chunk("IEND", Buffer.alloc(0))]));
    writeFileSync(join(home, "calc", "still.html"), `<style>body{margin:0;font:16px system-ui}footer{background:rgb(20, 40, 60);height:200px}</style><body><div style="height:1600px">Top</div><footer>End</footer></body>`);
  }
  let fixture = resolve("ogma/testdata/fixture.mjs");
  if (preview) {
    // Pictures take more context than the fixture has, and are kept to look at.
    const shots = process.env.VERSTA_TEST_SHOTS, keep = shots ? `import { writeFileSync } from "node:fs";
globalThis.pictured = (said, images) => { for (const i of images) writeFileSync(${JSON.stringify(resolve(shots))} + "/agent-" + (said.includes("dark") ? "dark" : "light") + ".jpg", Buffer.from(i.data, "base64")); };\n` : "";
    writeFileSync(join(home, "fixture.mjs"), keep + readFileSync(fixture, "utf8").replace("contextWindow: 32000", "contextWindow: 200000"));
    fixture = join(home, "fixture.mjs");
  }
  if (checkpoint && n === 1) {
    if (!resumeSession) throw Error("No saved interactive reply");
    writeFileSync(join(home, "next"), resumeSession);
  }
  const known = new Set(marathon || energy || soak ? execFileSync("ps", ["-axo", "pid=,comm="], { encoding: "utf8" })
    .split("\n").filter(line => line.includes("com.apple.WebKit")).map(line => line.trim().split(/\s+/)[0]) : []);
  const started = performance.now();
  const child = spawn(bin, [], { cwd: join(home, "calc"), env: {
    ...process.env, VERSTA_TEST_CONTROL: checkpoint ? home : control, VERSTA_TEST_DRIVER: driven ? driver : "", VERSTA_DEMO: home, VERSTA_DEMO_MODE: process.env.VERSTA_TEST_REAL ? "real" : "offline", VERSTA_FRONTEND: join(dir, "web"),
    VERSTA_DEMO_FIXTURE: process.env.VERSTA_TEST_REAL ? "" : fixture,
  } });
  // All that runs for the window: its own processes, the agents', and the
  // web processes that came with it.
  const family = () => {
    const rows = execFileSync("ps", ["-axo", "pid=,ppid=,rss=,%cpu=,comm="], { encoding: "utf8" }).trim().split("\n").map(l => l.trim().split(/\s+/));
    const ours = new Set([String(child.pid)]);
    for (const [pid, , , , ...name] of rows) if (name.join(" ").startsWith(bin)) ours.add(pid);
    for (let n = 0; n !== ours.size;) { n = ours.size; for (const [pid, parent] of rows) if (ours.has(parent)) ours.add(pid); }
    return { rows, ours };
  };
  // Pin the WebKit processes at startup so later windows don't enter this run.
  const webPids = new Set();
  const snapshot = phase => {
    const { rows, ours } = family();
    const rssKiB = { host: 0, children: 0 };
    for (const [pid, , rss, , ...name] of rows) {
      const role = name.join(" ").match(/com\.apple\.WebKit\.(\w+)$/)?.[1];
      if (phase === "ready" && role && !known.has(pid)) webPids.add(pid);
      const key = pid === String(child.pid) ? "host" : ours.has(pid) ? "children" : webPids.has(pid) ? role : null;
      if (key) rssKiB[key] = (rssKiB[key] || 0) + Number(rss);
    }
    console.log(new Date().toISOString(), "RSS", JSON.stringify({
      phase, elapsedMs: Math.round(performance.now() - started), rssKiB,
    }));
  };
  const monitor = soak && setInterval(() => snapshot("active"), 30000);
  const spent = what => {
    const { rows, ours } = family();
    const web = rows.filter(([pid, , , , ...name]) => name.join(" ").includes("com.apple.WebKit") && !known.has(pid)).map(r => r[0]);
    const top = spawn("top", ["-l", "2", "-s", "8", "-stats", "pid,cpu,idlew,power,command"]);
    let text = "";
    top.stdout.on("data", b => { text += b; });
    top.on("exit", () => {
      const sum = {};
      for (const line of text.slice(text.lastIndexOf("PID ")).split("\n").slice(1)) {
        const [pid, cpu, wakeups, power, ...name] = line.trim().split(/\s+/);
        if (!ours.has(pid) && !web.includes(pid)) continue;
        const of = sum[web.includes(pid) ? name.join(" ").slice(0, 24) : ours.has(pid) && name.join(" ").startsWith("versta") ? "app" : name.join(" ")] ??= { cpu: 0, wakeupsPerSecond: 0, power: 0 };
        of.cpu += parseFloat(cpu); of.wakeupsPerSecond += parseInt(wakeups) / 8; of.power += parseFloat(power);
      }
      console.log("ENERGY", what, JSON.stringify(sum, (_, v) => typeof v === "number" ? +v.toFixed(1) : v));
    });
  };
  const all = marathon && setInterval(() => {
    const { rows, ours } = family();
    const sum = { app: 0, web: 0, agents: 0, cpu: 0, processes: 0 };
    for (const [pid, , rss, cpu, ...name] of rows) {
      const web = name.join(" ").includes("com.apple.WebKit") && !known.has(pid);
      if (!web && !ours.has(pid)) continue;
      sum[web ? "web" : name.join(" ").startsWith(bin) ? "app" : "agents"] += rss / 1024;
      sum.cpu += Number(cpu);
      sum.processes++;
    }
    console.log(new Date().toISOString(), "MEMORY", JSON.stringify(sum, (_, v) => typeof v === "number" ? Math.round(v) : v));
  }, 15000);
  const samples = [], idle = [];
  const sample = setInterval(() => {
    try {
      const stats = execFileSync("ps", ["-o", "%cpu=,rss=", "-p", String(child.pid)], { encoding: "utf8" });
      samples.push(stats.trim().split(/\s+/).map(Number));
    } catch { /* exiting */ }
  }, 500);
  let result, panelValue;
  const timeout = setTimeout(() => child.kill("SIGKILL"), (energy ? 240000 : 120000) + Number(process.env.VITE_VERSTA_SOAK_MS || 0));
  const exit = once(child, "exit");
  for await (const line of createInterface({ input: child.stderr })) {
    if (!line.startsWith("VERSTA_TEST ")) continue;
    if (line.endsWith(" READY")) {
      if (soak) snapshot("ready");
      console.log("composer ready ms", Math.round(performance.now() - started));
      continue;
    }
    if (line.includes(" METRIC checkpoint saved ")) resumeSession = line.split(" ").at(-1);
    if (line.includes(" METRIC panel initial ")) panelValue = line.split(" ").at(-1);
    if (line.endsWith(" METRIC idle sample")) {
      if (soak) snapshot(idle.length ? "end" : "start");
      const batch = samples.slice(-6).map(([, rss]) => rss).sort((a, b) => a - b);
      if (!batch.length) throw Error("no host memory samples");
      idle.push(batch[Math.floor(batch.length / 2)]);
      if (idle.length === 2) console.log("METRIC idle host RSS KiB", idle.join("/"), "growth %", (100 * (idle[1] / idle[0] - 1)).toFixed(2));
    }
    if (line.includes(" METRIC ENERGY ")) { spent(line.split(" ENERGY ")[1]); continue; }
    if (line.includes(" METRIC ")) { console.log(...(marathon ? [new Date().toISOString()] : []), line); continue; }
    result = line.slice(12);
    child.kill("SIGTERM");
  }
  await exit;
  clearInterval(sample);
  clearInterval(all);
  clearInterval(monitor);
  clearTimeout(timeout);
  if (!marathon) console.log("host CPU %, RSS KiB", JSON.stringify(samples.slice(-120)));
  if (restorePanel && result === "PASS" && panelValue !== (n ? "6" : "1"))
    result = "panel choice did not persist across launch " + n + ": " + panelValue;
  if (result !== "PASS") {
    const error = result || "Desktop test timed out or exited early (a locked or sleeping display stops the page)";
    if (runs === 1 || checkpoint) throw new Error(error);
    failures++;
    console.log("run " + n + " failed: " + error);
    continue;
  }
  console.log(journey ? "Desktop journey PASS" : checkpoint ? "Desktop checkpoint PASS" : motion ? "Desktop motion PASS" : native ? "Native desktop PASS" : energy ? "Desktop energy PASS" : marathon ? "Desktop marathon PASS" : preview ? "Desktop preview PASS" : bench ? "Desktop benchmark PASS" : "Desktop error recovery PASS");
  }
  if (failures) throw new Error(failures + " of " + runs + " runs failed");
} finally {
  rmSync(dir, { recursive: true, force: true });
}
