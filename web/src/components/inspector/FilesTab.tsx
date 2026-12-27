import { ChevronRight, Code2, Copy, ExternalLink, Eye, FileDiff, FolderOpen, Play, Search, SquareTerminal } from "lucide-react";
import { useContext, useMemo, useRef, useState } from "react";
import { usePendingValue } from "../../app/usePendingValue";
import { act } from "../../actions";
import { PanelContent, useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { FormBones } from "../Bones";
import { FileView } from "../FileView";
import { IconButton, MenuItem, useLeaving } from "@versta/ui";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";
import { FileIcon, splitPath } from "./FileIcon";
import { ListButton, More, Pane, useList } from "./Pane";

/** 打开的文件，目录是会话文件夹的文件树。 */
export function FilesTab() {
  const content = useContext(PanelContent);
  const tree = content?.inspector?.tree;
  const changes = content?.changes;
  const session = useView((s) => s.current?.id);
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  const actual = tree?.file;
  const [target, choose] = usePendingValue(actual?.path);
  const rowsRef = useRef<HTMLDivElement>(null);
  const entries = useMemo(() => tree?.rows.map(file => ({ id: file.path, file })) ?? [], [tree?.rows]);
  const rows = useLeaving(entries, rowsRef);
  const changed = useMemo(() => !!target && !!changes?.order.some((id) => changes.byId[id]?.path === target), [changes, target]);
  const list = useList(!tree?.treeHidden);
  const file = actual?.path === target ? actual : undefined;
  // Never the last file under the new one's name: until this one is there the
  // pane keeps its size, and its placeholder shows only when that takes long.
  const shown = file?.loading ? undefined : file;
  if (!tree) return null;
  const pick = (path: string) => { list.done(); choose(path, () => Versta.pickFile(path)); };
  const openMenu = (e: React.MouseEvent, path: string) => {
    e.preventDefault();
    e.stopPropagation();
    setCtx({ x: e.clientX, y: e.clientY, path });
  };
  const [name, dir] = splitPath(target ?? "");
  const twoWays = shown && (shown.markdown || shown.html || /\.svg$/i.test(shown.path) && !shown.note);
  const bar = target ? (
    <>
      <span className="where mono" title={target} onContextMenu={(e) => openMenu(e, target)}>{dir && <span className="ell">{dir}/</span>}<b className="ell">{name}</b></span>
      <span className="grow" />
      {twoWays && (
        <IconButton title={shown.source ? t.markdownPreview() : t.markdownSource()} onClick={() => act(Versta.showMarkdownSource(shown.path, !shown.source))}>
          {shown.source ? <Eye /> : <Code2 />}
        </IconButton>
      )}
      {shown?.html && session && <IconButton title={t.runPage()} onClick={() => act(Versta.openPage(session, target))}><Play /></IconButton>}
      {changed && <IconButton title={t.showChanges()} onClick={() => act(Versta.showFileDiff(target))}><FileDiff /></IconButton>}
      <IconButton title={t.revealInEditor()} onClick={() => act(Versta.openFileInEditor(target))}><ExternalLink /></IconButton>
      <ListButton on={list.on} onClick={() => list.narrow ? list.toggle() : act(Versta.toggleFileTree())} />
      <More>
        <MenuItem onClick={() => act(Versta.shortcut("findfile"))}><Search />{t.searchFileName()}<span className="r">⌘P</span></MenuItem>
        <hr />
        <MenuItem onClick={() => navigator.clipboard.writeText(target).catch(() => {})}><Copy />{t.copyPath()}</MenuItem>
        <MenuItem onClick={() => act(Versta.revealInFinder(target))}><FolderOpen />{t.revealInFinder()}</MenuItem>
        <MenuItem onClick={() => act(Versta.openTerminalIn(target))}><SquareTerminal />{bi("在此目录开终端", "Open Terminal Here")}</MenuItem>
      </More>
    </>
  ) : (
    <>
      <span className="where"><b>{t.files()}</b></span>
      <span className="grow" />
      <IconButton title={t.searchFileName() + " ⌘P"} onClick={() => act(Versta.shortcut("findfile"))}><Search /></IconButton>
    </>
  );
  const folder = (
    <div ref={rowsRef} className="tree" role="tree" aria-label={t.files()}>
      {rows.map(({ row: { file: r }, leaving }) => (
        <button
          key={r.path} title={r.path} inert={leaving} data-leaving={leaving || undefined}
          role="treeitem" aria-level={r.depth + 1}
          aria-expanded={r.dir ? !!r.open : undefined}
          aria-selected={r.path === target}
          className={`trow ${r.path === target ? "on" : ""}`}
          style={{ paddingLeft: `calc(var(--size-inset) / 2 + ${r.depth} * var(--size-tree-indent))` }}
          onClick={() => r.dir ? act(Versta.openTreeFolder(r.path, !r.open)) : pick(r.path)}
          onContextMenu={(e) => openMenu(e, r.path)}
        >
          <span className={`tw ${r.open ? "open" : ""}`}>{r.dir && <ChevronRight />}</span>
          <FileIcon dir={r.dir} open={r.open} icon={r.icon} />
          <span className={`ell ${r.dir ? "" : "mono"}`}>{r.name}</span>
        </button>
      ))}
      {tree.more && <div className="gfoot">{t.treeMore()}</div>}
    </div>
  );
  return (
    <>
      <Pane kind="ftab" bar={bar} list={(!target || list.on) && folder} alone={!target}>
        {shown
          ? <FileView key={shown.path} file={shown} jump={tree.jump} />
          : <div className="fcol" aria-busy="true"><div className="fview"><FormBones /></div></div>}
      </Pane>
      <FileContextMenu target={ctx} onClose={() => setCtx(null)} />
    </>
  );
}
