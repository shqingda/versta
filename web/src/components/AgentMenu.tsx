import { isMyGo } from "mygo-runtime";
import { MenuItem } from "@versta/ui";
import { Check, ChevronLeft, ChevronRight, Search } from "lucide-react";
import { type ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import { act } from "../actions";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { type AgentOption, type AgentProvider, Versta } from "../mygo";
import { bi } from "../prefs";

// More rows than this scroll, and can be searched.
const plenty = 7;

/** providerOf names the provider an agent runs with, where it has several. */
export function providerOf(a: AgentOption | undefined, provider: string | undefined) {
  return a?.providers?.find(p => p.id === (provider || a.provider))?.name;
}

/**
 * AgentMenu is the inside of every menu an agent is picked from. An agent with
 * several providers leads to their list in the same place.
 */
export function AgentMenu({ agents, current, provider, switching, heading, pick, back, children }: {
  agents: AgentOption[];
  current?: string;
  provider?: string;
  switching?: boolean;
  heading?: string;
  pick: (agent: AgentOption, provider?: AgentProvider) => void;
  back?: () => void;
  children?: ReactNode;
}) {
  const [into, setInto] = useState<string>();
  const [query, setQuery] = useState("");
  const root = useRef<HTMLDivElement>(null);
  const moved = useRef(false);
  useEffect(() => { if (isMyGo()) act(Versta.loadAgents()); }, []);
  const agent = agents.find(a => a.id === into && a.providers);
  const go = (id?: string) => { moved.current = true; setQuery(""); setInto(id); };
  useLayoutEffect(() => {
    if (!moved.current) return;
    (root.current?.querySelector("input") ?? root.current?.closest<HTMLElement>(".menu"))?.focus({ preventScroll: true });
  }, [into]);

  const q = query.trim().toLowerCase();
  const rows: { id: string; name: string; on: boolean; run: () => void; more?: boolean; note?: string }[] = agent
    ? agent.providers!.map(p => {
      const on = agent.id === current && p.id === provider;
      return { id: p.id, name: p.name, on, note: switching && !on ? agent.switchLabel : undefined, run: () => pick(agent, p) };
    })
    : agents.map(a => {
      const on = a.id === current;
      const target = switching ? a.switchLabel : undefined;
      if (a.signIn) return { id: a.id, name: a.name, on: false, note: target ?? (a.id ? t.signInAgent() : t.addAccount()), run: () => pick(a) };
      if (!a.providers) return { id: a.id, name: a.name, on, note: on ? undefined : target, run: () => pick(a) };
      const selected = on ? a.providers.find(p => p.id === provider)?.name : undefined;
      return { id: a.id, name: a.name, on: false, more: true, note: selected ?? target, run: () => go(a.id) };
    });
  const search = rows.length > plenty;
  // Of many, the one in use comes first.
  const at = rows.findIndex(r => r.on);
  if (search && at > 0) rows.unshift(...rows.splice(at, 1));
  const shown = rows.filter(r => `${r.name} ${r.id}`.toLowerCase().includes(q));
  const leave = agent ? () => go() : back;
  const label = agent ? t.searchProviders(agent.name) : bi("搜索助手", "Search agents");

  return <div className="agent-menu" ref={root} onClick={e => e.stopPropagation()} onKeyDown={e => {
    if (composing(e.nativeEvent) || query) return;
    const row = (e.target as HTMLElement).closest<HTMLElement>("[data-more]");
    if (e.key === "ArrowLeft" && leave) leave();
    else if (e.key === "ArrowRight" && row) row.click();
    else return;
    e.preventDefault();
    e.stopPropagation();
  }}>
    {(leave || search) && <div className="agent-head">
      {leave && <button type="button" tabIndex={-1} title={t.back()} aria-label={t.back()} onClick={leave}><ChevronLeft /></button>}
      {search ? <>
        {!leave && <Search aria-hidden />}
        <input data-handles-escape={query ? "" : undefined} aria-label={label} placeholder={label} value={query}
          onChange={e => setQuery(e.target.value)}
          onKeyDown={e => {
            if (composing(e.nativeEvent)) return;
            if (e.key === "Escape" && query) setQuery("");
            else if (e.key === "Enter") shown[0]?.run();
            else return;
            e.preventDefault();
            e.stopPropagation();
          }} />
      </> : <span className="ell">{agent?.name ?? heading ?? t.engineSettings()}</span>}
    </div>}
    <div className="agent-rows">
      {shown.map(r => <MenuItem key={r.id} title={r.note ? r.name + t.clauseSeparator() + r.note : r.name} aria-current={r.on || undefined} data-more={r.more || undefined} onClick={r.run}>
        <span className="grow ell">{r.name}</span>
        {r.note && <span className="s ell">{r.note}</span>}
        {r.on && <Check className="tick" aria-hidden />}
        {r.more && <ChevronRight aria-hidden />}
      </MenuItem>)}
      {!shown.length && <div className="agent-none">{t.noMatches()}</div>}
    </div>
    {!agent && children}
  </div>;
}
