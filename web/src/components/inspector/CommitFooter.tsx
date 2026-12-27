import { composing } from "../../keys";
import { Check, ChevronDown, Sparkles } from "lucide-react";
import { useContext, useEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useControl, useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { type ChangedFile, Versta } from "../../mygo";

type CommitAction = "" | "push" | "pr";

/** 用户动笔写的提交说明，按会话留着：切到别的页或提交失败都还在，提交成功（commits 变了）才作废。 */
const written = new Map<string, { text?: string; body?: string; commits: number }>();

/** 未提交的改动底部：提交、推送和建 PR。都提交了就只剩开 PR，要的时候才出现。 */
export function CommitFooter({ files, primary, asksPR, askPR }: { files: ChangedFile[]; primary: boolean; asksPR: boolean; askPR: (ask: boolean) => void }) {
  const insp = useContext(PanelContent)?.inspector;
  const session = useView((s) => s.current?.id) ?? "";
  const [, redraw] = useState(0);
  const [picked, setMode] = useState<CommitAction>("");
  const [test, setTest] = useState(false);
  const [more, setMore] = useState(false);
  const messageBox = useRef<HTMLTextAreaElement>(null);
  const only = files.length === 0;
  const hidden = only && !asksPR;
  useControl("commit", () => messageBox.current?.focus());
  useControl("pr", () => {
    setMode("pr");
    askPR(true);
    messageBox.current?.focus();
  });
  useEffect(() => { if (only && asksPR) messageBox.current?.focus(); }, [only, asksPR]);
  // 已经有 PR 时推送就会更新它。
  const mode = only ? "pr" : picked === "pr" && !insp?.canPR ? "push" : picked;
  const menu = usePresence(more ? true : null);
  useDismiss(more, () => setMore(false));
  if (!insp || hidden) return null;
  // 没动过笔就用自动拟好的说明。
  const commits = insp.commits ?? 0;
  const kept = written.get(session);
  const own = kept?.commits === commits ? kept : undefined;
  const message = own?.text ?? insp.message ?? "";
  const body = own?.body ?? insp.prBody ?? "";
  const write = (next: { text?: string; body?: string }) => {
    written.set(session, { ...own, ...next, commits });
    redraw((n) => n + 1);
  };
  const draft = () => {
    written.delete(session);
    act(Versta.draftMessage(mode === "pr"));
  };
  const commit = () => {
    setMore(false);
    act(mode === "pr" ? Versta.commitAndPR(message, body, test ? insp.testCommand ?? "" : "") : Versta.commit(message, mode === "push"));
  };
  const modes: { id: CommitAction; label: string }[] = [
    { id: "", label: t.commit() },
    { id: "push", label: t.commitAndPush() },
    ...(insp.canPR ? [{ id: "pr" as const, label: t.createPR() }] : []),
  ];
  const label = modes.find((m) => m.id === mode)?.label ?? t.commit();
  const chosen = files.filter((f) => !f.excluded).length;
  const busy = !!insp.committing || !!insp.pushing || !!insp.testing;
  const ready = (mode === "pr" ? !!insp.canPR : !!insp.canCommit) && !busy && !!message.trim();
  return (
    <div className="pfoot">
      <div className="pfoot-row">
        <textarea
          ref={messageBox}
          rows={1}
          placeholder={mode === "pr" ? t.prTitle() : t.commitMessage()}
          aria-label={mode === "pr" ? t.prTitle() : t.commitMessage()}
          value={message}
          readOnly={insp.committing}
          onChange={(e) => write({ text: e.target.value })}
          onKeyDown={(e) => {
            if (!composing(e.nativeEvent) && e.metaKey && !e.shiftKey && e.key === "Enter" && ready) {
              e.preventDefault();
              commit();
            }
          }}
        />
        {insp.canDraft && <IconButton title={t.draftMessage()} disabled={busy || insp.drafting} onClick={draft}>
          {insp.drafting ? <span className="spin" /> : <Sparkles />}
        </IconButton>}
        <span className="split-btn" onPointerDown={(e) => e.stopPropagation()}>
          <Button primary={primary} disabled={!ready} title={`${label} ⌘↩`} onClick={commit}>
            {busy && <span className="spin" />}{label}{!only && chosen < files.length && " " + t.filesCount(chosen)}
          </Button>
          {!only && <Button primary={primary} title={t.commitHow()} aria-haspopup="menu" aria-expanded={more} disabled={busy} onClick={() => setMore(!more)}><ChevronDown /></Button>}
          {menu.shown && (
            <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onClick={() => setMore(false)}>
              {modes.map((m) => (
                <MenuItem key={m.id || "commit"} role="menuitemradio" aria-checked={m.id === mode} onClick={() => setMode(m.id)}>
                  <span className="ck">{m.id === mode && <Check />}</span>
                  {m.label}
                </MenuItem>
              ))}
            </Menu>
          )}
        </span>
      </div>
      {mode === "pr" && (
        <div className="pfoot-pr">
          <textarea rows={3} placeholder={t.prBody()} aria-label={t.prBody()} value={body} readOnly={busy}
            onChange={(e) => write({ body: e.target.value })} />
          {insp.testCommand && (
            <label title={insp.testCommand}><input type="checkbox" checked={test} disabled={busy} onChange={() => setTest(!test)} />{t.prTestFirst()}</label>
          )}
        </div>
      )}
    </div>
  );
}
