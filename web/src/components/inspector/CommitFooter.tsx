import { ArrowUp, Check, ChevronsUpDown } from "lucide-react";
import { useContext, useEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useControl, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { Discard } from "./Discard";

type CommitAction = "" | "push" | "pr";

/** 改动页底部。看本轮或本会话时只能撤销，看未提交的改动时可以提交、推送和建 PR。 */
export function CommitFooter() {
  const insp = useContext(PanelContent)?.inspector;
  const [message, setMessage] = useState("");
  // 自动拟好的提交说明先填进来，用户自己动笔后就不再覆盖。
  const [own, setOwn] = useState(false);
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
  const draft = insp?.message ?? "";
  useEffect(() => {
    if (!own) setMessage(draft);
  }, [draft, own]);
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
  const done = () => {
    setMessage("");
    setOwn(false);
  };
  const commit = (then: CommitAction = mode) => {
    setMore(false);
    act((then === "pr" ? Versta.commitAndPR(message) : Versta.commit(message, then === "push")).then(done));
  };
  const modes: { id: CommitAction; label: string }[] = [
    { id: "", label: t.commit() },
    { id: "push", label: t.commitAndPush() },
    { id: "pr", label: t.createPR() },
  ];
  const currentLabel = modes.find((m) => m.id === mode)?.label ?? t.commit();
  const drafted = !own && !!draft && message === draft;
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
            onChange={(e) => {
              setMessage(e.target.value);
              setOwn(true);
            }}
            onKeyDown={(e) => {
              if (e.metaKey && !e.shiftKey && e.key === "Enter" && ready) {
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
          {drafted && <span className="ctx ell drafted-note">{t.messageDrafted()}</span>}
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
