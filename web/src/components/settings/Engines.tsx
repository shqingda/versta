import { failure } from "../../errors";
import { useEffect, useState } from "react";
import { ChevronRight, FolderSearch, Info, Plus, RefreshCw } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type AgentForm, type EngineRow, type RegistryAgent, type SettingsView, Versta } from "../../mygo";
import { SheetPresence, Sheet, Field, Button, IconButton, Row, Toggle } from "@versta/ui";
import { Group, save } from "./common";
import { AddAccountHost, NewSession, OgmaAccounts, OgmaBackground } from "./Accounts";
import { Bone } from "../Bones";

export function Engines({ s }: { s: SettingsView }) {
  const [directory, setDirectory] = useState(false);
  const [edit, setEdit] = useState<EngineRow | "new" | null>(null);
  const [confirm, setConfirm] = useState<EngineRow | null>(null);
  const [adding, setAdding] = useState(false);
  useEffect(() => { act(Versta.refreshEngines()); }, []);
  const toggle = (a: EngineRow, on: boolean) => (on && a.protected ? setConfirm(a) : act(Versta.enableEngine(a.id, on)));
  return (
    <>
      <AddAccountHost s={s} open={adding} close={() => setAdding(false)} />
      <div className="gh">{t.accountsHead()}</div>
      <OgmaAccounts s={s} add={() => setAdding(true)} />
      <Group head={t.engineExternal()}>
        {s.engines?.map(a => (
          <Row
            key={a.id}
            title={<>{a.name} <span className="s">{a.found ? [t.agentInstalled(), a.version].filter(Boolean).join(" · ") : t.agentMissing()}</span></>}
            sub={a.found ? <span className="ell" style={{ display: "block" }} title={a.path}>{a.path}</span> : undefined}
          >
            <IconButton title={t.agentInfo(a.name)} onClick={() => setEdit(a)}><Info /></IconButton>
            <Toggle on={a.enabled} label={a.name} disabled={!a.found && !a.enabled} onChange={on => toggle(a, on)} />
          </Row>
        ))}
        <button className="fr add-row" onClick={() => setDirectory(true)}><Plus />{t.agentAdd()}<span className="grow" /><ChevronRight /></button>
      </Group>
      <NewSession s={s} add={() => setAdding(true)} />
      <OgmaBackground s={s} />
      <Group>
        <Row title={t.protocolLog()}>
          {s.protocolLog && <Button small onClick={() => act(Versta.showProtocolLogs())}>{t.protocolLogShow()}</Button>}
          <Toggle on={s.protocolLog} label={t.protocolLog()} onChange={(protocolLog) => save({ protocolLog })} />
        </Row>
      </Group>
      <SheetPresence>{directory && <Registry engines={s.engines ?? []} custom={() => { setDirectory(false); setEdit("new"); }} close={() => setDirectory(false)} />}</SheetPresence>
      <SheetPresence>{edit && <AgentSheet row={edit === "new" ? null : edit} close={() => setEdit(null)} />}</SheetPresence>
      <SheetPresence>{confirm && (
        <Sheet className="stacked" aria-label={t.agentProtectedTitle(confirm.name)} onDismiss={() => setConfirm(null)}>
          <h4>{t.agentProtectedTitle(confirm.name)}</h4>
          <p>{t.agentProtectedBody(confirm.name)}</p>
          <div className="sbtns">
            <Button onClick={() => setConfirm(null)}>{t.cancel()}</Button>
            <Button primary onClick={() => { act(Versta.enableEngine(confirm.id, true)); setConfirm(null); }}>{t.agentProtectedOn()}</Button>
          </div>
        </Sheet>
      )}</SheetPresence>
    </>
  );
}

const words = (v: string) => v.split(/\s+/).filter(Boolean);
const copy = (text: string) => navigator.clipboard?.writeText(text);

