import { Copy, ExternalLink, FileText, FolderOpen, Terminal } from "lucide-react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { Menu, MenuItem } from "@versta/ui";

export type FileContextTarget = { x: number; y: number; path: string };

/** 通用的文件/目录右键菜单：参考 Codex / Claude Desktop，按本机已安装应用动态列出打开方式。 */
export function FileContextMenu({
  target,
  onClose,
  onOpenInternal,
}: {
  target: FileContextTarget | null;
  onClose: () => void;
  onOpenInternal?: (path: string) => void;
}) {
  const apps = useView((s) => s.app?.openApps) ?? [];
  if (!target) return null;
  const editors = apps.filter((a) => a.kind === "editor");
  const terminals = apps.filter((a) => a.kind === "terminal");
  return (
    <Menu
      point={target}
      style={{ position: "fixed", zIndex: 90, width: 220 }}
      onPointerDown={(e) => e.stopPropagation()}
      onClick={onClose}
    >
      {onOpenInternal && (
        <MenuItem onClick={() => onOpenInternal(target.path)}>
          <FileText />
          {bi("在文件页查看", "Open in Files")}
        </MenuItem>
      )}
      <MenuItem onClick={() => act(Versta.revealInFinder(target.path))}>
        <FolderOpen />
        {t.revealInFinder()}
      </MenuItem>
      {editors.length > 0 && <hr />}
      {editors.map((a) => (
        <MenuItem key={a.app} onClick={() => act(Versta.openWithApp(target.path, a.app))}>
          <ExternalLink />
          {bi(`在 ${a.name} 中打开`, `Open in ${a.name}`)}
        </MenuItem>
      ))}
      <hr />
      <MenuItem onClick={() => act(Versta.openTerminalIn(target.path))}>
        <Terminal />
        {bi("在内置终端打开目录", "Open in Built-in Terminal")}
      </MenuItem>
      {terminals.map((a) => (
        <MenuItem key={a.app} onClick={() => act(Versta.openWithApp(target.path, a.app))}>
          <Terminal />
          {bi(`在 ${a.name} 中打开`, `Open in ${a.name}`)}
        </MenuItem>
      ))}
      <hr />
      <MenuItem onClick={() => navigator.clipboard.writeText(target.path).catch(() => {})}>
        <Copy />
        {t.copyPath()}
      </MenuItem>
    </Menu>
  );
}
