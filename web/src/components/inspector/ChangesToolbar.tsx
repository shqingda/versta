import { ArrowUpFromLine, Columns2, FlaskConical, GitPullRequest, Check, ChevronsDownUp, ChevronsUpDown, ChevronsUpDown as Expand, Ellipsis, PanelRight, RefreshCw } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import type { InspectorView } from "../../mygo";

type Props = {
  insp: InspectorView;
  count: number;
  totals: { added: number; removed: number };
  collapsed: boolean;
  toggleFold: () => void;
  split: boolean;
  setSplit: (split: boolean) => void;
  showList: boolean;
  toggleList: () => void;
  toggleRevision: () => void;
};

export function ChangesToolbar({ insp, count, totals, collapsed, toggleFold, split, setSplit, showList, toggleList, toggleRevision }: Props) {
  const [popup, setPopup] = useState<"scope" | "more" | null>(null);
  const scopeMenu = popup === "scope";
  const moreMenu = popup === "more";
  const setScopeMenu = (open: boolean) => setPopup(open ? "scope" : null);
  const setMoreMenu = (open: boolean) => setPopup(open ? "more" : null);
  const menu = usePresence(scopeMenu ? true : null);
  const more = usePresence(moreMenu ? true : null);
  useDismiss(!!popup, () => setPopup(null));
  const onBaseBranch = !!(insp.branch && insp.base && insp.branch === insp.base);
  const scopes = [
    { id: "turn", name: t.thisTurn(), group: "ai" },
    { id: "session", name: t.scopeSession(), group: "ai" },
    { id: "uncommitted", name: t.scopeUncommitted(), group: "git" },
    ...(!onBaseBranch
      ? [{ id: "base", name: insp.base ? bi(`相对 ${insp.base} 分支`, `vs. ${insp.base}`) : bi("相对基准分支", "vs. base branch"), group: "git" }]
      : []),
  ];
  return (
    <div className="scope">
      <button className={`popup scope-pick ${scopeMenu ? "open" : ""}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => setScopeMenu(!scopeMenu)} aria-expanded={scopeMenu}>
        <span className="ell">{scopes.find((s) => s.id === insp.scope)?.name}</span>
        <ChevronsUpDown className="ud" />
      </button>
      {menu.shown && (
        <Menu motion className="menu" style={{ top: 34, left: 10, transformOrigin: "0 0" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
          {scopes.map((s, idx) => (
            <div key={s.id}>
              {idx > 0 && scopes[idx - 1]!.group !== s.group && <hr />}
              <MenuItem
                onClick={() => {
                  setScopeMenu(false);
                  act(Versta.showInspector(true, s.id));
                }}
              >
                <span className="ck">{s.id === insp.scope && <Check />}</span>
                {s.name}
              </MenuItem>
            </div>
          ))}
        </Menu>
      )}
      {insp.loading ? (
        <span className="spin" />
      ) : count > 0 ? (
        <span className="scope-stats" title={insp.byKind}>
          <span className="add">+{totals.added}</span>
          <span className="del">−{totals.removed}</span>
        </span>
      ) : null}
      {insp.prLabel && (
        <button className="popup l2" disabled={!insp.prLink} onClick={() => act(Versta.openLink(insp.prLink!))}>
          {insp.prLabel}{insp.prState === "merged" && bi(" · 已合并", " · Merged")}
        </button>
      )}
      <span className="grow" />
      {count > 0 && (
        <>
          <IconButton title={collapsed ? t.expandAll() : t.collapseAll()} onClick={toggleFold}>
            {collapsed ? <Expand /> : <ChevronsDownUp />}
          </IconButton>
          <span className="seg plain">
            <button className={split ? "" : "on"} onClick={() => setSplit(false)}>
              {t.diffUnified()}
            </button>
            <button className={split ? "on" : ""} onClick={() => setSplit(true)}>
              {t.diffSplit()}
            </button>
          </span>
          <IconButton title={t.filesCount(count)} aria-pressed={showList} onClick={toggleList}>
            <PanelRight />
          </IconButton>
        </>
      )}
      <span className="more-menu" onPointerDown={(e) => e.stopPropagation()}>
        <IconButton title={t.moreOptions()} aria-haspopup="menu" aria-expanded={moreMenu} onClick={() => setMoreMenu(!moreMenu)}>
          <Ellipsis />
        </IconButton>
        {more.shown && (
          <Menu motion className="menu changes-actions" ref={more.ref} hidden={more.hidden}>
            {count > 0 && (
              <MenuItem className="scope-split-item" role="menuitemcheckbox" aria-checked={split} onClick={() => { setMoreMenu(false); setSplit(!split); }}>
                <Columns2 />
                {bi("拆分视图", "Split view")}
                {split && <span className="r ck"><Check /></span>}
              </MenuItem>
            )}
            <MenuItem onClick={() => { setMoreMenu(false); act(Versta.showInspector(true, insp.scope)); }}>
              <RefreshCw />
              {bi("刷新改动", "Refresh changes")}
            </MenuItem>
            {insp.branch && !onBaseBranch && (
              <MenuItem disabled={insp.merging || insp.pushing || insp.committing} onClick={() => { setMoreMenu(false); act(Versta.lookupPR()); }}>
                <GitPullRequest />
                {bi("从 GitHub 查询 PR", "Look up PR on GitHub")}
              </MenuItem>
            )}
            {insp.revision && (
              <MenuItem onClick={() => { setMoreMenu(false); toggleRevision(); }}>
                <FlaskConical />
                {t.checkRevision()}
                <span className="r mono">{insp.revision.slice(0, 8)}</span>
              </MenuItem>
            )}
            {insp.canPush && (
              <MenuItem disabled={insp.pushing} onClick={() => { setMoreMenu(false); act(Versta.push()); }}>
                <ArrowUpFromLine />
                {t.push()}
                {!!insp.ahead && <span className="r">{insp.ahead}</span>}
              </MenuItem>
            )}
          </Menu>
        )}
      </span>
    </div>
  );
}
