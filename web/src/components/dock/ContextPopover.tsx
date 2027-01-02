import { useState } from "react";
import { act } from "../../actions";
import { useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, DialogPopover, usePresence } from "@versta/ui";
import { type CurrentView, Versta } from "../../mygo";

/** 上下文用量。色条的每一段对应下面的一行，顺序和颜色一致，空白部分就是余量。 */
export function ContextPopover({ current, pct }: { current: CurrentView; pct: number }) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const q = useView(s => s.app?.quota);
  const u = current.usage;
  const known = !!u?.limit;
  return (
    <span style={{ position: "relative" }}>
      <button
        type="button"
        className={`ctx popup ${known ? "" : "round"} ${open ? "open" : ""}`}
        title={t.contextUsage()}
        aria-label={known ? `${t.contextUsage()} ${pct}%` : t.contextUsage()}
        aria-expanded={open}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => setOpen((v) => !v)}
      >
        <Pie f={current.context ?? 0} />
        {known && `${pct}%`}
      </button>
      {pop.shown && u && (
        <DialogPopover aria-label={t.contextUsage()} motion className="ctxpop" ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
          <div className="chead">
            <b>{t.contextUsage()}</b>
            <span>{u.used ? (known ? `${u.used} / ${u.limit}` : u.used) : t.contextUncounted()}</span>
          </div>
          {known && (
            <div className="cbar">
              {u.parts.map((p) => (
                <i key={p.id} className={`seg-${p.id}`} style={{ width: `${p.share * 100}%` }} />
              ))}
            </div>
          )}
          {u.parts.length > 0 && (
            <dl className="cparts">
              {u.parts.map((p) => (
                <div key={p.id}>
                  <i className={`seg-${p.id}`} />
                  <dt>{p.name}</dt>
                  <dd>{p.tokens}</dd>
                </div>
              ))}
            </dl>
          )}
          {(u.note || u.canCompact) && (
            <div className="cnote">
              <span>{u.note}</span>
              {u.canCompact && (
                <Button
                  small
                  disabled={current.state === "running"}
                  onClick={() => {
                    setOpen(false);
                    act(Versta.runCommand(current.id, "compact", ""));
                  }}
                >
                  {t.compactButton()}
                </Button>
              )}
            </div>
          )}
          {q?.summary && (!q.loading || q.updated || q.percent != null) && (
            <div className="cquota">
              <div className="chead">
                <b>{q.label}</b>
                {q.percent != null && <span>{q.summary}</span>}
              </div>
              {q.percent == null && <div className="cquota-msg">{q.summary}</div>}
              {q.percent != null && <div className="cbar">
                <i className="seg-messages" style={{ width: q.percent + "%" }} />
              </div>}
              {(q.detail || q.updated) && <div className="cnote">
                {q.detail && <span>{q.detail}</span>}
                {q.updated && <span>{q.updated}</span>}
              </div>}
            </div>
          )}
        </DialogPopover>
      )}
    </span>
  );
}

/** 用量小饼图。数值变得很频繁，所以不加动画。 */
function Pie({ f }: { f: number }) {
  return (
    <svg width="15" height="15" viewBox="0 0 18 18" aria-hidden>
      <circle cx="9" cy="9" r="7.25" fill="none" stroke="var(--label3)" strokeWidth="1.5" />
      <circle
        cx="9"
        cy="9"
        r="2.75"
        fill="none"
        stroke="var(--label2)"
        strokeWidth="5.5"
        strokeDasharray={`${(f * 17.28).toFixed(2)} 17.28`}
        transform="rotate(-90 9 9)"
      />
    </svg>
  );
}
