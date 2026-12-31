// Headless Chrome, private CDP pipe, no browser profile or desktop bridge.
import { spawn } from "node:child_process";
import { once } from "node:events";
import { readFileSync, writeFileSync } from "node:fs";
import { createServer } from "vite";
import { exercise, scenes } from "./screens.mjs";

const out = process.argv[2];
const batch = Number(process.argv[4]);
if (!process.env.HOME?.startsWith("/tmp/versta-s6.") || process.env.OGMA_OFFLINE !== "1")
  throw Error("Use scripts/verify-s6.sh");
const labels = readFileSync(process.env.HOME + "/s6-labels.json", "utf8");
const server = await createServer({
  server: { host: "127.0.0.1", port: 0, strictPort: false, hmr: false, watch: null },
  cacheDir: process.env.HOME + "/vite",
  plugins: [
    {
      name: "s6-offline",
      enforce: "pre",
      transform(code, id) {
        if (id.endsWith("/web/src/state/store.ts"))
          return (
            code.replace(
              "set(fromView((await load()).default));",
              `
        const v = (await load()).default;
        const q = new URLSearchParams(location.search);
        Object.assign(v.app,{language:q.get("lang"),windowTheme:"system",textSize:q.get("size"),reduceMotion:q.has("size")});
        if(v.inspector?.browser) Object.assign(v.inspector.browser,{tab:0,tabs:[{id:1,url:"https://fixture.invalid/",title:"Offline"}],url:"https://fixture.invalid/",err:"Offline"});
        const l=(${labels})[v.app.language];
        window.imageWarning=l.image;
        if(v.composer) Object.assign(v.composer,{commands:l.commands,placeholder:l.placeholder});
        if(v.current?.start){v.current.start=l.start;v.current.title=l.title}
        for (const tab of v.inspector?.tabs ?? []) if (tab.kind === "changes") tab.name = l.tabs[0];
        if(v.palette)v.palette=l.palette;
        if(v.settings) Object.assign(v.settings,l.settings,{
          accounts:[{id:"fixture",name:"Fixture",detail:"offline",active:true,quota:-1}],
          engines:[{id:"fixture",name:"Fixture",found:true,enabled:false,path:"/offline/fixture"}]
        });
        set(fromView(v));`,
            ) + "\nwindow.updateView = change => { const v = structuredClone(state); change(v); set(v) }"
          );
        if (id.endsWith("/web/src/mygo.ts"))
          return (
            code +
            `
        window.calls = [];
        for (const key of Object.keys(Versta)) Versta[key] = async (...args) => {
          window.calls.push([key, ...args]);
          if (key === "automationForm") return {cwd:"/work",name:"S6",prompt:"fixture",engine:"",model:"",effort:"",mode:"ask",agents:[{id:"",name:"Fixture",models:[],efforts:[]}],trigger:{repeat:"daily",at:"09:00"}};
          if(key==="systemFonts")return [{id:"mono",name:"Mono",fixed:true}];
          if (key === "nextRun") return "09:00";
          if (key === "searchFiles") return ["src/test.ts", "src/文件.ts"];
          return [];
        };`
          );
      },
    },
  ],
});
await server.listen();
const origin = server.resolvedUrls.local[0];
function fixtureURL(view, pane, language, small = false) {
  const query = new URLSearchParams({ lang: language });
  if (small) query.set("size", "large");
  let scene;
  if (pane) {
    // The other settings panes are populated by exercise() before the audit.
    const base = ["terminal", "browser"].includes(pane) ? "general" : pane;
    scene = "settings-" + base;
    query.set("window", "settings");
  } else if (view === "new") scene = "fresh";
  else if (view === "automations") scene = view;
  if (scene) query.set("scene", (language === "en" ? "en-" : "") + scene);
  else query.set("view", view);
  return origin + "?" + query;
}

