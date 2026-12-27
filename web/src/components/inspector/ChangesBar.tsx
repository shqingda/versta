import { ArrowUpFromLine, Check, ChevronsDownUp, ChevronsUpDown, Columns2, FlaskConical, GitPullRequest, RefreshCw, RotateCcw } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Menu, MenuItem, usePresence } from "@versta/ui";
import { type InspectorView, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { ListButton, More, type useList } from "./Pane";

/** 改动的说明行：和什么比、PR、文件目录，其余都在更多里。 */
export function ChangesBar({ insp, count, collapsed, toggleFold, split, setSplit, list, toggleRevision, undoAll }: {
  insp: InspectorView;
  count: number;
  collapsed: boolean;
  toggleFold: () => void;
  split: boolean;
  setSplit: (split: boolean) => void;
  list: ReturnType<typeof useList>;
  toggleRevision: () => void;
  undoAll?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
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
    <>
      <span className="scope" onPointerDown={(e) => e.stopPropagation()}>
        <button className={`popup ${open ? "open" : ""}`} onClick={() => setOpen(!open)} aria-haspopup="menu" aria-expanded={open}>
          <span className="ell">{scopes.find((s) => s.id === insp.scope)?.name}</span>
          <ChevronsUpDown className="ud" />
        </button>
        {menu.shown && (
          <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onClick={() => setOpen(false)}>
            {scopes.map((s, i) => (
              <div key={s.id}>
                {i > 0 && scopes[i - 1]!.group !== s.group && <hr />}
                <MenuItem role="menuitemradio" aria-checked={s.id === insp.scope} onClick={() => act(Versta.showInspector(true, s.id))}>
                  <span className="ck">{s.id === insp.scope && <Check />}</span>
                  {s.name}
                </MenuItem>
              </div>
            ))}
          </Menu>
        )}
      </span>
      {insp.loading && <span className="spin" />}
      <span className="grow" />
      {insp.prLabel && (
        <button className="popup l2" disabled={!insp.prLink} onClick={() => act(Versta.openLink(insp.prLink!))}>
          <GitPullRequest />{insp.prLabel}{insp.prState === "merged" && bi("，已合并", ", Merged")}
        </button>
      )}
      {count > 0 && <ListButton on={list.on} onClick={list.toggle} />}
      <More>
        {count > 0 && <>
          <MenuItem role="menuitemcheckbox" aria-checked={split} onClick={() => setSplit(!split)}>
            <Columns2 />{t.sideBySide()}{split && <span className="r ck"><Check /></span>}
          </MenuItem>
          <MenuItem onClick={toggleFold}>
            {collapsed ? <ChevronsUpDown /> : <ChevronsDownUp />}{collapsed ? t.expandAll() : t.collapseAll()}
          </MenuItem>
        </>}
        <MenuItem onClick={() => act(Versta.showInspector(true, insp.scope))}>
          <RefreshCw />{bi("刷新改动", "Refresh changes")}
        </MenuItem>
        {insp.branch && !onBaseBranch && (
          <MenuItem disabled={insp.merging || insp.pushing || insp.committing} onClick={() => act(Versta.lookupPR())}>
            <GitPullRequest />{bi("从 GitHub 查询 PR", "Look up PR on GitHub")}
          </MenuItem>
        )}
        {insp.revision && (
          <MenuItem onClick={toggleRevision}>
            <FlaskConical />{t.checkRevision()}<span className="r mono">{insp.revision.slice(0, 8)}</span>
          </MenuItem>
        )}
        {insp.canPush && (
          <MenuItem disabled={insp.pushing} onClick={() => act(Versta.push())}>
            <ArrowUpFromLine />{t.push()}{!!insp.ahead && <span className="r">{insp.ahead}</span>}
          </MenuItem>
        )}
        {undoAll && <>
          <hr />
          <MenuItem danger onClick={undoAll}><RotateCcw />{t.undoAll()}</MenuItem>
        </>}
      </More>
    </>
  );
}
