import { isMyGo } from "mygo-runtime";
import { AddAccount } from "./AddAccount";
import { Button, Field, IconButton, Menu, MenuItem, Sheet, SheetForm } from "./UI";
import { GlassTabs, ToolButton, ToolGroup } from "./Tools";
import { useEffect, useState, type ReactNode } from "react";
import { Cable, RefreshCw, ChevronLeft, ChevronRight, Ellipsis, Globe, Keyboard, Minus, Palette as PaletteIcon, Plus, Puzzle, Search, Settings2, SquareTerminal, Shield, UserRound } from "lucide-react";
import { messages as t } from "../locales";
import { events, Versta, type HookRow, type SettingsPatch, type SettingsView } from "../mygo";
import { useCan, useDismiss, useView } from "../hooks";
import { act } from "../actions";
import { usePresence } from "../motion";
import { Bone, FormBones } from "./Bones";
import { FontPicker } from "./FontPicker";
import { terminalFont } from "../fonts";
import { Choices, Row, Segmented, Select, Toggle } from "./Controls";

type Pane = "engines" | "accounts" | "general" | "look" | "terminal" | "keys" | "perms" | "browser" | "ext";

const panes: { id: Pane; icon: typeof UserRound; name: () => string }[][] = [
  [{ id: "accounts", icon: UserRound, name: t.accountsAndModels }, {id:"engines",icon:Cable,name:t.engineSettings}],
  [
    { id: "general", icon: Settings2, name: t.general },
    { id: "look", icon: PaletteIcon, name: t.appearance },
    { id: "terminal", icon: SquareTerminal, name: t.terminal },
    { id: "keys", icon: Keyboard, name: t.shortcutsPane },
  ],
  [
    { id: "perms", icon: Shield, name: t.permissionsPane },
    { id: "browser", icon: Globe, name: t.settingsBrowser },
    { id: "ext", icon: Puzzle, name: t.extensions },
  ],
];

const save = (p: SettingsPatch) => act(Versta.updateSettings(p));

/**
 * Settings is the settings window, its panes grouped as System Settings.
 * Go reads and words the settings; a change goes back as a patch.
 */
export function Settings() {
  const set = useView((s) => s.settings);
  useEffect(() => !isMyGo() ? undefined : events.menuAction.on(key => {
    if (key === "close") {
      const el = document.activeElement ?? document.body;
      if (document.querySelector(".sheet:not([hidden]), .pop:not([hidden])")) {
        el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
      } else act(Versta.closeWindow());
    } else if (key === "find") document.querySelector<HTMLInputElement>(".search input")?.focus();
    else if (["larger", "smaller", "reset"].includes(key)) act(Versta.shortcut(key));
  }), []);
  const [hist, setHist] = useState<Pane[]>(["accounts"]);
  const [idx, setIdx] = useState(0);
  const pane = hist[idx] ?? "accounts";
  const navigate = (next: Pane) => {
    if (next === pane) return;
    setHist((h) => [...h.slice(0, idx + 1), next]);
    setIdx((i) => i + 1);
  };
  const canBack = idx > 0;
  const canForward = idx < hist.length - 1;
  const [query, setQuery] = useState("");
  const all = panes.flat();
  const shown = query ? all.filter((p) => p.name().toLowerCase().includes(query.toLowerCase())) : all;
  useEffect(() => {
    const requested = all.find((p) => p.id === set?.pane);
    if (requested) {
      setQuery("");
      navigate(requested.id);
    }
  }, [set?.navigation]);
  const current = all.find((p) => p.id === pane)!;
  return (
    <div className="win swin">
      <aside className="sb lg">
        <div className="sb-top" />
        <label className="row search">
          <Search />
          <input placeholder={t.searchSettings()} value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
        {panes.map((g, i) => (
          <div key={i}>
            {i > 0 && <div className="sgap" />}
            {g
              .filter((p) => shown.includes(p))
              .map((p) => (
                <button key={p.id} className={`row ${p.id === pane ? "on" : ""}`} onClick={() => navigate(p.id)}>
                  <p.icon />
                  {p.name()}
                </button>
              ))}
          </div>
        ))}
        <span className="grow" />
        {set?.version && (
          <div style={{ fontSize: 11, color: "var(--label2)", padding: "0 8px 14px" }}>
            Versta {set.version}
            {set.updateNote ? ` · ${set.updateNote}` : ""}
          </div>
        )}
      </aside>
      <section className="main">
        <div className="page">
          {set ? (
            <div className="pcol" key={pane}>
              {pane === "engines" && <Engines s={set} />}
              {pane === "accounts" && <Accounts s={set} />}
              {pane === "general" && <General s={set} />}
              {pane === "look" && <Look s={set} />}
              {pane === "terminal" && <TerminalSettings s={set} />}
              {pane === "keys" && <Keys s={set} />}
              {pane === "perms" && <Perms s={set} />}
              {pane === "browser" && <Browser s={set} />}
              {pane === "ext" && <Ext s={set} />}
            </div>
          ) : (
            <div className="pcol">
              <FormBones />
              <div className="gh" />
              <FormBones rows={2} />
            </div>
          )}
        </div>
        <div className="edge" />
        <div className="tb">
          <ToolGroup>
            <ToolButton title={t.back()} aria-label={t.back()} disabled={!canBack} onClick={() => canBack && setIdx((i) => i - 1)}>
              <ChevronLeft />
            </ToolButton>
            <ToolButton title={t.forward()} aria-label={t.forward()} disabled={!canForward} onClick={() => canForward && setIdx((i) => i + 1)}>
              <ChevronRight />
            </ToolButton>
          </ToolGroup>
          <div className="tt">
            <b>{current.name()}</b>
          </div>
        </div>
      </section>
    </div>
  );
}

