import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.gen.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/session.css";
import "./styles/panels.css";
import "./styles/motion.css";
import { App } from "./App";
import { start } from "./store";

start();
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
