import { IconButton, vtName } from "@versta/ui";
import { Ellipsis } from "lucide-react";
import { messages as t } from "../../locales";
import { Versta, type SessionRow } from "../../mygo";
import { act } from "../../actions";
import { memo } from "react";
import { State } from "../State";
import { canClickRow, cancelRowPress, pressRow } from "./settling";

/** Session is a row of the list. What can be done to it is behind the button that takes the place of its time under the pointer, and a right click. */
export const Session = memo(function Session({ row, menu, openMenu }: { row: SessionRow; menu: boolean; openMenu: (e: React.MouseEvent | React.KeyboardEvent, cwd: string, row: SessionRow) => void }) {
  const context = (e: React.MouseEvent | React.KeyboardEvent) => openMenu(e, row.cwd, row);
  return (
    <div className={`ses mrow ${row.selected ? "on" : ""} ${row.archived ? "away" : ""} ${menu ? "menued" : ""}`} data-session={row.id}
      onPointerDownCapture={e => { if (e.button === 0) pressRow(row.id, e.currentTarget.getBoundingClientRect().top); }}
      onPointerCancel={cancelRowPress}
      onClickCapture={e => {
        if (e.detail && !canClickRow(row.id, e.currentTarget.getBoundingClientRect().top)) e.stopPropagation();
      }}
      style={{ viewTransitionName: vtName("ses", row.id) } as React.CSSProperties} onContextMenu={context}>
      <button className="open" aria-current={row.selected} aria-haspopup="menu" title={[row.title, row.waiting, row.archived && row.project, row.ago].filter(Boolean).join("\n")}
        onClick={() => act(Versta.openSession(row.id))}
        onKeyDown={(e) => { if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) context(e); }}>
        <span className="ell">{row.title}</span>
        <span className="tr">
          {row.unread && <span className="ud" aria-label={t.unread()} />}
          {row.state === "requires_action" ? <State mark="ask" label={row.waiting} />
            : row.group === "running" ? <State mark="run" label={t.running()} />
            : row.failed ? <State mark="fail" label={t.failed()} /> : <span className="ago">{row.ago}</span>}
        </span>
      </button>
      <IconButton className="more" tabIndex={-1} title={t.sessionMenu()} aria-haspopup="menu" aria-expanded={menu} onPointerDown={(e) => e.stopPropagation()} onClick={context}>
        <Ellipsis />
      </IconButton>
    </div>
  );
});
