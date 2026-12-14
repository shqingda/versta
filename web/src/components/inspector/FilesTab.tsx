import { ChevronRight, Copy, ExternalLink, File as GenericFile, FileCode2, FileCog, FileImage, FileJson, FileTerminal, FileText, FlaskConical, Folder, FolderOpen, Search, Terminal } from "lucide-react";
import { useContext, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { FileView } from "../FileView";
import { PanelRight } from "../Icons";
import { Button, CopyButton, IconButton, Menu, MenuItem, TabTrack } from "@versta/ui";

/** 会话目录的文件树，以及打开的文件。 */
export function FilesTab() {
  const tree = useContext(PanelContent)?.inspector?.tree;
  const [ctx, setCtx] = useState<{ x: number; y: number; path: string } | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  if (!tree) return null;
  const file = tree.file;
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
          if (file?.path) openMenu(e, file.path);
        }}
      >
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
      {ctx && (
        <Menu
          style={{ position: "fixed", left: ctx.x, top: ctx.y, zIndex: 90, width: 210 }}
          onPointerDown={(e) => e.stopPropagation()}
          onClick={() => setCtx(null)}
        >
          <MenuItem onClick={() => act(Versta.revealInFinder(ctx.path))}>
            <FolderOpen />
            {t.revealInFinder()}
          </MenuItem>
          <MenuItem onClick={() => act(Versta.openFileInEditor(ctx.path))}>
            <ExternalLink />
            {t.revealInEditor()}
          </MenuItem>
          <MenuItem onClick={() => act(Versta.openWithApp(ctx.path, "Cursor"))}>
            <ExternalLink />
            在 Cursor 中打开
          </MenuItem>
          <MenuItem onClick={() => act(Versta.openTerminalIn(ctx.path))}>
            <Terminal />
            在此目录开终端
          </MenuItem>
          <hr />
          <MenuItem onClick={() => navigator.clipboard.writeText(ctx.path).catch(() => {})}>
            <Copy />
            {t.copyPath()}
          </MenuItem>
        </Menu>
      )}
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
