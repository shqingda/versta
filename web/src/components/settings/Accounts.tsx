import { Ellipsis } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { Button, IconButton, Menu, MenuItem, Row, Select, Toggle, usePresence } from "@versta/ui";
import { type SettingsView, Versta } from "../../mygo";
import { AddAccount } from "../AddAccount";
import { Bone } from "../Bones";
import { Group, save } from "./common";
import { AgentSelect } from "../AgentSelect";

/** NewSession picks what a new session starts with: the agent and provider, the model and the effort. */
export function NewSession({ s, add }: { s: SettingsView; add: () => void }) {
  const ogma = !s.defaultEngine;
  const agent = s.engineOptions.find(a => a.id === s.defaultEngine);
  const signIn = () => ogma ? add() : act(Versta.signInAgent(s.defaultEngine));
  return (
    <Group head={t.newSessions()}>
      <Row title={t.engineDefault()}>
        <AgentSelect label={t.engineDefault()} agents={s.engineOptions} value={s.defaultEngine} provider={ogma ? s.account : s.engineProvider}
          onChange={(a, p) => {
            save(a.id ? { defaultEngine: a.id, engineModel: p?.model ?? "" } : { defaultEngine: "", ...(p && { account: p.id }) });
            if (a.signIn && !a.id) add();
          }} />
      </Row>
      <Row title={t.defaultModel()}>
        {agent?.signIn ? <Button small onClick={signIn}>{ogma ? t.addAccount() : t.signInAgent()}</Button>
          : ogma ? <Select label={t.defaultModel()} value={s.model} options={s.model ? s.models : [{ id: "", name: s.modelsLoading ? t.loading() : t.agentDecides() }, ...s.models]} onChange={model => save({ model })} />
          : s.engineModels?.length ? <Select label={t.defaultModel()} value={s.engineModel ?? ""} options={s.engineModel ? s.engineModels : [{ id: "", name: t.agentDecides() }, ...s.engineModels]} onChange={engineModel => save({ engineModel })} />
          : <span className="s">{t.agentDecides()}</span>}
      </Row>
      {!agent?.signIn && (!ogma || s.efforts.length > 1) && <Row title={t.reasoningEffort()}>
        {ogma ? <Select value={s.effort} options={s.efforts} onChange={(effort) => save({ effort })} /> : <span className="s">{t.agentDecides()}</span>}
      </Row>}
    </Group>
  );
}

/** OgmaAccounts lists Ogma's accounts; shown when Ogma's row is opened. */
export function OgmaAccounts({ s, add }: { s: SettingsView; add: () => void }) {
  return (
    <div className="form">
      {s.accounts.length === 0 && <Row title={s.accountsNote ? <span className="l2">{s.accountsNote}</span> : <Bone w={120} />} sub={s.accountsNote ? undefined : <Bone w={72} />} />}
      {s.accounts.map((a) => (
        <Row
          key={a.id}
          title={<>{a.name}{a.active && <span className="mini">{t.inUse()}</span>}</>}
          sub={a.detail || a.quota >= 0 ? <>{a.detail}{a.quota >= 0 && <div className="meter"><i style={{ width: `${a.quota}%` }} /></div>}</> : undefined}
        >
          <AccountMenu id={a.id} name={a.name} active={!!a.active} />
        </Row>
      ))}
      <Row title={<button className="link" onClick={add}>{t.addAccount()}</button>} />
    </div>
  );
}

/** OgmaBackground holds what only Ogma does: its side models and quota fallback. */
export function OgmaBackground({ s }: { s: SettingsView }) {
  return (
    <>
      <Group head={t.backgroundTasks()}>
        <Row title={t.subtasks()}>
          <Select value={s.sub} options={s.roles} onChange={(sub) => save({ sub })} />
        </Row>
        <Row title={t.titlesAndSummaries()}>
          <Select value={s.light} options={s.roles} onChange={(light) => save({ light })} />
        </Row>
      </Group>
      <Group head={t.whenQuotaRunsOut()}>
        <Row title={t.switchAccount()}>
          <Toggle on={s.fallback} disabled={!s.canFallback} label={t.switchAccount()} onChange={(fallback) => save({ fallback })} />
        </Row>
      </Group>
    </>
  );
}

/** AddAccountHost keeps the sign-in sheet mounted so a sign-in started elsewhere still shows. */
export function AddAccountHost({ s, open, close }: { s: SettingsView; open: boolean; close: () => void }) {
  return <AddAccount open={open || !!s.signIn} s={s} onClose={close} />;
}

function AccountMenu({ id, name, active }: { id: string; name: string; active: boolean }) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  return (
    <span style={{ position: "relative", flex: "none" }}>
      <IconButton
        type="button"
        className={`${open ? "on" : ""}`}
        title={t.accountOptions(name)}
        aria-label={t.accountOptions(name)}
        aria-expanded={open}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => setOpen((v) => !v)}
      >
        <Ellipsis />
      </IconButton>
      {pop.shown && (
        <Menu
          motion className="menu r"
          style={{ width: 160, right: 0, left: "auto", top: "calc(100% + 4px)", bottom: "auto", zIndex: 30 }}
          ref={pop.ref}
          hidden={pop.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
          {!active && (
            <>
              <MenuItem
                type="button"
                onClick={() => {
                  setOpen(false);
                  act(Versta.setAccount(id));
                }}
              >
                {bi("切换到此账号", "Switch to this")}
              </MenuItem>
              <hr />
            </>
          )}
          <MenuItem
            type="button"
            danger
            onClick={() => {
              setOpen(false);
              act(Versta.signOut(id));
            }}
          >
            {t.signOut()}
          </MenuItem>
        </Menu>
      )}
    </span>
  );
}
