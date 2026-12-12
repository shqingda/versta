import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.gen.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/session.css";
import "./styles/panels.css";
import "./styles/forms.css";
import "./styles/motion.css";
import "./styles/glass.css";
import { useWindowPrefs } from "./prefs";
import { start } from "./store";

const App = lazy(() => import("./App").then((m) => ({ default: m.App })));
const Settings = lazy(() => import("./components/Settings").then((m) => ({ default: m.Settings })));

// The settings window loads the same page with ?window=settings.
const settings = new URLSearchParams(location.search).get("window") === "settings";

function Root() {
  const lang = useWindowPrefs();
  return <Suspense fallback={null}>{settings ? <Settings key={lang} /> : <App key={lang} />}</Suspense>;
}

start();
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
