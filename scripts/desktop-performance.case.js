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
// One reply that grows the same way each time, below a long conversation: how
// long the page takes to draw each piece, and how many frames come late.
async function stream(base) {
  const section = i => `## Step ${i}\n\nThe **parser** reads \`token_${i}\` first, then 逐个检查每一项的结果。\n\n` +
    "```go\nfunc step" + i + "(in []byte) error {\n\treturn check(in, " + i + ")\n}\n```\n\n" +
    "| Case | Time |\n| --- | --- |\n" + Array.from({length: 4}, (_, n) => `| case ${n} | ${n * i} ms |\n`).join("") + "\n- one\n- two\n\n";
  const reply = Array.from({length: 24}, (_, i) => section(i)).join("");
  const ids = Array.from({length: 300}, (_, i) => "s" + i);
  const byId = Object.fromEntries(ids.map((id, i) => [id, i % 2 ? {id, kind:"agent_message", text:section(i)} : {id, kind:"user_message", text:"Question " + i}]));
  const rows = {order: [...ids, "live"], structureRev: 2};
  const show = text => flushSync(() => globalThis.testView({...base, items: {...rows, byId: {...byId, live: {id:"live", kind:"agent_message", text, streaming:true}}}}));
  show("");
  await wait(500);
  const draws = [], gaps = [], size = Math.ceil(reply.length / 300);
  let last = await frame();
  for (let n = size; n - size < reply.length; n += size) {
    const start = performance.now();
    show(reply.slice(0, n));
    void document.body.offsetHeight;
    draws.push(performance.now() - start);
    const now = await frame();
    gaps.push(now - last);
    last = now;
  }
  const at = (list, p) => [...list].sort((a, b) => a - b)[Math.min(list.length - 1, Math.floor(list.length * p))].toFixed(2);
  await report("METRIC stream draw " + [.5, .95, .99, 1].map(p => at(draws, p)).join("/"));
  const early = draws.slice(20, 80), late = draws.slice(-60);
  await report("METRIC stream draw early/late " + at(early, .5) + "/" + at(late, .5));
  if (suspended) return;
  const beat = +at(gaps, .5);
  await report("METRIC stream frame " + [.5, .95, .99, 1].map(p => at(gaps, p)).join("/") + " late " + gaps.filter(x => x > 1.5 * beat).length + " of " + gaps.length);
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
  const metrics = { input: [], inputFrame: [], commit: [], layout: [], scrollFrame: [] };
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
      // Include the concurrent stream update and layout up to the next frame.
      metrics.inputFrame.push(performance.now() - start);
      metrics.commit.push(committed - prepared);
      metrics.layout.push(laidOut - committed);
      metrics.scrollFrame.push(now - previous);
    }
    previous = now;
  }
  if (suspended) { delete metrics.inputFrame; delete metrics.scrollFrame; await report("METRIC animation frames suspended"); }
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
  await stream(base);
  await wait(3000);
  const ms = Number(import.meta.env.VITE_VERSTA_SOAK_MS || 0);
  if (!ms) return;
  // Restore exactly the same idle transcript at each end. Reuse the same
  // 10,000 rows so increasing history size cannot mask a detached-view leak.
  const idle = async () => {
    flushSync(() => globalThis.testView({ ...base, items }));
    el.scrollTop = el.scrollHeight;
    await wait(5000);
    await report("METRIC idle sample");
  };
  await idle();
  const end = performance.now() + ms;
  let count = 0;
  while (performance.now() < end) {
    const tag = "m9999";
    const live = { id: tag, kind: "agent_message", streaming: true, text: "Checking " + (++count) };
    flushSync(() => globalThis.testView({ ...base, items: { ...items, byId: { ...byId, [tag]: live } } }));
    el.scrollTop = count % 100 < 20 ? el.scrollHeight : count * 3919 % el.scrollHeight;
    await wait(50);
  }
  await idle();
  await report("METRIC scroll cycles " + count);
}
run().then(() => report("PASS"), error => report(String(error)));