/** AgentSheet shows an agent's executable, arguments, environment and how to install it; with no row it adds a custom ACP agent. */
function AgentSheet({ row, close }: { row: EngineRow | null; close: () => void }) {
  const isNew = !row;
  const acp = isNew || row.custom || !!row.defaultArgs?.length;
  const [name, setName] = useState(row?.name ?? "");
  const [path, setPath] = useState(row?.customPath ?? "");
  const [args, setArgs] = useState((row?.args ?? []).join(" "));
  const [env, setEnv] = useState((row?.env ?? []).join(" "));
  const [test, setTest] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const form = (): AgentForm => ({ id: row?.id, name: name.trim(), path: path.trim(), args: words(args), env: words(env), enabled: isNew ? true : row.enabled });
  const run = async () => {
    setBusy(true);
    setTest(null);
    try {
      const c = await Versta.testAgent(form());
      setTest({ ok: true, text: t.agentTestOk(c.name || name || row?.name || "", String(c.protocol)) });
    } catch (e) {
      setTest({ ok: false, text: failure(e).message.replace(/^Error: /, "") });
    } finally {
      setBusy(false);
    }
  };
  const submit = async () => {
    try {
      await Versta.saveAgent(form());
      close();
    } catch (e) {
      setTest({ ok: false, text: failure(e).message.replace(/^Error: /, "") });
    }
  };
  return (
    <Sheet wide className="task-sheet agent-sheet" aria-label={isNew ? t.agentAddTitle() : row.name} onDismiss={close}>
      <h4>{isNew ? t.agentAddTitle() : row.name}</h4>
      <div className="task-scroll">
        <div className="form">
          {(isNew || row.custom) && <Row title={t.agentName()}><Field className="agent-field" value={name} placeholder="Gemini CLI" onChange={e => setName(e.target.value)} /></Row>}
          {row && !row.custom && <Row title={t.agentStatus()} sub={row.found ? <span className="ell" title={row.path}>{row.path}</span> : undefined}>
            <span className="s">{row.found ? row.version || t.agentInstalled() : t.agentMissing()}</span>
            {row.found && <IconButton title={t.agentReveal()} onClick={() => act(Versta.revealAgent(row.id))}><FolderSearch /></IconButton>}
            {row.found && !row.protected && <IconButton title={t.agentCheckVersion()} onClick={() => act(Versta.agentVersion(row.id))}><RefreshCw /></IconButton>}
          </Row>}
          <Row title={isNew ? t.agentExecutable() : t.agentCustomPath()}>
            <Field className="agent-field mono" value={path} placeholder={isNew ? "/opt/homebrew/bin/gemini" : row.binary || row.id} onChange={e => setPath(e.target.value)} />
            {row && <Button small onClick={() => { close(); act(Versta.chooseEngine(row.id)); }}>{t.engineChoose()}</Button>}
          </Row>
          {acp && <>
            <Row title={t.agentArgs()}><Field className="agent-field mono" value={args} placeholder={row?.defaultArgs?.join(" ") || "--acp"} onChange={e => setArgs(e.target.value)} /></Row>
            <Row title={t.agentEnv()}><Field className="agent-field mono" value={env} placeholder="KEY=value" onChange={e => setEnv(e.target.value)} /></Row>
            <Row title={t.agentTest()} sub={test ? <span className={test.ok ? "ok" : "bad"} role="status">{test.text}</span> : undefined}>
              <Button small disabled={busy || (isNew && !path.trim())} onClick={run}>{busy ? t.loading() : t.agentTestRun()}</Button>
            </Row>
          </>}
        </div>
        {row && (row.install || row.login || row.docs) && <>
          <div className="gh">{t.agentInstallLogin()}</div>
          <div className="form">
            {row.install && <Row title={t.agentInstallCmd()} sub={<code>{row.install}</code>}><Button small onClick={() => copy(row.install ?? "")}>{t.copy()}</Button></Row>}
            {row.login && <Row title={t.agentLoginCmd()} sub={<code>{row.login}</code>}><Button small onClick={() => copy(row.login ?? "")}>{t.copy()}</Button></Row>}
            {row.docs && <Row title={t.agentDocs()}><Button small onClick={() => act(Versta.openLink(row.docs ?? ""))}>{t.open()} ↗</Button></Row>}
          </div>
        </>}
      </div>
      <div className="sbtns">
        {row?.custom && <Button onClick={() => { act(Versta.removeAgent(row.id)); close(); }}>{t.agentRemove()}</Button>}
        <span className="grow" />
        <Button onClick={close}>{t.cancel()}</Button>
        <Button primary disabled={isNew && (!name.trim() || !path.trim())} onClick={submit}>{isNew ? t.agentAdd() : t.save()}</Button>
      </div>
    </Sheet>
  );
}

// The directory is fetched once per window and kept: reopening shows the last
// listing at once and refreshes it quietly when it is older than ten minutes.
let directoryCache: { agents: RegistryAgent[]; at: number } | null = null;

