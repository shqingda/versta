import { File as GenericFile, FileCode2, FileCog, FileImage, FileJson, FileTerminal, FileText, FlaskConical, Folder, FolderOpen } from "lucide-react";

const fileIcons: Record<string, typeof GenericFile> = {
  code: FileCode2, test: FlaskConical, doc: FileText, config: FileCog,
  image: FileImage, data: FileJson, shell: FileTerminal,
};

export function FileIcon({ dir, open, icon }: { dir?: boolean; open?: boolean; icon?: string }) {
  const Glyph = dir ? (open ? FolderOpen : Folder) : fileIcons[icon ?? ""] ?? GenericFile;
  return <Glyph aria-hidden className={`file-icon ${dir ? "folder" : icon ?? ""}`} />;
}

export function splitPath(path: string): [name: string, dir: string] {
  const i = path.lastIndexOf("/");
  return i < 0 ? [path, ""] : [path.slice(i + 1), path.slice(0, i)];
}
