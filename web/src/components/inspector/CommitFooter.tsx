import { ChevronDown } from "lucide-react";
import { useContext, useEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useControl, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { Discard } from "./Discard";

/** 改动页底部。看本轮或本会话时只能撤销，看未提交的改动时可以提交、推送和建 PR。 */
export function CommitFooter() {
  const insp = useContext(PanelContent)?.inspector;
  const [message, setMessage] = useState("");
  // 自动拟好的提交说明先填进来，用户自己动笔后就不再覆盖。
  const [own, setOwn] = useState(false);
  const [more, setMore] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const messageBox = useRef<HTMLTextAreaElement>(null);
  useControl("commit", () => messageBox.current?.focus());
  useControl("pr", () => setMore(true));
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
          <div className="btns">
            <Button small disabled={!insp.canRevert} onClick={() => act(Versta.revertAll())}>
              {t.undoAll()}
            </Button>
            <span className="grow" />
          </div>
        </div>
      </div>
    );
  }
  const done = () => {
    setMessage("");
    setOwn(false);
  };
  const commit = (then: "" | "push" | "pr") => {
    setMore(false);
    act((then === "pr" ? Versta.commitAndPR(message) : Versta.commit(message, then === "push")).then(done));
  };
  const drafted = !own && !!draft && message === draft;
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
              if (e.metaKey && !e.shiftKey && e.key === "Enter" && insp.canCommit && !insp.committing && message.trim()) {
                e.preventDefault();
                commit("");
              }
            }}
          />
          <span className="split-wrap">
            <span className="split">
              <button disabled={!insp.canCommit || insp.committing || !message.trim()} onClick={() => commit("")}>
                {insp.committing ? <span className="spin" /> : t.commit()}
              </button>
              <button disabled={!insp.canCommit || insp.committing} title={t.moreOptions()} aria-label={t.moreOptions()} aria-haspopup="menu" onClick={() => setMore(!more)} aria-expanded={more}>
                <ChevronDown />
              </button>
            </span>
            {menu.shown && (
              <Menu motion className="menu" style={{ right: 0, bottom: "calc(100% + 10px)", transformOrigin: "100% 100%" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
                <MenuItem disabled={!message.trim()} onClick={() => commit("push")}>
                  {t.commitAndPush()}
                </MenuItem>
                <MenuItem disabled={!message.trim()} onClick={() => commit("pr")}>
                  {t.createPR()}
                </MenuItem>
              </Menu>
            )}
          </span>
        </div>
        <div className="btns">
          <Button small disabled={!insp.canDiscard} onClick={() => setConfirm(true)}>
            {t.undoAll()}
          </Button>
          {insp.branch && <span className="l2 ell" style={{ fontSize: 12 }}>{insp.branch}</span>}
          {drafted && <span className="l2 ell" style={{ fontSize: 11.5 }}>{t.messageDrafted()}</span>}
          <span className="grow" />
          {insp.canPush && (
            <Button small disabled={insp.pushing} onClick={() => act(Versta.push())}>
              {insp.pushing ? <span className="spin" /> : t.push()}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
