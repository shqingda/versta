import { SheetPresence } from "@versta/ui";
import { useState } from "react";
import { useView } from "../hooks";
import { FormBones } from "../components/Bones";
import { part } from "../part";

const Rewind = part(() => import("../components/Rewind").then((m) => m.Rewind));
const AddAccount = part(() => import("../components/AddAccount").then((m) => m.AddAccount));
const Inspector = part(() => import("../components/inspector/Inspector").then((m) => m.Inspector), InspectorWait);

function InspectorWait() {
  const open = useView(s => !!s.inspector);
  return open ? <aside className="insp" aria-busy="true"><FormBones /></aside> : null;
}
const Settings = part(() => import("../components/settings/Settings").then((m) => m.Settings));
const Palette = part(() => import("../components/Palette").then((m) => m.Palette));

/** Stays true once flag has been true, so lazy panels keep exit animations. */
function useEver(flag: boolean | undefined): boolean {
  const [seen, setSeen] = useState(!!flag);
  if (flag && !seen) setSeen(true);
  return seen;
}


export function GlobalOverlays({ adding, close }: { adding: boolean; close: () => void }) {
  const rewind = useView(s => s.current?.rewind);
  const sessionId = useView(s => s.current?.id);
  const login = useView((s) => s.app.loginEntry);
  const inspector = useView((s) => !!s.inspector);
  const palette = useView((s) => !!s.palette);
  const settings = useView((s) => !!s.settings);
  const loadInspector = useEver(inspector);
  const loadPalette = useEver(palette);
  return <>
      <SheetPresence>{settings && <Settings />}</SheetPresence>
      <SheetPresence>{rewind && sessionId && <Rewind key={rewind.seq} value={rewind} session={sessionId} />}</SheetPresence>
      {login && <AddAccount open={adding} s={login} onClose={close} />}
      {loadInspector && <Inspector />}
      {loadPalette && <Palette />}
  </>;
}

export function preloadOverlays() {
  for (const p of [Palette, Inspector, Settings]) void p.load().catch(() => {});
}
