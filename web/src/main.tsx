import { StrictMode, type ComponentType } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.gen.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/session.css";
import "./styles/panels.css";
import "./styles/terminal.css";
import "./styles/forms.css";
import "./styles/motion.css";
import "./styles/glass.css";
import { useWindowPrefs } from "./prefs";
import { start } from "./store";

// The settings window loads the same page with ?window=settings.
const settings = new URLSearchParams(location.search).get("window") === "settings";

function Root({ page: Page }: { page: ComponentType }) {
  useWindowPrefs();
  return <Page />;
}

async function show() {
  const started = start().catch((err: unknown) => console.error(err));
  const page = settings ? import("./components/Settings").then((m) => m.Settings) : import("./App").then((m) => m.App);
  // The first thing drawn is the window as it is, not an empty one.
  const [Page] = await Promise.all([page, started]);
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <Root page={Page} />
    </StrictMode>,
  );
}

void show();
