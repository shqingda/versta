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

export function Accounts({ s }: { s: SettingsView }) {
  const [adding, setAdding] = useState(false);
  return (
    <>
      <AddAccount open={adding || !!s.signIn} s={s} onClose={() => setAdding(false)} />
      <Group head={t.accountsHead()}>
        {s.accounts.length === 0 && <Row title={s.accountsNote ? <span className="l2">{s.accountsNote}</span> : <Bone w={120} />} sub={s.accountsNote ? undefined : <Bone w={72} />} />}
        {s.accounts.map((a) => (
          <Row
            key={a.id}
            title={
              <>
                {a.name}
                {a.active && <span className="mini">{t.inUse()}</span>}
              </>
            }
            sub={
              a.detail || a.quota >= 0 ? (
                <>
                  {a.detail}
                  {a.quota >= 0 && (
                    <div className="meter">
                      <i style={{ width: `${a.quota}%` }} />
                    </div>
                  )}
                </>
              ) : undefined
            }
          >
            <AccountMenu id={a.id} name={a.name} active={!!a.active} />
          </Row>
        ))}
        <Row
          title={
            <button className="link" onClick={() => setAdding(true)}>
              {t.addAccount()}
            </button>
          }
        />
      </Group>
      {s.accounts.length > 0 && (
        <Group head={t.newSessions()}>
          <Row title={t.defaultModel()} sub={t.defaultModelNote()}>
            {s.accounts.length > 1 && <Select style={{ width: 112 }} value={s.account} options={s.accounts.map((a) => ({ id: a.id, name: a.name }))} onChange={(account) => save({ account })} />}
            {s.modelsLoading && !s.model ? <Bone w={200} /> : <Select style={{ width: 200 }} value={s.model} options={s.model ? s.models : [{ id: "", name: "—" }, ...s.models]} onChange={(model) => save({ model })} />}
          </Row>
          <Row title={t.reasoningEffort()} sub={t.effortNote()}>
            <Segmented value={s.effort} options={s.efforts} onChange={(effort) => save({ effort })} />
          </Row>
        </Group>
      )}
      <Group head={t.backgroundTasks()}>
        <Row title={t.subtasks()} sub={t.subtasksNote()}>
          <Select value={s.sub} options={s.roles} onChange={(sub) => save({ sub })} />
        </Row>
        <Row title={t.titlesAndSummaries()} sub={t.lightNote()}>
          <Select value={s.light} options={s.roles} onChange={(light) => save({ light })} />
        </Row>
      </Group>
      <Group head={t.whenQuotaRunsOut()}>
        <Row title={t.switchAccount()} sub={s.fallbackNote}>
          <Toggle on={s.fallback} disabled={!s.canFallback} label={t.switchAccount()} onChange={(fallback) => save({ fallback })} />
        </Row>
      </Group>
    </>
  );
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
