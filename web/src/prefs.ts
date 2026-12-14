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

/**
 * useWindowPrefs applies the settings every window follows: Reduce Motion
 * swaps the motion tokens (data-motion), the text size zooms the page,
 * language switches the active locale live without touching readonly mygo
 * globals, and the accent, glass and Reduce Transparency set data-accent,
 * data-glass and data-transparency.
 */
export function useWindowPrefs(): string {
  const reduce = useView((s) => !!s.app?.reduceMotion);
  const size = useView((s) => s.app?.textSize) ?? "";
  const language = useView((s) => s.app?.language) ?? "";
  if (language !== appliedLang) {
    appliedLang = language;
    Object.assign(messages, language ? messagesIn(language) : systemMessages);
  }
  useEffect(() => {
    document.documentElement.lang = language || navigator.language || "zh-Hans";
  }, [language]);
  useEffect(() => {
    // Off leaves the system's prefers-reduced-motion in charge.
    if (reduce) document.documentElement.dataset.motion = "reduce";
    else delete document.documentElement.dataset.motion;
  }, [reduce]);
  useEffect(() => {
    const root = document.documentElement.style;
    root.zoom = zoom[size] ?? "";
    // The traffic lights do not zoom: --bar keeps the toolbar level with them.
    root.setProperty("--zoom", zoom[size] ?? "1");
  }, [size]);
  const accent = useView((s) => s.app?.accent) ?? "";
  const sidebar = useView((s) => s.app?.sidebar);
  useLayoutEffect(() => {
    const root = document.documentElement;
    if (sidebar === "flush") root.dataset.sidebar = sidebar;
    else delete root.dataset.sidebar;
    try {
      localStorage.setItem("sidebar", sidebar ?? "");
    } catch { /* Storage can be unavailable in a WebView. */ }
  }, [sidebar]);
  const glass = useView((s) => s.app?.glass) ?? "";
  const solid = useView((s) => !!s.app?.reduceTransparency);
  const code = useView((s) => s.app?.codeTheme) ?? "";
  useEffect(() => {
    if (code) document.documentElement.dataset.code = code;
    else delete document.documentElement.dataset.code;
  }, [code]);
  useEffect(() => {
    const d = document.documentElement.dataset;
    if (accent) d.accent = accent;
    else delete d.accent;
    if (glass) d.glass = glass;
    else delete d.glass;
    // Off leaves the system's prefers-reduced-transparency in charge.
    if (solid) d.transparency = "reduce";
    else delete d.transparency;
  }, [accent, glass, solid]);
  return language;
}
