import { useLayoutEffect, useRef, useState } from "react";

export function useComposerMeasure() {
  const measure = useRef<HTMLDivElement>(null);
  const [wrapped, setWrapped] = useState(false);
  // Measure at the single-row width even after moving the buttons below the text.
  // Otherwise the extra space can unwrap the last word and oscillate between layouts.
  useLayoutEffect(() => {
    const probe = measure.current!;
    const check = () => setWrapped(probe.offsetHeight > 20);
    const observer = new ResizeObserver(check);
    observer.observe(probe);
    check();
    return () => observer.disconnect();
  }, []);
  return { measure, wrapped };
}
