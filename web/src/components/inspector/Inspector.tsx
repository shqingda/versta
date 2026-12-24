import { ChevronDown, ChevronUp, Maximize2, Minimize2, X } from "lucide-react";
import { useContext, useMemo } from "react";
import { act } from "../../actions";
import { PanelContent, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { GlassTabs, IconButton, ToolButton, ToolGroup, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { part } from "../../part";
import { FormBones } from "../Bones";
import { BrowserTab } from "../BrowserTab";
import { Changes } from "./Changes";
import { FilesTab } from "./FilesTab";

const TerminalTab = part(() => import("../Terminal").then(m => m.TerminalTab), FormBones);

/** 右侧面板的外壳。退出动画期间仍显示关闭前的内容，所以经 PanelContent 传给各页。 */
export function Inspector() {
  const inspector = useView(s => s.inspector);
  const changes = useView(s => s.changes);
  const content = useMemo(() => inspector && changes ? { inspector, changes } : null, [inspector, changes]);
  const panel = usePresence(content);
  if (!panel.shown) return null;
  return (
    <aside className="insp m-side" ref={panel.ref} inert={panel.hidden} data-leaving={panel.hidden || undefined}>
      <PanelContent value={content ?? panel.shown}>
        <Body />
      </PanelContent>
    </aside>
  );
}

function Body() {
  const session = useView(s => s.current?.id);
  const insp = useContext(PanelContent)?.inspector;
  if (!insp) return null;
  return (
    <>
      <div className="itb" inert={insp.folded}>
        <GlassTabs tabs={insp.tabs} active={insp.tab} onSelect={id => act(Versta.showInspectorTab(id))} />
        <ToolGroup>
          <ToolButton title={(insp.maximized ? t.restorePane() : t.maximizePane()) + " ⇧⌘↩"} onClick={() => act(Versta.maximizeInspector(!insp.maximized))}>
            {insp.maximized ? <Minimize2 /> : <Maximize2 />}
          </ToolButton>
          {insp.maximized && <ToolButton title={t.close()} onClick={() => act(Versta.showInspector(false, ""))}><X /></ToolButton>}
        </ToolGroup>
      </div>
      {insp.tab === "files" ? <FilesTab key={session} /> : insp.tab === "terminal" ? <TerminalTab /> : insp.tab === "browser" ? <BrowserTab /> : <Changes />}
      {insp.maximized && <IconButton className="fold" title={insp.folded ? t.unfoldTabs() : t.foldTabs()} aria-expanded={!insp.folded}
        onClick={() => act(Versta.foldInspector(!insp.folded))}>{insp.folded ? <ChevronDown /> : <ChevronUp />}</IconButton>}
    </>
  );
}
