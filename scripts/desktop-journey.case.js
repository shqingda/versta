// Real bridge, store, workspace and window. Only the model is a fixture.
// Measure through the first animation callback after content reaches the DOM.
import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { getState } from "../web/src/store";

const report = bind("Versta.ReportTest", value => [value]);
const frame = () => new Promise(resolve => requestAnimationFrame(resolve));
const transcript = () => document.querySelector('.scroll[role="region"]')?.innerText ?? "";
async function until(read, name) {
  const start = performance.now();
  while (performance.now() - start < 15000) {
    if (read()) return;
    await frame();
  }
  throw Error(name + " not visible");
}

async function timed(label, action, visible) {
  const start = performance.now();
  await action();
  await until(visible, label);
  await frame();
  await report("METRIC " + label + " ms " + (performance.now() - start).toFixed(1));
}

async function run() {
  await until(() => document.querySelector(".composer textarea:enabled"), "composer");
  await report("READY");
  const { id, cwd } = getState().current;
  await timed("first response", () => Versta.submit(id, "latency probe"),
    () => transcript().includes("echo:"));
  await until(() => !getState().composer.busy, "turn end");
  await Versta.setMode("full");
  await Versta.submit(id, "edit queue.ts pending processed");
  await until(() => !getState().composer.busy && transcript().includes("tool said:"), "edit");
  await timed("open changes", () => Versta.showInspector(true, "uncommitted"),
    () => document.querySelector(".fileblk .name"));
  const name = document.querySelector(".fileblk .name");
  await timed("diff content", () => {
    if (name.getAttribute("aria-expanded") !== "true") name.click();
  }, () => document.querySelector(".fileblk")?.innerText.includes("processed"));
  await Versta.showInspector(false, "");
  await Versta.newSession(cwd);
  await until(() => {
    const current = getState().current?.id;
    return current && current !== id && !transcript().includes("tool said:");
  }, "new session");
  await timed("reopen transcript", () => Versta.openSession(id),
    () => getState().current?.id === id && transcript().includes("tool said:"));
}
run().then(() => report("PASS"), e => report(String(e)));
