import { StrictMode, type ComponentType } from "react";
import { createRoot } from "react-dom/client";
import "./styles/index.css";
import { App } from "./App";
import { useWindowPrefs } from "./prefs";
import { start } from "./store";

// The settings window loads the same page with ?window=settings.
const settings = new URLSearchParams(location.search).get("window") === "settings";

function Root({ page: Page }: { page: ComponentType }) {
  useWindowPrefs();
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

void show();