if (process.argv[3] === "webkit") {
  // The Chromium run additionally exercises CDP-only input and visual variants.
  const names = new Set(["model", "history", "queue", "mention", "find", "chat", "child",
    "question", "approval", "terminal", "browser", "settings-general", "settings-ext", "pr-merge"]);
  const cases = ["zh-Hans", "en"].flatMap((language) =>
    scenes.filter(([name]) => names.has(name)).map(([name, view, pane]) => ({
      name, language, pane: pane || "", url: fixtureURL(view, pane, language),
    })),
  );
  const script = `
    const exercise = ${exercise};
    for (let n = 0; n < 100; n++) {
      if (window.updateView && document.querySelector(".win:not(.boot-main), .pcol")) break;
      await new Promise(r => setTimeout(r, 40));
    }
    const opts = { name, pane, language, small: false };
    const audit = await exercise({...opts, action: "prepare"});
    if (audit.overflow.length || audit.unnamed.length)
      throw Error(JSON.stringify([audit.overflow, audit.unnamed]));
    if (name === "child" && !document.body.innerText.includes("go test ./..."))
      throw Error("missing subagent progress");
    await exercise({...opts, action: "keys"});
    return true;`;
  try {
    const workers = 4;
    const codes = await Promise.all(Array.from({ length: workers }, async (_, index) => {
      const child = spawn(process.env.HOME + "/webkit", [], { stdio: ["pipe", "inherit", "inherit"] });
      const batch = cases.filter((_, i) => i % workers === index);
      child.stdin.end(JSON.stringify({ cases: batch, script }));
      const [code] = await once(child, "exit");
      return code ?? 1;
    }));
    process.exitCode = Math.max(...codes);
  } finally {
    await server.close();
  }
  process.exit(process.exitCode);
}
const browser = spawn(
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  [
    "--headless=new",
    "--no-first-run",
    "--no-default-browser-check",
    "--use-mock-keychain",
    "--password-store=basic",
    "--disable-background-networking",
    "--disable-component-update",
    "--disable-extensions",
    "--disable-sync",
    "--disable-default-apps",
    "--disable-breakpad",
    "--disable-gpu",
    "--remote-debugging-pipe",
    "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
    "--user-data-dir=" + process.env.HOME + "/profile",
  ],
  { stdio: ["ignore", "ignore", "ignore", "pipe", "pipe"] },
);
const exited = once(browser, "exit");
let closed = false;
exited.then(() => {
  closed = true;
  for (const handle of pending.values()) handle({ error: { message: "Chrome exited" } });
  pending.clear();
});
let serial = 0,
  sessionId,
  buffer = "";
const pending = new Map(),
  failures = [],
  report = [];
