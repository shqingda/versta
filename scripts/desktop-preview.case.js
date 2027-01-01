// HTML pages: the card under a reply, the page running beside it, and the marks
// on it going into the composer. Also how the composer and a still page take the room they have.
import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { getState } from "../web/src/store";

const report = bind("Versta.ReportTest", value => [value]);
const driver = bind("Versta.WindowTest", value => [value]);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(read, label, ms = 9000) {
  for (const start = performance.now(); performance.now() - start < ms;) {
    const value = await read();
    if (value) return value;
    await wait(60);
  }
  throw Error(label);
}
const $ = q => document.querySelector(q);
const snap = async (which, name) => { await driver(`snap ${which} ${name}`); await wait(350); };
async function click(x, y) {
  for (const type of [5, 1, 2]) { await driver(`page ${type} ${x} ${y}`); await wait(60); }
}

async function run() {
  const area = await until(() => $(".composer textarea:enabled"), "no composer");
  await report("READY");
  await Versta.setMode("full");

  // An empty composer is one line high however narrow it gets.
  const col = area.closest(".composer").parentElement;
  const heights = [];
  for (const width of [700, 340, 260, 180]) {
    col.style.width = width + "px";
    await wait(250);
    heights.push(area.closest(".composer").offsetHeight);
    if (area.scrollHeight > area.clientHeight + 1) throw Error("the empty composer scrolls at " + width);
  }
  col.style.width = "";
  if (new Set(heights).size !== 1) throw Error("the empty composer grows: " + heights);
  await report("METRIC composer heights " + heights);

  // A turn that writes a page leaves its card.
  await Versta.submit(getState().current.id, "edit design/index.html VERSION one");
  const card = await until(() => $(".page-card strong")?.textContent === "waiting" && $(".page-card"), "no card");
  if (!card.querySelector("iframe") || card.querySelector("iframe").sandbox.contains("allow-scripts")) throw Error("the card runs the page");
  await wait(700);
  await snap(0, "card.png");
  [...card.querySelectorAll("button")].find(b => b.classList.contains("btn") || /^(打开|Open)$/.test(b.textContent)).click();
  await until(() => driver("page?"), "no page beside the session");
  await until(() => driver("page-title ran one"), "the page's script did not run");
  // Of a desktop's first screen, however narrow the page is beside the session.
  await until(() => $(".page-card img")?.naturalWidth, "the card has no picture of the page");
  const drawnAs = $(".page-card img");
  if (Math.abs(drawnAs.naturalWidth / drawnAs.naturalHeight - 1280 / 816) > .02) throw Error("the picture is of the pane: " + drawnAs.naturalWidth + "×" + drawnAs.naturalHeight);
  await wait(500);
  await snap(0, "open.png");
  await snap(1, "page.png");

  // What opens over the page is not behind it.
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "k", code: "KeyK", metaKey: true, bubbles: true, cancelable: true }));
  await until(() => $(".scrim:not([hidden])"), "no palette");
  await until(async () => !(await driver("page?")), "the page covers the palette");
  document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
  await until(() => driver("page?"), "the page did not come back");

  // Maximized, the tabs start where the session's title was, clear of the
  // window's tools, and the page keeps the room under them.
  await Versta.maximizeInspector(true);
  await wait(600);
  const roomTop = () => Math.round($(".bframe.room").getBoundingClientRect().top);
  const roomAt = roomTop();
  await snap(0, "tabs.png"); await snap(1, "tabs-page.png");
  await composerOverPage(area);
  await driver("look-dark"); await wait(500);
  await snap(0, "tabs-dark.png");
  await driver("look-light"); await wait(300);
  const covers = (a, b) => { const p = $(a).getBoundingClientRect(), q = $(b).getBoundingClientRect(); return p.right > q.left && q.right > p.left && p.bottom > q.top && q.bottom > p.top; };
  $(".sb button").click();
  await until(() => $(".win.nosb"), "the sidebar stays");
  await wait(600);
  if (covers(".win-tools", ".ptab")) throw Error("the tabs are under the window's tools");
  await snap(0, "tabs-wide.png"); await snap(1, "tabs-wide-page.png");
  $(".win-tools button").click();
  await until(() => $(".win:not(.nosb)"), "the sidebar does not come back");

  // The tabs can be put away, and what is under them goes up.
  const arrow = () => [...document.querySelectorAll(".pane-bar > .ib")].at(-1);
  arrow().click();
  await until(() => $(".win.folded"), "the tabs stay");
  await until(() => roomTop() < roomAt - 40, "the page did not go up: " + roomTop() + " " + roomAt);
  await wait(400); await snap(0, "folded.png");
  $(".sb button").click();
  await until(() => $(".win.nosb"), "the sidebar stays");
  await wait(600);
  if (covers(".win-tools", ".pane-bar > *")) throw Error("the line is under the window's tools");
  await snap(0, "folded-wide.png");
  $(".win-tools button").click();
  await until(() => $(".win:not(.nosb)"), "the sidebar does not come back");
  arrow().click();
  await until(() => !$(".win.folded") && roomTop() === roomAt, "the tabs do not come back");

  // Every kind of tab is in one row; what is closed gives way to the one beside it.
  const tabs = () => getState().inspector.tabs.map(x => x.kind).join();
  const pageTab = getState().inspector.front;
  await Versta.showInspectorTab("new");
  const field = await until(() => $(".ntab .address"), "no field to open something with");
  if (document.activeElement !== field) throw Error("an empty tab does not take what is typed");
  await until(async () => !(await driver("page?")), "the page covers the empty tab");
  await wait(300); await snap(0, "new-tab.png");
  if (!$(".opener [role=option]")) throw Error("an empty tab offers nothing");
  await Versta.pickFile("still.html");
  await until(() => getState().inspector.tab === "files", "no file tab");
  if (!/^changes,browser,files$/.test(tabs())) throw Error("the file did not take the empty tab's place: " + tabs());
  await until(() => document.querySelectorAll(".ftab .tree [role=treeitem]").length > 2, "no files listed beside the file: " + JSON.stringify(getState().inspector.tree));
  await wait(500); await snap(0, "file-tab.png");
  await Versta.showInspectorTab("changes");
  await wait(500); await snap(0, "changes-tab.png");
  await Versta.showInspectorTab("terminal");
  await until(() => $(".ttab .terminal-screen .xterm"), "no terminal");
  await wait(700); await snap(0, "terminal-tab.png");
  $(".ptab.on .x").click();
  await until(() => !tabs().includes("terminal") && getState().inspector.tab !== "terminal", "the terminal stays: " + tabs());
  await Versta.selectTab(pageTab);
  await until(() => $(".bframe.room") && driver("page?"), "no page to go back to");
  if (!$(".btab .address").value.startsWith("http") && !$(".btab .address").value.startsWith("file")) throw Error("no address: " + $(".btab .address").value);
  await until(() => roomTop() === roomAt, "the page moved: " + roomTop() + " " + roomAt);
  await Versta.maximizeInspector(false);
  await wait(500);

  // It follows its file.
  await Versta.submit(getState().current.id, "edit design/index.html one two");
  await until(() => driver("page-title ran two"), "the page was not loaded again");
  await until(() => !getState().composer.busy, "turn still runs");
  await report("METRIC page follows its file");

  // A page may ask for a file, and again after none was given.
  for (const time of ["", " again"]) {
    await click(80, 215);
    await until(() => driver("files?"), "no files to choose from" + time);
    await driver("files-cancel");
    await until(async () => !(await driver("files?")), "the files stay" + time);
  }
  await report("METRIC a page asks for a file");

  // Marks: a picked element and a box.
  const mark = await until(() => document.querySelector('.btab [data-mark]'), "no button to mark the page");
  mark.click();
  await until(() => getState().inspector.browser.marking, "not marking");
  await wait(400);
  await click(80, 215);
  const room = $(".bframe.room").getBoundingClientRect();
  // The tools are in the middle at the bottom: pick, pen, box, text | undo, close, done.
  const y = room.height - 37;
  await click(room.width / 2 - 48, y);
  for (const [type, x, y] of [[1, 30, 300], [6, 90, 340], [2, 180, 380]]) { await driver(`page ${type} ${x} ${y}`); await wait(60); }
  await wait(200);
  await snap(1, "marks.png");
  let picked = "";
  for (let x = Math.round(room.width / 2 + 150); x > room.width / 2 + 60 && !picked; x -= 15) {
    await click(x, y);
    await wait(500);
    if (!getState().inspector.browser.marking) picked = "done at " + x;
  }
  if (!picked) throw Error("the marks were not sent");
  await until(() => area.value.includes("#buy") && area.value.includes("design/index.html") && /\n2\. .* 150×80/.test(area.value), "the marks are not in the draft: " + JSON.stringify(area.value));
  // The fixture's model sees no pictures: one attached would keep the draft from being sent.
  if (getState().composer.attachments?.length) throw Error("a picture for a model that sees none");
  await until(() => $(".page-card strong").textContent === "ran two", "the card kept the old title");
  await report("METRIC marks " + JSON.stringify(area.value));
  await wait(400);
  await snap(0, "draft.png");

  await agentPage(area);

  // The files tab shows it still, and the page's end is clear of the composer.
  await Versta.pickFile("still.html");
  await Versta.maximizeInspector(true);
  const frame = await until(() => $(".page-preview")?.contentDocument?.querySelector("footer") && $(".page-preview"), "no still page");
  await until(() => $(".win.expanded-files"), "files not expanded");
  await wait(700);
  const doc = frame.contentDocument.documentElement;
  doc.scrollTop = 1e6;
  await wait(200);
  const footer = frame.contentDocument.querySelector("footer");
  const after = frame.contentWindow.getComputedStyle(doc, "::after");
  if (after.backgroundColor !== "rgb(20, 40, 60)") throw Error("a blank strip under the page: " + after.backgroundColor);
  const clear = () => footer.getBoundingClientRect().bottom + frame.getBoundingClientRect().top <= $(".tuck-ground").getBoundingClientRect().top + 1;
  await until(clear, "the page ends under the line of the composer");
  if (frame.parentElement.scrollHeight > frame.parentElement.clientHeight) throw Error("two scrolls");
  await snap(0, "still.png");
  $(".tuck").click();
  await until(() => $(".win").dataset.tuck === "open", "the composer did not open over the file");
  await wait(500);
  await until(clear, "opening the composer covered the end of the page");
  doc.scrollTop = 400;
  area.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  await until(() => $(".win").dataset.tuck !== "open", "the composer stayed open over the file");
  await wait(300);
  if (Math.abs(doc.scrollTop - 400) > 1) throw Error("closing the composer moved the page");

  // A picture is whole and in the middle.
  await Versta.pickFile("wide.png");
  const picture = await until(() => $(".image-room img")?.naturalWidth && $(".image-room img"), "no picture");
  await wait(300);
  const p = picture.getBoundingClientRect(), around = picture.closest(".image-room").getBoundingClientRect();
  if (Math.abs(p.width / p.height - 4) > .05 || p.width > around.width + 1 || Math.abs(p.left + p.right - around.left - around.right) > 2 ||
      Math.abs(p.top + p.bottom - around.top - around.bottom) > 2) throw Error(`the picture is out of place: ${JSON.stringify([p, around])}`);
  await snap(0, "image.png");
  await panels();
}

