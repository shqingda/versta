import { redact } from "../../errors";
import { itemAt } from "../../state/stream";
import { ChevronDown } from "lucide-react";
import { memo, useContext, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type Item, Versta } from "../../mygo";
import { Reply } from "../LazyReply";
import { Button } from "@versta/ui";
import { ToolEntry } from "./ToolEntry";
import { Jump } from "./jump";
import { NoticeEntry } from "./NoticeEntry";
import { UserMessage } from "./UserMessage";
import { Thought } from "./Thought";
import { TurnActions } from "./TurnActions";

export function Node({ id, kids }: { id: string; kids: Map<string, string[]> }) {
  const it = useView((s) => itemAt(s.items, id));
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
      return <Reply interactive text={item.text ?? ""} streaming={!!item.streaming} />;
    case "agent_thought":
      return <Thought item={item} />;
    case "tool_call":
      return item.tool ? <ToolEntry tool={item.tool} turn={item.turnSeq ?? 0} /> : null;
    case "plan_output":
      return (
        <section className={`plan-output sel ${item.tone ?? ""}`} data-plan-item={item.id}>
          <strong>{redact(item.text ?? "")}</strong>
          {item.detail && <div>{redact(item.detail)}</div>}
        </section>
      );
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