function Group({ head, foot, children }: { head?: string; foot?: string; children: ReactNode }) {
  return (
    <>
      {head && <div className="gh">{head}</div>}
      <div className="form">{children}</div>
      {foot && <div className="gfoot">{foot}</div>}
    </>
  );
}

function Engines({ s }: { s: SettingsView }) {
  return (
    <>
      <Group foot={t.engineNote()}>
        <Row title={t.engineDefault()}>
          <Select value={s.defaultEngine} options={s.engineOptions} onChange={defaultEngine => save({ defaultEngine })} />
        </Row>
      </Group>
      <Group head={t.engineExternal()} foot={t.engineHint()}>
        {s.engines?.map(a => (
          <Row key={a.id} title={a.name} sub={<span className="ell" style={{ display: "block" }} title={a.path}>{a.path}</span>}>
            {a.id === "codex" && <Button small onClick={() => act(Versta.chooseEngine(a.id))}>{t.engineChoose()}</Button>}
            <Toggle on={a.enabled} label={a.name} disabled={!a.found && !a.enabled} onChange={on => act(Versta.enableEngine(a.id, on))} />
          </Row>
        ))}
        <Row title={<button className="popup" onClick={() => act(Versta.chooseEngine("acp"))}><Plus />{t.engineAdd()}</button>}>
          <IconButton title={t.engineRefresh()} onClick={() => act(Versta.refreshEngines())}><RefreshCw /></IconButton>
        </Row>
      </Group>
      <button className="popup" onClick={() => act(Versta.openLink("https://agentclientprotocol.com/get-started/registry"))}>{t.engineRegistry()}</button>
    </>
  );
}