function Registry({ engines, custom, close }: { engines: EngineRow[]; custom: () => void; close: () => void }) {
  const [agents, setAgentsState] = useState<RegistryAgent[] | null>(directoryCache?.agents ?? null);
  const setAgents = (a: RegistryAgent[] | null) => { if (a) directoryCache = { agents: a, at: Date.now() }; setAgentsState(a); };
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<"all" | "added" | "pkg" | "binary">("all");
  const [use, setUse] = useState<RegistryAgent | null>(null);
  const load = async () => {
    setBusy(true);
    setError("");
    try {
      setAgents(await Versta.acpRegistry());
    } catch (e) {
      setError(failure(e).message.includes("Offline demo") ? t.registryOffline() : failure(e).message);
    } finally {
      setBusy(false);
    }
  };
  useEffect(() => { if (!directoryCache || Date.now() - directoryCache.at > 600_000) load(); }, []);
  const q = query.trim().toLowerCase();
  const matches = agents?.filter(a =>
    (filter === "all" || (filter === "added" && a.added) || (filter === "pkg" && (a.kind === "npx" || a.kind === "uvx")) || (filter === "binary" && a.kind === "binary")) &&
    [a.id, a.name, a.description, ...(a.authors ?? [])].join(" ").toLowerCase().includes(q));
  const filters = [["all", t.registryAll()], ["added", t.registryAdded()], ["pkg", "npx / uvx"], ["binary", t.registryBinary()]] as const;
  return (
    <Sheet wide className="task-sheet registry" aria-label={t.engineRegistry()} onDismiss={close}>
      <div className="fr">
        <h4 className="grow">{t.engineRegistry()}</h4>
        <IconButton title={t.engineRefresh()} disabled={busy} onClick={load}><RefreshCw /></IconButton>
      </div>
      <div className="fr">
        <Field className="grow" type="search" aria-label={t.search()} placeholder={t.registrySearch()} value={query} onChange={e => setQuery(e.target.value)} />
        <span className="seg" role="radiogroup">
          {filters.map(([id, label]) => <button key={id} role="radio" aria-checked={filter === id} className={filter === id ? "on" : ""} onClick={() => setFilter(id)}>{label}</button>)}
        </span>
      </div>
      {error && <p role="alert">{error}</p>}
      <div className="task-scroll">
        {!agents && !error && [0, 1, 2, 3, 4, 5].map(i => (
          <div key={i} className="reg-row reg-bone" aria-hidden>
            <div className="reg-main">
              <div className="reg-head"><Bone w={[120, 150, 100][i % 3]} /></div>
              <p className="reg-desc"><Bone w="72%" /></p>
              <p className="reg-meta"><Bone w={110} /></p>
            </div>
          </div>
        ))}
        {matches?.length === 0 && <p className="s">{t.registryEmpty()}</p>}
        {matches?.map(a => {
          // Whole name or its last words ("Google Antigravity"), never a fragment ("Pi" in "Copilot").
          const builtin = engines.some(e => { const n = e.name.toLowerCase(), m = a.name.toLowerCase(); return !e.custom && (m === n || m.endsWith(" " + n)); });
          return (
            <div key={a.id} className="reg-row">
              <div className="reg-main">
                <div className="reg-head">
                  <strong>{a.name}</strong>
                  <span className="reg-tag">v{a.version}</span>
                  {a.kind && <span className="reg-tag">{a.kind === "binary" ? t.registryBinary() : a.kind}</span>}
                  {a.kind === "binary" && a.installed && <span className="reg-tag ok">{t.registryInstalled()}</span>}
                  {builtin && <span className="reg-tag">{t.agentBuiltin()}</span>}
                </div>
                {a.description && <p className="reg-desc">{a.description}</p>}
                <p className="reg-meta">
                  {[...(a.authors ?? []), a.license].filter(Boolean).join(" · ")}
                  {a.repository && <button className="link" title={a.repository} onClick={() => act(Versta.openLink(a.repository))}>{t.registrySource()} ↗</button>}
                </p>
              </div>
              <div className="reg-act">
                {builtin ? null
                  : a.added ? <span className="reg-state">{t.registryAdded()}</span>
                  : a.command?.length ? <Button small primary={a.installed} disabled={!a.installed} title={a.installed ? undefined : t.registryNeeds(a.command[0])} onClick={() => setUse(a)}>{a.kind === "binary" ? t.registryUse() : t.registryAdd()}</Button>
                  : a.website || a.repository ? <Button small onClick={() => act(Versta.openLink(a.website || a.repository))}>{t.registryInstall()} ↗</Button>
                  : null}
              </div>
            </div>
          );
        })}
      </div>
      <div className="sbtns">
        <Button onClick={custom}>{t.agentAddCustom()}</Button>
        <span className="grow" />
        <Button primary onClick={close}>{t.done()}</Button>
      </div>
      <SheetPresence>{use && (
        <Sheet className="stacked" aria-label={t.registryUseTitle(use.name)} onDismiss={() => setUse(null)}>
          <h4>{t.registryUseTitle(use.name)}</h4>
          <p>{use.kind === "binary" ? t.registryUseBinary() : t.registryUsePkg(use.kind ?? "")}</p>
          <code className="s" style={{ display: "block", overflowWrap: "anywhere" }}>{use.command?.join(" ")}</code>
          <div className="sbtns">
            <Button onClick={() => setUse(null)}>{t.cancel()}</Button>
            <Button primary onClick={async () => {
              try { await Versta.useRegistryAgent(use.id); setAgents(agents?.map(x => x.id === use.id ? { ...x, added: true } : x) ?? null); }
              catch (e) { setError(failure(e).message); }
              setUse(null);
            }}>{use.kind === "binary" ? t.registryUse() : t.registryAdd()}</Button>
          </div>
        </Sheet>
      )}</SheetPresence>
    </Sheet>
  );
}
