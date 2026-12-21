import { usePendingValue } from "./usePendingValue";
import { Versta } from "../mygo";
import { useView } from "../hooks";

// Settings travel back through a view patch independently of the RPC.
// Keep the released width until that patch arrives, even across another drag.
export function usePanelWidth(key: "sidebarWidth" | "inspectorWidth") {
  const saved = useView(s => s.app[key]) ?? 0;
  const [width, commit] = usePendingValue(saved);
  return [width, (value: number) => commit(value, () => Versta.updateSettings({ [key]: value }))] as const;
}
