import { useEffect } from "react";
import { useView } from "./hooks";

const zoom: Record<string, string> = { small: "0.92", large: "1.1" };

const g = globalThis as { mygo?: { locale?: string | (() => string) } };
const initialLocale = typeof g.mygo?.locale === "function" ? g.mygo.locale() : (g.mygo?.locale ?? "");

/**
 * useWindowPrefs applies the settings every window follows: Reduce Motion
 * swaps the motion tokens (data-motion), the text size zooms the page,
 * language switches the active locale live, and the accent, glass and
 * Reduce Transparency set data-accent, data-glass and data-transparency.
 */
export function useWindowPrefs(): string {
  const reduce = useView((s) => !!s.app?.reduceMotion);
  const size = useView((s) => s.app?.textSize) ?? "";
  const language = useView((s) => s.app?.language) ?? "";
  // Apply locale synchronously before children render so t.* reads the new language.
  const nextLocale = language || initialLocale;
  if (g.mygo) {
    if (g.mygo.locale !== nextLocale) g.mygo.locale = nextLocale;
  } else if (nextLocale) {
    g.mygo = { locale: nextLocale };
  }
  useEffect(() => {
    document.documentElement.lang = nextLocale || navigator.language || "zh-Hans";
  }, [nextLocale]);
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
