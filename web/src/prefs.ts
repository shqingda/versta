import { useEffect } from "react";
import { useView } from "./hooks";

const zoom: Record<string, string> = { small: "0.92", large: "1.1" };

/**
 * useWindowPrefs applies the settings every window follows: Reduce Motion
 * swaps the motion tokens (data-motion), and the text size zooms the page.
 */
export function useWindowPrefs() {
  const reduce = useView((s) => !!s.app?.reduceMotion);
  const size = useView((s) => s.app?.textSize) ?? "";
  useEffect(() => {
    // Off leaves the system's prefers-reduced-motion in charge.
    if (reduce) document.documentElement.dataset.motion = "reduce";
    else delete document.documentElement.dataset.motion;
  }, [reduce]);
  useEffect(() => {
    document.documentElement.style.zoom = zoom[size] ?? "";
  }, [size]);
}
