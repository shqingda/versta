import { composing } from "../../keys";
import { ArrowUp, Check, ChevronsUpDown, Sparkles } from "lucide-react";
import { useContext, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useControl, useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { Discard } from "./Discard";

type CommitAction = "" | "push" | "pr";

/** 用户动笔写的提交说明，按会话留着：切到别的页或提交失败都还在，提交成功（commits 变了）才作废。 */
const written = new Map<string, { text?: string; body?: string; commits: number }>();

/** 改动页底部。看本轮或本会话时只能撤销，看未提交的改动时可以提交、推送和建 PR。 */
export function CommitFooter() {
  const insp = useContext(PanelContent)?.inspector;
  const session = useView((s) => s.current?.id) ?? "";
  const [, redraw] = useState(0);
  const [picked, setMode] = useState<CommitAction>("");
  const [test, setTest] = useState(false);
  const [more, setMore] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const messageBox = useRef<HTMLTextAreaElement>(null);
  useControl("commit", () => messageBox.current?.focus());
  useControl("pr", () => {
    setMode("pr");
    messageBox.current?.focus();
  });
  // 都提交了就只剩开 PR 这一件事。已经有 PR 时推送就会更新它。
  const only = insp?.files === 0;
  const mode = only ? "pr" : picked === "pr" && !insp?.canPR ? "push" : picked;
  const menu = usePresence(more ? true : null);
  useDismiss(more, () => setMore(false));
  if (!insp) return null;
  if (insp.scope === "session" || insp.scope === "turn") {
    return (
      <div className="pfoot">
        <div className="pfoot-col">
          <div className="cfoot">
            <span className="grow" />
            <button className="popup undo-all" disabled={!insp.canRevert} onClick={() => act(Versta.revertAll())}>
              {t.undoAll()}
            </button>
          </div>
        </div>
      </div>
    );
  }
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
  const commit = (then: CommitAction = mode) => {
    setMore(false);
    act(then === "pr" ? Versta.commitAndPR(message, body, test ? insp.testCommand ?? "" : "") : Versta.commit(message, then === "push"));
  };
  const modes: { id: CommitAction; label: string }[] = [
    { id: "", label: t.commit() },
    { id: "push", label: t.commitAndPush() },
    ...(insp.canPR ? [{ id: "pr" as const, label: t.createPR() }] : []),
  ];
  const currentLabel = modes.find((m) => m.id === mode)?.label ?? t.commit();
  const busy = !!insp.committing || !!insp.pushing || !!insp.testing;
  const ready = (mode === "pr" ? !!insp.canPR : !!insp.canCommit) && !busy && !!message.trim();
  return (
    <div className="pfoot">
      <div className="pfoot-col">
        <Discard open={confirm} path="" onClose={() => setConfirm(false)} />
        <div className={`pmsg raised ${mode === "pr" ? "pr" : ""}`}>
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
                commit(mode);
              }
            }}
          />
          {mode === "pr" && (
            <textarea className="pr-body" rows={3} placeholder={t.prBody()} aria-label={t.prBody()} value={body} readOnly={busy}
              onChange={(e) => write({ body: e.target.value })} />
          )}
          {insp.canDraft && <IconButton className="draft" title={t.draftMessage()} disabled={busy || insp.drafting} onClick={draft}>
            {insp.drafting ? <span className="spin" /> : <Sparkles />}
          </IconButton>}
          <button
            className={`send ${ready ? "ready" : ""}`}
            disabled={!ready}
            title={`${currentLabel} ⌘↩`}
            aria-label={currentLabel}
            onClick={() => commit(mode)}
          >
            {busy ? <span className="spin" /> : mode === "" ? <Check /> : <ArrowUp />}
          </button>
        </div>
        <div className="cfoot">
          <button
            className={`popup ${more ? "open" : ""}`}
            aria-haspopup="menu"
            aria-expanded={more}
            disabled={busy || only}
            onPointerDown={(e) => e.stopPropagation()}
            onClick={() => setMore(!more)}
          >
            {currentLabel}
            <ChevronsUpDown className="ud" />
          </button>
          {menu.shown && (
            <Menu motion className="menu" style={{ left: 10, bottom: 34, transformOrigin: "0 100%" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
              {modes.map((m) => (
                <MenuItem key={m.id || "commit"} onClick={() => { setMode(m.id); setMore(false); }}>
                  <span className="ck">{m.id === mode && <Check />}</span>
                  {m.label}
                </MenuItem>
              ))}
            </Menu>
          )}
          {mode === "pr" && insp.testCommand ? (
            <button className="popup ck" role="checkbox" aria-checked={test} title={insp.testCommand} disabled={busy} onClick={() => setTest(!test)}>
              <i>{test && <Check />}</i>
              {t.prTestFirst()}
            </button>
          ) : insp.branch && <span className="ctx ell">{insp.branch}</span>}
          {insp.canPush && (
            <button className="popup" disabled={insp.pushing} onClick={() => act(Versta.push())}>
              {insp.pushing ? <span className="spin" /> : t.push()}
            </button>
          )}
          <span className="grow" />
          {!only && <button className="popup undo-all" disabled={!insp.canDiscard} onClick={() => setConfirm(true)}>
            {t.undoAll()}
          </button>}
        </div>
      </div>
    </div>
  );
}