// Over the maximized page the composer is a line. The key brings it, the page
// goes on around it, and what is sent puts it away again.
async function composerOverPage(area) {
  const state = () => $(".win").dataset.tuck;
  const room = () => $(".bframe.room").getBoundingClientRect();
  const press = (el, key, more) => el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...more }));
  if (state() !== "line" || document.activeElement === area) throw Error("no line under the page: " + state());
  const whole = room().height;
  if (Math.abs(innerHeight - room().bottom) > 1) throw Error("the page stops short of the bottom: " + (innerHeight - room().bottom));
  await wait(400);
  // The line shows through the page, and is what is pressed there.
  const line = $(".tuck-ground").getBoundingClientRect(), mid = (line.top + line.bottom) / 2;
  if (await driver(`page-at ${line.left + line.width / 2} ${mid}`)) throw Error("the page covers the line");
  if (!(await driver(`page-at ${line.left - 60} ${mid}`)) || !(await driver(`page-at ${line.left + line.width / 2} ${mid - 40}`))) throw Error("the page is not pressed beside the line");
  await driver("snap-window line.png");
  press(document.body, "l", { code: "KeyL", metaKey: true });
  await until(() => state() === "open" && document.activeElement === area, "the key did not bring the composer");
  await wait(600);
  if (!(await driver("page?")) || room().height !== whole) throw Error("the page went away for the composer");
  const box = $(".tuck-ground").getBoundingClientRect(), middle = (box.top + box.bottom) / 2;
  if (await driver(`page-at ${box.left + 20} ${middle}`)) throw Error("the page covers the composer");
  if (!(await driver(`page-at ${box.left - 40} ${middle}`))) throw Error("the page is not there beside the composer");
  // A press on the page puts it away.
  await driver("page 1 40 300"); await driver("page 2 40 300");
  await until(() => state() === "line", "a press on the page left the composer open");
  press(document.body, "l", { code: "KeyL", metaKey: true });
  await until(() => state() === "open", "the composer did not come back");
  await wait(600);
  // Its menus show through as well.
  $(".composer button[aria-haspopup], .composer button").click();
  const menu = await until(() => $(".dock .pop:not([hidden])"), "no menu");
  await wait(300);
  const m = menu.getBoundingClientRect();
  await until(async () => await driver("page?") && !(await driver(`page-at ${m.left + 20} ${m.top + 12}`)), "the page covers the menu, or went away for it");
  await driver("snap-window menu-window.png");
  press(document.activeElement, "Escape");
  await until(() => !$(".dock .pop:not([hidden])"), "the menu stays");
  if (state() !== "open") { press(document.body, "l", { code: "KeyL", metaKey: true }); await until(() => state() === "open", "the composer went with its menu"); }
  await wait(600);
  await driver("snap-window composer-window.png");
  await snap(0, "composer.png"); await snap(1, "composer-page.png");
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(area, "hello there");
  area.dispatchEvent(new Event("input", { bubbles: true }));
  await wait(100);
  press(area, "Escape");
  await until(() => state() === "pill" && room().height === whole, "the page did not come back under the draft: " + state());
  await wait(600);
  await driver("snap-window pill.png");
  press(document.body, "l", { code: "KeyL", metaKey: true });
  await until(() => state() === "open" && document.activeElement === area, "the draft did not come back");
  press(area, "Enter");
  await until(() => state() === "line" && !area.value, "sending did not put the composer away: " + state());
  await until(() => room().height === whole, "the page did not get its room back");
  await until(() => getState().items.order.some(id => getState().items.byId[id].text === "hello there"), "the message was not sent");
  await until(() => !getState().composer.busy, "turn still runs");
  await report("METRIC composer over a page");
}

