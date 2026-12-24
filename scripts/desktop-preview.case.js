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
  if (location.search.includes("window=settings")) return;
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
  await until(() => $(".page-card img"), "the card has no picture of the page");
  await wait(500);
  await snap(0, "open.png");
  await snap(1, "page.png");

  // What opens over the page is not behind it.
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "k", code: "KeyK", metaKey: true, bubbles: true, cancelable: true }));
  await until(() => $(".scrim:not([hidden])"), "no palette");
  await until(async () => !(await driver("page?")), "the page covers the palette");
  document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
  await until(() => driver("page?"), "the page did not come back");

  // It follows its file.
  await Versta.submit(getState().current.id, "edit design/index.html one two");
  await until(() => driver("page-title ran two"), "the page was not loaded again");
  await until(() => !getState().composer.busy, "turn still runs");
  await report("METRIC page follows its file");

  // Marks: a picked element and a box.
  const mark = await until(() => document.querySelector('.btab [aria-pressed]'), "no button to mark the page");
  mark.click();
  await until(() => getState().inspector.browser.marking, "not marking");
  await wait(400);
  await click(80, 215);
  const room = $(".bframe.room").getBoundingClientRect();
  // The tools are in the middle at the bottom: pick, pen, box, text | undo, close, done.
  const y = room.height - 37;
  await click(room.width / 2 - 48, y);
  for (const [type, x, y] of [[1, 30, 300], [6, 90, 340], [6, 180, 380], [2, 180, 380]]) { await driver(`page ${type} ${x} ${y}`); await wait(60); }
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

  // The files tab shows it still, and the page's end is clear of the composer.
  await Versta.pickFile("still.html");
  await Versta.showInspectorTab("files");
  await Versta.maximizeInspector(true);
  const frame = await until(() => $(".page-preview")?.contentDocument?.querySelector("footer") && $(".page-preview"), "no still page");
  await until(() => $(".win.expanded-files"), "files not expanded");
  await wait(700);
  const doc = frame.contentDocument.documentElement;
  doc.scrollTop = 1e6;
  await wait(200);
  const footer = frame.contentDocument.querySelector("footer").getBoundingClientRect();
  const after = frame.contentWindow.getComputedStyle(doc, "::after");
  if (after.backgroundColor !== "rgb(20, 40, 60)") throw Error("a blank strip under the page: " + after.backgroundColor);
  const top = $(".composer").getBoundingClientRect().top - frame.getBoundingClientRect().top;
  if (footer.bottom > top + 1) throw Error(`the page ends under the composer: ${footer.bottom} > ${top}`);
  if (frame.parentElement.scrollHeight > frame.parentElement.clientHeight) throw Error("two scrolls");
  await snap(0, "still.png");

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
}
run().then(() => location.search.includes("window=settings") ? undefined : report("PASS"), e => report(String(e)));
