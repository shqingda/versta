import { useEffect, useLayoutEffect } from "react";
import { useView } from "./hooks";
import { messages, messagesIn, type Messages } from "./locales";

const zoom: Record<string, string> = { small: "0.92", large: "1.1" };
const systemMessages: Messages = { ...messages };
let appliedLang = "";

/** Returns en when the active UI locale is English, otherwise zh. */
export function bi(zh: string, en: string): string {
  return messages.language() === "Language" ? en : zh;
}

/** Has the system's glass, which keeps the look it was made in, made anew whenever the page turns light or dark. */
function remakeGlass() {
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const root = document.documentElement;
  let frame = 0;
  const remake = () => {
    cancelAnimationFrame(frame);
    root.dataset.reglass = "";
    frame = requestAnimationFrame(() => { frame = requestAnimationFrame(() => { delete root.dataset.reglass; }); });
  };
  dark.addEventListener("change", remake);
  return () => {
    dark.removeEventListener("change", remake);
    cancelAnimationFrame(frame);
    delete root.dataset.reglass;
  };
}

/**
 * useWindowPrefs applies the settings every window follows: Reduce Motion
 * swaps the motion tokens (data-motion), the text size zooms the page,
 * language switches the active locale live without touching readonly mygo
 * globals, and the accent, glass and Reduce Transparency set data-accent,
 * data-glass and data-transparency.
 */
export function useWindowPrefs(): string {
  const size = useView((s) => s.app?.textSize) ?? "";
  const theme = useView(s => s.app.windowTheme);
  useLayoutEffect(() => {
    if (!theme) return;
    const root = document.documentElement;
    if (theme === "dark" || theme === "light") root.dataset.theme = theme;
    else delete root.dataset.theme;
    try {
      localStorage.setItem("windowTheme", theme);
      localStorage.setItem("windowZoom", zoom[size] ?? "");
    } catch { /* Storage may be disabled. */ }
  }, [theme, size]);
  useEffect(remakeGlass, []);
  const reduce = useView((s) => !!s.app?.reduceMotion);
  const language = useView((s) => s.app?.language) ?? "";
  if (language !== appliedLang) {
    appliedLang = language;
    Object.assign(messages, language ? messagesIn(language) : systemMessages);
  }
  useLayoutEffect(() => {
    document.documentElement.lang = language || navigator.language || "zh-Hans";
  }, [language]);
  useLayoutEffect(() => {
    // Off leaves the system's prefers-reduced-motion in charge.
    if (reduce) document.documentElement.dataset.motion = "reduce";
    else delete document.documentElement.dataset.motion;
  }, [reduce]);
  useLayoutEffect(() => {
    if (!theme) return;
    const root = document.documentElement.style;
    root.zoom = zoom[size] ?? "";
    // The traffic lights do not zoom: --bar keeps the toolbar level with them.
    root.setProperty("--zoom", zoom[size] ?? "1");
  }, [size, theme]);
  const accent = useView((s) => s.app?.accent) ?? "";
  const sidebar = useView((s) => s.app?.sidebar);
  useLayoutEffect(() => {
    if (!theme) return;
    const root = document.documentElement;
    if (sidebar === "flush") root.dataset.sidebar = sidebar;
    else delete root.dataset.sidebar;
    try {
      localStorage.setItem("sidebar", sidebar ?? "");
    } catch { /* Storage can be unavailable in a WebView. */ }
  }, [sidebar, theme]);
  const glass = useView((s) => s.app?.glass) ?? "";
  const solid = useView((s) => !!s.app?.reduceTransparency);
  const code = useView((s) => s.app?.codeTheme) ?? "";
  useLayoutEffect(() => {
    if (code) document.documentElement.dataset.code = code;
    else delete document.documentElement.dataset.code;
  }, [code]);
  useLayoutEffect(() => {
    if (!theme) return;
    const d = document.documentElement.dataset;
    if (accent) d.accent = accent;
    else delete d.accent;
    if (glass) d.glass = glass;
    else delete d.glass;
    // Off leaves the system's prefers-reduced-transparency in charge.
    if (solid) d.transparency = "reduce";
    else delete d.transparency;
    try {
      localStorage.setItem("glass", glass);
    } catch { /* Storage can be unavailable in a WebView. */ }
  }, [accent, glass, solid, theme]);
  return language;
}
