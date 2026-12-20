import { useEffect, useState } from "react";
import { Versta } from "../mygo";
import { useView } from "../hooks";
import { act } from "../actions";

// Settings travel back through a view patch independently of the RPC.
// Keep the released width until that patch arrives, even across another drag.
export function usePanelWidth(key: "sidebarWidth" | "inspectorWidth") {
  const saved = useView(s => s.app[key]) ?? 0;
  const [pending, setPending] = useState<{ width: number }>();
  useEffect(() => {
    if (pending?.width === saved) setPending(undefined);
  }, [pending, saved]);

  function save(width: number) {
    const request = { width };
    setPending(request);
    act(Versta.updateSettings({ [key]: width }).catch(error => {
      setPending(current => current === request ? undefined : current);
      throw error;
    }));
  }
  return [pending?.width ?? saved, save] as const;
}
