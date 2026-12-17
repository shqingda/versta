import { ArrowUpFromLine, Columns2, FlaskConical, GitPullRequest, Check, ChevronsDownUp, ChevronsUpDown, ChevronsUpDown as Expand, Ellipsis, FileDiff, PanelRight, RefreshCw, Search, X } from "lucide-react";
import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, Field, IconButton, Menu, MenuItem, UndoNote, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { FormBones } from "../Bones";
import { ChangedFile } from "./ChangedFile";
import { CommitFooter } from "./CommitFooter";
import { Discard } from "./Discard";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";
import { useNear } from "./useNear";

/** 接近列表末尾时，每次多画这么多个文件。 */
const batch = 60;
/** 超过这个文件数时默认只展开首个文件，避免大变更集同时渲染所有 diff 占满内存。 */
const largeSetThreshold = 15;

function splitPath(p: string): [string, string] {
  const i = p.lastIndexOf("/");
  return i < 0 ? [p, ""] : [p.slice(i + 1), p.slice(0, i)];
}

/** 改动页：选择对比范围、逐个文件审查、给行写意见，底部是提交。 */
export function Changes() {
  const insp = useContext(PanelContent)?.inspector;
  const changes = useContext(PanelContent)?.changes;
  const [fold, setFold] = useState({ all: false, rev: 0 });
  const [split, setSplit] = useState(false);
  const [discard, setDiscard] = useState({ path: "", open: false });
  const ask = useCallback((path: string) => setDiscard({ path, open: true }), []);
  const [drawn, setDrawn] = useState(batch);
  const [scopeMenu, setScopeMenu] = useState(false);
  const [moreMenu, setMoreMenu] = useState(false);
  const [showRevision, setShowRevision] = useState(false);
  const [listOverride, setListOverride] = useState<boolean | null>(null);
  const [filter, setFilter] = useState("");
  const [activeId, setActiveId] = useState("");
  const [expandTarget, setExpandTarget] = useState<{ id: string; rev: number }>({ id: "", rev: 0 });
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  const filesRef = useRef<HTMLDivElement>(null);
  const menu = usePresence(scopeMenu ? true : null);
  const more = usePresence(moreMenu ? true : null);
  useDismiss(scopeMenu, () => setScopeMenu(false));
  useDismiss(moreMenu, () => setMoreMenu(false));
  useDismiss(!!ctx, () => setCtx(null));
  const maximized = !!insp?.maximized;
  useEffect(() => {
    setListOverride(null);
  }, [maximized]);
  const openMenu = useCallback((e: React.MouseEvent, path: string) => {
    e.preventDefault();
    e.stopPropagation();
    setCtx({ x: e.clientX, y: e.clientY, path });
  }, []);
  const files = useMemo(
    () => (changes ? changes.order.map((id) => changes.byId[id]!).filter(Boolean) : []),
    [changes],
  );
  const totals = useMemo(() => {
    let added = 0;
    let removed = 0;
    for (const f of files) {
      if (!f.binary) {
        added += f.added ?? 0;
        removed += f.removed ?? 0;
      }
    }
    return { added, removed };
  }, [files]);
  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return q ? files.filter((f) => f.path.toLowerCase().includes(q)) : files;
  }, [files, filter]);
  const jumpTo = useCallback((id: string, idx: number) => {
    setActiveId(id);
    setExpandTarget((prev) => ({ id, rev: prev.rev + 1 }));
    if (idx >= drawn) setDrawn(idx + batch);
    requestAnimationFrame(() => {
      const el = filesRef.current?.querySelector<HTMLElement>(`[data-file-id="${CSS.escape(id)}"]`);
      el?.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  }, [drawn]);
  const jumped = useRef(0);
  useEffect(() => {
    if (!insp?.jumpRev || !insp.jumpPath || insp.loading || jumped.current === insp.jumpRev) return;
    const idx = files.findIndex(f => (!insp.jumpTurn || f.turnSeq === insp.jumpTurn) &&
      (f.path === insp.jumpPath || f.abs === insp.jumpPath));
    if (idx < 0) return;
    jumped.current = insp.jumpRev;
    setFilter("");
    jumpTo(files[idx]!.id, idx);
  }, [insp, files, jumpTo]);
  if (!insp) return null;
  const missingJump = insp.jumpPath && !insp.loading && !files.some(f =>
    (!insp.jumpTurn || f.turnSeq === insp.jumpTurn) && (f.path === insp.jumpPath || f.abs === insp.jumpPath));
  const largeSet = files.length > largeSetThreshold;
  const showList = files.length > 0 && (listOverride ?? maximized);
  const revisionOpen = !!insp.revision && (showRevision || !!insp.testing || !!insp.result);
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
      <Discard open={discard.open} path={discard.path} onClose={() => setDiscard({ ...discard, open: false })} />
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
        ) : files.length > 0 ? (
          <span className="scope-stats">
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
        {files.length > 0 && (
          <>
            <IconButton title={fold.all ? t.expandAll() : t.collapseAll()} onClick={() => setFold({ all: !fold.all, rev: fold.rev + 1 })}>
              {fold.all ? <Expand /> : <ChevronsDownUp />}
            </IconButton>
            <span className="seg plain">
              <button className={split ? "" : "on"} onClick={() => setSplit(false)}>
                {t.diffUnified()}
              </button>
              <button className={split ? "on" : ""} onClick={() => setSplit(true)}>
                {t.diffSplit()}
              </button>
            </span>
            <IconButton title={t.filesCount(files.length)} aria-pressed={showList} onClick={() => setListOverride(!showList)}>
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
              {files.length > 0 && (
                <MenuItem className="scope-split-item" role="menuitemcheckbox" aria-checked={split} onClick={() => { setMoreMenu(false); setSplit((v) => !v); }}>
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
                <MenuItem onClick={() => { setMoreMenu(false); setShowRevision((v) => !v); }}>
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
      <div className="changes-body">
        <div className="changes-main">
          <div className="files" ref={filesRef}>
            {largeSet && (
              <div className="changes-banner">
                <span>{bi(`改动文件较多（共 ${files.length} 个），已默认折叠其余文件以节省内存`, `Large diff (${files.length} files): collapsed remaining files to save memory`)}</span>
              </div>
            )}
            {revisionOpen && (
              <div className="revision-check" key={insp.revision}>
                <div className="rev-head">
                  <span className="ell grow">
                    {t.checkRevision()} · <span className="mono">{insp.revision!.slice(0, 8)}</span>
                    {insp.testing ? <span className="spin" /> : insp.result && <span className={insp.result.passed ? "l2" : "danger"}> · {insp.result.passed ? t.checksPass() : t.checksFail()}</span>}
                  </span>
                  <IconButton title={t.close()} onClick={() => setShowRevision(false)}><X /></IconButton>
                </div>
                <form onSubmit={e => {
                  e.preventDefault();
                  act(Versta.testRevision(insp.revision!, String(new FormData(e.currentTarget).get("command"))));
                }}>
                  <Field small required className="grow mono" aria-label={t.checkRevision()} name="command" defaultValue={insp.testCommand} disabled={insp.testing} />
                  <Button small disabled={insp.testing || insp.committing}>{t.runNow()}</Button>
                </form>
                {insp.result && <pre className="mono sel">{insp.result.command}{"\n"}{insp.result.output}</pre>}
                {insp.prTitle && <div className="btns">
                  <span className="grow ell" title={insp.prTitle}>{insp.prTitle}</span>
                  <Button small disabled={insp.pushing || insp.committing} onClick={() => act(Versta.publishChecked(insp.revision!))}>{t.publishChecked()}</Button>
                </div>}
              </div>
            )}
            {insp.mergeHead && insp.prLink && (
              <div className="pr-merge">
                <span className="grow ell" title={insp.prLink}>{insp.branch}</span>
                <Button small disabled={insp.merging} onClick={() => act(Versta.mergePR(insp.prLink!, insp.mergeHead!, "merge"))}>
                  {bi("合并", "Merge")}
                </Button>
                <Button small disabled={insp.merging} onClick={() => act(Versta.mergePR(insp.prLink!, insp.mergeHead!, "squash"))}>
                  {bi("压缩合并", "Squash Merge")}
                </Button>
              </div>
            )}
            {missingJump && <div className="notice">{bi("本回合暂无此文件的改动", "No diff for this file in this turn")} · {insp.jumpPath}</div>}
            {insp.error && <div className="notice bad">{insp.error}</div>}
            {insp.loading && files.length === 0 && <FormBones />}
            {!insp.loading && files.length === 0 && (
              <div className="changes-empty">
                <div className="changes-empty-icon">
                  <FileDiff aria-hidden />
                </div>
                <div className="changes-empty-title">{insp.scope === "uncommitted" ? t.noUncommitted() : t.noChangesYet()}</div>
                {insp.ahead && <div className="changes-empty-sub">{insp.branch ? `${insp.branch} · ` : ""}{insp.ahead}</div>}
                {insp.canPush && (
                  <Button primary className="changes-empty-btn" disabled={insp.pushing} onClick={() => act(Versta.push())}>
                    {insp.pushing ? <span className="spin" /> : <><ArrowUpFromLine size={14} />{bi("推送到远端", "Push to remote")}</>}
                  </Button>
                )}
              </div>
            )}
            {files.slice(0, drawn).map((f, idx) => (
              <ChangedFile
                key={f.id + ":" + fold.rev}
                collapsed={fold.rev > 0 ? fold.all : largeSet && idx > 0}
                expandRev={expandTarget.id === f.id ? expandTarget.rev : 0}
                file={f}
                split={split}
                scope={insp.scope}
                read={insp.read}
                onDiscard={ask}
                onContextMenu={openMenu}
              />
            ))}
            {drawn < files.length && <More key={drawn} onNear={() => setDrawn(drawn + batch)} />}
          </div>
          {insp.hunkUndone && <div className="undo-spot"><UndoNote label={t.hunkUndone(insp.hunkUndone)} action={t.redo()} onClick={() => act(Versta.redoChange())} /></div>}
          {!!insp.remarks?.length && (
            <div className="pfoot remarks">
              {insp.remarks.map(r => (
                <div key={r.file + r.side + r.line} className="fh">
                  <span className="ell grow" title={r.text}>{r.path}:{r.line} · {r.text}</span>
                  <IconButton title={t.removeRemark()} onClick={() => act(Versta.reviewLine(r.file, r.side, r.line, ""))}><X /></IconButton>
                </div>
              ))}
              <div className="btns">
                <Button small onClick={() => act(Versta.finishReview(false))}>{t.clearRemarks()}</Button>
                <Button small primary onClick={() => act(Versta.finishReview(true))}>{t.sendRemarks()}</Button>
              </div>
            </div>
          )}
          {insp.scope !== "base" && files.length > 0 && <CommitFooter />}
        </div>
        {showList && (
          <aside className="changes-list">
            <div className="cl-search">
              <Search aria-hidden />
              <Field small value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={bi("筛选文件", "Filter files")} aria-label={bi("筛选文件", "Filter files")} />
            </div>
            <div className="cl-rows">
              {filtered.map((f) => {
                const [name, dir] = splitPath(f.path);
                const idx = files.findIndex((x) => x.id === f.id);
                return (
                  <button
                    key={f.id}
                    className={`cl-row ${activeId === f.id ? "on" : ""} ${f.reverted ? "reverted" : ""}`}
                    onClick={() => jumpTo(f.id, idx)}
                    onContextMenu={(e) => openMenu(e, f.path)}
                  >
                    <span className="cl-name ell">
                      <span>{name}</span>
                      {dir && <span className="l3">{dir}</span>}
                    </span>
                    {!f.binary && (
                      <span className="cl-stat">
                        {f.added > 0 && <span className="add">+{f.added}</span>}
                        {f.removed > 0 && <span className="del">−{f.removed}</span>}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </aside>
        )}
      </div>
      <FileContextMenu
        target={ctx}
        onClose={() => setCtx(null)}
        onOpenInternal={(path) => {
          act(Versta.showInspectorTab("files").then(() => Versta.pickFile(path)));
        }}
      />
    </>
  );
}

function More({ onNear }: { onNear: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  const near = useNear(end);
  useEffect(() => { if (near) onNear(); }, [near]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div ref={end} style={{ height: 1 }} />;
}
