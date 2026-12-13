import { BrowserTab } from "./BrowserTab";
import { FileView } from "./FileView";
import { PanelContent, useControl } from "../hooks";
import { CopyButton, Button, Field, IconButton, Menu, MenuItem, Sheet, UndoNote } from "./UI";
import { TabTrack } from "./TabTrack";
import { PanelRight } from "./Icons";
import { Search, Folder, FolderOpen, File as GenericFile, FileCode2, FileText, FileJson, FileImage, FileTerminal, FileCog, FlaskConical } from "lucide-react";
import { Code } from "./Code";
import { createContext, memo, useCallback, useContext, useMemo, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { GlassTabs, ToolGroup, ToolButton } from "./Tools";
import { Maximize2, Minimize2, ChevronsDownUp, ChevronsUpDown as Expand, ChevronDown, ChevronRight, ChevronsUpDown, Check, ExternalLink, RotateCcw, RotateCw, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type ChangedFile, type FileDiff, type DiffLine } from "../mygo";
import { useDismiss, useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";
import { FormBones } from "./Bones";

import { part } from "../part";
const TerminalTab = part(() => import("./Terminal").then(m => m.TerminalTab), FormBones);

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
  const insp = useContext(PanelContent)?.inspector;
  if (!insp) return null;
  return (
    <>
      <div className="itb">
        <GlassTabs tabs={insp.tabs} active={insp.tab} onSelect={id => act(Versta.showInspectorTab(id))} />
        <ToolGroup>
          <ToolButton title={insp.maximized ? t.restorePane() : t.maximizePane()} onClick={() => act(Versta.maximizeInspector(!insp.maximized))}>
            {insp.maximized ? <Minimize2 /> : <Maximize2 />}
          </ToolButton>
          {insp.maximized && <ToolButton title={t.close()} onClick={() => act(Versta.showInspector(false, ""))}><X /></ToolButton>}
        </ToolGroup>
      </div>
      {insp.tab === "files" ? <FilesTab /> : insp.tab === "terminal" ? <TerminalTab /> : insp.tab === "browser" ? <BrowserTab /> : <Changes />}
    </>
  );
}

/** batch is how many files more are drawn as the list's end comes near. */
const batch = 60;

/** useNear tells whether an element is in sight or about to be. */
function useNear(el: RefObject<HTMLElement | null>) {
  const [near, setNear] = useState(false);
  useEffect(() => {
    const watch = new IntersectionObserver((all) => setNear(all.at(-1)!.isIntersecting), { root: el.current!.closest(".files"), rootMargin: "800px 0px" });
    watch.observe(el.current!);
    return () => watch.disconnect();
  }, [el]);
  return near;
}

function More({ onNear }: { onNear: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  const near = useNear(end);
  useEffect(() => { if (near) onNear(); }, [near]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div ref={end} style={{ height: 1 }} />;
}

function Changes() {
  const insp = useContext(PanelContent)?.inspector;
  const changes = useContext(PanelContent)?.changes;
  const [fold, setFold] = useState({ all: false, rev: 0 });
  const [split, setSplit] = useState(false);
  const [discard, setDiscard] = useState({ path: "", open: false });
  const ask = useCallback((path: string) => setDiscard({ path, open: true }), []);
  const [drawn, setDrawn] = useState(batch);
  const [scopeMenu, setScopeMenu] = useState(false);
  const menu = usePresence(scopeMenu ? true : null);
  useDismiss(scopeMenu, () => setScopeMenu(false));
  if (!insp) return null;
  const files = changes ? changes.order.map((id) => changes.byId[id]!).filter(Boolean) : [];
  const scopes = [
    { id: "turn", name: t.thisTurn() },
    { id: "session", name: t.scopeSession() },
    { id: "uncommitted", name: t.scopeUncommitted() },
    { id: "base", name: insp.base ? t.againstBase(insp.base) : t.againstBranch() },
  ];
  return (
    <>
      <Discard open={discard.open} path={discard.path} onClose={() => setDiscard({ ...discard, open: false })} />
      {(insp.ahead || insp.prLabel) && (
        <div className="scope l2">
          <span className="ell">{insp.branch}</span>
          <span className="grow ell" title={insp.ahead}>{insp.ahead}</span>
          {insp.prLabel && <button className="popup" disabled={!insp.prLink} onClick={() => act(Versta.openLink(insp.prLink!))}>{insp.prLabel}</button>}
        </div>
      )}
      <div className="scope">
        <button className={`popup ${scopeMenu ? "open" : ""}`} onClick={() => setScopeMenu(!scopeMenu)} aria-expanded={scopeMenu}>
          {scopes.find((s) => s.id === insp.scope)?.name}
          <ChevronsUpDown className="ud" />
        </button>
        {menu.shown && (
          <Menu motion className="menu" style={{ top: 34, left: 10, transformOrigin: "0 0" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
            {scopes.map((s) => (
              <MenuItem
                key={s.id}

                onClick={() => {
                  setScopeMenu(false);
                  act(Versta.showInspector(true, s.id));
                }}
              >
                <span className="ck">{s.id === insp.scope && <Check />}</span>
                {s.name}
              </MenuItem>
            ))}
          </Menu>
        )}
        <span className="l2" style={{ fontSize: 12 }}>
          {insp.loading ? <span className="spin" /> : t.filesCount(insp.files)}
        </span>
        <span className="grow" />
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
      </div>
      <div className="files">
        {insp.revision && <details className="revision-check" key={insp.revision}>
          <summary>{t.checkRevision()} · <span className="mono">{insp.revision.slice(0, 8)}</span>
            {insp.testing ? <span className="spin" /> : insp.result && <span className={insp.result.passed ? "l2" : "danger"}> · {insp.result.passed ? t.checksPass() : t.checksFail()}</span>}
          </summary>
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
        </details>}
        {insp.error && <div className="notice bad">{insp.error}</div>}
        {insp.loading && files.length === 0 && <FormBones />}
        {!insp.loading && files.length === 0 && (
          <div className="sbempty">{insp.scope === "uncommitted" ? t.noUncommitted() : t.noChangesYet()}</div>
        )}
        {files.slice(0, drawn).map((f) => (
          <File key={f.id + ":" + fold.rev} collapsed={fold.all} file={f} split={split} scope={insp.scope} read={insp.read} onDiscard={ask} />
        ))}
        {drawn < files.length && <More key={drawn} onNear={() => setDrawn(drawn + batch)} />}
      </div>
      {insp.hunkUndone && <div className="undo-spot"><UndoNote label={t.hunkUndone(insp.hunkUndone)} action={t.redo()} onClick={() => act(Versta.redoChange())} /></div>}
      {!!insp.remarks?.length && (
        <div className="pfoot">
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
      {insp.scope !== "base" && <Footer />}
    </>
  );
}

const Review = createContext<{ file: ChangedFile; comment: (side: string, line: number) => void } | null>(null);

function HunkBar({ header }: { header: string }) {
  const review = useContext(Review);
  const can = useContext(PanelContent)?.inspector?.canRevert;
  const file = review?.file;
  if (file?.selectHunks) return <label className="fh">
    <input type="checkbox" aria-label={t.commit() + " " + header}
      checked={!file.excluded && !file.skipped?.includes(header)}
      onChange={e => act(Versta.selectCommitHunk(file.abs, header, e.currentTarget.checked))} />
    <span className="mono l3">{header}</span>
  </label>;
  if (!review?.file.turnSeq || review.file.reverted || review.file.diff?.truncated || !can) return null;
  return <div className="fh">
    <span className="grow l3">{header}</span>
    <IconButton title={t.undoHunk()} onClick={() => act(Versta.undoChange(review.file.id, header))}><RotateCcw /></IconButton>
  </div>;
}

function NumberButton({ side, line }: { side: string; line?: number }) {
  const review = useContext(Review);
  return <button className="n" disabled={!line} title={t.addRemark()} aria-label={line ? t.addRemark() + " " + line : undefined} onClick={() => line && review?.comment(side, line)}>{line || ""}</button>;
}

/**
 * File is one changed file. Its diff is asked for and drawn only near what is
 * in sight; farther away a room as high is left for it, so that thousands of
 * files scroll as a few do.
 */
const File = memo(function File({ file, split, scope, collapsed, read, onDiscard }: {
  collapsed: boolean; file: ChangedFile; split: boolean; scope: string; read: number; onDiscard: (path: string) => void;
}) {
  const [open, setOpen] = useState(!collapsed);
  const [line, setLine] = useState<{ side: string; n: number }>();
  const block = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const near = useNear(block);
  const height = useRef(0);
  // The last diff stays until the next one is read.
  const last = useRef(file.diff);
  if (file.diff) last.current = file.diff;
  const diff = last.current;
  const missing = open && near && !file.diff;
  useEffect(() => {
    if (!missing) return;
    // Not for files that only rush by.
    const ask = setTimeout(() => act(Versta.readDiff(file.id)), 80);
    return () => clearTimeout(ask);
  }, [missing, read, file.id]);
  // Once opened, a file keeps its diff as it folds shut.
  const opened = useRef(open);
  opened.current ||= open;
  const draw = opened.current && (near || !!line);
  useLayoutEffect(() => { if (draw && open && body.current) return () => { height.current = body.current?.offsetHeight || height.current; }; });
  return (
    <div className={`fileblk ${file.reverted ? "reverted" : ""}`} ref={block}>
      <div className="fh">
        {scope === "uncommitted" && (
          file.staged ? <span className="l2">{t.stagedKept()}</span> :
          <input type="checkbox" aria-label={t.commit() + " " + file.path} checked={!file.excluded && !file.skipped?.length}
            ref={el => { if (el) el.indeterminate = !!file.skipped?.length; }}
            onChange={(e) => act(Versta.selectCommitFile(file.abs, e.currentTarget.checked))} />
        )}
        <button className={`disc ${open ? "" : "shut"}`} style={{ margin: 0 }} aria-label={file.path} onClick={() => setOpen(!open)} aria-expanded={open}>
          <ChevronDown />
        </button>
        <button className="mono grow ell" title={file.abs} onClick={() => act(Versta.openFileInEditor(file.path))}>
          {file.path}
        </button>
        <CopyButton title={t.copyPath()} text={file.path} />
        {!file.binary && <>
          <span className="add">+{file.added}</span>
          <span className="del">−{file.removed}</span>
        </>}
        {scope === "uncommitted" && (
          <IconButton title={t.revertFile()} onClick={() => onDiscard(file.abs)}>
            <RotateCcw />
          </IconButton>
        )}
        {file.turnSeq ? (
          <IconButton

            title={file.reverted ? t.redoFile() : t.revertFile()}
            onClick={() => act(Versta.revertFile(file.turnSeq!, file.abs, !!file.reverted))}
          >
            {file.reverted ? <RotateCw /> : <RotateCcw />}
          </IconButton>
        ) : null}
      </div>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          {draw ? <div ref={body}>
            {line && <Field key={line.side + line.n} autoFocus placeholder={line.n + " · " + t.remarkPlaceholder()}
              onKeyDown={e => {
                if (e.key === "Escape") setLine(undefined);
                if (e.key === "Enter" && !e.nativeEvent.isComposing && e.currentTarget.value.trim()) {
                  act(Versta.reviewLine(file.id, line.side, line.n, e.currentTarget.value));
                  setLine(undefined);
                }
              }} />}
            <Review.Provider value={{ file, comment: (side, n) => setLine({ side, n }) }}>
              {!diff ? <div className="dl l3"><span className="spin" /></div>
                : diff.note ? <div className="dnote">{diff.note}</div>
                : split ? <SplitDiff diff={diff} /> : <Unified diff={diff} />}
              {!!diff?.truncated && <div className="dnote">{t.moreLines(diff.truncated)}</div>}
            </Review.Provider>
          </div> : open && <div style={{ height: height.current || 26 }} />}
        </div>
      </div>
    </div>
  );
});

function Unified({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff">
      {diff.hunks.map((h, i) => (
        <div key={i}>
          {i > 0 && <div className="gap" />}
          <HunkBar header={h.header} />
          {h.lines.map((l, j) => (
            <Line key={j} l={l} />
          ))}
        </div>
      ))}
    </div>
  );
}

function Line({ l }: { l: DiffLine }) {
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  const mark = l.kind === "add" ? "+" : l.kind === "del" ? "-" : " ";
  return (
    <div className={`dl ${cls}`}>
      <NumberButton side={l.kind === "del" ? "old" : "new"} line={l.new || l.old} />
      <span className={l.kind === "add" ? "add" : l.kind === "del" ? "del" : "l3"}>{mark}</span>
      <span>
        <Code text={l.text} toks={l.toks} />
      </span>
    </div>
  );
}

/** SplitDiff lays a hunk out old beside new: removed lines face the lines added in their place. */
function SplitDiff({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff beside">
      {diff.hunks.map((h, i) => {
        const rows: [DiffLine | null, DiffLine | null][] = [];
        let dels: DiffLine[] = [];
        let adds: DiffLine[] = [];
        const pair = () => {
          for (let k = 0; k < Math.max(dels.length, adds.length); k++) rows.push([dels[k] ?? null, adds[k] ?? null]);
          dels = [];
          adds = [];
        };
        for (const l of h.lines) {
          if (l.kind === "del") dels.push(l);
          else if (l.kind === "add") adds.push(l);
          else {
            pair();
            rows.push([l, l]);
          }
        }
        pair();
        return (
          <div key={i}>
            {i > 0 && <div className="gap" />}
          <HunkBar header={h.header} />
            {rows.map(([a, b], j) => (
              <div key={j} className="srow">
                <Half l={a} side="old" />
                <Half l={b} side="new" />
              </div>
            ))}
          </div>
        );
      })}
    </div>
  );
}

function Half({ l, side }: { l: DiffLine | null; side: "old" | "new" }) {
  if (!l) return <div className="dl blank" />;
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  return (
    <div className={`dl ${cls}`}>
      <NumberButton side={side} line={side === "old" ? l.old : l.new} />
      <span>
        <Code text={l.text} toks={l.toks} />
      </span>
    </div>
  );
}

function Footer() {
  const insp = useContext(PanelContent)?.inspector;
  const [message, setMessage] = useState("");
  // The drafted message fills the box until the user writes their own.
  const [own, setOwn] = useState(false);
  const [more, setMore] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const messageBox = useRef<HTMLTextAreaElement>(null);
  useControl("commit", () => messageBox.current?.focus());
  useControl("pr", () => setMore(true));
  const menu = usePresence(more ? true : null);
  useDismiss(more, () => setMore(false));
  const draft = insp?.message ?? "";
  useEffect(() => {
    if (!own) setMessage(draft);
  }, [draft, own]);
  if (!insp) return null;
  if (insp.scope === "session" || insp.scope === "turn") {
    return (
      <div className="pfoot">
        <div className="btns">
          <Button small disabled={!insp.canRevert} onClick={() => act(Versta.revertAll())}>
            {t.undoAll()}
          </Button>
          <span className="grow" />
        </div>
      </div>
    );
  }
  const done = () => {
    setMessage("");
    setOwn(false);
  };
  const commit = (then: "" | "push" | "pr") => {
    setMore(false);
    act((then === "pr" ? Versta.commitAndPR(message) : Versta.commit(message, then === "push")).then(done));
  };
  const drafted = !own && !!draft && message === draft;
  return (
    <div className="pfoot">
      <Discard open={confirm} path="" onClose={() => setConfirm(false)} />
      <label className="msg">
        <textarea
          ref={messageBox}
          placeholder={t.commitMessage()}
          aria-label={t.commitMessage()}
          value={message}
          onChange={(e) => {
            setMessage(e.target.value);
            setOwn(true);
          }}
        />
        {drafted && <span className="l2">{t.messageDrafted()}</span>}
      </label>
      <div className="btns">
        <Button small disabled={!insp.canDiscard} onClick={() => setConfirm(true)}>
          {t.undoAll()}
        </Button>
        {insp.branch && <span className="l2 ell" style={{ fontSize: 12 }}>{insp.branch}</span>}
        <span className="grow" />
        {insp.canPush && (
          <Button small disabled={insp.pushing} onClick={() => act(Versta.push())}>
            {insp.pushing ? <span className="spin" /> : t.push()}
          </Button>
        )}
        <span className="split">
          <button disabled={!insp.canCommit || insp.committing || !message.trim()} onClick={() => commit("")}>
            {insp.committing ? <span className="spin" /> : t.commit()}
          </button>
          <button disabled={!insp.canCommit || insp.committing} title={t.moreOptions()} aria-label={t.moreOptions()} aria-haspopup="menu" onClick={() => setMore(!more)} aria-expanded={more}>
            <ChevronDown />
          </button>
        </span>
        {menu.shown && (
          <Menu motion className="menu" style={{ right: 12, bottom: 50, transformOrigin: "100% 100%" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
            <MenuItem disabled={!message.trim()} onClick={() => commit("push")}>
              {t.commitAndPush()}
            </MenuItem>
            <MenuItem disabled={!message.trim()} onClick={() => commit("pr")}>
              {t.createPR()}
            </MenuItem>
          </Menu>
        )}
      </div>
    </div>
  );
}

/** Discard asks before taking uncommitted changes back: one file, or all with "". */
function Discard({ open, path, onClose }: { open: boolean; path: string; onClose: () => void }) {
  const sheet = usePresence(open ? true : null);
  if (!sheet.shown) return null;
  const title = path ? t.discardFileTitle(path.split("/").pop() ?? path) : t.discardAllTitle();
  return (
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={title}>
        <h3>{title}</h3>
        <p>{t.discardBody()}</p>
        <div className="sbtns">
          <Button autoFocus onClick={onClose}>
            {t.cancel()}
          </Button>
          <Button
            danger
            onClick={() => {
              onClose();
              act(Versta.discard(path));
            }}
          >
            {t.discardIt()}
          </Button>
        </div>
      </Sheet>
    </>
  );
}

const fileIcons: Record<string, typeof GenericFile> = {
  code: FileCode2, test: FlaskConical, doc: FileText, config: FileCog,
  image: FileImage, data: FileJson, shell: FileTerminal,
};

function TreeIcon({ dir, open, icon }: { dir?: boolean; open?: boolean; icon?: string }) {
  const Glyph = dir ? (open ? FolderOpen : Folder) : fileIcons[icon ?? ""] ?? GenericFile;
  return <Glyph aria-hidden className={`file-icon ${dir ? "folder" : icon ?? ""}`} />;
}

/** FilesTab is the session's folder as a tree, and the file picked in it. */
function FilesTab() {
  const tree = useContext(PanelContent)?.inspector?.tree;
  if (!tree) return null;
  const file = tree.file;
  return (
    <div className="ftab">
      <div className="tab-tools">
        {tree.tabs?.length ? (
          <TabTrack tabs={tree.tabs.map((x) => ({ ...x, tip: x.id }))} active={file?.path} closeTitle={t.closeTab()}
            onSelect={(path) => act(Versta.pickFile(path))} onClose={(path) => act(Versta.closeFile(path))} />
        ) : <span className="grow" />}
        {file && (
          <>
            {file.markdown && (
              <Button small onClick={() => act(Versta.showMarkdownSource(file.path, !file.source))}>
                {file.source ? t.markdownPreview() : t.markdownSource()}
              </Button>
            )}
            <CopyButton title={t.copyPath()} text={file.path} />
            <IconButton title={t.revealInEditor()} onClick={() => act(Versta.openFileInEditor(file.path))}><ExternalLink /></IconButton>
          </>
        )}
        <IconButton title={t.searchFileName() + " ⌘P"} onClick={() => act(Versta.shortcut("findfile"))}><Search /></IconButton>
        <IconButton title={t.toggleFileTree()} disabled={!file} aria-pressed={!tree.treeHidden}
          onClick={() => act(Versta.toggleFileTree())}><PanelRight /></IconButton>
      </div>
      <div className="file-panes">
        {file && <FileView key={file.path} file={file} />}
        <div className="tree" role="tree" hidden={tree.treeHidden} aria-label={t.files()}>
          {tree.rows.map((r) => (
            <button
              key={r.path} title={r.path}
              role="treeitem"
              aria-expanded={r.dir ? !!r.open : undefined}
              aria-selected={!!r.picked}
              className={`trow ${r.picked ? "on" : ""}`}
              style={{ paddingLeft: `calc(var(--size-inset) / 2 + ${r.depth} * var(--size-tree-indent))` }}
              onClick={() => act(r.dir ? Versta.openTreeFolder(r.path, !r.open) : Versta.pickFile(r.path))}
            >
              <span className={`tw ${r.open ? "open" : ""}`}>{r.dir && <ChevronRight />}</span>
              <TreeIcon dir={r.dir} open={r.open} icon={r.icon} />
              <span className={`ell ${r.dir ? "" : "mono"}`}>{r.name}</span>
            </button>
          ))}
          {tree.more && <div className="gfoot">{t.treeMore()}</div>}
        </div>
      </div>

    </div>
  );
}
