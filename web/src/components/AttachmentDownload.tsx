import { useEffect, useState } from "react";
import { Check, Download, File, FileX2, Film, Image, LoaderCircle, RotateCw } from "lucide-react";
import { type Attachment, Versta } from "../mygo";
import { bi } from "../prefs";

export function AttachmentIcon({ file }: { file: Attachment }) {
  if (!file.downloadKey && !file.preview) return <FileX2 />;
  if (file.kind === "video") return <Film />;
  return file.kind === "image" ? <Image /> : <File />;
}

export function AttachmentDownload({ file }: { file: Attachment }) {
  const [state, setState] = useState<"ready" | "busy" | "done" | "error" | "expired">("ready");
  useEffect(() => {
    if (state !== "done") return;
    const timer = setTimeout(() => setState("ready"), 2200);
    return () => clearTimeout(timer);
  }, [state]);
  const key = file.downloadKey;
  if (!key || state === "expired") return file.preview ? null :
    <span className="attachment-expired">{bi("已失效", "Unavailable")}</span>;
  const label = state === "done" ? bi("已下载", "Downloaded") : state === "error" ? bi("下载失败，点击重试", "Download failed, retry") :
    state === "busy" ? bi("正在下载", "Downloading") : bi("下载", "Download");
  const Icon = state === "done" ? Check : state === "error" ? RotateCw : state === "busy" ? LoaderCircle : Download;
  return <button type="button" className="attachment-download" data-state={state} disabled={state === "busy"}
    title={label} aria-label={label + " " + file.name} onClick={async () => {
      setState("busy");
      try {
        const path = await Versta.downloadAttachment(key);
        setState(path ? "done" : "expired");
      } catch { setState("error"); }
    }}><Icon /></button>;
}

export function AttachmentLine({ file }: { file: Attachment }) {
  return <span className="attachment-line">
    <AttachmentIcon file={file} />
    <span className="ell" title={file.name}>{file.name}</span>
    <AttachmentDownload file={file} />
  </span>;
}
