import { composing } from "../../keys";
import { ArrowUp, Check, ChevronsUpDown } from "lucide-react";
import { useContext, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useControl, useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { Discard } from "./Discard";

type CommitAction = "" | "push" | "pr";

/** 用户动笔写的提交说明，按会话留着：切到别的页或提交失败都还在，提交成功（commits 变了）才作废。 */
const written = new Map<string, { text: string; commits: number }>();

/** 改动页底部。看本轮或本会话时只能撤销，看未提交的改动时可以提交、推送和建 PR。 */
export function CommitFooter() {
  const insp = useContext(PanelContent)?.inspector;
  const session = useView((s) => s.current?.id) ?? "";
  const [, redraw] = useState(0);
  const [mode, setMode] = useState<CommitAction>("");
  const [more, setMore] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const messageBox = useRef<HTMLTextAreaElement>(null);
  useControl("commit", () => messageBox.current?.focus());
  useControl("pr", () => {
    setMode("pr");
    messageBox.current?.focus();
  });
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
  const own = written.get(session);
  const message = own?.commits === commits ? own.text : insp.message ?? "";
  const write = (text: string) => {
    written.set(session, { text, commits });
    redraw((n) => n + 1);
  };
  const commit = (then: CommitAction = mode) => {
    setMore(false);
    act(then === "pr" ? Versta.commitAndPR(message) : Versta.commit(message, then === "push"));
  };
  const modes: { id: CommitAction; label: string }[] = [
    { id: "", label: t.commit() },
    { id: "push", label: t.commitAndPush() },
    { id: "pr", label: t.createPR() },
  ];
  const currentLabel = modes.find((m) => m.id === mode)?.label ?? t.commit();
  const ready = !!insp.canCommit && !insp.committing && !!message.trim();
  return (
    <div className="pfoot">
      <div className="pfoot-col">
        <Discard open={confirm} path="" onClose={() => setConfirm(false)} />
        <div className="pmsg lg">
          <textarea
            ref={messageBox}
            rows={1}
            placeholder={t.commitMessage()}
            aria-label={t.commitMessage()}
            value={message}
            readOnly={insp.committing}
            onChange={(e) => write(e.target.value)}
            onKeyDown={(e) => {
              if (!composing(e.nativeEvent) && e.metaKey && !e.shiftKey && e.key === "Enter" && ready) {
                e.preventDefault();
                commit(mode);
              }
            }}
          />
          <button
            className={`send ${ready ? "ready" : ""}`}
            disabled={!ready}
            title={`${currentLabel} ⌘↩`}
            aria-label={currentLabel}
            onClick={() => commit(mode)}
          >
            {insp.committing ? <span className="spin" /> : mode === "" ? <Check /> : <ArrowUp />}
          </button>
        </div>
        <div className="cfoot">
          <button
            className={`popup ${more ? "open" : ""}`}
            aria-haspopup="menu"
            aria-expanded={more}
            disabled={insp.committing}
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
          {insp.branch && <span className="ctx ell">{insp.branch}</span>}
          {insp.canPush && (
            <button className="popup" disabled={insp.pushing} onClick={() => act(Versta.push())}>
              {insp.pushing ? <span className="spin" /> : t.push()}
            </button>
          )}
          <span className="grow" />
          <button className="popup undo-all" disabled={!insp.canDiscard} onClick={() => setConfirm(true)}>
            {t.undoAll()}
          </button>
        </div>
      </div>
    </div>
  );
}
