import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { getState } from "../web/src/store";
import { fromView } from "../web/src/state/snapshot";

const report = bind("Versta.ReportTest", value => [value]);
const driver = bind("Versta.WindowTest", value => [value]);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(check, label) {
  const start = performance.now();
  while (performance.now() - start < 8000) {
    if (await check()) return;
    await wait(60);
  }
  throw Error(label);
}
async function run() {
  await until(() => document.querySelector(".composer textarea:enabled"), "no composer");
  await report("READY");
  const errors = [];
  async function test(name, check) {
    try {
      await check();
      await report("METRIC " + name + " PASS");
    } catch (err) {
      errors.push(name + " " + err);
      await report("METRIC " + errors.at(-1));
    }
  }
  const activate = async () => {
    await driver("activate");
    await until(() => driver("active"), "window not active");
    await wait(80);
  };
  await test("pinyin", async () => {
    await activate();
    const area = document.querySelector(".composer textarea");
    area.focus();
    const rect = area.getBoundingClientRect();
    const point = (rect.left + 10) + " " + (rect.top + 8);
    await until(() => document.hasFocus() && document.activeElement === area, "composer not focused");
    await driver("mouse 1 " + point);
    await driver("mouse 2 " + point);
    await wait(350);
    let started = 0, ended = 0, sends = 0, toggled = false;
    const trace = [];
    for (const type of ["keydown", "compositionstart", "compositionend", "input"])
      area.addEventListener(type, e => trace.push(type === "keydown" ? [e.key, e.keyCode, e.isComposing].join(":") : type), true);
    Versta.submit = Versta.steer = async () => { sends++; };
    area.addEventListener("compositionstart", e => { if (e.isTrusted) started++; });
    area.addEventListener("compositionend", e => { if (e.isTrusted) ended++; });
    try {
      if (!await driver("pinyin")) throw Error("input source unavailable");
      await until(() => driver("selected"), "input source not selected");
      await activate();
      const type = async keys => {
        for (const key of keys) {
          if (!await driver(key)) {
            await activate();
            if (!await driver(key)) throw Error("focus lost");
          }
          await wait(20);
        }
      };
      // Plain letters mean the input method is in direct input, not that
      // composition is broken. Switch it to Chinese once, then require marked text.
      const tap = async () => {
        if (!await driver("shift down")) throw Error("focus lost");
        await wait(60);
        if (!await driver("shift up")) throw Error("focus lost");
        await wait(200);
      };
      for (const recover of [null, "reselect", "shift"]) {
        if (recover) {
          Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(area, "");
          area.dispatchEvent(new Event("input", { bubbles: true }));
          await until(() => !area.value, "direct input not cleared");
          if (recover === "reselect") {
            await driver("ascii");
            await until(async () => !await driver("selected"), "layout not selected");
            await wait(200);
            await driver("reselect");
            await until(() => driver("selected"), "input source not selected");
            await wait(300);
          } else {
            await tap();
            toggled = true;
          }
        }
        await type("n");
        await until(() => started || area.value, "key not received");
        await report("METRIC " + (recover ?? "initial") + (started ? " composing" : " direct input"));
        if (started) break;
      }
      await until(() => started > 0, "no marked text " + area.value.length);
      await type("ihao");
      await wait(200);
      await driver(" ");
      await until(() => ended && area.value.includes("你好"), "candidate not committed");
      await driver("n");
      await until(() => started === 2, "second composition missing");
      await driver("\r");
      await until(() => ended === 2, "Return did not finish composition");
      if (sends || !area.value.startsWith("你好")) throw Error("IME sent a message");
      await report("METRIC confirmed " + [started, ended, sends]);
      // Composing while the composer moves to the bottom: the marked text,
      // its confirmation and the input element all outlive the move.
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(area, "");
      area.dispatchEvent(new Event("input", { bubbles: true }));
      await wait(100);
      const base = getState();
      if (!base.current?.start) throw Error("no first send to test");
      globalThis.testOwnsView = true;
      const top = () => document.querySelector(".dock").getBoundingClientRect().top;
      const from = top();
      const { items } = fromView({ sessions: [], projects: [], permissions: [], changes: [], automations: [], items: [{ id: "m", kind: "user_message", text: "m" }] });
      globalThis.testView({ ...base, current: { ...base.current, start: undefined }, items });
      await driver("n");
      while (started < 3 && top() < from + 300) await wait(5);
      if (started !== 3) throw Error("no composition while moving");
      const during = top();
      await type("ihao");
      await wait(500);
      const to = top();
      await driver(" ");
      await until(() => ended === 3 && area.value.includes("你好"), "composition lost while moving " + area.value);
      if (area !== document.querySelector(".composer textarea") || document.activeElement !== area || sends) throw Error("input lost while moving");
      await report("METRIC composed while moving " + [from, during, to].map(Math.round));
      if (during > to - 1) throw Error("composition began after the move");
      globalThis.testView(base);
      globalThis.testOwnsView = false;
      await wait(400);
      await report("METRIC trace " + trace.join(" "));
    } catch (err) {
      await report("METRIC " + err + " " + [started, ended, sends]);
      await report("METRIC trace " + trace.join(" "));
      throw err;
    } finally {
      if (toggled) {
        await activate();
        await driver("shift down");
        await wait(60);
        await driver("shift up");
      }
      await driver("restore");
      await until(() => driver("restored"), "input source not restored");
    }
  });
  await test("divider", async () => {
    await activate();
    const panel = document.querySelector(".sb");
    const divider = document.querySelector(".divider.left");
    let downs = 0;
    divider.addEventListener("pointerdown", e => { if (e.isTrusted) downs++; });
    for (const delta of [32, -18, 10]) {
      await activate();
      const r = divider.getBoundingClientRect();
      const x = r.left + r.width / 2, y = r.top + r.height / 2;
      const width = panel.offsetWidth;
      const mouse = (type, dx) => driver("mouse " + type + " " + (x + dx) + " " + y);
      if (!await mouse(1, 0)) throw Error("mouse inactive");
      try {
        await until(() => document.documentElement.dataset.dragging, "no capture " + downs);
      } catch (error) {
        await mouse(2, 0);
        throw error;
      }
      await mouse(6, delta / 2);
      await mouse(6, delta);
      await mouse(2, delta);
      await until(() => !document.documentElement.dataset.dragging && getState().app.sidebarWidth === width + delta, "width not saved");
      await wait(250);
      if (panel.offsetWidth !== width + delta) throw Error("width jumped");
    }
    if (downs !== 3) throw Error("trusted drags " + downs);
  });
  await test("fullscreen", async () => {
    await activate();
    await wait(500);
    await driver("fullscreen");
    try { await until(() => driver("entered"), "not entered"); }
    finally { await driver("window state"); }
    await wait(400);
  });
  await test("fullscreen reopen", async () => {
    await driver("hide");
    await until(() => driver("status"), "not hidden");
    await driver("show");
    await until(() => driver("windowed"), "not reopened");
  });
  if (errors.length) throw Error(errors.join(", "));
}
run().then(() => report("PASS"), e => report(String(e)));
