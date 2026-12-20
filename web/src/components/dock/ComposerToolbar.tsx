import { ArrowUp, Maximize2, Minimize2, Square } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { Versta } from "../../mygo";

type ToolbarProps = {
  sessionId: string;
  showSize: boolean;
  expanded: boolean;
  toggleSize: () => void;
  stop: boolean;
  sendable: boolean;
  send: () => void;
};

export function ComposerToolbar({ sessionId, showSize, expanded, toggleSize, stop, sendable, send }: ToolbarProps) {
  return <>
    {showSize && (
      <button
        className="composer-size"
        aria-label={expanded ? bi("收起输入框", "Collapse composer") : bi("展开输入框", "Expand composer")}
        aria-expanded={expanded}
        onMouseDown={(e) => e.preventDefault()}
        onClick={toggleSize}
      >
        {expanded ? <Minimize2 /> : <Maximize2 />}
      </button>
    )}
    {stop ? (
      <button key="stop" className="send stop m-swap" title={t.stopEsc()} onClick={() => act(Versta.cancel(sessionId))}>
        <Square />
      </button>
    ) : (
      <button key="send" className={`send m-swap ${sendable ? "ready" : ""}`} title={t.send()} disabled={!sendable} onClick={() => send()}>
        <ArrowUp />
      </button>
    )}
  </>;
}
