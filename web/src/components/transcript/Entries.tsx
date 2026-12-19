import { AttachmentLine } from "../AttachmentDownload";
import { ImagePreview } from "../ImagePreview";
import { Check, ChevronDown, Copy, RotateCcw, Undo2 } from "lucide-react";
import { memo, useContext, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type Item, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { Reply } from "../LazyReply";
import { Button, IconButton } from "@versta/ui";
import { ToolEntry } from "./ToolEntry";
import { Jump } from "./jump";

export function Node({ id, kids }: { id: string; kids: Map<string, string[]> }) {
  const it = useView((s) => s.items.byId[id]);
  const jump = useContext(Jump);
  if (!it) return null;
  if (it.kind === "fold") {
    const reveal = jump.ancestors.has(id);
    return <Fold key={reveal ? jump.request : 0} item={it} kids={kids} reveal={reveal} />;
  }
  if (jump.id === id) return <div data-jump><Entry item={it} /></div>;
  return <Entry item={it} />;
}

function Fold({ item, kids, reveal }: { reveal: boolean; item: Item; kids: Map<string, string[]> }) {
  // 默认收起。没打开过就不挂载里面的内容，长会话才不会慢。
  const [open, setOpen] = useState(reveal);
  const [mounted, setMounted] = useState(reveal);
  const toggle = () => {
    if (!mounted) setMounted(true);
    setOpen((v) => !v);
  };
  const children = kids.get(item.id) ?? [];
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={toggle} aria-expanded={open}>
        <ChevronDown />
        {item.text}
        {item.detail && <span> · {item.detail}</span>}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          {mounted && (
            <div className="log">
              {children.map((id) => (
                <Node key={id} id={id} kids={kids} />
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

const Entry = memo(function Entry({ item }: { item: Item }) {
  switch (item.kind) {
    case "user_message":
      return <UserMessage item={item} />;
    case "agent_message":
      return <Reply text={item.text ?? ""} streaming={!!item.streaming} />;
    case "agent_thought":
      return <Thought item={item} />;
    case "tool_call":
      return item.tool ? <ToolEntry tool={item.tool} turn={item.turnSeq ?? 0} /> : null;
    case "notice":
      return <NoticeEntry item={item} />;
    case "turn_summary":
      return item.summary ? (
        <div className="chgline m-in">
          <span>{item.summary.text}</span>
          {item.summary.paths && <code className="ell">{item.summary.paths}</code>}
          {item.summary.reverted ? null : (
            <>
              <span className="add">+{item.summary.added}</span>
              <span className="del">−{item.summary.removed}</span>
            </>
          )}
          <span className="grow" />
          <button className="link" onClick={() => act(Versta.showInspector(true, "session"))}>
            {t.reviewChanges()}
          </button>
        </div>
      ) : null;
    case "turn_actions":
      return <TurnActions item={item} />;
    case "older":
      return (
        <div className="older">
          <Button small onClick={() => act(Versta.loadOlder())}>
            {t.loadEarlier()}
          </Button>
        </div>
      );
  }
  return null;
});

const ERROR_LABELS: Record<string, [string, string]> = {
  auth: ["认证失败", "Authentication Failed"],
  quota: ["额度/限流", "Quota / Rate Limit"],
  disconnected: ["连接中断", "Disconnected"],
  uncertain: ["结果待核对", "Status Uncertain"],
  conflict: ["状态冲突", "Conflict"],
  provider: ["接入异常", "Provider Error"],
  permission: ["权限受限", "Permission Denied"],
  unknown: ["操作失败", "Action Failed"],
};

function NoticeEntry({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const [openSummary, setOpenSummary] = useState(false);
  const busy = useView((s) => !!s.composer?.busy);
  const sessionId = useView((s) => s.current?.id ?? "");
  const err = item.tone === "bad" ? item.error : undefined;
  if (!err) {
    if (item.detail === "continue") {
      return (
        <div className={`notice m-in ${item.tone ?? ""}`}>
          <div className="notice-row">
            <span>{item.text}</span>
            {!busy && sessionId && (
              <Button small onClick={() => act(Versta.submit(sessionId, bi("请继续完成未结束的步骤。", "Please continue and finish the remaining steps.")))}>
                {bi("继续", "Continue")}
              </Button>
            )}
          </div>
        </div>
      );
    }
    if (item.detail) {
      return (
        <div className={`notice m-in ${item.tone ?? ""}`}>
          <div className="notice-row">
            <span>{item.text}</span>
            <Button small onClick={() => setOpenSummary((v) => !v)}>
              {openSummary ? bi("收起摘要", "Hide Summary") : bi("查看摘要", "Show Summary")}
            </Button>
          </div>
          {openSummary && <div className="thought" style={{ marginTop: 8 }}>{item.detail}</div>}
        </div>
      );
    }
    return <div className={`notice m-in ${item.tone ?? ""}`}>{item.text}</div>;
  }
  const pair = ERROR_LABELS[err.category] ?? ERROR_LABELS.unknown!;
  const label = bi(pair[0], pair[1]);
  const copyDetails = () => {
    const payload = `[${err.category}] ${item.text ?? ""}${err.detail && err.detail !== item.text ? "\n" + err.detail : ""}`;
    navigator.clipboard
      .writeText(payload)
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      })
      .catch(() => {});
  };
  return (
    <div className={`notice m-in ${item.tone ?? ""}`}>
      <div className="notice-row">
        <div className="notice-body">
          <span className="notice-tag">{label}</span>
          <span>{item.text}</span>
        </div>
        <div className="notice-acts">
          {err.action === "reconnect" && (
            <Button small onClick={() => act(Versta.reconnect())}>{bi("重新连接", "Reconnect")}</Button>
          )}
          {err.action === "settings" && (
            <Button small onClick={() => act(Versta.openSettings())}>{t.openSettings()}</Button>
          )}
          {err.action === "retry" && !busy && (
            <Button small onClick={() => act(Versta.retryTurn(item.turnSeq ?? 0))}>
              <RotateCcw size={12} /> {t.retry()}
            </Button>
          )}
          <IconButton type="button" title={t.copy()} aria-label={t.copy()} onClick={copyDetails}>
            {copied ? <Check /> : <Copy />}
          </IconButton>
        </div>
      </div>
    </div>
  );
}

/** 用户的提问，悬停时显示时间、复制和回退。 */
function UserMessage({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const [preview, setPreview] = useState<number | null>(null);
  const busy = useView((s) => !!s.composer?.busy);
  const copy = () => {
    navigator.clipboard
      .writeText(item.text ?? "")
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      })
      .catch(() => {});
  };
  return (
    <div className="u m-in m-rise">
      {!!item.sentImages?.length ? (
        <div className="sent-thumbs">
          {item.sentImages.map((img, i) =>
            img.preview ? (
              <button key={img.id || i} type="button" className="sent-thumb-btn" title={img.name} onClick={() => setPreview(i)}>
                <img className="sent-thumb" src={img.preview} alt={img.name} />
              </button>
            ) : (
              <AttachmentLine key={img.downloadKey || i} file={img} />
            )
          )}
        </div>
      ) : (item.images ?? 0) > 0 && <span className="img">🖼 × {item.images}</span>}
      {(item.text || !!item.files?.length) && (
        <div className="ubub">
          {item.text}
          {item.files?.map((f, i) => <AttachmentLine key={item.sentFiles?.[i]?.downloadKey || i} file={item.sentFiles?.[i] ?? { id: String(i), name: f }} />)}
        </div>
      )}
      {preview !== null && item.sentImages?.[preview]?.preview && (
        <ImagePreview images={item.sentImages} initial={preview} onClose={() => setPreview(null)} />
      )}
      <div className="uacts">
        {item.detail && <span className="t">{item.detail}</span>}
        <IconButton type="button" title={t.copy()} aria-label={t.copy()} onClick={copy}>
          {copied ? <Check /> : <Copy />}
        </IconButton>
        {(item.turnSeq ?? 0) > 0 && (
          <IconButton type="button" title={t.rewind()} aria-label={t.rewind()} disabled={busy} onClick={() => act(Versta.rewindTurn(item.turnSeq!))}>
            <Undo2 />
          </IconButton>
        )}
      </div>
    </div>
  );
}

function Thought({ item }: { item: Item }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={() => setOpen(!open)} aria-expanded={open}>
        <ChevronDown />
        {item.streaming ? <span className="spin" /> : null}
        {item.streaming ? t.thinkingNow() : item.detail ? t.thoughtFor(item.detail) : t.thinking()}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>{open && <div className="thought">{item.text}</div>}</div>
      </div>
    </div>
  );
}

/** 最后一条回复下方的复制、重试和结束时间。 */
function TurnActions({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const copy = () =>
    navigator.clipboard.writeText(item.text ?? "").then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  return (
    <div className="acts m-in">
      <IconButton title={t.copy()} aria-label={t.copy()} onClick={copy}>
        {copied ? <Check /> : <Copy />}
      </IconButton>
      <IconButton title={t.retry()} aria-label={t.retry()} onClick={() => act(Versta.retryTurn(item.turnSeq ?? 0))}>
        <RotateCcw />
      </IconButton>
      {item.detail && <span className="t">{item.detail}</span>}
    </div>
  );
}
