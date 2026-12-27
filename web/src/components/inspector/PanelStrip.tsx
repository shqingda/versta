import { FileDiff, Globe, Maximize2, Minimize2, Plus, Search, SquareTerminal, X } from "lucide-react";
import { type KeyboardEvent, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ToolButton, ToolGroup } from "@versta/ui";
import { act } from "../../actions";
import { usePendingValue } from "../../app/usePendingValue";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { type InspectorView, type PanelTab, Versta } from "../../mygo";
import type { State } from "../../store";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";
import { FileIcon } from "./FileIcon";

const glyphs: Record<string, typeof Globe> = { changes: FileDiff, terminal: SquareTerminal, browser: Globe, new: Search };

/** 面板最上面一行：打开着的东西，新标签，放大。放不下时没选中的只剩图标。 */
export function PanelStrip({ insp, changes }: { insp: InspectorView; changes: State["changes"] }) {
  const [front, choose] = usePendingValue(insp.front);
  const strip = useRef<HTMLDivElement>(null);
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  const { added, removed } = useMemo(() => {
    const sum = { added: 0, removed: 0 };
    for (const id of changes?.order ?? []) {
      const f = changes!.byId[id];
      if (!f || f.binary || f.reverted) continue;
      sum.added += f.added ?? 0;
      sum.removed += f.removed ?? 0;
    }
    return sum;
  }, [changes]);
  const tabs = insp.tabs;
  const names = JSON.stringify([tabs.map((x) => [x.id, x.name]), added, removed]);
  useLayoutEffect(() => {
    const el = strip.current!;
    const fit = () => {
      el.removeAttribute("data-tight");
      el.toggleAttribute("data-tight", el.scrollWidth > el.clientWidth + 1);
      el.querySelector(".on")?.scrollIntoView({ inline: "nearest", block: "nearest" });
    };
    fit();
    const size = new ResizeObserver(fit);
    size.observe(el.parentElement!);
    return () => size.disconnect();
  }, [names, front]);
  const select = (tab: PanelTab) => choose(tab.id, () => Versta.selectTab(tab.id));
  const step = (e: KeyboardEvent) => {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!by || e.metaKey || e.ctrlKey || e.altKey) return;
    e.preventDefault();
    const next = (tabs.findIndex((x) => x.id === front) + by + tabs.length) % tabs.length;
    strip.current?.querySelectorAll<HTMLElement>("[role=tab]")[next]?.focus();
    select(tabs[next]!);
  };
  return (
    <div className="itb" inert={insp.folded}>
      <div className="pstrip" role="tablist" ref={strip}>
        {tabs.map((tab) => {
          const on = tab.id === front;
          const Glyph = glyphs[tab.kind];
          const close = () => act(Versta.closeTab(tab.id));
          return (
            <span key={tab.id} className={`ptab ${on ? "on" : ""}`}
              onAuxClick={(e) => { if (e.button === 1 && tab.kind !== "changes") close(); }}
              onContextMenu={(e) => {
                if (tab.kind !== "files" || !tab.tip) return;
                e.preventDefault();
                e.stopPropagation();
                setCtx({ x: e.clientX, y: e.clientY, path: tab.tip });
              }}>
              <button role="tab" aria-selected={on} aria-label={tab.name} tabIndex={on ? 0 : -1} title={tab.tip ?? tab.name} onClick={() => select(tab)} onKeyDown={step}>
                {Glyph ? <Glyph aria-hidden /> : <FileIcon dir={!tab.tip} icon={tab.icon} />}
                <span className="ell">{tab.name}</span>
                {tab.kind === "changes" && added + removed > 0 && (
                  <span className="pnum" title={insp.byKind}><span className="add">+{added}</span><span className="del">−{removed}</span></span>
                )}
              </button>
              {tab.kind !== "changes" && <button className="x" title={t.closeTab() + " ⌘W"} onClick={close}><X /></button>}
            </span>
          );
        })}
      </div>
      <ToolGroup>
        <ToolButton title={t.newTab() + " ⌘T"} onClick={() => act(Versta.showInspectorTab("new"))}><Plus /></ToolButton>
      </ToolGroup>
      <span className="grow" />
      <ToolGroup>
        <ToolButton title={(insp.maximized ? t.restorePane() : t.maximizePane()) + " ⇧⌘↩"} onClick={() => act(Versta.maximizeInspector(!insp.maximized))}>
          {insp.maximized ? <Minimize2 /> : <Maximize2 />}
        </ToolButton>
        {insp.maximized && <ToolButton title={t.close()} onClick={() => act(Versta.showInspector(false, ""))}><X /></ToolButton>}
      </ToolGroup>
      <FileContextMenu target={ctx} onClose={() => setCtx(null)} />
    </div>
  );
}