function Accounts({ s }: { s: SettingsView }) {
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
            <AccountMenu id={a.id} name={a.name} />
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
      <Group head={t.newSessions()}>
        <Row title={t.defaultModel()} sub={t.defaultModelNote()}>
          {s.accounts.length > 1 && <Select value={s.account} options={s.accounts.map((a) => ({ id: a.id, name: a.name }))} onChange={(account) => save({ account })} />}
          {s.modelsLoading && !s.model ? <Bone w={96} /> : <Select value={s.model} options={s.model ? s.models : [{ id: "", name: "—" }, ...s.models]} onChange={(model) => save({ model })} />}
        </Row>
        <Row title={t.reasoningEffort()} sub={t.effortNote()}>
          <Segmented value={s.effort} options={s.efforts} onChange={(effort) => save({ effort })} />
        </Row>
      </Group>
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

function AccountMenu({ id, name }: { id: string; name: string }) {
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
          style={{ width: 140, right: 0, left: "auto", top: "calc(100% + 4px)", bottom: "auto", zIndex: 30 }}
          ref={pop.ref}
          hidden={pop.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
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

function General({ s }: { s: SettingsView }) {
  const can = useCan();
  return (
    <>
      <Group head={t.language()}>
        <Row title={t.language()}>
          <Select value={s.language} options={s.languages} label={t.language()} onChange={(language) => save({ language })} />
        </Row>
      </Group>
      <Group head={t.input()}>
        <Row title={t.returnKeySetting()} sub={s.returnKey === "newline" ? t.returnBreaksNote() : t.returnSendsNote()}>
          <Select value={s.returnKey} options={s.returnKeys} onChange={(returnKey) => save({ returnKey })} />
        </Row>
        {can("steer") && (
          <Row title={t.whileRunning()} sub={t.whileRunningNote()}>
            <Segmented
              value={s.enterSteers ? "steer" : "queue"}
              options={[
                { id: "queue", name: t.queueIt() },
                { id: "steer", name: t.steerIt() },
              ]}
              onChange={(v) => save({ enterSteers: v === "steer" })}
            />
          </Row>
        )}
        {can("suggest") && (
          <Row title={t.promptSuggestions()} sub={t.suggestionsNote()}>
            <Toggle on={s.suggestions} label={t.promptSuggestions()} onChange={(suggestions) => save({ suggestions })} />
          </Row>
        )}
      </Group>
      <Group head={t.notifications()}>
        <Row title={t.notifyWhen()}>
          <Select
            value={s.notifyWhen}
            options={[
              { id: "", name: t.notifyInBackground() },
              { id: "always", name: t.notifyAlways() },
              { id: "never", name: t.notifyNever() },
            ]}
            onChange={(notifyWhen) => save({ notifyWhen })}
          />
        </Row>
        <Row title={t.notifyWaitSetting()}>
          <Toggle on={s.notifyWait} label={t.notifyWaitSetting()} onChange={(notifyWait) => save({ notifyWait })} />
        </Row>
        <Row title={t.notifyDoneSetting()}>
          <Toggle on={s.notifyDone} label={t.notifyDoneSetting()} onChange={(notifyDone) => save({ notifyDone })} />
        </Row>
        <Row title={t.notifyFailSetting()}>
          <Toggle on={s.notifyFail} label={t.notifyFailSetting()} onChange={(notifyFail) => save({ notifyFail })} />
        </Row>
        <Row title={t.dockBadge()}>
          <Toggle on={s.badge} label={t.dockBadge()} onChange={(badge) => save({ badge })} />
        </Row>
      </Group>
      <Group head={t.running()}>
        <Row title={t.preventSleep()} sub={t.sleepNote()}>
          <Toggle on={s.preventSleep} label={t.preventSleep()} onChange={(preventSleep) => save({ preventSleep })} />
        </Row>
      </Group>
    </>
  );
}

function TerminalSettings({ s }: { s: SettingsView }) {
  const style = s.terminal;
  if (!style) return null;
  const change = (patch: Partial<typeof style>) => save({ terminal: { ...style, ...patch } });
  const color = (name: string, text: string) => <span style={{ color: `var(--term-${name})` }}>{text}</span>;
  return <>
    <div className="terminal-preview" data-terminal={style.theme} aria-hidden
      style={{ fontFamily: terminalFont(style.font), fontSize: style.size, lineHeight: style.lineHeight / 100 }}>
      {color("cyan", "~/versta")} on {color("magenta", "\ue0a0 main")} {color("red", "!2")} {color("green", "+18")} {color("red", "−4")} took {color("yellow", "3s")}{"\n"}
      {color("green", "❯")} ls {color("dim", "--all")}{"\n"}
      {color("blue", "docs")}  {color("blue", "web")}  go.mod  {color("green", "build.sh")}  README.md{"\n"}
      {color("green", "❯")} <i className={style.cursor} />
    </div>
    <Group foot={t.terminalFontNote()}>
      <Row title={t.terminalTheme()}>
        <Select label={t.terminalTheme()} value={style.theme} onChange={theme => change({ theme })} options={s.terminalThemes} />
      </Row>
      <Row title={t.terminalFont()}>
        <FontPicker label={t.terminalFont()} value={style.font} onChange={font => change({ font })} />
      </Row>
      <Row title={t.terminalSize()}>
        <Select label={t.terminalSize()} value={String(style.size)} options={Array.from({ length: 15 }, (_, i) =>
          ({ id: String(i + 10), name: String(i + 10) }))} onChange={size => change({size: Number(size)})} />
      </Row>
      <Row title={t.terminalLineHeight()}>
        <Segmented value={String(style.lineHeight)} onChange={height => change({ lineHeight: Number(height) })} options={[
          { id: "100", name: t.lineTight() }, { id: "115", name: t.lineNormal() }, { id: "135", name: t.lineLoose() },
        ]} />
      </Row>
    </Group>
    <Group head={t.terminalCursorGroup()}>
      <Row title={t.terminalCursor()}>
        <Select label={t.terminalCursor()} value={style.cursor} onChange={cursor => change({ cursor })} options={[
          { id: "block", name: t.cursorBlock() }, { id: "bar", name: t.cursorBar() }, { id: "underline", name: t.cursorUnderline() },
        ]} />
      </Row>
      <Row title={t.terminalBlink()}>
        <Toggle on={style.blink} label={t.terminalBlink()} onChange={blink => change({blink})} />
      </Row>
    </Group>
    <Group head={t.terminalBehavior()}>
      <Row title={t.terminalScrollback()} sub={t.terminalScrollbackNote()}>
        <Select label={t.terminalScrollback()} value={String(style.scrollback)} onChange={lines => change({ scrollback: Number(lines) })}
          options={[1000, 5000, 20000, 100000].map(n => ({ id: String(n), name: t.terminalLines(n.toLocaleString()) }))} />
      </Row>
      <Row title={t.terminalCopyOnSelect()}>
        <Toggle on={style.copyOnSelect} label={t.terminalCopyOnSelect()} onChange={copyOnSelect => change({ copyOnSelect })} />
      </Row>
      <Row title={t.terminalOptionMeta()} sub={t.terminalOptionMetaNote()}>
        <Toggle on={style.optionMeta} label={t.terminalOptionMeta()} onChange={optionMeta => change({ optionMeta })} />
      </Row>
    </Group>
  </>;
}

function Look({ s }: { s: SettingsView }) {
  const themes = [
    { id: "", name: t.themeAuto(), pv: ["lt", "dk"] },
    { id: "light", name: t.themeLight(), pv: ["lt"] },
    { id: "dark", name: t.themeDark(), pv: ["dk"] },
  ];
  const accentNames: Record<string, () => string> = {
    "": t.accentDefault,
    violet: t.accentViolet,
    rose: t.accentRose,
    amber: t.accentAmber,
    green: t.accentGreen,
    graphite: t.accentGraphite,
  };
  return (
    <>
      <Group>
        <Choices className="thumbs" aria-label={t.appearance()}>
          {themes.map((th) => (
            <button key={th.id} className="th" role="radio" aria-checked={s.theme === th.id} onClick={() => save({ theme: th.id })}>
              <div className="pv">
                {th.pv.map((c) => (
                  <ThemePreview key={c} kind={c} />
                ))}
              </div>
              {th.name}
            </button>
          ))}
        </Choices>
        <Row title={t.sidebarStyle()}>
          <Segmented
            value={s.sidebar ?? ""}
            options={[
              { id: "", name: t.floatingSidebar() },
              { id: "flush", name: t.flushSidebar() },
            ]}
            onChange={(sidebar) => save({ sidebar })}
          />
        </Row>
        <Row title={t.glassEffect()} sub={t.glassNote()}>
          <Segmented
            value={s.glass}
            options={[
              { id: "", name: t.glassClear() },
              { id: "tinted", name: t.glassTinted() },
            ]}
            onChange={(glass) => save({ glass })}
          />
        </Row>
      </Group>
      <Group head={t.colorsHead()}>
        <Row title={t.accentColor()}>
          <Choices className="accents" aria-label={t.accentColor()}>
            {s.accents.map((a) => (
              <button
                key={a}
                role="radio"
                aria-checked={s.accent === a}
                aria-label={accentNames[a]?.() ?? a}
                title={accentNames[a]?.() ?? a}
                style={{ background: `var(--accent-${a || "blue"})` }}
                onClick={() => save({ accent: a })}
              />
            ))}
          </Choices>
        </Row>
      </Group>
      <Group>
        <Row title={t.codeTheme()} sub={t.codeThemeNote()}>
          <Select value={s.codeTheme} options={s.codeThemes} onChange={(codeTheme) => save({ codeTheme })} />
        </Row>
      </Group>
      <Group head={t.accessibility()} foot={t.lookFoot()}>
        <Row title={t.textSize()}>
          <Select
            value={s.textSize}
            options={[
              { id: "small", name: t.textSmall() },
              { id: "", name: t.textDefault() },
              { id: "large", name: t.textLarge() },
            ]}
            onChange={(textSize) => save({ textSize })}
          />
        </Row>
        <Row title={t.reduceTransparency()}>
          <Toggle on={s.reduceTransparency} label={t.reduceTransparency()} onChange={(reduceTransparency) => save({ reduceTransparency })} />
        </Row>
        <Row title={t.reduceMotion()}>
          <Toggle on={s.reduceMotion} label={t.reduceMotion()} onChange={(reduceMotion) => save({ reduceMotion })} />
        </Row>
      </Group>
    </>
  );
}

/** ThemePreview is a little window in the light ("lt") or dark ("dk") look: a sidebar and a page, with lines for text. */
function ThemePreview({ kind }: { kind: string }) {
  return (
    <span className={kind}>
      <span className="ps">
        <i className="ac" style={{ width: "80%" }} />
        <i style={{ width: "60%" }} />
        <i style={{ width: "70%" }} />
      </span>
      <span className="pm">
        <i className="ac" style={{ width: "45%" }} />
        <i style={{ width: "80%", alignSelf: "flex-start" }} />
        <i style={{ width: "60%", alignSelf: "flex-start" }} />
      </span>
    </span>
  );
}

function Keys({ s }: { s: SettingsView }) {
  return (
    <>
      {s.shortcuts.map((g, i) => (
        <Group key={g.title} head={g.title} foot={i === s.shortcuts.length - 1 ? t.shortcutsFoot() : undefined}>
          {g.items.map((k) => (
            <Row key={k.name} title={k.name}>
              <kbd>{k.keys}</kbd>
            </Row>
          ))}
        </Group>
      ))}
    </>
  );
}

function Browser({ s }: { s: SettingsView }) {
  const [confirm, setConfirm] = useState(false);
  const [cleared, setCleared] = useState(false);
  const sheet = usePresence(confirm ? true : null);
  return (
    <>
      <p className="lede">{t.browserLede()}</p>
      <Group head={t.downloadsHead()}>
        <Row title={t.downloadsTo()} sub={<span className="mono ell">{s.downloads}</span>}>
          <Button small onClick={() => act(Versta.chooseDownloads())}>
            {t.changeFolder()}
          </Button>
        </Row>
      </Group>
      <Group head={t.historyHead()} foot={cleared ? t.clearedNote() : s.tabs > 0 ? t.openTabs(s.tabs) : undefined}>
        <Row title={t.clearBrowserData()}>
          <Button small disabled={!s.canClear} onClick={() => setConfirm(true)}>
            {t.clearIt()}
          </Button>
        </Row>
      </Group>
      {sheet.shown && (
        <>
          <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={() => setConfirm(false)} />
          <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.clearBrowserData()}>
            <h3>{t.clearBrowserData()}</h3>
            <p>{t.clearWebBody()}</p>
            <div className="sbtns">
              <Button autoFocus onClick={() => setConfirm(false)}>
                {t.cancel()}
              </Button>
              <Button
                danger
                onClick={() => {
                  setConfirm(false);
                  act(Versta.clearBrowsing().then(() => setCleared(true)));
                }}
              >
                {t.clearWebOK()}
              </Button>
            </div>
          </Sheet>
        </>
      )}
    </>
  );
}

function Perms({ s }: { s: SettingsView }) {
  const modes = [
    { id: "ask", name: t.modeAsk(), sub: t.modeAskSub() },
    { id: "auto", name: t.modeAuto(), sub: t.modeAutoSub() },
    { id: "full", name: t.modeFullAccess(), sub: t.modeFullWarn(), warn: true },
  ];
  return (
    <>
      <Group head={t.newSessionPermissions()} foot={t.modeFoot()}>
        <Choices aria-label={t.newSessionPermissions()}>
          {modes.map((m) => (
            <button key={m.id} className="fr" style={{ width: "100%", textAlign: "left" }} role="radio" aria-checked={s.mode === m.id} onClick={() => save({ mode: m.id })}>
              <span className="radio" aria-checked={s.mode === m.id} />
              <div className="grow">
                <div className={`t ${m.warn ? "danger" : ""}`}>{m.name}</div>
                <div className={`s ${m.warn ? "danger" : ""}`}>{m.sub}</div>
              </div>
            </button>
          ))}
        </Choices>
      </Group>
      <Group head={t.alwaysAllowed()} foot={t.alwaysAllowedFoot()}>
        {s.rules.length === 0 ? (
          <Row title={<span className="l2">{t.noRules()}</span>} />
        ) : (
          s.rules.map((r) => (
            <Row key={r.index} title={r.text}>
              <span className="hov">
                <button className="rm" title={t.removeServer()} onClick={() => save({ removeRule: r.index })}>
                  <Minus />
                </button>
              </span>
            </Row>
          ))
        )}
      </Group>
    </>
  );
}

type ExtTab = "mcp" | "skills" | "agents" | "hooks" | "plugins";
type ExtForm = { kind: "mcp" | "hook" | "plugin"; hook?: HookRow };

function Ext({ s }: { s: SettingsView }) {
  const [tab, setTab] = useState<ExtTab>("mcp");
  const [form, setForm] = useState<ExtForm | null>(null);
  const tabs: { id: ExtTab; name: string }[] = [
    { id: "mcp", name: "MCP" },
    { id: "skills", name: t.skills() },
    { id: "agents", name: t.agentsTab() },
    { id: "hooks", name: t.hooksTab() },
    { id: "plugins", name: t.pluginsTab() },
  ];
  const adds: Partial<Record<ExtTab, ExtForm["kind"]>> = { mcp: "mcp", hooks: "hook", plugins: "plugin" };
  const add = adds[tab];
  const scoped = (name: string, scope: string) => (
    <>
      {name} <span className="l2" style={{ fontSize: 12 }}>{scope}</span>
    </>
  );
  return (
    <>
      <ExtSheet form={form} s={s} onClose={() => setForm(null)} />
      <div className="exttabs">
        <GlassTabs tabs={tabs} active={tab} onSelect={setTab} />
        {add && (
          <ToolGroup>
            <ToolButton title={add === "mcp" ? t.addServer() : add === "hook" ? t.addHook() : t.installPlugin()} onClick={() => setForm({ kind: add })}>
              <Plus />
            </ToolButton>
          </ToolGroup>
        )}
      </div>
      {tab === "mcp" && (
        <Group foot={t.mcpNote()}>
          {s.mcp.length === 0 && <Row title={<span className="l2">{t.noServers()}</span>} />}
          {s.mcp.map((m) => (
            <Row key={m.name + m.scope} title={scoped(m.name, m.scope)} sub={<span className="mono ell" style={{ display: "block" }}>{m.target}</span>}>
              <span className={`stat ${m.tone ?? ""}`}>{m.status}</span>
              {m.login && (
                <Button small onClick={() => act(Versta.loginMCP(m.name))}>
                  {t.mcpSignIn()}
                </Button>
              )}
              {m.loginUrl && (
                <Button small onClick={() => act(Versta.openLink(m.loginUrl ?? ""))}>
                  {t.openSignInPage()}
                </Button>
              )}
              {m.failed && (
                <Button small onClick={() => act(Versta.retryMCP(m.name))}>
                  {t.retry()}
                </Button>
              )}
              {m.untrusted ? (
                <Button small onClick={() => act(Versta.trustMCP(m.name, true))}>
                  {t.trustServer()}
                </Button>
              ) : (
                <span className="hov">
                  <button className="rm" title={t.removeServer()} onClick={() => act(Versta.removeMCP(m.name, !!m.project))}>
                    <Minus />
                  </button>
                </span>
              )}
            </Row>
          ))}
        </Group>
      )}
      {tab === "skills" && (
        <Group>
          {s.skills.length === 0 && <Row title={<span className="l2">{t.noSkills()}</span>} />}
          {s.skills.map((k) => (
            <Row key={k.name + k.scope} title={scoped(k.name, k.scope)} sub={k.description}>
              <Toggle on={k.enabled} label={k.name} onChange={(on) => act(Versta.toggleSkill(k.name, on))} />
            </Row>
          ))}
        </Group>
      )}
      {tab === "agents" && (
        <Group foot={t.agentsNote()}>
          {s.agents.length === 0 && <Row title={<span className="l2">{t.noAgents()}</span>} />}
          {s.agents.map((a) => (
            <Row key={a.name + a.scope} title={scoped(a.name, a.scope)} sub={a.description}>
              <span className="l2" style={{ fontSize: 12 }}>{a.model ? `${a.kind} · ${a.model}` : a.kind}</span>
            </Row>
          ))}
        </Group>
      )}
      {tab === "hooks" && (
        <Group foot={s.hooksError || t.hooksNote()}>
          {s.hooks.length === 0 && <Row title={<span className="l2">{t.noHooks()}</span>} />}
          {s.hooks.map((h, i) => (
            <Row
              key={i}
              title={scoped(h.matcher ? `${h.event} · ${h.matcher}` : h.event, h.scope)}
              sub={<span className="mono ell" style={{ display: "block" }}>{h.command}</span>}
            >
              {h.id && (
                <span className="hov">
                  <IconButton title={t.editHook()} onClick={() => setForm({ kind: "hook", hook: h })}>
                    <Ellipsis />
                  </IconButton>
                  <button className="rm" title={t.removeIt()} onClick={() => act(Versta.saveHook(h.id!, h.event, h.matcher ?? "", "", !!h.project))}>
                    <Minus />
                  </button>
                </span>
              )}
            </Row>
          ))}
        </Group>
      )}
      {tab === "plugins" && (
        <Group foot={s.pluginsError || t.pluginsNote()}>
          {s.plugins.length === 0 && <Row title={<span className="l2">{t.noPlugins()}</span>} />}
          {s.plugins.map((p) => (
            <Row
              key={p.name}
              title={scoped(p.version ? `${p.name} ${p.version}` : p.name, p.scope)}
              sub={[p.description, p.detail].filter(Boolean).join(" — ") || undefined}
            >
              <span className="hov">
                <button className="rm" title={t.removeIt()} onClick={() => act(Versta.removePlugin(p.name))}>
                  <Minus />
                </button>
              </span>
              <Toggle on={p.enabled} label={p.name} onChange={(on) => act(Versta.togglePlugin(p.name, on))} />
            </Row>
          ))}
        </Group>
      )}
    </>
  );
}

/** ExtSheet adds an MCP server, adds or edits a hook, or installs a plugin. */
function ExtSheet({ form, s, onClose }: { form: ExtForm | null; s: SettingsView; onClose: () => void }) {
  const sheet = usePresence<ExtForm, HTMLFormElement>(form);
  const f = sheet.shown;
  const [a, setA] = useState("");
  const [b, setB] = useState("");
  const [event, setEvent] = useState("PreToolUse");
  const [project, setProject] = useState(false);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!form) return;
    setA(form.hook?.matcher ?? "");
    setB(form.hook?.command ?? "");
    setEvent(form.hook?.event ?? "PreToolUse");
    setProject(!!form.hook?.project);
    setErr("");
    setBusy(false);
  }, [form]);
  if (!f) return null;
  const title = f.kind === "mcp" ? t.addServer() : f.kind === "plugin" ? t.installPlugin() : f.hook ? t.editHook() : t.addHook();
  const ready = f.kind === "mcp" ? a.trim() && b.trim() : f.kind === "hook" ? b.trim() : a.trim();
  const submit = () => {
    if (!ready || busy) return;
    const call =
      f.kind === "mcp"
        ? Versta.addMCP(a, b, project)
        : f.kind === "plugin"
          ? Versta.installPlugin(a, project)
          : Versta.saveHook(f.hook?.id ?? "", event, a, b, project);
    setBusy(true);
    call.then(onClose, (e: unknown) => {
      setBusy(false);
      setErr(e instanceof Error ? e.message : String(e));
    });
  };
  return (
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <SheetForm
        wide className="extform"
        ref={sheet.ref}
        hidden={sheet.hidden}
        role="dialog"
        aria-label={title}
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
        onKeyDown={(e) => e.key === "Escape" && onClose()}
      >
        <h4>{title}</h4>
        {f.kind === "mcp" && (
          <>
            <div className="lbl">{t.nameLabel()}</div>
            <Field className="name" autoFocus value={a} onChange={(e) => setA(e.target.value)} placeholder="github" />
            <div className="lbl">{t.serverTarget()}</div>
            <Field className="name mono" value={b} onChange={(e) => setB(e.target.value)} placeholder={t.serverTargetHint()} />
          </>
        )}
        {f.kind === "hook" && (
          <>
            <div className="lbl">{t.hookEvent()}</div>
            <div className="name">
              <Segmented value={event} options={s.hookEvents} onChange={setEvent} />
            </div>
            <div className="lbl">{t.hookMatcher()}</div>
            <Field className="name mono" value={a} onChange={(e) => setA(e.target.value)} placeholder="shell" />
            <div className="lbl">{t.hookCommand()}</div>
            <Field className="name mono" autoFocus value={b} onChange={(e) => setB(e.target.value)} />
          </>
        )}
        {f.kind === "plugin" && (
          <>
            <div className="lbl">{t.pluginSource()}</div>
            <Field className="name mono" autoFocus value={a} onChange={(e) => setA(e.target.value)} placeholder={t.pluginSourceHint()} />
          </>
        )}
        {!f.hook && (
          <label className="chk">
            <input type="checkbox" checked={project} onChange={(e) => setProject(e.target.checked)} />
            {t.forThisProject()}
          </label>
        )}
        <div className="sbtns">
          {err && <span className="hint bad">{err}</span>}
          <Button type="button" onClick={onClose}>
            {t.cancel()}
          </Button>
          <Button type="submit" primary disabled={!ready || busy}>
            {f.kind === "plugin" ? t.installIt() : f.kind === "hook" && f.hook ? t.saveIt() : t.addIt()}
          </Button>
        </div>
      </SheetForm>
    </>
  );
}
