import { useContext, useLayoutEffect, useMemo, useState } from "react";
import { PanelContent, useView } from "../../hooks";
import { usePresence } from "@versta/ui";
import { part } from "../../part";
import { FormBones } from "../Bones";
import { BrowserTab } from "../BrowserTab";
import { Changes } from "./Changes";
import { FilesTab } from "./FilesTab";
import { NewTab } from "./NewTab";
import { Narrow } from "./Pane";
import { PanelStrip } from "./PanelStrip";

const TerminalTab = part(() => import("../Terminal").then(m => m.TerminalTab), FormBones);

/** 正文加目录至少要这么宽，再窄目录就盖在正文上。 */
const roomy = 560;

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
  const content = useContext(PanelContent);
  const [el, ref] = useState<HTMLDivElement | null>(null);
  const [narrow, setNarrow] = useState(true);
  useLayoutEffect(() => {
    if (!el) return;
    const fit = () => setNarrow(el.offsetWidth < roomy);
    fit();
    const size = new ResizeObserver(fit);
    size.observe(el);
    return () => size.disconnect();
  }, [el]);
  const insp = content?.inspector;
  if (!insp) return null;
  return (
    <Narrow value={narrow}>
      <div className="pstack" ref={ref}>
        <PanelStrip insp={insp} changes={content.changes} />
        {insp.tab === "files" ? <FilesTab key={session} />
          : insp.tab === "terminal" ? <TerminalTab />
          : insp.tab === "browser" ? <BrowserTab />
          : insp.tab === "new" ? <NewTab key={insp.front} />
          : <Changes />}
      </div>
    </Narrow>
  );
}
