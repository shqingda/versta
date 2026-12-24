// Long work in the real window, told what to do from outside: each command is a
// line of JSON in the control folder ({id, op, ...}), answered by "METRIC REPLY".
// Every minute it says how the window feels: how long a key takes to show, and
// the longest time the page did not answer.
import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { getState } from "../web/src/store";

const report = bind("Versta.ReportTest", value => [value]);
const driver = bind("Versta.WindowTest", value => [value]);
const next = bind("Versta.NextTest", () => []);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const $ = q => document.querySelector(q);
const say = (what, value) => report("METRIC " + what + " " + JSON.stringify(value));
const setValue = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set;

/** painted resolves once what changed is on the screen; null while the window is hidden. */
const painted = () => new Promise(resolve => {
  const timer = setTimeout(() => resolve(null), 1500);
  requestAnimationFrame(() => { const c = new MessageChannel(); c.port1.onmessage = () => { clearTimeout(timer); resolve(performance.now()); }; c.port2.postMessage(0); });
});
async function type(text) {
  const area = $(".composer textarea:enabled");
  if (!area) return [];
  // Work is the page's own share, which counts also where nothing is drawn.
  const before = area.value, took = [], work = [];
  for (let i = 1; i <= text.length; i++) {
    const start = performance.now();
    setValue.call(area, before + text.slice(0, i));
    area.dispatchEvent(new Event("input", { bubbles: true }));
    await Promise.resolve();
    area.getBoundingClientRect();
    work.push(performance.now() - start);
    const end = await painted();
    if (end !== null) took.push(end - start);
    else if (i > 4) break;
    await wait(30);
  }
  setValue.call(area, before);
  area.dispatchEvent(new Event("input", { bubbles: true }));
  return Object.assign(took, { work });
}
const at = (list, p) => list.length ? +[...list].sort((a, b) => a - b)[Math.min(list.length - 1, Math.floor(list.length * p))].toFixed(1) : null;

function state() {
  const s = getState(), items = s.items.order.map(id => s.items.byId[id]);
  const texts = items.filter(x => x.kind === "agent_message");
  return {
    sid: s.current?.id, title: s.current?.title, busy: s.composer.busy, state: s.current?.state, status: s.current?.turnStatus,
    connection: s.app.connection, items: items.length, asks: (s.permissions.order ? s.permissions.order.map(id => s.permissions.byId[id]) : s.permissions).map(p => ({ id: p.id, title: p.title, question: p.question, options: p.options.map(o => o.id ?? o.optionId) })),
    queued: s.composer.queued.map(q => q.text.slice(0, 60)), draft: $(".composer textarea")?.value.slice(0, 80),
    task: s.composer.task, context: s.current?.usage, notices: items.filter(x => x.kind === "notice").slice(-3).map(x => x.text),
    errors: items.filter(x => x.error).slice(-2).map(x => x.error), last: texts.at(-1)?.text?.slice(-700), rows: s.sessions.order.map(id => { const r = s.sessions.byId[id]; return [id, r.title, r.state]; }).slice(0, 6),
  };
}

const ops = {
  state,
  call: c => Versta[c.name](...(c.args ?? [])),
  window: c => driver(c.action),
  snap: async c => { await driver(`snap ${c.which ?? 0} ${c.name}`); await wait(300); },
  click: c => { const el = [...document.querySelectorAll(c.q)].find(e => !c.text || e.textContent.includes(c.text)); if (!el) throw Error("nothing to click"); el.click(); },
  text: c => [...document.querySelectorAll(c.q)].map(e => e.innerText).slice(0, c.max ?? 5),
  type: async c => { const took = await type(c.text); return { p50: at(took, .5), p95: at(took, .95), max: at(took, 1), work: at(took.work ?? [], .95), shown: !document.hidden }; },
  draft: c => { const area = $(".composer textarea"); setValue.call(area, c.text); area.dispatchEvent(new Event("input", { bubbles: true })); },
  /** open says how long another session takes to show, and where it is scrolled. */
  open: async c => {
    const start = performance.now();
    await Versta.openSession(c.sid);
    while (getState().current?.id !== c.sid || !getState().items.order.length || !$(".scroll[role=region]")) {
      if (performance.now() - start > 10000) throw Error("not opened");
      await wait(5);
    }
    await painted();
    const took = performance.now() - start, el = $(".scroll[role=region]");
    await wait(400);
    return { ms: Math.round(took), fromBottom: Math.round(el.scrollHeight - el.clientHeight - el.scrollTop) };
  },
  /** stop says how long until the window shows the turn stopped. */
  stop: async () => {
    const start = performance.now();
    await Versta.cancel(getState().current.id);
    while (getState().composer.busy) {
      if (performance.now() - start > 15000) throw Error("still busy");
      await wait(5);
    }
    await painted();
    return { ms: Math.round(performance.now() - start) };
  },
  /** scroll goes up through the session and back, and says the longest frame. */
  scroll: async () => {
    const el = $(".scroll[role=region]");
    let last = performance.now(), most = 0;
    for (let i = 0; i < 40; i++) {
      el.scrollTop = i < 20 ? el.scrollHeight * (1 - i / 20) : el.scrollHeight * (i - 19) / 20;
      const now = await painted();
      if (now === null) return null;
      most = Math.max(most, now - last);
      last = now;
    }
    el.scrollTop = el.scrollHeight;
    return { maxFrame: Math.round(most), height: el.scrollHeight };
  },
};

async function run() {
  if (location.search.includes("window=settings")) return;
  for (const start = performance.now(); !$(".composer textarea:enabled");) {
    if (performance.now() - start > 20000) throw Error("no composer");
    await wait(50);
  }
  await report("READY");
  let gap = 0, beat = performance.now();
  let hidden = false;
  // The system slows the timers of a window that is not showing.
  setInterval(() => { const now = performance.now(); if (!hidden && !document.hidden) gap = Math.max(gap, now - beat - 50); hidden = document.hidden; beat = now; }, 50);
  (async () => {
    for (;;) {
      await wait(60000);
      const stalled = Math.round(gap);
      gap = 0;
      const took = await type("检查打字是否跟手");
      const s = getState();
      await say("MINUTE", { typing: [at(took, .5), at(took, .95), at(took, 1)], work: at(took.work ?? [], .95), shown: !document.hidden, stall: stalled, busy: s.composer.busy, items: s.items.order.length, nodes: document.querySelectorAll("*").length, used: s.current?.usage?.used });
    }
  })();
  for (;;) {
    const line = await next();
    if (!line) { await wait(150); continue; }
    const c = JSON.parse(line);
    if (c.op === "end") return;
    try { await say("REPLY " + c.id, (await ops[c.op](c)) ?? "ok"); }
    catch (e) { await say("REPLY " + c.id, { failed: String(e?.message ?? e) }); }
  }
}
run().then(() => location.search.includes("window=settings") ? undefined : report("PASS"), e => report(String(e)));
