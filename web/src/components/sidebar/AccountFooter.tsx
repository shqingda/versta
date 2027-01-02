import { isMyGo } from "mygo-runtime";
import { IconButton, DialogPopover, Menu } from "@versta/ui";
import { useEffect, useId, useRef, useState } from "react";
import { ArrowLeftRight, ChartNoAxesColumn, ChevronRight, ChevronUp, ExternalLink, FileSearch, Forward, RefreshCw, Settings } from "lucide-react";
import { messages as t } from "../../locales";
import { type AgentOption, type AgentProvider, Versta } from "../../mygo";
import { useView, useDismiss } from "../../hooks";
import { act } from "../../actions";
import { AgentMenu } from "../LazyAgentMenu";
import { draftTargets, messageExcerpt, type Excerpt } from "./agentDraft";

export function AccountFooter() {
  const app = useView(s => s.app);
  const [open, setOpen] = useState(false);
  const q = app?.quota;
  const hintId = useId();
  const [dismissed, dismissHint] = useState(false);
  const hint = q?.summary && [q.summary, q.updated, q.loading && q.updated && t.quotaLoading()].filter(Boolean).join(t.clauseSeparator());
  const current = useView(s => s.current);
  const engines = app?.engines ?? [];
  const canPick = engines.length > 0 && !!current;
  const canOpen = !!q || canPick;
  const name = app?.account || (canPick ? current.external || t.ogmaAgent() : t.settings());
  // Without a quota to show, or before a sign-in, the agents are all there is.
  const onlyPick = canPick && (!(q?.summary || q?.url) || !!engines.find(a => a.id === (current.engineId ?? ""))?.signIn);
  const [direct, setDirect] = useState(false);
  const [picking, setPicking] = useState<"switch" | "review" | "handoff">();
  const pressed = useRef<Excerpt | undefined>(undefined);
  const [excerpt, setExcerpt] = useState<Excerpt>();
  const targets = draftTargets(engines, current?.engineId ?? "", current?.id ?? "", excerpt);
  const drafting = picking === "review" || picking === "handoff";
  const inMenu = useRef(false);
  inMenu.current = !!picking;
  // Escape, which gives no event, goes back from the agents to the quota.
  useDismiss(open, (e?: Event) => {
    if (e || !inMenu.current) setOpen(false);
    setPicking(undefined);
  });
  // Nothing is left to show once the switch is to one without a quota.
  useEffect(() => {
    if (!open) setExcerpt(undefined);
    else if ((excerpt && excerpt.source !== current?.id) || (!direct && onlyPick && !targets.length)) setOpen(false);
  }, [open, direct, onlyPick, excerpt, current?.id, targets.length]);
  const pick = (a: AgentOption, p?: AgentProvider) => {
    setPicking(undefined);
    if (drafting) {
      setOpen(false);
      if (excerpt && targets.some(target => target.id === a.id)) {
        act(Versta.prepareAgentDraft(excerpt.source, a.id, p?.id ?? "", picking, excerpt.text));
      }
      return;
    }
    if (direct) setOpen(false);
    act(Versta.switchAgent(a.id, p?.id ?? ""));
  };
  const settings = () => { setOpen(false); act(Versta.openSettings()); };
  const title = t.openSettings() + " ⌘,";
  return (
    <div className="acct">
      {q?.percent != null && <i key={app?.accountId ?? JSON.stringify([current?.engineId, current?.provider])} className="acct-gauge" style={{ width: q.percent + "%" }} aria-hidden />}
      <button className="acct-info" aria-expanded={canOpen ? open : undefined}
        title={canOpen ? hint ? undefined : name : title}
        aria-describedby={!open && hint ? hintId : undefined}
        onPointerEnter={() => dismissHint(false)}
        onFocus={() => dismissHint(false)}
        onKeyDown={e => { if (!open && e.key === "Escape") dismissHint(true); }}
        onPointerDown={e => {
          e.stopPropagation();
          pressed.current = !open && current ? messageExcerpt(current.id, window.getSelection()) : undefined;
        }}
        onPointerCancel={() => { pressed.current = undefined; }}
        onClick={e => {
          if (!canOpen) return settings();
          if (!open && isMyGo()) act(Versta.quotaOpened());
          setPicking(undefined);
          if (!open) {
            const selected = e.detail ? pressed.current : messageExcerpt(current?.id ?? "", window.getSelection());
            const available = draftTargets(engines, current?.engineId ?? "", current?.id ?? "", selected);
            setExcerpt(available.length ? selected : undefined);
            setDirect(onlyPick && !available.length);
          }
          pressed.current = undefined;
          setOpen(!open);
        }}>
        <span className="acct-text">
          <span className="nm ell">{name}</span>
          {app?.plan && <span className="pl">· {app.plan}</span>}
        </span>
        {q?.percent != null && <span className="acct-left">{q.percent}%</span>}
        {canOpen && q?.percent == null && <ChevronUp aria-hidden />}
      </button>
      {!open && hint && <div id={hintId} role="tooltip" className="acct-hint raised" data-dismissed={dismissed || undefined}>{hint}</div>}
      <IconButton title={title} onClick={settings}><Settings /></IconButton>
      {open && canPick && (direct || picking) && <Menu className="menu agent-pop" onPointerDown={e => e.stopPropagation()}>
        <AgentMenu switching={!drafting} agents={drafting ? targets : engines}
          heading={picking === "review" ? t.agentReviewDraft() : picking === "handoff" ? t.agentHandoffDraft() : undefined}
          current={drafting ? undefined : current.engineId ?? ""} provider={current.provider} pick={pick}
          back={direct ? undefined : () => setPicking(undefined)} />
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
              {q.updated && <span>{q.updated}</span>}
            </div>}
          </div>}
          {canPick && <button className="pi" onClick={() => setPicking("switch")}>
            <ArrowLeftRight />
            <span>{t.switchAgent()}</span>
            <span className="r"><span className="ell">{current.external || t.ogmaAgent()}</span><ChevronRight aria-hidden /></span>
          </button>}
          {targets.length > 0 && <>
            <button className="pi" onClick={() => setPicking("review")}>
              <FileSearch /><span>{t.agentReviewSelection()}</span><span className="r"><ChevronRight aria-hidden /></span>
            </button>
            <button className="pi" onClick={() => setPicking("handoff")}>
              <Forward /><span>{t.agentHandoffSelection()}</span><span className="r"><ChevronRight aria-hidden /></span>
            </button>
          </>}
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
