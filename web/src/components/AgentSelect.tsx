import { Menu, usePresence } from "@versta/ui";
import { ChevronsUpDown } from "lucide-react";
import { useState } from "react";
import { useDismiss } from "../hooks";
import type { AgentOption, AgentProvider } from "../mygo";
import { AgentMenu, providerOf } from "./AgentMenu";

/** AgentSelect picks an agent and its provider in a form. */
export function AgentSelect({ label, agents, value, provider, onChange }: {
  label: string;
  agents: AgentOption[];
  value: string;
  provider?: string;
  onChange: (agent: AgentOption, provider?: AgentProvider) => void;
}) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const agent = agents.find(a => a.id === value);
  const from = providerOf(agent, provider);
  return <span className="agent-field">
    <button type="button" className={`popup box agent-select ${open ? "open" : ""}`} aria-label={[label, agent?.name, from].filter(Boolean).join(" ")} aria-expanded={open}
      onPointerDown={e => e.stopPropagation()} onClick={() => setOpen(!open)}>
      <span className="ell">{agent?.name}</span>{from && <span className="s ell">{from}</span>}<ChevronsUpDown className="ud" aria-hidden />
    </button>
    {pop.shown && <Menu motion className="menu r agent-pop" ref={pop.ref} hidden={pop.hidden} onPointerDown={e => e.stopPropagation()}>
      <AgentMenu agents={agents} current={value} provider={provider} pick={(a, p) => { setOpen(false); onChange(a, p); }} />
    </Menu>}
  </span>;
}