// The agent opens a page of its own and uses it, with the window closed as
// well, and the user's tab stays as it is.
async function agentPage(area) {
  // The browser pane is projected only in the session where it is frontmost.
  // The tab strip still lists the project's pages while other sessions work.
  const browserTabs = () => JSON.stringify(getState().inspector.tabs.filter(t => t.kind === "browser"));
  const tabs = browserTabs(), original = JSON.stringify(getState().inspector.browser.tabs);
  const session = getState().current.id, cwd = getState().current.cwd;
  // Each in a session of its own, whose page is its own.
  const steps = async list => {
    const was = getState().current.id;
    await Versta.newSession(cwd);
    await until(() => getState().current?.id && getState().current.id !== was, "no other session");
    await Versta.setMode("full");
    await Versta.submit(getState().current.id, "page " + JSON.stringify(list));
    const last = () => getState().items.order.map(id => getState().items.byId[id]).filter(x => x.kind === "agent_message").at(-1);
    const before = last()?.id;
    const start = performance.now();
    await until(() => !getState().composer.busy && last()?.id !== before && last().text, "the agent's page did not answer", 40000).catch(e => { throw Error(e.message + " " + JSON.stringify(getState().items.order.slice(-6).map(id => getState().items.byId[id])).slice(0, 3500)); });
    await report("METRIC agent steps " + list.length + " in ms " + Math.round(performance.now() - start));
    return last().text.split("\n=====\n");
  };
  const has = (text, ...wants) => { for (const want of wants) if (!text.includes(want)) throw Error("not in the page: " + want + " — " + text); };
  const [opened] = await steps([{ action: "open", target: "shop.html" }]);
  await report("METRIC agent reads " + JSON.stringify(opened));
  has(opened, "Shop — shop.html", "window 1280×816", "# Shop", "Pick one size.", 'radio "Small"', 'field "Name"', 'select "Bean" = "House"', 'button "Off" (disabled)', "could not load", '"Cup", broken');
  if (opened.includes("secret") || opened.includes("wider")) throw Error("hidden text, or a width that is right: " + opened);
  const ref = name => +opened.match(new RegExp("\\[(\\d+)\\] [a-z ]+" + JSON.stringify(name)))[1];
  const open = { action: "open", target: "shop.html" };
  const wrong = await steps([{ action: "read" }, open, { action: "click", ref: ref("Under") }, { action: "click", ref: ref("Off") }, { action: "click", ref: 99 }, { action: "click", ref: ref("Away") }, { action: "open", target: "../x.html" }, { action: "open", target: "https://example.com" }]);
  has(wrong[0], "Use open first"); has(wrong[2], "covered by i.lid"); has(wrong[3], "disabled"); has(wrong[4], "no [99]"); has(wrong[5], "example.com, which is not on this machine"); has(wrong[6], "outside"); has(wrong[7], "this machine");
  const said = await steps([open, { action: "click", ref: ref("Large") }, { action: "type", ref: ref("Name"), text: "Ann" }, { action: "type", ref: ref("Bean"), text: "Dark roast" }, { action: "click", ref: ref("Name") }, { action: "press", text: "Enter" }]);
  await report("METRIC agent says " + JSON.stringify(said.map(s => s.slice(0, 260))));
  has(said[1], 'radio "Large" (checked'); has(said[2], '= "Ann"'); has(said[5], "Ordered l, Ann, Dark roast", 'console.error: late {"code":7}');
  if (browserTabs() !== tabs) throw Error("the user's tabs changed");
  await wait(300); await snap(0, "agent-page.png");
  await driver("hide"); await wait(500);
  const narrow = await steps([open, { action: "screenshot", width: 390 }]), dark = await steps([{ ...open, dark: true }, { action: "screenshot" }]);
  await driver("show"); await wait(500);
  has(narrow[0], "ready"); has(narrow[1], "window 390×816", "wider than the window", "pictures"); has(dark[1], "window 1280×816", "pictures");
  await Versta.openSession(session);
  await until(() => getState().current?.id === session && getState().inspector?.browser, "not back on the original page");
  if (JSON.stringify(getState().inspector.browser.tabs) !== original) throw Error("the user's pages changed");
}

