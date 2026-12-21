import { IconButton, DialogPopover } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { ChevronUp, ExternalLink, RefreshCw, Settings } from "lucide-react";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { Versta } from "../../mygo";
import { useView, useDismiss } from "../../hooks";
import { act } from "../../actions";

export function AccountFooter() {
  const app = useView(s => s.app);
  const [open, setOpen] = useState(false);
  const q = app?.quota;
  const accounts = app?.accounts ?? [];
  const canOpen = !!q || accounts.length > 1;
  useDismiss(open, () => setOpen(false));
  // Switching provider with the popover open reads the new one's quota (the
  // saved reading shows at once; a fresh one is not read again).
  const accountId = app?.accountId;
  const shown = useRef(accountId);
  useEffect(() => {
    if (open && shown.current !== accountId) act(Versta.quotaOpened());
    shown.current = accountId;
  }, [open, accountId]);
  const settings = () => { setOpen(false); act(Versta.openSettings()); };
  const title = t.openSettings() + " ⌘,";
  return (
    <div className="acct">
      <button className="acct-info" aria-expanded={canOpen ? open : undefined}
        title={q ? q.summary || app?.account : title}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => {
          if (!canOpen) return settings();
          if (!open) act(Versta.quotaOpened());
          setOpen(!open);
        }}>
        <span className="acct-text">
          <span className="nm ell">{app?.account || t.settings()}</span>
          {app?.plan && <span className="pl ell">· {app.plan}</span>}
        </span>
        {q?.percent != null && <svg className="quota-ring" viewBox="0 0 20 20" aria-label={q.summary}>
          <circle cx="10" cy="10" r="8" opacity=".2" />
          <circle cx="10" cy="10" r="8" pathLength="100" strokeDasharray={q.percent + " 100"} />
        </svg>}
        {canOpen && <ChevronUp aria-hidden />}
      </button>
      <IconButton className="glass" title={title} onClick={settings}><Settings /></IconButton>
      {open && canOpen && (
        <DialogPopover className="ctxpop quota-pop" role="dialog" aria-label={t.usageQuota()}
          onPointerDown={e => e.stopPropagation()}>
          <div className="acct-head">
            {accounts.length > 1 ? (
              <select
                className="popup box acct-select"
                aria-label={bi("切换账号", "Switch provider")}
                value={app?.accountId ?? ""}
                onChange={(e) => {
                  const next = e.target.value;
                  if (next && next !== app?.accountId) {
                    act(Versta.setAccount(next));
                  }
                }}
              >
                {accounts.map((a) => (
                  <option key={a.id} value={a.id}>{a.name}</option>
                ))}
              </select>
            ) : (
              <b className="nm ell">{app?.account}</b>
            )}
            {app?.plan && <span className="pl ell">· {app.plan}</span>}
          </div>
          {q?.summary && <div className="cquota">
            <div className="chead">
              <b>{q.label}</b>
              <IconButton disabled={q.loading} title={t.quotaRefresh()} onClick={() => act(Versta.refreshQuota())}>
                <RefreshCw className={q.loading ? "spin-icon" : undefined} />
              </IconButton>
            </div>
            <div className={q.percent == null ? "cquota-msg" : undefined} aria-live="polite">{q.summary}</div>
            {q.percent != null && <div className="meter"><i style={{ width: q.percent + "%" }} /></div>}
            {q.detail && <div className="cnote">{q.detail}</div>}
            {q.updated && <div className="cnote">{t.quotaUpdated()} {q.updated}</div>}
          </div>}
          {q?.url && <button className="popup" onClick={() => { setOpen(false); act(Versta.openLink(q.url!)); }}>
            {t.quotaVisit()} <ExternalLink />
          </button>}
        </DialogPopover>
      )}
    </div>
  );
}
