import { createElement as h } from "react";
import { createRoot } from "react-dom/client";
import { ActionError } from "../web/src/components/ActionError";
import { RetryTurn } from "../web/src/components/RetryTurn";
import { ReplyBoundary } from "../web/src/components/ReplyBoundary";
import { part } from "../web/src/part";
import { getState } from "../web/src/store";
import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { messages as t } from "../web/src/locales";
const report = bind("Versta.ReportTest", value => [value]);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(read, label) {
  for (const start = performance.now(); performance.now() - start < 6000;) {
    const value = await read();
    if (value) return value;
    await wait(50);
  }
  const region = document.querySelector(".scroll[role=region]");
  throw Error([label, getState()?.items.order.length, region?.scrollTop, region?.clientHeight, region?.scrollHeight,
    document.querySelector(".loom-panel") != null, !!document.querySelector(".to-bottom")].join(" "));
}
// Use an actual recorded reply for the SQLite checkpoint, before replacing
// the bridge with the failure fixtures below. Only in the throwaway profile.
async function checkpoint() {
  const $ = selector => document.querySelector(".loom-app " + selector);
  const control = bind("Versta.NextTest", () => []);
  const id = await control();
  if (id) {
    if (getState().current.id !== id) await Versta.openSession(id);
  } else {
    const source = "const n=event.id==='step' ? state.n-2 : state.n??8;return {state:{n},view:[{type:'button',label:'Step',id:'step',disabled:n<=0}],draft:'Left '+n}";
    const reply = "\x60\x60\x60loomkit\n" + JSON.stringify({ title: "Queue", blocks: [{ type: "app", v: 1, source }] }) + "\n\x60\x60\x60";
    await Versta.submit(getState().current.id, "script " + JSON.stringify([reply]));
  }
  const launch = await until(() => !getState().composer.busy && $(".loom-app-actions button:enabled"), "no checkpoint action");
  if ($(".loom-app-content") || $(".loom-app-draft")) throw Error("checkpoint ran without a click");
  const item = Object.values(getState().items.byId).find(it => it.panelKey);
  const session = getState().current.id;
  const stored = () => Versta.readPanelState(session, item.id, item.panelKey);
  launch.focus();
  launch.click();
  await until(() => $(".loom-app-draft .sel")?.textContent === (id ? "Left 6" : "Left 8"), "wrong checkpoint");
  if (document.activeElement !== $(".loom-app-content button")) throw Error("launch lost keyboard focus");
  if (id) {
    $(".loom-app-actions .link").focus();
    $(".loom-app-actions .link").click();
    await until(async () => (await stored()) === "", "reset left saved state");
    if (document.activeElement !== $(".loom-app-actions button")) throw Error("reset lost keyboard focus");
    await report("METRIC checkpoint resumed and reset with keyboard focus");
  }
  if (!id) {
    $(".loom-app-content button").click();
    await until(async () => (await stored()) === '{"n":6}', "progress was not saved");
    await report("METRIC checkpoint saved " + session);
  }
}
async function run() {
  const windowTest = bind("Versta.WindowTest", action => [action]);
  const area = await until(() => document.querySelector(".composer textarea:enabled"), "composer unavailable");
  await report("READY");
  if (import.meta.env.VERSTA_TEST_CHECKPOINT) return checkpoint();
  function type(value) {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(area, value);
    area.dispatchEvent(new Event("input", { bubbles: true }));
  }
  // Saving the draft at each pause in typing must not move the composer.
  const box = area.closest(".composer"), top = box.getBoundingClientRect().top;
  let moved = "";
  const still = new MutationObserver(() => {
    const now = box.getBoundingClientRect().top;
    if (now !== top) moved ||= `composer moved ${now - top} while saving a draft: ${document.querySelector(".composer-banner")?.innerText}`;
  });
  still.observe(document.body, { childList: true, subtree: true });
  for (const text of ["看看", "看看 now", ""]) {
    type(text);
    await until(() => getState().composer.draft === text, "draft not saved");
    await wait(100);
  }
  still.disconnect();
  if (moved) throw Error(moved);
  const requests = [];
  Versta.submit = (_, text) => new Promise((resolve, reject) => requests.push({ text, resolve, reject }));
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host, { onCaughtError() {} });
  const button = () => host.querySelector("button");
  const dialog = () => document.querySelector('[role="alertdialog"]');
  const attempts = [];
  // A stale session must be rejected by Go itself before any rewind can be dispatched.
  const rejected = await Versta.retryTurn("nonexistent-session", 17).then(() => false, () => true);
  if (!rejected) throw Error("invalid session accepted");
  await until(() => document.querySelector(".tb-end button.err"), "Go rejection not surfaced");
  Versta.retryTurn = async (...args) => { attempts.push(args); };
  root.render(h(RetryTurn, { seq: 17 }));
  (await until(button, "retry unavailable")).click();
  await until(dialog, "retry without confirmation");
  dialog().querySelector("button").click();
  await until(() => !dialog(), "cancel failed");
  if (attempts.length) throw Error("cancel rewound the session");
  button().click();
  await until(dialog, "confirmation missing on second click");
  dialog().querySelector("button:last-child").click();
  await until(() => !dialog(), "dialog still open");
  if (attempts.length !== 1 || attempts[0][0] !== getState().current.id || attempts[0][1] !== 17) throw Error("incorrect retry target");

  root.render(h(ActionError, { message: "failure details" }));
  await until(() => button()?.title === "failure details", "missing toolbar error");
  root.render(h(ActionError, {}));
  await until(() => button()?.innerText !== "failure details", "old error still active");
  button().click();
  const detail = await until(() => document.querySelector('[role="dialog"] .failure-detail'), "missing persistent details");
  if (detail.innerText !== "failure details") throw Error("details changed on unrelated patch");
  detail.closest('[role="dialog"]').querySelector(".sbtns button:last-child").click();
  await until(() => !button(), "dismiss failed");

  let broken = true;
  function Broken() {
    if (broken) throw Error("synthetic failure");
    return "recovered";
  }
  root.render(h(ReplyBoundary, { text: "<img src=x>" }, h(Broken)));
  await until(() => host.innerText.includes("<img src=x>"), "message fallback missing");
  if (host.querySelector("img")) throw Error("unsafe fallback");
  broken = false;
  button().click();
  await until(() => host.innerText === "recovered", "local render retry failed");

  let loads = 0;
  const Lazy = part(async () => {
    if (!loads++) throw Error("chunk unavailable");
    return () => "loaded";
  });
  root.render(h(Lazy));
  (await until(button, "missing lazy load recovery")).click();
  await until(() => host.innerText === "loaded", "lazy retry failed");
  const { Sheet } = await import("@versta/ui");
  const dismissals = [];
  function sheets(n) {
    root.render(n ? h(Sheet, {onDismiss: () => { dismissals.push("outer"); sheets(0); }},
      h("button", {}, "outer"),
      n === 2 && h(Sheet, {onDismiss: () => { dismissals.push("inner"); sheets(1); }},
        h("button", {}, "inner"))) : null);
  }
  const escape = () => document.activeElement.dispatchEvent(new KeyboardEvent("keydown", {key:"Escape", bubbles:true, cancelable:true}));
  sheets(1);
  await until(() => document.activeElement.innerText === "outer", "outer focus");
  sheets(2);
  await until(() => document.activeElement.innerText === "inner", "inner focus");
  escape();
  await until(() => document.activeElement.innerText === "outer", "nested focus restoration");
  if (dismissals.join() !== "inner") throw Error("Escape closed multiple sheets");
  escape();
  await until(() => dismissals.join() === "inner,outer", "sheet cleanup");
  const { ChangedFile } = await import("../web/src/components/inspector/ChangedFile");
  host.style.cssText = "position:fixed;top:0;left:0;width:450px;z-index:200";
  let reads = 0;
  Versta.readDiff = async () => {
    if (!reads++) throw Error("broken");
    if (reads === 2) return new Promise(() => {});
  };
  const diff = (revision, note) => root.render(h(ChangedFile, {
    file: { id:"diff", path:"file.txt", diff: note ? {note} : undefined },
    scope:"session", read:revision, collapsed:false, split:false,
  }));
  diff(1, "old revision");
  await until(() => host.innerText.includes("old revision"), "old diff not rendered");
  diff(2);
  const retry = await until(() => host.querySelector(".fileblk button.link"), "missing diff retry");
  if (host.innerText.includes("old revision")) throw Error("stale diff visible");
  retry.click();
  await until(() => reads === 2, "diff retry not dispatched");
  await wait(10200);
  (await until(() => host.querySelector(".fileblk button.link"), "missing timeout retry")).click();
  await until(() => reads === 3, "timeout retry not dispatched");
  diff(2, "fresh revision");
  await until(() => host.innerText.includes("fresh revision"), "diff never recovered");
  const { Changes } = await import("../web/src/components/inspector/Changes");
  const { PanelContent } = await import("../web/src/hooks");
  const files = Array.from({ length: 82 }, (_, i) => ({ id: "f" + i, path: "src/f" + i, diff: { note: "sample" } }));
  const changes = { order: files.map(f => f.id), byId: Object.fromEntries(files.map(f => [f.id, f])) };
  function showChanges(scope, jumpRev, jumpPath) {
    const inspector = { scope, jumpRev, jumpPath, maximized: true, read: jumpRev };
    root.render(h(PanelContent.Provider, { value: { inspector, changes } }, h(Changes)));
  }
  showChanges("base", 1, "src/f79");
  await until(() => host.querySelector('.cl-row.on')?.innerText.includes("f79") &&
    host.querySelector('[data-file-id=f79] [aria-expanded=true]'), "jump across batch");
  showChanges("turn", 2, "src/f12");
  await until(() => host.querySelector('.cl-row.on')?.innerText.includes("f12") &&
    host.querySelector('[data-file-id=f12] [aria-expanded=true]'), "jump after changing scope");
  root.unmount();
  host.remove();

  type("第一条消息");
  await until(() => document.querySelector(".composer .send.ready"), "send disabled");
  area.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", isComposing: true, bubbles: true }));
  area.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", shiftKey: true, bubbles: true }));
  if (requests.length) throw Error("IME or Shift+Enter submitted");
  const send = () => document.querySelector(".composer .send").click();
  send();
  await until(() => !area.value, "input not cleared after submit");
  type("继续输入");
  requests[0].reject(Error("offline test"));
  const restore = await until(() => document.querySelector(".send-failure button.restore"), "missing rejected message recovery");
  if (area.value !== "继续输入") throw Error("overwrote newer draft");
  restore.click();
  await until(() => area.value.includes("第一条消息") && area.value.includes("继续输入"), "restore lost text");
  if (requests.length !== 1) throw Error("automatic resend");
  send();
  requests[1].reject(Error("second failure"));
  // Nothing was typed since: the text goes straight back.
  await wait(100);
  await until(() => area.value === requests[1].text, "failed to restore exact draft");
  await until(() => document.querySelector(".composer .send.ready"), "restored text cannot be sent");
  send();
  requests[2].resolve();
  await wait(500);
  if (area.value || document.querySelector(".send-failure") || requests.length !== 3) throw Error("successful submission regression");

  const marshal = bind("Versta.MarshalTest", () => []);
  const times = { serialize: [], bridge: [], snapshot: [] };
  for (let i = 0; i < 30; i++) {
    times.serialize.push(await marshal());
    const t = performance.now();
    await windowTest("status");
    times.bridge.push(performance.now() - t);
    const start = performance.now();
    await Versta.snapshot();
    times.snapshot.push(performance.now() - start);
  }
  for (const [name, samples] of Object.entries(times)) {
    samples.sort((a,b) => a - b);
    await report("METRIC " + name + " " + [14, 28, 29].map(i => samples[i].toFixed(3)).join("/"));
  }
  for (let i = 0; i < 2; i++) {
    await Versta.openSettings();
    await until(() => document.querySelector(".settings .pcol"), "settings unavailable");
    document.querySelector(".settings-head button:last-child").click();
    await until(() => !document.querySelector(".settings"), "settings did not close");
  }
  await windowTest("hide");
  await until(() => windowTest("status"), "window did not hide");
  await windowTest("show");
  await until(async () => !(await windowTest("status")), "window did not reopen");
  await report("METRIC background close/reopen");
  const base = getState();
  const saves = new Map();
  Versta.setDraft = async (id, value) => { saves.set(id, value); };
  function switchTo(id) {
    globalThis.testView({ ...base, current: { ...base.current, id },
      composer: { ...base.composer, draftFor: id, draft: saves.get(id) ?? "" } });
  }
  let resolveFiles;
  let picks = 0;
  Versta.attachFiles = id => {
    picks++;
    if (id !== base.current.id) throw Error("wrong attachment session");
    return new Promise(resolve => { resolveFiles = resolve; });
  };
  document.querySelector(".composer .plus").click();
  (await until(() => document.querySelector(".addmenu button"), "missing attachment action")).click();
  await until(() => resolveFiles, "picker not called");
  type("草稿 A");
  await wait(30);
  switchTo("test-b");
  await until(() => !area.value, "session B inherited A");
  resolveFiles(["late.txt"]);
  await wait(30);
  if (picks !== 1 || area.value) throw Error("late attachment crossed session");
  type("草稿 B");
  await wait(30);
  switchTo(base.current.id);
  await until(() => area.value === "草稿 A" && saves.get("test-b") === "草稿 B", "rapid switch lost draft");

  const rows = Array.from({length: 120}, (_, i) => ({ id: "row" + i, kind: "notice", text: "row " + i }));
  rows[119] = { id: "row119", panelKey: import.meta.env.VERSTA_TEST_PANEL || undefined, kind: "agent_message", text: "\x60\x60\x60loomkit\n" +
    JSON.stringify({ title: "Guest count", blocks: [{type: "range", label: "Guests", max: 8}] }) + "\n\x60\x60\x60" };
  const items = { order: rows.map(r => r.id), byId: Object.fromEntries(rows.map(r => [r.id, r])), structureRev: 1 };
  globalThis.testView({ ...base, items });
  const scroll = await until(() => document.querySelector('.scroll[role="region"]'), "no scroll region");
  await until(() => scroll.scrollTop > 0 && scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop < 40, "not pinned");
  await report("METRIC pinned");
  const slider = await until(() => scroll.querySelector(".loom-panel input"), "missing panel");
  if (import.meta.env.VERSTA_TEST_PANEL) await report("METRIC panel initial " + slider.value);
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(slider, "6");
  slider.dispatchEvent(new Event("input", { bubbles: true }));
  await until(() => scroll.innerText.includes("× 6"), "panel did not change");
  globalThis.testView({ ...base, items, current: { ...base.current, jumpId: "row12", jumpRequest: 100 } });
  await until(() => scroll.querySelector("[data-jump]")?.innerText.includes("row 12"), "jump lost");
  await wait(150);
  if (scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop < 40) throw Error("jump snapped back");
  if (slider.isConnected) throw Error("offscreen panel still mounted");
  document.querySelector(".to-bottom button").click();
  await until(() => scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop < 40, "return to bottom failed");
  await until(() => scroll.innerText.includes("× 6"), "panel state lost");
  scroll.querySelector(".loom-panel button").click();
  await until(() => area.value.includes("Guest count"), "selection lost");
  if (area.value.split("Guest count").length !== 2) throw Error("duplicate selection");
  await report("METRIC panel restored");
  // ⌥⌘↑ and ⌥⌘↓ must stop at each prompt once, near both ends too, where
  // none can be scrolled to the middle. Go picks the prompt; this stands in.
  const jumpPrompt = Versta.jumpPrompt, region = () => document.querySelector('.scroll[role="region"]');
  for (const count of [16, 240]) {
    const chat = Array.from({ length: count }, (_, i) => ({ id: "c" + i, kind: i % 4 ? "notice" : "user_message", text: "line " + i }));
    const list = { order: chat.map(r => r.id), byId: Object.fromEntries(chat.map(r => [r.id, r])), structureRev: 1 };
    const current = { ...base.current, id: "prompts-" + count };
    globalThis.testView({ ...base, current, items: list });
    await until(() => region().innerText.includes("line " + (count - 1)), "prompts not shown");
    let request = 1000, went;
    Versta.jumpPrompt = async (at, on, forward) => {
      let i = list.order.indexOf(at) + (forward || on ? 0 : 1);
      do i += forward ? 1 : -1; while (chat[i] && chat[i].kind !== "user_message");
      went = chat[i]?.id ?? "";
      if (went) globalThis.testView({ ...base, items: list, current: { ...current, jumpId: went, jumpRequest: ++request } });
    };
    const press = async (code) => {
      went = undefined;
      window.dispatchEvent(new KeyboardEvent("keydown", { code, metaKey: true, altKey: true, cancelable: true }));
      await until(() => went !== undefined, "no prompt asked for");
      if (went) await until(() => region().querySelector("[data-jump]")?.innerText.includes("line " + went.slice(1)), "prompt not shown");
      await wait(30);
      return went;
    };
    const steps = Math.min(count / 4, 8), last = count - 4;
    for (let i = 0; i < steps; i++) {
      const got = await press("ArrowUp");
      if (got !== "c" + (last - 4 * i)) throw Error(`prompt up ${count}/${i}: ${got}`);
    }
    for (let i = steps - 2; i >= 0; i--) {
      const got = await press("ArrowDown");
      if (got !== "c" + (last - 4 * i)) throw Error(`prompt down ${count}/${i}: ${got}`);
    }
  }
  Versta.jumpPrompt = jumpPrompt;
  globalThis.testView({ ...base, items });
  await report("METRIC prompts walked");
  // Repeat session teardown with the same IDs. A removed control must be
  // disconnected and its selection must not become another session's default.
  const panelRun = crypto.randomUUID().replaceAll("-", "").slice(0, 28);
  for (let round = 0; round < 5; round++) {
    const panels = { ...items, byId: { ...items.byId } };
    for (const [i, id] of items.order.slice(-12).entries()) {
      panels.byId[id] = { ...rows[119], id, panelKey: panelRun + (round * 12 + i).toString(16).padStart(4, "0") };
    }
    const current = { ...base.current, id: "panels-" + round };
    globalThis.testView({ ...base, current, items: panels });
    const panelInputs = () => {
      const controls = [...document.querySelectorAll(".scroll .loom-panel input")];
      return controls.length === 12 && controls;
    };
    const inputs = await until(panelInputs, "panel mount");
    if (inputs.some(input => input.value !== "1")) throw Error("selection leaked across sessions");
    const expected = new Map();
    for (const [i, input] of inputs.entries()) {
      const value = i < 6 ? String(i + 2) : "1";
      expected.set(input.closest("[data-row]").dataset.row, value);
      if (i >= 6) {
        input.closest("section").querySelector("strong").click();
        continue;
      }
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, value);
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
    const matches = input => {
      const value = expected.get(input.closest("[data-row]").dataset.row);
      return input.value === value && input.closest("section").innerText.includes("× " + value);
    };
    await until(() => inputs.every(matches), "panel changes not rendered");
    globalThis.testView({ ...base, current: { ...current, jumpId: "row12", jumpRequest: 201 + round }, items: panels });
    await until(() => inputs.every(el => !el.isConnected) && !region().querySelector(".loom-panel"), "offscreen panels retained");
    (await until(() => document.querySelector(".to-bottom button"), "no return to bottom")).click();
    const restored = await until(panelInputs, "panels did not remount");
    if (restored.some(el => inputs.includes(el) || !matches(el))) throw Error("panel selection lost after remount");
    globalThis.testView({ ...base, items });
    await until(() => restored.every(el => !el.isConnected), "session retained old controls");
    globalThis.testView({ ...base, current, items: panels });
    const reopened = await until(panelInputs, "panels did not reopen");
    if (!reopened.every(matches)) throw Error("panel selection lost across sessions");
    const revised = { ...panels, byId: { ...panels.byId } };
    const first = reopened[0].closest("[data-row]").dataset.row;
    revised.byId[first] = { ...panels.byId[first], panelKey: panelRun + "ff" + round + "0" };
    globalThis.testView({ ...base, current, items: revised });
    await until(() => panelInputs()?.[0]?.value === "1", "old choice survived a revision");
    globalThis.testView({ ...base, items });
    await until(() => reopened.every(el => !el.isConnected), "reopened controls retained");

  }
  await report("METRIC 60 panel controls detached");
  await report("METRIC panel history restored and invalidated");
  {
    const saved = { prepareAgentDraft: Versta.prepareAgentDraft, loadAgents: Versta.loadAgents, quotaOpened: Versta.quotaOpened };
    const drafted = [], submitted = requests.length;
    Versta.prepareAgentDraft = async (...args) => { drafted.push(args); };
    Versta.loadAgents = Versta.quotaOpened = async () => {};
    const engines = [{ id: "", name: "Ogma" }, { id: "pi", name: "Pi", providers: [{ id: "xai", name: "xAI" }] },
      { id: "codex", name: "Codex", signIn: true }];
    const excerpt = { id: "excerpt", kind: "user_message", text: "before selected after" };
    globalThis.testView({ ...base, current: { ...base.current, engineId: "" }, app: { ...base.app, quota: undefined, engines },
      items: { order: ["excerpt"], byId: { excerpt }, structureRev: 42 } });
    const target = await until(() => document.querySelector('.scroll [data-message-text]')?.firstChild, "no excerpt");
    const footer = await until(() => document.querySelector(".acct-info"), "no account footer");
    const original = area.value;
    for (const [action, label] of [["review", t.agentReviewSelection()], ["handoff", t.agentHandoffSelection()]]) {
      const range = document.createRange(), selection = window.getSelection();
      range.setStart(target, 7);
      range.setEnd(target, 15);
      selection.removeAllRanges();
      selection.addRange(range);
      footer.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
      selection.removeAllRanges();
      footer.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
      (await until(() => [...document.querySelectorAll(".quota-pop .pi")].find(el => el.innerText.includes(label)), "excerpt lost on menu focus")).click();
      const choice = name => {
        const rows = document.querySelectorAll(".agent-pop .agent-rows .pi");
        return rows.length === 1 && rows[0].innerText.includes(name) && rows[0];
      };
      (await until(() => choice("Pi"), "unavailable or current agent offered")).click();
      const index = drafted.length;
      (await until(() => choice("xAI"), "provider missing")).click();
      await until(() => drafted.length === index + 1, "no draft request");
      if (JSON.stringify(drafted[index]) !== JSON.stringify([base.current.id, "pi", "xai", action, "selected"])) throw Error("incorrect excerpt");
      await until(() => !document.querySelector(".agent-pop"), "draft menu still open");
    }
    if (requests.length !== submitted || area.value !== original) throw Error("draft sent or source changed");
    Object.assign(Versta, saved);
    globalThis.testView({ ...base, items });
    await report("METRIC selected draft only");
  }
  const row = { id: "fixture", group: "recent", state: "idle", cwd: "", title: "Sample" };
  const sessions = { order: [row.id], byId: { fixture: row }, structureRev: 1 };
  globalThis.testView({ ...getState(), sessions });
  const more = await until(() => document.querySelector(".ses .open"), "no fixture session");
  const before = globalThis.rowRenders;
  if (!before) throw Error("row counter unavailable");
  for (let i = 0; i < 20; i++) {
    globalThis.testView({ ...getState(), items: { ...items, byId: { ...items.byId,
      row118: { ...rows[118], text: "stream " + i } } } });
    await Promise.resolve();
  }
  if (globalThis.rowRenders !== before) throw Error("unrelated session row rendered");
  await report("METRIC unrelated session renders 0");
  // A click on its way to one row must not open the one that took its place.
  const two = { ...row, id: "second", title: "Second" }, opened = [], openSession = Versta.openSession;
  const pair = order => globalThis.testView({ ...getState(), sessions: { order, byId: { fixture: row, second: two }, structureRev: 1 } });
  const first = () => document.querySelector(".ses .open"), click = detail => first().dispatchEvent(new MouseEvent("click", { detail, bubbles: true }));
  Versta.openSession = async id => { opened.push(id); };
  pair(["fixture", "second"]);
  await until(() => document.querySelectorAll(".ses").length === 2, "no second session");
  await wait(600);
  click(1);
  pair(["second", "fixture"]);
  await until(() => first().innerText.includes("Second"), "rows not moved");
  click(1);
  click(0);
  await wait(600);
  click(1);
  if (opened.join() !== "fixture,second,second") throw Error("click on a moved row " + opened);
  Versta.openSession = openSession;
  globalThis.testView({ ...getState(), sessions });
  await until(() => document.querySelectorAll(".ses").length === 1, "second session kept");
  // Return in an empty composer goes on with a turn that failed.
  const continued = [], continueTurn = Versta.continueTurn;
  Versta.continueTurn = async id => { continued.push(id); };
  type("");
  const enter = init => area.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true, ...init }));
  const offer = continues => globalThis.testView({ ...getState(), composer: { ...getState().composer, busy: false, canSend: true, attachments: undefined, continues } });
  for (const continues of [false, true]) {
    offer(continues);
    await wait(50);
    enter({ repeat: true });
    enter();
    await wait(50);
  }
  if (continued.length !== 1 || continued[0] !== getState().current.id) throw Error("empty Return continued " + continued);
  offer(false);
  Versta.continueTurn = continueTurn;
  await report("METRIC moved rows and empty Return");
  const commands = [];
  Versta.snoozeChoices = async () => [{ id: "evening", name: "This evening", time: "18:00" }];
  for (const name of ["rename", "archive", "delete", "snooze"]) {
    Versta[name] = async (...args) => { commands.push([name, ...args]); };
  }
  const menu = () => document.querySelector(".sidebar-menu");
  const open = async () => {
    const trigger = document.querySelector(".ses .open");
    trigger.focus();
    trigger.dispatchEvent(new KeyboardEvent("keydown", {key:"F10", shiftKey:true, bubbles:true, cancelable:true}));
    return (await until(menu, "no session menu")).querySelectorAll("[role=menuitem]");
  };
  const options = await open();
  await wait(50);
  if (document.activeElement !== menu()) throw Error("menu opened with an item chosen");
  for (const i of [0, 1]) {
    document.activeElement.dispatchEvent(new KeyboardEvent("keydown", {key:"ArrowDown", bubbles:true, cancelable:true}));
    if (document.activeElement !== options[i]) throw Error("menu keyboard navigation failed");
  }
  options[2].dispatchEvent(new PointerEvent("pointermove", {movementY:1, bubbles:true}));
  if (document.activeElement !== options[2]) throw Error("the pointer and the keys chose apart");
  menu().dispatchEvent(new PointerEvent("pointerleave"));
  if (document.activeElement !== menu()) throw Error("item kept after the pointer left");
  document.activeElement.dispatchEvent(new KeyboardEvent("keydown", {key:"Escape", bubbles:true}));
  await until(() => !menu() && document.activeElement === more, "focus lost on Escape");
  const rootStyle = document.documentElement.style;
  const zoom = rootStyle.zoom;
  for (const size of ["0.92", "1.1"]) {
    rootStyle.zoom = size;
    more.dispatchEvent(new MouseEvent("contextmenu", {
      bubbles:true, cancelable:true, clientX:innerWidth - 1, clientY:innerHeight - 1
    }));
    const popup = await until(menu, "context menu unavailable");
    await wait(300);
    const rect = popup.getBoundingClientRect();
    if (rect.left < -1 || rect.top < -1 || rect.right > innerWidth + 2 || rect.bottom > innerHeight + 2)
      throw Error("menu overflow " + size + " " + [rect.right, rect.bottom, innerWidth, innerHeight]);
    document.body.dispatchEvent(new PointerEvent("pointerdown", { bubbles:true }));
    await until(() => !menu(), "outside click failed");
  }
  rootStyle.zoom = zoom;
  (await open())[0].click();
  const field = await until(() => document.querySelector(".sb-rename"), "no rename");
  field.value = "Edited";
  field.blur();
  await until(() => more.isConnected || document.querySelector(".ses .open"), "rename did not close");
  (await open())[3].click();
  globalThis.testView({ ...getState(), app: { ...base.app, undoArchive: row.id, undoLabel: "Undo test" } });
  const undo = await until(() => document.querySelector(".undo-note button"), "undo unavailable");
  undo.click();
  (await open())[4].click();
  (await until(() => [...document.querySelectorAll(".sidebar-menu [role=menuitem]")].find(item => item.textContent.includes("18:00")), "no snooze times")).click();
  await until(() => !menu(), "snooze kept the menu");
  [...await open()].at(-1).click();
  (await until(dialog, "missing delete confirmation")).querySelector("button").click();
  await until(() => !dialog(), "delete cancel");
  [...await open()].at(-1).click();
  (await until(dialog, "missing second confirmation")).querySelector("button:last-child").click();
  const expected = [["rename","fixture","Edited"],["archive","fixture",true],["archive","fixture",false],["snooze","fixture","evening"],["delete","fixture"]];
  if (JSON.stringify(commands) !== JSON.stringify(expected)) throw Error("session target " + JSON.stringify(commands));
}
run().then(() => report("PASS"), e => report(String(e)));
