import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.gen.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/session.css";
import "./styles/panels.css";
import "./styles/forms.css";
import "./styles/motion.css";
import "./styles/glass.css";
import { App } from "./App";
import { Settings } from "./components/Settings";
import { useWindowPrefs } from "./prefs";
import { start } from "./store";

// The settings window loads the same page with ?window=settings.
const settings = new URLSearchParams(location.search).get("window") === "settings";

function Root() {
  useWindowPrefs();
  return settings ? <Settings /> : <App />;
}

start();
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
