import { flushSync } from "react-dom";
import { bind } from "mygo-runtime";
import { getState } from "../web/src/store";
import { Versta } from "../web/src/mygo";

const report = bind("Versta.ReportTest", value => [value]);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const ping = bind("Versta.WindowTest", action => [action]);
let suspended = false;
async function frame() {
  if (suspended) {
    await ping("status");
    return performance.now();
  }
  return new Promise(resolve => {
    const id = requestAnimationFrame(time => { clearTimeout(timer); resolve(time); });
    const timer = setTimeout(() => {
      cancelAnimationFrame(id);
      suspended = true;
      resolve(performance.now());
    }, 500);
  });
}
async function run() {
  while (!document.querySelector(".composer textarea:enabled")) {
    if (performance.now() > 10000) throw Error("composer unavailable " + getState()?.app.connection);
    await wait(20);
  }
  await report("READY");
  // The first enabled control can precede React's passive store
  // subscription. Inject the fixture only after the initial commit settles.
  await wait(500);
  const base = getState();
  Versta.setDraft = async () => {};
  const ids = Array.from({length: 10000}, (_, i) => "m" + i);
  const byId = Object.fromEntries(ids.map(id => [id, {id, kind:"notice", text:id}]));
  const items = { order:ids, byId, structureRev:1 };
  flushSync(() => globalThis.testView({...base, items}));
  const el = document.querySelector(".scroll[role=region]");
  const input = document.querySelector(".composer textarea");
  const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set;
  if (!el || !input) throw Error("10,000-row fixture was not mounted");
  const metrics = { input: [], commit: [], layout: [], scrollFrame: [] };
  await report("METRIC visibility " + document.visibilityState);
  let previous = await frame();
  for (let i = 0; i < 120; i++) {
    const start = performance.now();
    flushSync(() => {
      setter.call(input, "草稿 " + i);
      input.dispatchEvent(new Event("input", { bubbles:true }));
    });
    const entered = performance.now();
    const row = el.querySelector(".notice")?.textContent?.split(" ")[0] ?? "m9999";
    const next = { ...items, byId: { ...byId, [row]: { ...byId[row], text:row + " stream " + i } } };
    const prepared = performance.now();
    flushSync(() => globalThis.testView({...base, items:next}));
    const committed = performance.now();
    el.scrollTop = el.scrollHeight - el.clientHeight - i * 72;
    void el.offsetHeight;
    const laidOut = performance.now();
    const now = await frame();
    if (i >= 20) {
      metrics.input.push(entered - start);
      metrics.commit.push(committed - prepared);
      metrics.layout.push(laidOut - committed);
      metrics.scrollFrame.push(now - previous);
    }
    previous = now;
  }
  if (suspended) { delete metrics.scrollFrame; await report("METRIC animation frames suspended"); }
  if (!suspended) {
    const periods = metrics.scrollFrame;
    const median = [...periods].sort((a, b) => a - b)[49];
    const stalls = periods.filter((x, i) => x > 2 * median && periods[i-1] > 2 * median).length;
    await report("METRIC consecutive stalls " + stalls);
  }
  for (const [name, values] of Object.entries(metrics)) {
    values.sort((a,b) => a-b);
    await report("METRIC " + name + " " + [49,94,98,99].map(i => values[i].toFixed(2)).join("/"));
  }
  await wait(3000);
  const end = performance.now() + Number(import.meta.env.VITE_VERSTA_SOAK_MS || 0);
  let count = 0;
  while (performance.now() < end) {
    el.scrollTop = (++count * 3919) % el.scrollHeight;
    await wait(50);
  }
  await report("METRIC scroll cycles " + count);
}
run().then(() => report("PASS"), error => report(String(error)));
