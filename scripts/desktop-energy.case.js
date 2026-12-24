// Leaves the window alone in each of its states long enough to be measured
// from outside (scripts/desktop-errors.mjs --energy).
import { bind } from "mygo-runtime";
import { Versta } from "../web/src/mygo";
import { getState } from "../web/src/store";

const report = bind("Versta.ReportTest", value => [value]);
const driver = bind("Versta.WindowTest", value => [value]);
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));

async function measure(what) {
  await wait(2000);
  await report("METRIC ENERGY " + what);
  await wait(10000);
}

async function run() {
  while (!document.querySelector(".composer textarea:enabled")) await wait(50);
  await report("READY");
  // VITE_ENERGY names the states to look at, all of them by default.
  const only = import.meta.env.VITE_ENERGY, wanted = what => !only || only.split(",").includes(what);
  const during = async (what, prompt) => {
    if (!wanted(what)) return;
    await Versta.submit(getState().current.id, prompt);
    while (!getState().composer.busy) await wait(50);
    await measure(what);
    await Versta.cancel(getState().current.id);
    while (getState().composer.busy) await wait(50);
  };
  if (wanted("idle")) await measure("idle");
  await during("waiting", "slow");
  await during("asking", "marathon energy 400 300");
  if (wanted("closed")) {
    await driver("hide");
    await measure("closed");
  }
}
if (!location.search.includes("window=settings")) run().then(() => report("PASS"), e => report(String(e)));
