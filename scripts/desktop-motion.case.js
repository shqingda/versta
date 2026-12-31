// Runs only in the isolated desktop test build. Read layout at presentation
// frames, never substitute timers for a suspended WebKit frame clock.
import { bind } from "mygo-runtime";
import { getState } from "../web/src/store";
import { fromView } from "../web/src/state/snapshot";
import { findInFile } from "../web/src/shortcuts";
import { Versta } from "../web/src/mygo";
import question from "../web/src/testdata/question.json";
import terminal from "../web/src/testdata/inspector-terminal.json";
import browser from "../web/src/testdata/inspector-browser.json";
import files from "../web/src/testdata/inspector-files.json";

const report = bind("Versta.ReportTest", value => [value]);
const frame = () => new Promise(requestAnimationFrame);
const $ = selector => document.querySelector(selector);
const rect = selector => $(selector).getBoundingClientRect();
const check = (ok, name) => { if (!ok) throw Error(name); };
async function until(read, name) {
  const start = performance.now();
  while (!read()) {
    check(performance.now() - start < 6000, typeof name === "function" ? name() : name);
    await frame();
  }
}
async function sample(read, ms = 400) {
  const values = [];
  const start = performance.now();
  do {
    await frame();
    values.push(read());
  } while (performance.now() - start < ms);
  return values;
}
// Compare frame intervals on this display only. Keep timing out of CI.
async function measure(name, change) {
  let last = await frame();
  const values = [];
  for (let i = 0; i < 120; i++) {
    if (i % 10 === 0) change(i % 20 === 0);
    const time = await frame();
    if (i >= 20) values.push(time - last);
    last = time;
  }
  const sorted = values.slice().sort((a, b) => a - b);
  const stalls = values.filter((x, i) => x > sorted[49]*2 && values[i-1] > sorted[49]*2).length;
  await report("METRIC frames " + name + " " + [49,94,98,99].map(i => sorted[i]).join("/") + " stalls " + stalls);
}
const tuck = () => $(".win").dataset.tuck;
const press = key => (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
// Over a maximized pane the composer is a line, a pill or itself.
async function tucked(state) {
  const render = globalThis.testView;
  const field = $(".composer textarea");
  const hit = el => { const r = el.getBoundingClientRect(); return document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); };
  render(state);
  await until(() => tuck() === "line" && Math.abs(rect(".tuck-ground").width - 44) < 1, () => "no line " + tuck() + " " + rect(".tuck-ground").width);
  check(hit($(".tuck"))?.closest(".tuck") && hit(field) !== field, "the line is covered by " + hit($(".tuck"))?.outerHTML.slice(0, 120));
  $(".tuck").click();
  const wide = await sample(() => rect(".tuck-ground").width, 700);
  check(wide.every((x, i) => !i || x >= wide[i - 1] - 1) && wide.at(-1) > 300, "the line did not grow into the composer " + wide.map(Math.round));
  check(document.activeElement === field && hit(field) === field, "cannot write in the open composer " + document.activeElement?.outerHTML.slice(0, 80));
  const set = value => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(field, value);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  };
  set("half a thought");
  await sample(() => 0, 100);
  press("Escape");
  await sample(() => 0, 700);
  check(tuck() === "pill" && $(".tuck").innerText.includes("half a thought") && document.activeElement !== field, "the draft is not in the pill");
  $(".tuck").click();
  await sample(() => 0, 700);
  set("");
  await sample(() => 0, 100);
  $(".insp").dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
  await sample(() => 0, 700);
  check(tuck() === "line", "a click on the pane left the composer open");
  $(".tuck").click();
  await sample(() => 0, 700);
  $(".sb").dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
  await sample(() => 0, 700);
  check(tuck() === "line", "a click on the sidebar left the composer open");
  // What waits comes up as a pill, and takes no focus.
  const asked = fromView(question).permissions;
  render({ ...state, permissions: asked });
  await until(() => tuck() === "pill" && $(".tuck .mark"), "the request did not show");
  check(document.activeElement !== field, "a request took the focus");
  $(".tuck").click();
  await sample(() => 0, 700);
  check(tuck() === "open" && hit($(".ask .opt, .ask button")) && document.activeElement !== field, "the card is not there");
  render(state);
  await until(() => tuck() === "line", "the composer stayed after the answer");
}
async function run() {
  await until(() => $(".composer textarea:enabled") && document.visibilityState === "visible",
    () => "no composer, page " + document.visibilityState + ", " + getState()?.app.connection);
  Versta.setDraft = async () => {};
  const input = $(".composer textarea");
  const type = value => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  };
  const draftState = () => [getState()?.rev, getState()?.app.connection, getState()?.current?.id,
    getState()?.composer?.draftFor, getState()?.composer?.draftRev, input.isConnected, input.value];
  const before = draftState();
  type("test");
  const typed = draftState();
  await frame();
  check(input.value === "test", "input dropped " + JSON.stringify([before, typed, draftState()]));
  await report("READY");
  await sample(() => 0, 180);
  check(input === $(".composer textarea") && input.value === "test", "input replaced after sync " + JSON.stringify([before, draftState()]));
  type("");
  const trace = window.bootFrames ?? [];
  await report("METRIC startup " + JSON.stringify(trace));
  const bones = trace.filter(row => row[1] === "bones");
  check(bones.length <= 1 && (!bones.length || trace.at(-2) === bones[0]), "skeleton restarted");
  check(!bones.length || bones[0][0] >= 149, "early skeleton");
  if (import.meta.env.VITE_MOTION_THEME != null) {
    // With --same-data the next run starts in this theme, whatever the system's is.
    await Versta.updateSettings({ theme: import.meta.env.VITE_MOTION_THEME });
    await Versta.openSettings();
    await sample(() => 0, 1200);
  }
  if (import.meta.env.VITE_MOTION_REOPEN) {
    const driver = bind("Versta.WindowTest", value => [value]);
    const pause = ms => new Promise(resolve => setTimeout(resolve, ms)); // a hidden page has no frames
    for (let i = 0; i < 3; i++) {
      await driver("hide");
      await pause(500);
      check(await driver("status"), "window not hidden");
      await driver("show");
      await pause(500);
      check(!await driver("status") && input === $(".composer textarea"), "window not back as it was");
    }
  }
  if (import.meta.env.VITE_MOTION_START_ONLY) return;
  await sample(() => 0, 500);
  await report("METRIC viewport " + innerWidth + "x" + innerHeight);
  if (import.meta.env.VITE_MOTION_MINIMUM) check(innerWidth === 900 && innerHeight === 600, "unexpected minimum viewport");
  globalThis.testOwnsView = true;
  const base = getState();
  const render = state => globalThis.testView(state);
  const messages = n => fromView({ ...question, permissions: [], items: Array.from({ length: n },
    (_, i) => ({ id: "row" + i, kind: "user_message", text: "row " + i })) }).items;
  const first = rect(".dock").top;
  render({ ...base, current: { ...base.current, start: undefined }, items: messages(1) });
  const positions = await sample(() => rect(".dock").top, 600);
  const last = positions.at(-1);
  // Typing while the composer moves neither stops it nor loses a character.
  render({ ...base });
  await sample(() => 0, 300);
  render({ ...base, current: { ...base.current, start: undefined }, items: messages(1) });
  const moving = await sample(() => {
    if (input.value.length < 5) type(input.value + "字");
    return rect(".dock").top;
  }, 600);
  check(input.value === "字字字字字" && document.activeElement === input, "typing lost during first send");
  check(moving.every((y, i) => !i || y >= moving[i - 1] - 1), "typing disturbed first send");
  type("");
  check(positions.some(y => y > first + 2 && y < last - 2), "first send jumped");
  check(input === $(".composer textarea"), "composer remounted");
  await report("METRIC first send " + positions.map(Math.round).join(","));
  // A paste, the way WebKit inserts one, survives the move too.
  render({ ...base });
  await sample(() => 0, 300);
  render({ ...base, current: { ...base.current, start: undefined }, items: messages(1) });
  await sample(() => 0, 100);
  input.focus();
  document.execCommand("insertText", false, "粘贴的一段文字");
  const pasted = await sample(() => rect(".dock").top, 500);
  check(input.value === "粘贴的一段文字" && input === $(".composer textarea"), "paste lost during first send " + input.value);
  check(pasted.every((y, i) => !i || y >= pasted[i - 1] - 1), "paste disturbed first send");
  type("");
  await sample(() => 0, 100);
  $(".sb-top button").click();
  const title = await sample(() => rect(".tt").left);
  check(title.every((x,i) => !i || x <= title[i-1]+1), "toolbar reversed");
  const duration = parseFloat(getComputedStyle($(".main")).transitionDuration) * 1000;
  for (const fraction of [.25, .5, .75]) {
    $(".win-tools button").click();
    await sample(() => 0, duration * fraction);
    await until(() => rect(".main").left > 0, "sidebar did not move");
    const midway = rect(".main").left;
    $(".sb-top button").click();
    const reverse = await sample(() => rect(".main").left);
    check(midway > 0 && reverse[0] > 0 && reverse.at(-1) < 1, "sidebar did not reverse at " + fraction + ": " + midway + " / " + reverse.map(Math.round));
  }
  $(".win-tools button").click();
  await sample(() => 0);
  const state = { ...base, current: { ...base.current, start: undefined }, items: messages(38) };
  render(state);
  await sample(() => 0);
  const scroll = $(".scroll");
  const withCard = { ...state, permissions: fromView(question).permissions };
  render(withCard);
  const lastBubble = Array.from(document.querySelectorAll(".ubub")).at(-1);
  const gap = () => rect(".dock").top - lastBubble.getBoundingClientRect().bottom;
  const presented = [];
  const gaps = await sample(() => { setTimeout(() => presented.push(gap())); return gap(); }, 550);
  await report("METRIC presented gaps " + presented.map(x => x.toFixed(1)).join(","));
  await report("METRIC gaps " + JSON.stringify(gaps) + " bottom " + (scroll.scrollHeight-scroll.clientHeight-scroll.scrollTop));
  check(Math.min(...presented) >= 40 && Math.abs(scroll.scrollHeight-scroll.clientHeight-scroll.scrollTop) <= 2, "card obscured message");
  if (import.meta.env.VITE_MOTION_FRAMES) {
    await measure("sidebar", close => $(close ? ".sb-top button" : ".win-tools button").click());
    await measure("menu", () => $(".pfilter .popup").click());
    await measure("card", close => render(close ? state : withCard));
    await sample(() => 0);
  }
  // Attachments make the composer taller, and leave it, without covering the last message.
  render(state);
  await sample(() => 0);
  for (const attachments of [[{ id: "a", name: "a.txt", kind: "file" }, { id: "b", name: "b.png", kind: "image" }], []]) {
    const before = rect(".dock").height;
    render({ ...state, composer: { ...state.composer, attachments } });
    const room = [];
    await sample(() => setTimeout(() => room.push(rect(".dock").top - Array.from(document.querySelectorAll(".ubub")).at(-1).getBoundingClientRect().bottom)), 300);
    check(rect(".dock").height !== before, "attachment did not change the composer");
    check(Math.min(...room) >= 40 && scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop <= 2, "attachment covered the last message " + Math.min(...room));
  }
  // A small wheel up while the card is still growing belongs to the user.
  render(state);
  await sample(() => 0);
  render(withCard);
  await frame(); await frame();
  scroll.dispatchEvent(new WheelEvent("wheel", { deltaY: -12, bubbles: true }));
  const held = scroll.scrollTop -= 12;
  await sample(() => 0);
  check(Math.abs(scroll.scrollTop - held) <= 1, "card took the scroll back " + held + " " + scroll.scrollTop);
  scroll.dispatchEvent(new WheelEvent("wheel", { deltaY: 500, bubbles: true }));
  scroll.scrollTop = scroll.scrollHeight;
  await sample(() => 0, 100);
  scroll.scrollTop -= 450;
  await frame(); await frame();
  const anchor = scroll.scrollTop;
  render(state);
  await sample(() => 0);
  check(Math.abs(scroll.scrollTop-anchor) <= 2, "lost reading position");
  await report("METRIC card final gap " + gaps.at(-1));
  $(".to-bottom button").click();
  await sample(() => 0);
  // At the virtualization boundary an old row must never replay its entry.
  for (const n of [79, 80, 81]) {
    render({ ...state, items: messages(n) });
    await frame();
    if (n === 81) {
      check($('[data-row="row80"]')?.getAnimations().length, "new virtual row did not enter");
      check(!$('.col [data-row="row79"]')?.getAnimations({ subtree: true }).length, "old row animated");
    }
    await sample(() => 0, 250);
  }
  // The same textarea must accept the next draft while cards resize.
  type("one\ntwo\nthree");
  await sample(() => 0, 250);
  check(scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop <= 2, "multiline draft unpinned list");
  type("");
  const queued = { ...state, composer: { ...base.composer, queued: [{id:"one", text:"1"}, {id:"two", text:"2"}] } };
  render(queued);
  await sample(() => 0);
  render(state);
  await frame();
  check($(".queue [inert]"), "leaving queue interactive");
  render(queued);
  await sample(() => 0);
  check(document.querySelectorAll(".queue .qi").length === 2 && !$(".queue [inert]"), "queue lost on reopen");
  render(state);
  await until(() => !$(".queue"), "empty queue remained");
  const item = messages(1);
  const svg = "data:image/svg+xml," + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="160" height="140"><rect width="160" height="140" fill="blue"/></svg>');
  item.byId.row0.sentImages = [0,1].map(i => ({ id: String(i), name: "photo" + i, preview: svg }));
  render({ ...state, items: item });
  await frame();
  const thumb = $(".sent-thumb-btn");
  thumb.focus();
  thumb.click();
  await until(() => $(".img-lightbox img")?.naturalWidth, "image did not open");
  $(".img-lightbox .next").click();
  await frame();
  check($(".img-lightbox img").alt === "photo1", "image navigation failed");
  $(".img-lightbox .close").click();
  await until(() => !$(".img-lightbox"), "image did not close");
  check(document.activeElement === thumb, "image lost focus");
  const expanded = fromView(files);
  // The panel's first opening: there from its first frame, coming in one way.
  check(!$(".insp"), "inspector already open");
  render(expanded);
  const entry = await sample(() => $(".insp")?.getBoundingClientRect().left ?? -1);
  check(entry[0] > 0 && entry.every((x, i) => !i || x <= entry[i - 1] + 1) && $(".insp .ftab"), "first panel " + entry.map(Math.round));
  render({ ...expanded, inspector: { ...expanded.inspector, maximized: true } });
  await until(() => $(".insp .ftab"), "file tab missing");
  await sample(() => 0);
  // Its tabs take the room of the title, and the composer stays.
  await until(() => getComputedStyle($(".tb .tt")).visibility === "hidden", "the title is under the tabs " + $(".win").className + " " + $(".tb .tt").parentElement.parentElement.className);
  check(getComputedStyle($(".dock")).visibility === "visible", "hidden .dock");
  await tucked({ ...expanded, composer: { ...expanded.composer, canEdit: true }, inspector: { ...expanded.inspector, maximized: true } });
  const insp = { ...expanded.inspector, maximized: true }; // with the tree beside the file
  const originalPick = Versta.pickFile;
  let rejectFirst;
  Versta.pickFile = path => path === "logo.png" ? new Promise((_, reject) => { rejectFirst = reject; }) : Promise.resolve();
  $('.tree [title="logo.png"]').click();
  await frame();
  $('.tree [title="README.md"]').click();
  await frame();
  rejectFirst(Error("obsolete selection"));
  await frame();
  check($('.tree [title="README.md"]').getAttribute("aria-selected") === "true", "old failure displaced new target");
  render({ ...expanded, inspector: { ...insp, tree: { ...insp.tree, file: { path: "README.md", lines: ["# New"] } } } });
  await frame();
  Versta.pickFile = originalPick;
  // Coloring a long file keeps the place, the search and its focus.
  const long = Array.from({ length: 300 }, (_, i) => "var value" + i + " = 1");
  const file = { ...insp.tree.file, path: "long.go", lines: long, toks: undefined };
  const show = value => render({ ...expanded, inspector: { ...insp, tree: { ...insp.tree, file: value } } });
  const originalFind = Versta.findInFile;
  Versta.findInFile = async () => ({ matches: [{ line: 150, start: 4, end: 12 }] });
  show(file);
  await until(() => $(".fview .code"), "long file missing");
  const code = $(".fview");
  findInFile.on("find");
  await until(() => $(".file-find input"), "no file search");
  const search = $(".file-find input");
  search.focus();
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(search, "value150");
  search.dispatchEvent(new Event("input", { bubbles: true }));
  await until(() => $(".fview mark.now"), "no search hit");
  await sample(() => 0, 100);
  const place = code.scrollTop;
  check(place > 0, "search did not scroll");
  show({ ...file, toks: long.map(text => [{ k: "k", t: "var" }, { t: text.slice(3) }]) });
  await until(() => $(".fview .tk-k"), "long file not colored");
  await sample(() => 0, 100);
  check(code.scrollTop === place && $(".fview mark.now")?.textContent && document.activeElement === search && search.value === "value150",
    "coloring moved the search");
  Versta.findInFile = originalFind;
  // Dragging the edge: a cancel or a lost pointer leaves nothing behind, and
  // a confirmation that comes late never moves the edge back.
  render(base);
  await sample(() => 0);
  const divider = $(".divider.left");
  divider.setPointerCapture = () => {}; // synthetic pointers cannot be captured
  const originalSettings = Versta.updateSettings;
  const writes = [];
  Versta.updateSettings = value => new Promise(resolve => writes.push([value, resolve]));
  const pointer = (type, x, target = window) => target.dispatchEvent(new PointerEvent(type,
    { pointerId: 7, isPrimary: true, button: 0, clientX: x, clientY: 300, bubbles: true, cancelable: true }));
  const width = $(".sb").offsetWidth;
  for (const end of [() => pointer("pointercancel", 340), () => pointer("lostpointercapture", 340, divider)]) {
    pointer("pointerdown", 300, divider);
    pointer("pointermove", 340);
    await frame();
    check($(".sb").offsetWidth !== width, "drag did not follow the pointer");
    end();
    await sample(() => 0);
    check($(".sb").offsetWidth === width && !$(".win").style.getPropertyValue("--left-preview") &&
      !document.documentElement.dataset.dragging && !writes.length, "canceled drag left something");
  }
  const widths = [];
  for (const x of [330, 350]) {
    pointer("pointerdown", 300, divider);
    pointer("pointermove", x);
    pointer("pointerup", x);
    await sample(() => 0, 700); // no frame between the moves: it goes there with motion
    widths.push($(".sb").offsetWidth);
  }
  check(writes.length === 2 && widths[1] > widths[0], "released width not kept");
  writes[0][1]();
  render({ ...base, app: { ...base.app, sidebarWidth: writes[0][0].sidebarWidth } });
  const late = await sample(() => $(".sb").offsetWidth, 100);
  check(late.every(x => x === widths[1]), "late confirmation moved the edge back " + late);
  divider.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
  await sample(() => 0, 700);
  check(writes.at(-1)[0].sidebarWidth === 0 && $(".sb").offsetWidth === width, "double click did not reset");
  Versta.updateSettings = originalSettings;
  render(expanded);
  await until(() => $(".fview .code"), "file missing after drags");
  const plain = { ...insp.tree.file, toks: undefined };
  render({ ...expanded, inspector: { ...insp, tree: { ...insp.tree, file: plain } } });
  await sample(() => 0, 700); // the panel is at its size
  const selection = getSelection();
  const line = $(".fview .code");
  selection.selectAllChildren(line);
  const selected = selection.toString();
  check(selected.length > 0, "plain source unavailable");
  await sample(() => 0, 500);
  render({ ...expanded, inspector: insp });
  await frame();
  check(selection.toString() === selected && !$(".fview .tk-k"), "coloring disturbed selection");
  selection.removeAllRanges();
  await until(() => $(".fview .tk-k"), "coloring did not resume");
  // Another file: its name never stands over the last one's text. The pane
  // keeps its size, and says it is loading only when that takes long.
  Versta.pickFile = () => new Promise(() => {});
  const size = rect(".fcol");
  $('.tree [title="logo.png"]').click();
  await frame();
  check($('.tree [title="logo.png"]').getAttribute("aria-selected") === "true", "selection waited for the file");
  check(!$(".fview .code"), "last file under the new name");
  check(Math.abs(rect(".fcol").width - size.width) < 1 && Math.abs(rect(".fcol").height - size.height) < 1, "pane resized while loading " + JSON.stringify([size, rect(".fcol")]));
  check(getComputedStyle($(".fcol[aria-busy] .bone")).visibility === "hidden", "placeholder flashed");
  await until(() => getComputedStyle($(".fcol[aria-busy] .bone")).visibility === "visible", "slow file has no placeholder");
  Versta.pickFile = originalPick;
  // The app's own page follows the panel, and makes way for what is over it.
  const placeBrowser = Versta.placeBrowser;
  const places = [];
  Versta.placeBrowser = async (...at) => { places.push(at); };
  const web = fromView({ ...browser, inspector: { ...browser.inspector, browser: { ...browser.inspector.browser, native: true } } });
  render(web);
  await until(() => $(".room"), "browser room missing");
  await sample(() => 0, 700);
  const fits = () => {
    const r = rect(".room"), w = rect(".win"), at = places.at(-1);
    return at && Math.abs(at[0] * w.width + w.left - r.left) < 1 && Math.abs(at[2] * w.width - r.width) < 1 && r.width > 0;
  };
  check(fits(), "page is not where its panel is");
  render({ ...web, inspector: { ...web.inspector, maximized: true } });
  await sample(() => 0, 700);
  check(fits(), "page did not follow the maximized panel");
  // It stays as it is for the composer, which shows through it.
  const whole = rect(".room").height;
  for (const [name, change] of [["open", () => $(".tuck").click()], ["shut", () => press("Escape")]]) {
    places.length = 0;
    change();
    await sample(() => 0, 900);
    const open = name === "open";
    const at = places.at(-1), g = rect(".tuck-ground");
    check(tuck() === (open ? "open" : "line") && fits() && rect(".room").height === whole && places.every(p => p[3] === places[0][3]) &&
      at[4].length === 5 && Math.abs(at[4][1] * innerHeight - g.top) < 1.5 && Math.abs(at[4][2] * innerWidth - g.width) < 2,
      "page and composer " + name + " " + JSON.stringify([tuck(), places]));
  }
  // Folding the tabs slides it, in one size, and is soon over.
  for (const folded of [true, false]) {
    places.length = 0;
    const tops = await sample(() => { if (!places.length) render({ ...web, inspector: { ...web.inspector, maximized: true, folded } }); return rect(".room").top; }, 500);
    const sizes = new Set(places.map(p => Math.round(p[3] * innerHeight)));
    check(fits() && places.length > 4 && sizes.size <= 2 && tops.slice(Math.round(tops.length * .6)).every(y => y === tops.at(-1)), "the page as the tabs fold " + JSON.stringify([folded, [...sizes], tops.map(Math.round)]));
  }
  const sheet = document.body.appendChild(document.createElement("div"));
  sheet.className = "scrim";
  await sample(() => 0, 100);
  check(places.at(-1)[2] === 0, "page drawn over a sheet");
  sheet.remove();
  await sample(() => 0, 300);
  check(fits(), "page did not come back");
  render(web);
  await sample(() => 0, 700);
  // The terminal's columns follow its panel, with one resize per change.
  const originals = [Versta.terminalRead, Versta.terminalResize];
  const resizes = [];
  // Complete history replay so the terminal becomes visible and focusable.
  Versta.terminalRead = (_, offset) => offset ? new Promise(() => {}) :
    Promise.resolve({ data: btoa("$ "), offset: 2, more: false });
  Versta.terminalResize = async (id, cols, rows) => { resizes.push([cols, rows]); };
  const shell = fromView(terminal);
  render(shell);
  await until(() => $(".terminal-screen .xterm"), "terminal missing");
  // What takes the focus while its panel is still outside leaves the window be.
  render({ ...shell, inspector: null });
  await sample(() => 0, 900);
  const win = $(".win"), sidebar = $(".sb");
  const left = rect(".win").left, sideLeft = rect(".sb").left;
  render(shell);
  // At minimum width the sidebar itself slides offscreen to make room.
  // Check the viewport and its scroll origin on every frame, independently
  // of the sidebar's intended transition.
  let focused = false;
  const still = await sample(() => {
    const field = $(".terminal-screen textarea");
    field?.focus();
    if (field && document.activeElement === field) focused = true;
    check(window.scrollX === 0 && win.scrollLeft === 0 && rect(".win").left === left,
      "the window went along with the focus " + [window.scrollX, win.scrollLeft, rect(".win").left]);
    return sidebar.getBoundingClientRect().left;
  }, 600);
  check(focused, "terminal did not receive focus");
  if (win.classList.contains("nosb")) {
    check(still.every((x, i) => x <= (i ? still[i - 1] : sideLeft) + 1) && Math.abs(rect(".sb").right - left) < 1,
      "sidebar did not slide out cleanly " + still.map(Math.round));
  } else {
    check(still.every(x => x === sideLeft), "sidebar moved with terminal focus " + still.map(Math.round));
  }
  check(places.at(-1)[2] === 0, "page left over the terminal");
  await sample(() => 0, 700);
  const narrow = resizes.at(-1)?.[0];
  const settledAt = resizes.length;
  render({ ...shell, inspector: { ...shell.inspector, maximized: true } });
  await sample(() => 0, 800);
  check(narrow >= 20 && resizes.at(-1)[0] > narrow && resizes.length <= settledAt + 2, "terminal size " + JSON.stringify(resizes));
  render(shell);
  await sample(() => 0, 800);
  check(resizes.at(-1)[0] === narrow, "terminal did not return to its size " + JSON.stringify(resizes));
  [Versta.terminalRead, Versta.terminalResize] = originals;
  Versta.placeBrowser = placeBrowser;
  // Rows in a folded project leave the page, and a view transition while
  // they fold must not draw them over the list.
  const row = (id, cwd) => ({ id, title: id, cwd, project: cwd, group: "recent", ago: "1h" });
  const rows = fromView({ ...question, sessions: [row("s1", "/one"), row("s2", "/one"), row("s3", "/two")] }).sessions;
  render({ ...base, sessions: rows });
  // On a narrow window closing the terminal brings the sidebar back. Fold
  // visible rows, not offscreen rows that WebKit has not rendered yet.
  await until(() => $(".project-group .ses") && !sidebar.inert && rect(".sb").left === sideLeft, "sidebar did not return with project rows");
  const fold = $(".project-group .m-fold");
  const toggle = $(".project-toggle");
  toggle.click();
  await frame();
  check(getComputedStyle(fold.querySelector(".ses")).viewTransitionName === "none",
    "folding row can be captured " + fold.className + " " + getComputedStyle(fold.querySelector(".ses")).viewTransitionName);
  toggle.click(); // reversed halfway
  await sample(() => 0);
  check(fold.querySelectorAll(".ses").length === 2 && fold.offsetHeight > 0 && !fold.inert, "fold did not reverse");
  toggle.click();
  await until(() => !fold.querySelector(".ses"), "folded rows stayed mounted");
  check(fold.offsetHeight < 1, "folded project takes room");
  toggle.click();
  const heights = await sample(() => fold.offsetHeight);
  check(heights.some(h => h > 0 && h < heights.at(-1)), "project unfolded in one step");
  try {
    for (const [windowTheme, textSize, bg] of [["dark", "large", "rgb(30, 30, 30)"], ["light", "small", "rgb(255, 255, 255)"]]) {
      render({ ...base, app: { ...base.app, windowTheme, textSize } });
      await sample(() => 0);
      const root = document.documentElement;
      check(getComputedStyle(document.body).backgroundColor === bg, "appearance mismatch " + windowTheme);
      const area = rect(".composer textarea");
      check(area.left >= 0 && area.right <= innerWidth && area.bottom <= innerHeight, "composer clipped " + textSize);
    }
  } finally {
    render(base);
    await frame();
  }
  render({ ...base, app: { ...base.app, reduceMotion:true } });
  await sample(() => 0);
  $(".pfilter .popup").click();
  await frame();
  check(["none","1"].includes(getComputedStyle($(".pfilter .menu")).scale), "reduced motion scaled");
}
run().then(() => report("PASS"), error => report(String(error) + " " + error.stack));