// An agent's panel, written bit by bit: what is there works at once, what was
// chosen stays, and the numbers follow without the agent.
async function panels() {
  const trip = { title: "三天两晚预算", blocks: [
    { type: "range", id: "people", label: "人数", min: 1, max: 8, value: 2, unit: "人" },
    { type: "choice", id: "fare", label: "交通", options: [{ label: "高铁二等", value: 553 }, { label: "高铁一等", value: 933 }] },
    { type: "toggle", id: "hotel", label: "含酒店", value: true },
    { type: "number", id: "food", label: "每天餐费", min: 0, max: 2000, value: 150, unit: "元" },
    { type: "metrics", items: [{ label: "总价", value: "people*(fare+food*3) + if(hotel, ceil(people/2)*960, 0)", unit: "¥" }, { label: "人均", value: "fare+food*3 + if(hotel, ceil(people/2)*960/people, 0)", unit: "¥", note: "两人一间" }] },
    { type: "bars", labels: ["交通", "餐饮", "酒店"], values: ["people*fare", "people*food*3", "if(hotel, ceil(people/2)*960, 0)"], unit: "¥" },
    { type: "ask", label: "换个更便宜的日期", text: "哪几天更便宜？" }] };
  const growth = { title: "两种方案", blocks: [
    { type: "columns", columns: [
      [{ type: "callout", tone: "good", text: "按年付更省" }, { type: "steps", items: [{ title: "核对人数", text: "含兼职" }, { title: "选方案" }] }],
      [{ type: "callout", tone: "warn", text: "月付可随时停" }, { type: "flow", labels: ["试用", "评估", "购买"] }]] },
    { type: "line", x: { label: "月份", from: 0, to: 24 }, series: [{ name: "按月", y: "99*x" }, { name: "按年", y: "899*ceil(x/12)" }], unit: "¥" },
    { type: "line", labels: ["一月", "二月", "三月", "四月", "五月"], series: [{ name: "净利润", values: [-12, 4, 18, 9, 31] }], unit: "万" },
    { type: "tabs", labels: ["按月", "按年"], panels: [[{ type: "table", rows: [["项目", "价格"], ["基础", "99"], ["团队", "299"]] }], [{ type: "text", text: "每年 899 元" }]] }] };
  const fenced = panel => "\x60\x60\x60loomkit\n" + JSON.stringify(panel) + "\n\x60\x60\x60";
  const text = fenced(trip) + "\n\n" + fenced(growth);
  await Versta.maximizeInspector(false);
  await wait(500);
  await until(() => !$(".win.expanded-files"), "files still over the session");
  const base = getState();
  const show = (value, streaming) => globalThis.testView({ ...base, items: { order: ["p"], structureRev: 1, byId: { p: { id: "p", kind: "agent_message", text: value, streaming } } } });
  const from = text.indexOf('{"type":"choice"');
  show(text.slice(0, from), true);
  const slider = await until(() => $(".loom-panel input[type=range]"), "no slider while the panel is written");
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(slider, "4");
  slider.dispatchEvent(new Event("input", { bubbles: true }));
  await until(() => $(".loom-panel").innerText.includes("4人"), "the slider does nothing yet");
  for (let i = from; i < text.length; i += 23) { show(text.slice(0, i), true); await wait(4); }
  show(text, false);
  await until(() => document.querySelectorAll(".loom-panel").length === 2, "panels missing");
  if (!slider.isConnected) throw Error("the slider was made anew");
  const [first, second] = document.querySelectorAll(".loom-panel");
  first.scrollIntoView({ block: "start" });
  await until(() => first.innerText.includes("¥5,932"), "wrong total");
  first.querySelector("[role=switch]").click();
  await until(() => first.innerText.includes("¥4,012"), "the total does not follow the switch");
  first.querySelector("[role=switch]").click();
  for (const panel of [first, second]) for (const el of panel.querySelectorAll("*"))
    if (!el.closest(".loom-hidden") && el.getBoundingClientRect().right > panel.getBoundingClientRect().right + 1) throw Error("out of the panel: " + el.className);
  for (const theme of ["dark", "light"]) {
    await driver("look-" + theme);
    await wait(500);
    show(text, false);
    first.scrollIntoView({ block: "start" });
    await wait(200);
    await snap(0, "loom-" + theme + ".png");
    second.scrollIntoView({ block: "end" });
    const plot = second.querySelector(".loom-area"), r = plot.getBoundingClientRect();
    plot.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: r.left + r.width * .7, clientY: r.top + 20 }));
    await wait(200);
    if (!second.querySelector(".loom-tip")) throw Error("no reading under the pointer");
    await snap(0, "loom2-" + theme + ".png");
  }
  Array.from(first.querySelectorAll("button")).find(b => b.innerText.includes("便宜")).click();
  await until(() => $(".composer textarea").value.includes("哪几天更便宜"), "the question is not in the draft");

  // Inputs and metrics take the columns the panel has room for.
  const names = ["客单价", "每天杯数", "每月营业天数", "月房租", "店员人数", "人均月成本", "每杯豆子和耗材", "水电杂费"];
  const maxes = [120, 160, 31, 60000, 6, 15000, 30, 10000], units = ["元", "杯", "天", "元", "人", "元", "元", "元"], values = [58, 45, 26, 15000, 2, 6500, 9, 2500];
  const income = "a0*a1*a2", cost = "a6*a1*a2+a4*a5+a3+a7";
  const shop = { title: "山隅月度盈亏", blocks: [
    ...names.map((label, i) => ({ type: "range", id: "a" + i, label, min: 0, max: maxes[i], value: values[i], unit: units[i] })),
    { type: "metrics", items: [["月杯数", "a1*a2", "杯"], ["月收入", income, "元"], ["原料耗材", "a6*a1*a2", "元"], ["人工", "a4*a5", "元"], ["月成本", cost, "元"], ["月利润", income + "-(" + cost + ")", "元"], ["利润率", "100*(" + income + "-(" + cost + "))/(" + income + ")", "%"], ["保本每天杯数", "(a4*a5+a3+a7)/((a0-a6)*a2)", "杯"]].map(([label, value, unit]) => ({ label, value, unit })) },
    { type: "ask", label: "按真实房租重算", text: "按真实房租重算" }, { type: "ask", label: "加一个外卖渠道", text: "加一个外卖渠道" }] };
  await Versta.showInspector(false, "");
  await until(() => !$(".main.with-insp"), "the pane stays");
  await wait(500);
  globalThis.testOwnsView = true;
  base.inspector = null;
  show(fenced(shop), false);
  const columns = q => getComputedStyle($(q)).gridTemplateColumns.split(" ").length;
  for (const [width, inputs, metrics] of [[620, 2, 4], [470, 2, 3], [340, 1, 2]]) {
    const box = await until(() => $(".loom-panel")?.innerText.includes("水电杂费") && $(".loom-panel"), "no panel");
    box.style.width = width + "px";
    await wait(250);
    await report("METRIC panel " + [width, columns(".loom-fields"), columns(".loom-metrics"), Math.round(box.getBoundingClientRect().height)]);
    if (columns(".loom-fields") !== inputs || columns(".loom-metrics") !== metrics) throw Error("columns at " + width + ": " + columns(".loom-fields") + ", " + columns(".loom-metrics"));
    for (const el of box.querySelectorAll("*")) if (el.getBoundingClientRect().right > box.getBoundingClientRect().right + 1) throw Error("out of the panel at " + width + ": " + el.className);
    box.scrollIntoView({ block: "start" });
    await wait(150);
    await snap(0, "fit-" + width + ".png");
  }
  // A complete reply, including one reopened from history, needs a click.
  // Only subsequent edits to this live tool should cause a local recompute.
  const memory = fenced({ title: "内存试算", blocks: [
    { type: "range", id: "budget", label: "内存上限", min: 160, max: 608, step: 64, value: 352 },
    { type: "tool", v: 1, steps: [
      { id: "fits", over: 8, where: "96+64*x<=budget", map: "x" },
      { id: "best", over: "fits", initial: 0, reduce: "max(acc,x)" },
    ], outputs: [
      { type: "metrics", items: [{ label: "并发数", value: "best" }] },
      { type: "text", when: "best<2", text: "当前内存只能串行处理" },
    ] },
  ] });
  show(memory, false);
  const runTool = await until(() => $(".loom-panel")?.innerText.includes("内存试算") &&
    $(".loom-panel > button"), "no local tool action");
  if ($(".loom-metrics")) throw Error("history auto-ran a calculation");
  runTool.click();
  await until(() => $(".loom-metrics dd")?.innerText === "4", "local worker did not calculate");
  const budget = $(".loom-panel input");
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(budget, "160");
  budget.dispatchEvent(new Event("input", { bubbles: true }));
  await until(() => $(".loom-metrics dd")?.innerText === "1" &&
    $(".loom-panel").innerText.includes("只能串行"), "local tool did not respond to its inputs");
  show("Plain text", false);
  await until(() => !$(".loom-panel"), "tool not unmounted");
  show(memory, false);
  await until(() => $(".loom-panel > button"), "reopened tool auto-ran");
  if ($(".loom-metrics")) throw Error("reopened tool restored a live worker");
  await report("METRIC interactive worker validated");

  // An uneven last batch should stop at zero even on repeated clicks.
  show(fenced({ title: "Queue", blocks: [
    { type: "stepper", id: "left", label: "Left", action: "Next", min: 0, max: 5, step: -2, value: 5 },
    { type: "metrics", items: [{label: "Processed", value: "5-left"}] },
  ] }), false);
  const advance = await until(() => $(".loom-stepper button:last-child"), "stepper not mounted");
  for (let i = 0; i < 4; i++) advance.click();
  await until(() => advance.disabled && $(".loom-stepper b").textContent === "0" &&
    $(".loom-metrics dd").textContent === "5", "batch count exceeded the limit");
  $(".loom-stepper button").click();
  await until(() => !advance.disabled && $(".loom-stepper b").textContent === "5", "reset did not restore the count");
  await report("METRIC stepper bounds, formula and reset validated");

  // A real fixture reply gives the host a panel identity for the draft check.
  globalThis.testOwnsView = false;
  const source = `
    const n = event.id === "four" ? 4 : 2;
    return {draft: "并发数设为 " + n, view: [
      {type:"drawing", label:"并发数", width:160, height:72, items:[
        {type:"rect", x:16, y:36, width:48, height:24, id:"two", label:"2", selected:n===2},
        {type:"rect", x:96, y:12, width:48, height:48, id:"four", label:"4", selected:n===4},
        {type:"text", x:40, y:53, text:"2", anchor:"middle", fill:"surface"},
        {type:"text", x:120, y:41, text:"4", anchor:"middle", fill:"surface"}
      ]}
    ]}`;
  const project = import.meta.env.VERSTA_TEST_PROJECT;
  const app = fenced({ title: "选择并发数", blocks: [{ type: "app", v: 1, project, source }] });
  await Versta.submit(getState().current.id, "script " + JSON.stringify([app]));
  const launch = await until(() => !getState().composer.busy && $(".loom-app-actions button:enabled"), "no app action");
  if ($(".loom-app-content, .loom-app-draft, .loom-app[aria-busy=true]")) throw Error("app ran before launch");
  const draft = () => $(".composer textarea").value, before = draft();
  launch.click();
  await until(() => $(".loom-app-draft .sel")?.textContent === "并发数设为 2", "app did not render");
  const [two, four] = document.querySelectorAll(".loom-drawing g[role=button]");
  const press = key => document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
  two.focus();
  press("ArrowRight");
  if (document.activeElement !== four) throw Error("keyboard did not reach the second bar");
  press("Enter");
  await until(() => four.getAttribute("aria-pressed") === "true" && $(".loom-app-draft .sel")?.textContent === "并发数设为 4", "app did not update the selection");
  if (draft() !== before) throw Error("app changed the composer before confirmation");
  for (const theme of ["dark", "light"]) {
    await driver("look-" + theme);
    $(".loom-app").scrollIntoView({ block: "center" });
    await wait(400);
    await snap(0, "app-" + theme + ".png");
  }
  $(".loom-app-draft button").click();
  const expected = [before, "并发数设为 4"].filter(Boolean).join("\n");
  await until(() => draft() === expected, "app draft did not reach the composer");
  if (project) {
    const [, check] = document.querySelectorAll(".loom-app-actions button:not(.link)");
    if (!check) throw Error("no revision check for the current project");
    check.click();
    await until(() => $(".ctab .revision-check input:enabled"), "missing test command in the inspector");
    await wait(400);
    await snap(0, "app-inspector.png");
    await report("METRIC interactive project review opened");
  }
  $(".loom-app-actions .link").click();
  await until(() => $(".loom-app-actions button:enabled") && !$(".loom-app-content, .loom-app-draft"), "app did not reset");
  if (draft() !== expected || getState().composer.busy) throw Error("reset disturbed the draft");
  await report("METRIC interactive app validated");
}
run().then(() => report("PASS"), e => report(String(e)));
