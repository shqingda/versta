import { useEffect, useState } from "react";

/**
 * True once `on` has held for `ms`. A draft is saved within a few milliseconds
 * after every pause in typing: a notice shown at once would push the composer
 * down and let it spring back each time.
 */
export function useLasting(on: boolean, ms: number): boolean {
  const [lasting, setLasting] = useState(false);
  useEffect(() => {
    if (!on) return;
    const id = setTimeout(() => setLasting(true), ms);
    return () => {
      clearTimeout(id);
      setLasting(false);
    };
  }, [on, ms]);
  return on && lasting;
}
