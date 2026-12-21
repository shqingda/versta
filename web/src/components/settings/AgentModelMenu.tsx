import { Check, ChevronDown, ChevronLeft, ChevronRight } from "lucide-react";
import { useState } from "react";
import { Menu, MenuItem, usePresence } from "@versta/ui";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { save } from "./common";

type Level = "agents" | "accounts" | "models";

/**
 * AgentModelMenu is one button for who a new session talks to. It drills in
 * within the same popover: agents, then Ogma's accounts, then that account's
 * models, each with a back row. External agents pick their own models.
 */
export function AgentModelMenu({ s, add }: { s: SettingsView; add: () => void }) {
  const [open, setOpen] = useState(false);
  const [level, setLevel] = useState<Level>("agents");
  const pop = usePresence(open ? true : null);
  const close = () => { setOpen(false); setLevel("agents"); };
  useDismiss(open, close);
  const ogma = !s.defaultEngine;
  const account = s.accounts.find(a => a.id === s.account) ?? s.accounts.find(a => a.active);
  const model = s.models.find(m => m.id === s.model)?.name ?? s.model;
  const label = ogma ? model || (s.accounts.length ? "Ogma" : t.addAccount()) : s.engineOptions.find(o => o.id === s.defaultEngine)?.name ?? s.defaultEngine;
  const agents = s.engineOptions.length ? s.engineOptions : [{ id: "", name: "Ogma" }];
  const intoOgma = () => setLevel(s.accounts.length > 1 ? "accounts" : "models");
  const back = (to: Level, name: string) => (
    <MenuItem className="amm-back" onClick={() => setLevel(to)}><ChevronLeft aria-hidden /><span className="grow ell">{name}</span></MenuItem>
  );
  return (
    <span style={{ position: "relative" }}>
      <button className={`popup box amm-btn ${open ? "open" : ""}`} aria-expanded={open} onPointerDown={e => e.stopPropagation()} onClick={() => (open ? close() : setOpen(true))}>
        <span className="ell">{label}</span><ChevronDown aria-hidden />
      </button>
      {pop.shown && (
        <Menu motion className="menu r amm-menu" style={{ width: 240 }} ref={pop.ref} hidden={pop.hidden} onPointerDown={e => e.stopPropagation()}>
          {level === "agents" && agents.map(a => a.id === "" && s.accounts.length === 0 ? (
            <MenuItem key="ogma" onClick={() => { close(); add(); }}>
              <span className="grow ell">Ogma</span><span className="s">{t.addAccount()}</span>
            </MenuItem>
          ) : a.id === "" ? (
            <MenuItem key="ogma" onClick={intoOgma}>
              <span className="grow ell">Ogma</span>{ogma && <Check aria-hidden />}<ChevronRight aria-hidden />
            </MenuItem>
          ) : (
            <MenuItem key={a.id} onClick={() => { save({ defaultEngine: a.id }); close(); }}>
              <span className="grow ell">{a.name}</span>{a.id === s.defaultEngine && <Check aria-hidden />}
            </MenuItem>
          ))}
          {level === "accounts" && <>
            {back("agents", "Ogma")}
            {s.accounts.map(a => (
              <MenuItem key={a.id} onClick={() => { if (a.id !== s.account) save({ account: a.id }); setLevel("models"); }}>
                <span className="grow ell">{a.name}</span>{a.id === account?.id && <Check aria-hidden />}<ChevronRight aria-hidden />
              </MenuItem>
            ))}
          </>}
          {level === "models" && <>
            {back(s.accounts.length > 1 ? "accounts" : "agents", s.accounts.length > 1 ? account?.name ?? "" : "Ogma")}
            <div className="amm-list">
              {s.models.length === 0 && <div className="pi s">{s.modelsLoading ? t.loading() : "—"}</div>}
              {s.models.map(m => (
                <MenuItem key={m.id} onClick={() => { save({ defaultEngine: "", model: m.id }); close(); }}>
                  <span className="grow ell">{m.name}</span>{ogma && m.id === s.model && <Check aria-hidden />}
                </MenuItem>
              ))}
            </div>
          </>}
        </Menu>
      )}
    </span>
  );
}