function cdp(method, params = {}) {
  if (closed) throw Error("Chrome exited");
  const id = ++serial;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(Error("Timeout " + method)), 20000);
    pending.set(id, (msg) => {
      clearTimeout(timer);
      msg.error ? reject(Error(msg.error.message)) : resolve(msg.result);
    });
    browser.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + "\0");
  });
}
browser.stdio[4].setEncoding("utf8").on("data", (chunk) => {
  const parts = (buffer + chunk).split("\0");
  buffer = parts.pop();
  for (const part of parts) {
    const msg = JSON.parse(part);
    // The stub host never acknowledges drafts. Only dismiss the local fixture's navigation guard.
    if (!closed && msg.method === "Page.javascriptDialogOpening" &&
        msg.params.type === "beforeunload" && msg.params.url.startsWith(origin))
      void cdp("Page.handleJavaScriptDialog", { accept: true });
    if (!closed && msg.method === "Fetch.requestPaused") {
      const { requestId, request } = msg.params;
      if (request.url.startsWith(origin)) void cdp("Fetch.continueRequest", { requestId });
      else {
        failures.push("Blocked non-fixture request");
        void cdp("Fetch.failRequest", { requestId, errorReason: "BlockedByClient" });
      }
    }
    if (msg.method === "Runtime.exceptionThrown") {
      const e = msg.params.exceptionDetails;
      failures.push(e.exception?.description ?? e.text);
    }
    pending.get(msg.id)?.(msg);
    pending.delete(msg.id);
  }
});
async function evaluate(expression) {
  const r = await cdp("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
  if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
}
try {
  const { targetId } = await cdp("Target.createTarget", { url: "about:blank" });
  ({ sessionId } = await cdp("Target.attachToTarget", { targetId, flatten: true }));
  await cdp("Page.enable");
  await cdp("Runtime.enable");
  await cdp("Fetch.enable", { patterns: [{ urlPattern: "http://*" }, { urlPattern: "https://*" }] });
  await cdp("Network.enable");
  await cdp("Network.setBlockedURLs", { urls: ["https://*", "wss://*", "ftp://*"] });
  const fixture = async (name, settings, lang, small) => {
    await cdp("Page.navigate", { url: fixtureURL(name, settings, lang, small) });
    for (let i = 0; i < 65; i++) {
      await new Promise((resolve) => setTimeout(resolve, 40));
      if (
        await evaluate(
          '!!window.updateView && !!document.querySelector(".win:not(.boot-main), .pcol") && !document.querySelector(".boot-main")',
        )
      )
        return;
    }
    throw Error("No page: " + (await evaluate("document.body.innerText.slice(0,120)")));
  };
  for (const [name, view, pane] of scenes.slice(batch, batch + 8)) {
    for (const [theme, language] of [
      ["light", "zh-Hans"],
      ["dark", "en"],
      ["light", "en"],
      ["dark", "zh-Hans"],
    ].slice(0, process.argv[3] === "quick" ? 1 : 4)) {
      const small = theme === "dark";
      const [width, height] = small ? (pane ? [760, 520] : [900, 600]) : pane ? [940, 680] : [1160, 760];
      const tag = name + "-" + theme + "-" + language;
      try {
        await cdp("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
        await cdp("Emulation.setEmulatedMedia", {
          features: [
            { name: "prefers-color-scheme", value: theme },
            { name: "prefers-reduced-motion", value: small ? "reduce" : "no-preference" },
          ],
        });
        await fixture(view, pane, language, small);
        const run = (action) =>
          evaluate(`(${exercise})(${JSON.stringify({ name, pane, language, small, action })})`);
        const audit = await run("prepare");
        if (audit.overflow.length || audit.unnamed.length)
          failures.push(tag + " " + JSON.stringify([audit.overflow, audit.unnamed]));
        const shot = await cdp("Page.captureScreenshot");
        writeFileSync(out + "/" + tag + ".png", Buffer.from(shot.data, "base64"));
        if (name === "history") {
          await cdp("Input.imeSetComposition", { text: "拼音", selectionStart: 2, selectionEnd: 2 });
          if (
            !(await evaluate(
              'document.querySelector(".composer textarea").value.endsWith("拼音") && !calls.some(([k])=>k==="submit")',
            ))
          )
            throw Error("composition");
          await cdp("Input.insertText", { text: "拼音" });
        }
        if (name === "commit") {
          const point = await evaluate(`(() => {
            const icon = document.querySelector(".idiff .dl.a2 button.n svg");
            const r = icon.getBoundingClientRect();
            return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
          })()`);
          await cdp("Input.dispatchMouseEvent", { type: "mouseMoved", x: point.x + 60, y: point.y });
          await evaluate("new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))");
          if (!await evaluate('getComputedStyle(document.querySelector(".idiff .dl.a2 button.n svg")).opacity === "1"'))
            throw Error("missing hover plus");
          for (const type of ["mousePressed", "mouseReleased"])
            await cdp("Input.dispatchMouseEvent", { type, ...point, button: "left", clickCount: 1 });
          await evaluate("new Promise(r => requestAnimationFrame(r))");
          if (!await evaluate('document.activeElement.matches(".idiff .tf")')) throw Error("plus click");
          await cdp("Input.dispatchKeyEvent", { type: "rawKeyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
          await cdp("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
        }
        if (name === "composer-expanded") {
          await cdp("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, text: "\r" });
          await cdp("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13 });
        }
        await run("keys");
        await cdp("Input.dispatchKeyEvent", {
          type: "rawKeyDown",
          key: "Tab",
          code: "Tab",
          windowsVirtualKeyCode: 9,
        });
        await cdp("Input.dispatchKeyEvent", { type: "keyUp", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9 });
        const focus = await evaluate("document.activeElement.tagName");
        report.push({ tag, ...audit, focus });
      } catch (e) {
        console.error(tag, e.message.slice(0, 220));
        failures.push(tag + " " + e.message);
      }
    }
    console.log(name, report.length, failures.length);
  }
} finally {
  browser.kill();
  await exited;
  await server.close();
  writeFileSync(out + "/report-" + batch + ".json", JSON.stringify({ report, failures }, null, 2));
  console.log(out);
}
if (failures.length) process.exitCode = 1;
