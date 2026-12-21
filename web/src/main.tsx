import { StrictMode, useLayoutEffect, type ComponentType } from "react";
import { createRoot } from "react-dom/client";
import "./styles/index.css";
import { App } from "./App";
import { useWindowPrefs } from "./prefs";
import { useView } from "./hooks";
import { start } from "./store";

// The settings window loads the same page with ?window=settings.
const settings = new URLSearchParams(location.search).get("window") === "settings";

function Root({ page: Page }: { page: ComponentType }) {
  useWindowPrefs();
  const ready = useView(s => s.app.connection === "disconnected" || !!s.app.error ||
    (settings ? !!s.settings : s.app.connection === "ready" || !!s.items.order.length || !!s.current?.start));
  useLayoutEffect(() => {
    const root = document.documentElement;
    if (!ready || !root.dataset.boot) return;
    const visible = root.dataset.boot === "visible" && parseFloat(getComputedStyle(root).getPropertyValue("--boot-opacity")) > 0;
    delete root.dataset.boot;
    document.getElementById("boot-retry")?.remove();
    // Fade just the arriving content. Never fade the window background.
    if (visible && !root.dataset.motion && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      document.querySelectorAll(".session-stage .col, .empty-stage .nhero, .swin .pcol").forEach(el =>
        el.animate([{ opacity: .65 }, { opacity: 1 }], { duration: 120, easing: "ease-out" }));
    }
  }, [ready]);
  return <Page />;
}

// Suppress macOS WKWebView's default browser context menu ("Reload / Play All
// Animations") on blank app surfaces while preserving native text menus inside
// inputs, editable fields, and active text selections.
window.addEventListener("contextmenu", (e) => {
  if (e.defaultPrevented) return;
  const el = e.target as HTMLElement | null;
  if (el && (el.closest("input, textarea, [contenteditable='true']") || window.getSelection()?.toString())) {
    return;
  }
  e.preventDefault();
});

async function show() {
  const started = start().catch((err: unknown) => console.error(err));
  const page = settings ? import("./components/settings/Settings").then((m) => m.Settings) : Promise.resolve(App);
  // The first thing drawn is the window as it is, not an empty one.
  const [Page] = await Promise.all([page, started]);
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <Root page={Page} />
    </StrictMode>,
  );
}

void show().catch(error => {
  console.error(error);
  document.getElementById("boot-retry")?.removeAttribute("hidden");
});
