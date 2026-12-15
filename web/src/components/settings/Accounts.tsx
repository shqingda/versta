import { Ellipsis } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { IconButton, Menu, MenuItem, Row, Segmented, Select, Toggle, usePresence } from "@versta/ui";
import { type SettingsView, Versta } from "../../mygo";
import { AddAccount } from "../AddAccount";
import { Bone } from "../Bones";
import { Group, save } from "./common";
import { AgentModelMenu } from "./AgentModelMenu";

/** NewSession picks who a new session talks to: the agent, then (for Ogma) its account, model and effort. */
export function NewSession({ s, add }: { s: SettingsView; add: () => void }) {
  const ogma = !s.defaultEngine;
  return (
    <Group head={t.newSessions()}>
      <Row title={t.defaultModel()}>
        <AgentModelMenu s={s} add={add} />
      </Row>
      <Row title={t.reasoningEffort()}>
        {ogma && s.accounts.length > 0 ? <Segmented value={s.effort} options={s.efforts} onChange={(effort) => save({ effort })} /> : <span className="s">{t.agentDecides()}</span>}
      </Row>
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
        <Row title={t.subtasks()} sub={t.subtasksNote()}>
          <Select value={s.sub} options={s.roles} onChange={(sub) => save({ sub })} />
        </Row>
        <Row title={t.titlesAndSummaries()} sub={t.lightNote()}>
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
