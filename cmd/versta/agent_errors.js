// Keeps what goes wrong in the page, for the agent that made it. It runs with
// the page's own scripts, before them.
(() => {
  const errors = [], add = text => { if (errors.length < 30) errors.push(String(text).replace(/\s+/g, " ").slice(0, 400)); };
  const show = v => { try { return v instanceof Error ? v.stack?.includes(v.message) ? v.stack : v + " " + (v.stack || "") : typeof v === "object" ? JSON.stringify(v) : String(v); } catch { return String(v); } };
  addEventListener("error", e => {
    if (e.target && e.target !== window) add("could not load " + (e.target.src || e.target.href || e.target.tagName));
    else add(`${e.message} (${(e.filename || "").split("/").pop()}:${e.lineno})`);
  }, true);
  addEventListener("unhandledrejection", e => add("unhandled rejection: " + show(e.reason)));
  const error = console.error;
  console.error = function (...args) { add("console.error: " + args.map(show).join(" ")); return error.apply(this, args); };
  Object.defineProperty(globalThis, "verstaErrors", { value: () => JSON.stringify(errors.splice(0)) });
})();
