import { IconButton, DialogPopover, Menu } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { ArrowLeftRight, ChartNoAxesColumn, ChevronRight, ChevronUp, ExternalLink, RefreshCw, Settings } from "lucide-react";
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
  // Read once when the footer becomes ready or its quota source changes.
  // The store restores the disk cache and skips fresh or in-flight reads.
  const quotaSource = app?.connection === "ready" && q
    ? current?.engineId ? `engine:${current.engineId}/${current.provider ?? ""}` : app.accountId
    : undefined;
  useEffect(() => {
    if (quotaSource) act(Versta.quotaOpened());
  }, [quotaSource]);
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
      {q?.percent != null && <i className="acct-gauge" style={{ width: q.percent + "%" }} aria-hidden />}
      <button className="acct-info" aria-expanded={canOpen ? open : undefined}
        title={canOpen ? [app?.plan ? `${name} · ${app.plan}` : name, q?.summary].filter(Boolean).join("\n") : title}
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
          {app?.plan && <span className="pl">· {app.plan}</span>}
        </span>
        {q?.percent != null && <span className="acct-left">{q.percent}%</span>}
        {canOpen && q?.percent == null && <ChevronUp aria-hidden />}
      </button>
      <IconButton title={title} onClick={settings}><Settings /></IconButton>
      {open && canPick && (direct || picking) && <Menu className="menu agent-pop" onPointerDown={e => e.stopPropagation()}>
        <AgentMenu agents={engines} current={current.engineId ?? ""} provider={current.provider} pick={pick}
          back={direct ? undefined : () => setPicking(false)} />
      </Menu>}
      {open && canOpen && !direct && !picking && (
        <DialogPopover className="ctxpop quota-pop" role="dialog" aria-label={t.usageQuota()} onPointerDown={e => e.stopPropagation()}>
          {q?.summary && <div className="quota-now">
            {app?.plan && <div className="quota-who"><span className="nm">{name}</span> <span className="pl">· {app.plan}</span></div>}
            <div className="chead">
              <span>{q.label}</span>
              <IconButton disabled={q.loading} title={t.quotaRefresh()} onClick={() => act(Versta.refreshQuota())}>
                <RefreshCw className={q.loading ? "spin-icon" : undefined} />
              </IconButton>
            </div>
            <div className={`quota-sum ${q.percent == null && !q.updated ? "msg" : ""}`} aria-live="polite">{q.summary}</div>
            {q.percent != null && <div className="meter"><i style={{ width: q.percent + "%" }} /></div>}
            {(q.detail || q.updated) && <div className="cnote">
              {q.detail && <span>{q.detail}</span>}
              {q.updated && <span>{t.quotaUpdated()} {q.updated}</span>}
            </div>}
          </div>}
          {canPick && <button className="pi" onClick={() => setPicking(true)}>
            <ArrowLeftRight />
            <span>{t.switchAgent()}</span>
            <span className="r"><span className="ell">{current.external || "Ogma"}</span><ChevronRight aria-hidden /></span>
          </button>}
          {q?.url && <button className="pi" onClick={() => { setOpen(false); act(Versta.openLink(q.url!)); }}>
            <ChartNoAxesColumn />
            <span>{t.quotaVisit()}</span>
            <span className="r"><ExternalLink aria-hidden /></span>
          </button>}
        </DialogPopover>
      )}
    </div>
  );
}
