import { IconButton, DialogPopover, Menu } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { ChevronRight, ChevronUp, ExternalLink, RefreshCw, Settings } from "lucide-react";
import { messages as t } from "../../locales";
import { type AgentOption, type AgentProvider, Versta } from "../../mygo";
import { useView, useDismiss } from "../../hooks";
import { act } from "../../actions";
import { AgentMenu } from "../AgentMenu";

export function AccountFooter() {
  const app = useView(s => s.app);
  const [open, setOpen] = useState(false);
  const q = app?.quota;
  const current = useView(s => s.current);
  const engines = app?.engines ?? [];
  const canPick = engines.length > 0 && !!current;
  const canOpen = !!q || canPick;
  const name = app?.account || (canPick ? current.external || "Ogma" : t.settings());
  // Without a quota to show, or before a sign-in, the agents are all there is.
  const onlyPick = canPick && (!(q?.summary || q?.url) || !!engines.find(a => a.id === (current.engineId ?? ""))?.signIn);
  const [direct, setDirect] = useState(false);
  const [picking, setPicking] = useState(false);
  const inMenu = useRef(false);
  inMenu.current = picking;
  // Escape, which gives no event, goes back from the agents to the quota.
  useDismiss(open, (e?: Event) => {
    if (e || !inMenu.current) setOpen(false);
    setPicking(false);
  });
  // Switching agent or provider with the popover open reads the new one's quota (the
  // saved reading shows at once; a fresh one is not read again).
  const accountId = current?.engineId ? `${current.engineId}/${current.provider ?? ""}` : app?.accountId;
  const shown = useRef(accountId);
  useEffect(() => {
    if (open && shown.current !== accountId) act(Versta.quotaOpened());
    shown.current = accountId;
  }, [open, accountId]);
  // Nothing is left to show once the switch is to one without a quota.
  useEffect(() => { if (open && !direct && onlyPick) setOpen(false); }, [open, direct, onlyPick]);
  const pick = (a: AgentOption, p?: AgentProvider) => {
    setPicking(false);
    if (direct) setOpen(false);
    act(Versta.switchAgent(a.id, p?.id ?? ""));
  };
  const settings = () => { setOpen(false); act(Versta.openSettings()); };
  const title = t.openSettings() + " ⌘,";
  return (
    <div className="acct">
      <button className="acct-info" aria-expanded={canOpen ? open : undefined}
        title={q?.summary || (canOpen ? name : title)}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => {
          if (!canOpen) return settings();
          if (!open) act(Versta.quotaOpened());
          setPicking(false);
          if (!open) setDirect(onlyPick);
          setOpen(!open);
        }}>
        <span className="acct-text">
          <span className="nm ell">{name}</span>
          {app?.plan && <span className="pl ell">· {app.plan}</span>}
        </span>
        {q?.percent != null && <svg className="quota-ring" viewBox="0 0 20 20" aria-label={q.summary}>
          <circle cx="10" cy="10" r="8" opacity=".2" />
          <circle cx="10" cy="10" r="8" pathLength="100" strokeDasharray={q.percent + " 100"} />
        </svg>}
        {canOpen && <ChevronUp aria-hidden />}
      </button>
      <IconButton className="glass" title={title} onClick={settings}><Settings /></IconButton>
      {open && canPick && (direct || picking) && <Menu className="menu agent-pop" onPointerDown={e => e.stopPropagation()}>
        <AgentMenu agents={engines} current={current.engineId ?? ""} provider={current.provider} pick={pick}
          back={direct ? undefined : () => setPicking(false)} />
      </Menu>}
      {open && canOpen && !direct && !picking && (
        <DialogPopover className="ctxpop quota-pop" role="dialog" aria-label={t.usageQuota()} onPointerDown={e => e.stopPropagation()}>
          {canPick ? (
            <button className="acct-head acct-switch" title={t.switchAgent()} onClick={() => setPicking(true)}>
              <span className="nm ell">{name}</span>
              {app?.plan && <span className="pl ell">· {app.plan}</span>}
              <ChevronRight aria-hidden />
            </button>
          ) : (
            <div className="acct-head">
              <b className="nm ell">{name}</b>
              {app?.plan && <span className="pl ell">· {app.plan}</span>}
            </div>
          )}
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
