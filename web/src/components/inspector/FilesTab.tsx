import { ChevronRight, ExternalLink, File as GenericFile, FileCode2, FileCog, FileImage, FileJson, FileTerminal, FileText, FlaskConical, Folder, FolderOpen, Play, Search } from "lucide-react";
import { useContext, useMemo, useRef, useState } from "react";
import { usePendingValue } from "../../app/usePendingValue";
import { act } from "../../actions";
import { PanelContent, useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { FormBones } from "../Bones";
import { FileView } from "../FileView";
import { PanelRight } from "../Icons";
import { Button, CopyButton, IconButton, TabTrack, useLeaving } from "@versta/ui";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";

/** 会话目录的文件树，以及打开的文件。 */
export function FilesTab() {
  const tree = useContext(PanelContent)?.inspector?.tree;
  const session = useView((s) => s.current?.id);
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  const actual = tree?.file;
  const [target, choose, reset] = usePendingValue(actual?.path);
  const list = useRef<HTMLDivElement>(null);
  const entries = useMemo(() => tree?.rows.map(file => ({ id: file.path, file })) ?? [], [tree?.rows]);
  const rows = useLeaving(entries, list);
  const file = actual?.path === target ? actual : undefined;
  // Never the last file under the new one's name: until this one is there the
  // pane keeps its size, and its placeholder shows only when that takes long.
  const shown = file?.loading ? undefined : file;
  if (!tree) return null;
  const pick = (path: string) => choose(path, () => Versta.pickFile(path));
  const openMenu = (e: React.MouseEvent, path: string) => {
    e.preventDefault();
    e.stopPropagation();
    setCtx({ x: e.clientX, y: e.clientY, path });
  };
  return (
    <div className="ftab">
      <div
        className="tab-tools"
        onContextMenu={(e) => {
          if (target) openMenu(e, target);
        }}
      >
        {tree.tabs?.length ? (
          <TabTrack tabs={tree.tabs.map((x) => ({ ...x, tip: x.id }))} active={target} closeTitle={t.closeTab()}
            onSelect={pick} onClose={(path) => { reset(); act(Versta.closeFile(path)); }} />
        ) : <span className="grow" />}
        {target && shown && (
          <>
            {(shown.markdown || shown.html || /\.svg$/i.test(shown.path) && !shown.note) && (
              <Button small onClick={() => act(Versta.showMarkdownSource(shown.path, !shown.source))}>
                {shown.source ? t.markdownPreview() : t.markdownSource()}
              </Button>
            )}
            {shown.html && session && <IconButton title={t.runPage()} onClick={() => act(Versta.openPage(session, target))}><Play /></IconButton>}
            <CopyButton title={t.copyPath()} text={target} />
            <IconButton title={t.revealInEditor()} onClick={() => act(Versta.openFileInEditor(target))}><ExternalLink /></IconButton>
          </>
        )}
        <IconButton title={t.searchFileName() + " ⌘P"} onClick={() => act(Versta.shortcut("findfile"))}><Search /></IconButton>
        <IconButton title={t.toggleFileTree()} disabled={!target} aria-pressed={!tree.treeHidden}
          onClick={() => act(Versta.toggleFileTree())}><PanelRight /></IconButton>
      </div>
      <div className="file-panes">
        {target && (shown
          ? <FileView key={shown.path} file={shown} jump={tree.jump} />
          : <div className="fcol" aria-busy="true"><div className="fview"><FormBones /></div></div>)}
        <div ref={list} className="tree" role="tree" hidden={tree.treeHidden} aria-label={t.files()}>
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
              <TreeIcon dir={r.dir} open={r.open} icon={r.icon} />
              <span className={`ell ${r.dir ? "" : "mono"}`}>{r.name}</span>
            </button>
          ))}
          {tree.more && <div className="gfoot">{t.treeMore()}</div>}
        </div>
      </div>
      <FileContextMenu target={ctx} onClose={() => setCtx(null)} />
    </div>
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
