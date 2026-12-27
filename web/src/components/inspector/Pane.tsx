import { ChevronDown, ChevronUp, Ellipsis } from "lucide-react";
import { createContext, type ReactNode, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { IconButton, Menu, usePresence } from "@versta/ui";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { PanelRight } from "../Icons";

/** 面板窄到放不下正文加目录。 */
export const Narrow = createContext(false);

/**
 * 面板里每种内容共用的外壳：一行说明、正文、目录和底部。
 * 面板窄时目录盖住正文；alone 是只有目录、没有正文。
 */
export function Pane({ kind, bar, list, alone, foot, children }: {
  kind: string; bar: ReactNode; list?: ReactNode; alone?: boolean; foot?: ReactNode; children?: ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const side = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const narrow = useContext(Narrow);
  const insp = useContext(PanelContent)?.inspector;
  const maximized = !!insp?.maximized;
  const listed = !!list;
  // The composer stands on the foot and left of the list, over a maximized panel.
  useLayoutEffect(() => {
    const win = root.current?.closest<HTMLElement>(".win");
    if (!win || !maximized) return;
    const place = () => {
      win.style.setProperty("--tuck-bottom", (end.current?.offsetHeight ?? 0) + "px");
      win.style.setProperty("--tuck-right", (alone ? 0 : side.current?.offsetWidth ?? 0) + "px");
    };
    place();
    const size = new ResizeObserver(place);
    for (const el of [end.current, side.current]) if (el) size.observe(el);
    return () => {
      size.disconnect();
      win.style.removeProperty("--tuck-bottom");
      win.style.removeProperty("--tuck-right");
    };
  }, [maximized, listed, alone]);
  return (
    <div className={`pane ${kind}`} ref={root}>
      <div className="pane-bar">
        {bar}
        {maximized && (
          <IconButton title={insp.folded ? t.unfoldTabs() : t.foldTabs()} aria-expanded={!insp.folded} onClick={() => act(Versta.foldInspector(!insp.folded))}>
            {insp.folded ? <ChevronDown /> : <ChevronUp />}
          </IconButton>
        )}
      </div>
      <div className="pane-view">
        {!alone && <div className="pane-body" inert={narrow && listed}>{children}</div>}
        {listed && <div className={`pane-list ${alone ? "alone" : narrow ? "over" : ""}`} ref={side}>{list}</div>}
      </div>
      <div className="pane-foot" ref={end}>{foot}</div>
    </div>
  );
}

/** 目录开没开。宽时照 standing；窄时要点开才盖上来，选完用 done 收回。 */
export function useList(standing: boolean) {
  const narrow = useContext(Narrow);
  const [asked, ask] = useState<boolean | null>(null);
  useEffect(() => ask(null), [narrow, standing]);
  const on = asked ?? (standing && !narrow);
  return { on, narrow, toggle: () => ask(!on), done: () => { if (narrow) ask(null); } };
}

export function ListButton({ on, disabled, onClick }: { on: boolean; disabled?: boolean; onClick: () => void }) {
  return <IconButton title={t.panelList()} disabled={disabled} aria-pressed={on} onClick={onClick}><PanelRight /></IconButton>;
}

/** 说明行最右边的菜单。native 是内容本身在页面之上时，改用系统菜单。 */
export function More({ native, children }: { native?: (button: HTMLElement) => void; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  return (
    <span className="more-menu" onPointerDown={(e) => e.stopPropagation()}>
      <IconButton title={t.moreOptions()} aria-haspopup="menu" aria-expanded={open}
        onClick={(e) => native ? native(e.currentTarget) : setOpen(!open)}><Ellipsis /></IconButton>
      {menu.shown && <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onClick={() => setOpen(false)}>{children}</Menu>}
    </span>
  );
}
