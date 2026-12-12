import { lazy, Suspense, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ArrowUp, Check, Folder, GitBranch, Image, ListChecks, Paperclip, Plus, Square, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type CurrentView, type SlashCommand } from "../mygo";
import { useDismiss, useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";
import { composing } from "../keys";
import { AnswerCard } from "./AnswerCard";
import { SlashMenu, matching, slashQuery } from "./SlashMenu";
import { MentionMenu, mentionQuery } from "./MentionMenu";

/**
 * Dock is what sits at the bottom of every session page: the answer card,
 * the queue, the composer and the pickers under it. It reports its height
 * to the page (--dock-h), so the transcript makes room for it.
 */
export function Dock({ tall = false }: { tall?: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    const main = el?.closest<HTMLElement>(".main");
    if (!el || !main) return;
    const ro = new ResizeObserver(() => main.style.setProperty("--dock-h", `${el.offsetHeight}px`));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return (
    <div className="dock" ref={ref}>
      <div className="dcol">
        <SideCard />
        <AnswerCard />
        <Queue />
        <Composer tall={tall} />
        <Pickers tall={tall} />
      </div>
    </div>
  );
}

// With the markdown it brings, it is not needed to start.
const Reply = lazy(() => import("./Reply").then((m) => ({ default: m.Reply })));

/** SideCard is the question asked aside (/btw) and its answer; nothing of it is kept. */
function SideCard() {
  const side = useView((s) => s.composer?.side);
  const card = usePresence(side);
  if (!card.shown) return null;
  const { question, answer, err } = card.shown;
  return (
    <div className="ask side lg m-card" ref={card.ref} hidden={card.hidden} role="region" aria-label={t.sideAsk()}>
      <div className="q">
        <span className="ell">{question}</span>
        <span className="l2">{t.sideAskBadge()}</span>
        <span className="grow" />
        <button className="ib" title={t.close()} onClick={() => act(Versta.dismissSide())}>
          <X />
        </button>
      </div>
      <div className="said" aria-live="polite">
        {err ? <p className="bad">{err}</p> : answer ? <Suspense><Reply text={answer} streaming={false} /></Suspense> : <p className="l2">{t.sideThinking()}</p>}
      </div>
    </div>
  );
}

/** attachImages gives the images pasted or dropped to Go, which checks them. */
function attachImages(files: File[]) {
  for (const f of files) {
    const read = new FileReader();
    read.onload = () => act(Versta.attachImage(f.name, String(read.result).split(",")[1] ?? ""));
    read.readAsDataURL(f);
  }
}

/**
 * AddMenu grows from the + of the composer: what can go with a prompt, and
 * plan mode. It lies beside the composer, not in it: glass within glass
 * does not blur what is behind.
 */
function AddMenu({ open, plan, onClose, onMention }: { open: boolean; plan: boolean; onClose: () => void; onMention: (paths: string[]) => void }) {
  const pop = usePresence(open ? true : null);
  useDismiss(open, onClose);
  if (!pop.shown) return null;
  const attach = async () => {
    onClose();
    const paths = await Versta.attachFiles().catch(() => []);
    if (paths?.length) onMention(paths);
  };
  return (
    <div className="pop lg menu addmenu m-pop" ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
      <button className="pi" onClick={attach}>
        <Paperclip />
        <span>
          {t.attachFiles()}
          <span className="d">{t.attachFilesNote()}</span>
        </span>
      </button>
      <button
        className="pi"
        role="menuitemcheckbox"
        aria-checked={plan}
        onClick={() => {
          onClose();
          act(Versta.setPlan(!plan));
        }}
      >
        <ListChecks />
        <span>
          {t.planMode()}
          <span className="d">{t.planModeNote()}</span>
        </span>
        {plan && <Check className="on" />}
      </button>
    </div>
  );
}

function Queue() {
  const queued = useView((s) => s.composer?.queued);
  if (!queued?.length) return null;
  return (
    <div className="queue">
      {queued.map((q) => (
        <div key={q.id} className="qi m-in">
          <span className="grow ell">{q.text}</span>
          <button className="ib" title={t.send()} onClick={() => act(Versta.sendNow(q.id))}>
            <ArrowUp />
          </button>
          <button className="ib" title={t.delete()} onClick={() => act(Versta.unqueue(q.id))}>
            <X />
          </button>
        </div>
      ))}
    </div>
  );
}

/**
 * Composer holds what the user is writing. Go decides what sending it
 * means (Versta.submit): an answer, a refusal with reasons, a command or a
 * prompt. Enter sends, ⇧↩ breaks the line, ⌘↩ sends the other way while a
 * turn runs: into it, or queued.
 */
function Composer({ tall }: { tall: boolean }) {
  const composer = useView((s) => s.composer);
  const current = useView((s) => s.current);
  const sessionId = current?.id ?? "";
  const [text, setText] = useState("");
  const area = useRef<HTMLTextAreaElement>(null);
  const loaded = useRef("");
  const taken = useRef("");
  const saved = useRef("");

  // Take the session's kept draft when it opens, or when Go replaced it, as
  // after going back to a prompt.
  useEffect(() => {
    if (!composer) return;
    const now = `${composer.draftFor ?? ""} ${composer.draftRev ?? 0}`;
    if (now === taken.current) return;
    // What was typed last in the session left is not in Go yet.
    if (loaded.current && loaded.current !== composer.draftFor && text !== saved.current) act(Versta.setDraft(loaded.current, text));
    taken.current = now;
    loaded.current = composer.draftFor ?? "";
    saved.current = composer.draft ?? "";
    setText(saved.current);
    area.current?.focus();
  }, [composer?.draftFor, composer?.draftRev, composer?.draft]); // eslint-disable-line react-hooks/exhaustive-deps

  // Keep the draft in Go, a moment after typing stops.
  useEffect(() => {
    if (!sessionId || loaded.current !== sessionId) return;
    const id = setTimeout(() => {
      saved.current = text;
      act(Versta.setDraft(sessionId, text));
    }, 400);
    return () => clearTimeout(id);
  }, [text, sessionId]);

  const busy = !!composer?.busy;
  const images = composer?.attachments ?? [];
  const ready = text.trim() !== "" || images.length > 0;
  const canSend = !!composer?.canSend && !!sessionId;

  const returnBreaks = useView((s) => s.app.returnKey === "newline");
  const send = (steer = false) => {
    if (!canSend || !ready) return;
    const sent = text;
    setText("");
    setCursor(0);
    setShut("");
    setMShut("");
    act(steer && busy ? Versta.steer(sessionId, sent) : Versta.submit(sessionId, sent));
  };

  const [adding, setAdding] = useState(false);
  const [cursor, setCursor] = useState(0);
  // The / menu, while the cursor is on a /word token and Esc has not put it away.
  const [sel, setSel] = useState(0);
  const [shut, setShut] = useState("");
  const sq = text === shut ? null : slashQuery(text, cursor);
  const q = sq?.query ?? null;
  const items = matching(composer?.commands, q);
  useEffect(() => setSel(0), [q]);
  const pick = (c: SlashCommand) => {
    const rest = sq ? (text.slice(0, sq.start) + text.slice(sq.end)).trim() : "";
    if (c.page) {
      setText(rest);
      // Commands that open part of the page.
      if (c.name === "changes") act(Versta.showInspector(true, "session"));
      else if (c.name === "search" || c.name === "find") act(Versta.showPalette(true));
      else if (c.name === "settings" || c.name === "skills") act(Versta.openSettings());
      else if (c.name === "model") act(Versta.showPalette(true));
      return;
    }
    if (c.args || rest) {
      const next = sq ? text.slice(0, sq.start) + "/" + c.name + " " + text.slice(sq.end) : "/" + c.name + " ";
      const pos = (sq ? sq.start : 0) + c.name.length + 2;
      setText(next);
      setCursor(pos);
      requestAnimationFrame(() => {
        area.current?.focus();
        area.current?.setSelectionRange(pos, pos);
      });
      return;
    }
    setText("");
    act(Versta.runCommand(sessionId, c.name, ""));
  };

  // The @ file mention menu, when typing @ followed by a path filter.
  const [mSel, setMSel] = useState(0);
  const [mShut, setMShut] = useState("");
  const [mFiles, setMFiles] = useState<string[]>([]);
  const mq = items.length === 0 && text !== mShut ? mentionQuery(text, cursor) : null;
  const mqQuery = mq?.query ?? null;
  useEffect(() => {
    setMSel(0);
    if (mqQuery === null) {
      setMFiles([]);
      return;
    }
    let alive = true;
    Versta.searchFiles(mqQuery)
      .then((files) => {
        if (alive) setMFiles(files ?? []);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [mqQuery, sessionId]);
  const pickMention = (path: string) => {
    if (!mq) return;
    const next = text.slice(0, mq.start) + "@" + path + " " + text.slice(mq.end);
    const pos = mq.start + path.length + 2;
    setText(next);
    setCursor(pos);
    setMShut("");
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(pos, pos);
    });
  };

  // mention puts the files picked where the cursor is.
  const mention = (paths: string[]) => {
    const at = area.current?.selectionStart ?? text.length;
    const before = text.slice(0, at);
    const add = (before && !/\s$/.test(before) ? " " : "") + paths.map((p) => "@" + p + " ").join("");
    const pos = at + add.length;
    setText(before + add + text.slice(at));
    setCursor(pos);
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(pos, pos);
    });
  };

  return (
    <div style={{ position: "relative" }}>
    <AddMenu open={adding} plan={!!composer?.plan} onClose={() => setAdding(false)} onMention={mention} />
    <SlashMenu items={items} sel={sel} onPick={pick} />
    <MentionMenu items={mq ? mFiles : []} sel={mSel} onPick={pickMention} />
    <div
      className={`composer lg ${tall ? "tall" : ""} ${images.length ? "has" : ""} ${canSend ? "" : "dis"}`}
      onDragOver={(e) => e.dataTransfer.types.includes("Files") && e.preventDefault()}
      onDrop={(e) => {
        if (!e.dataTransfer.files.length) return;
        e.preventDefault(); // the page would open the file
        if (canSend) attachImages([...e.dataTransfer.files]);
      }}
    >
      {images.length > 0 && (
        <div className="atts">
          {images.map((a) => (
            <span key={a.id} className="att m-in">
              <Image />
              <span className="ell">{a.name}</span>
              <button title={t.detach(a.name)} aria-label={t.detach(a.name)} onClick={() => act(Versta.detach(a.id))}>
                <X />
              </button>
            </span>
          ))}
        </div>
      )}
      <button className="plus" title={t.addToPrompt()} disabled={!canSend} aria-expanded={adding} onPointerDown={(e) => e.stopPropagation()} onClick={() => setAdding(!adding)}>
        <Plus />
      </button>
      <textarea
        ref={area}
        rows={1}
        value={text}
        placeholder={composer?.placeholder}
        disabled={!canSend}
        onChange={(e) => {
          const val = e.target.value;
          const pos = e.target.selectionStart;
          setText(val);
          setCursor(typeof pos === "number" && (pos > 0 || val.length === 0) ? pos : val.length);
          if (shut) setShut("");
          if (mShut) setMShut("");
        }}
        onPaste={(e) => {
          const files = [...e.clipboardData.files].filter((f) => f.type.startsWith("image/"));
          if (!files.length) return;
          e.preventDefault();
          attachImages(files);
        }}
        onSelect={(e) => setCursor(e.currentTarget.selectionStart ?? e.currentTarget.value.length)}
        onKeyUp={(e) => setCursor(e.currentTarget.selectionStart ?? e.currentTarget.value.length)}
        onCompositionEnd={(e) => setCursor(e.currentTarget.selectionStart ?? e.currentTarget.value.length)}
        onKeyDown={(e) => {
          if (composing(e.nativeEvent)) return; // the input method's keys
          if (items.length) {
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              const d = e.key === "ArrowDown" ? 1 : -1;
              setSel((i) => (i + d + items.length) % items.length);
              return;
            }
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              pick(items[sel] ?? items[0]!);
              return;
            }
            if (e.key === "Tab") {
              e.preventDefault();
              const c = items[sel] ?? items[0]!;
              const next = sq ? text.slice(0, sq.start) + "/" + c.name + " " + text.slice(sq.end) : "/" + c.name + " ";
              const pos = (sq ? sq.start : 0) + c.name.length + 2;
              setText(next);
              setCursor(pos);
              requestAnimationFrame(() => area.current?.setSelectionRange(pos, pos));
              return;
            }
            if (e.key === "Escape") {
              e.preventDefault();
              setShut(text);
              return;
            }
          }
          if (mq && mFiles.length) {
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              const d = e.key === "ArrowDown" ? 1 : -1;
              setMSel((i) => (i + d + mFiles.length) % mFiles.length);
              return;
            }
            if ((e.key === "Enter" && !e.shiftKey) || e.key === "Tab") {
              e.preventDefault();
              pickMention(mFiles[mSel] ?? mFiles[0]!);
              return;
            }
            if (e.key === "Escape") {
              e.preventDefault();
              setMShut(text);
              return;
            }
          }
          // Return sends, or with "newline" breaks the line and ⌘↩ sends.
          // While a turn runs, ⌘ (then ⇧⌘) sends the other way: see Versta.steer.
          const sends = returnBreaks ? e.metaKey : !e.shiftKey;
          if (e.key === "Enter" && sends) {
            e.preventDefault();
            send(returnBreaks ? e.shiftKey : e.metaKey);
          } else if (e.key === "Tab" && !text.trim() && composer?.suggestion) {
            e.preventDefault();
            setText(composer.suggestion);
          } else if (e.key === "Escape" && composer?.side && !text.trim()) {
            e.preventDefault();
            act(Versta.dismissSide());
          } else if (e.key === "Escape" && busy && !text.trim() && !current?.state.startsWith("requires")) {
            e.preventDefault();
            act(Versta.cancel(sessionId));
          }
        }}
      />
      {current?.state === "running" && !ready ? (
        <button key="stop" className="send stop m-swap" title={t.stopEsc()} onClick={() => act(Versta.cancel(sessionId))}>
          <Square />
        </button>
      ) : (
        <button key="send" className={`send m-swap ${ready ? "ready" : ""}`} title={t.send()} disabled={!ready || !canSend} onClick={() => send()}>
          <ArrowUp />
        </button>
      )}
    </div>
    </div>
  );
}

const modes = [
  { id: "ask", name: () => t.modeAsk(), sub: () => t.modeAskShort() },
  { id: "auto", name: () => t.modeAuto(), sub: () => t.modeAutoShort() },
  { id: "full", name: () => t.modeFull(), sub: () => t.modeFullShort() },
];

type Item = { id: string; name: string; sub?: string; on?: boolean; danger?: boolean };

/**
 * Picker is a pop-up button of the composer's footer and its menu, which
 * grows from the button.
 */
function Picker({ label, icon, items, onPick, right, width = 220, extra, danger }: {
  label: ReactNode;
  icon?: ReactNode;
  items: Item[];
  onPick: (id: string) => void;
  right?: boolean;
  width?: number;
  extra?: ReactNode;
  danger?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  return (
    <span style={{ position: "relative" }}>
      <button className={`popup ${open ? "open" : ""} ${danger ? "red" : ""}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => setOpen(!open)} aria-expanded={open}>
        {icon}
        {label}
      </button>
      {pop.shown && (
        <div className={`pop lg menu m-pop ${right ? "r" : ""}`} style={{ width }} ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
          {items.map((it) => (
            <button
              key={it.id}
              className={`pi ${it.danger ? "danger" : ""}`}
              style={it.sub ? { height: 40 } : undefined}
              onClick={() => {
                setOpen(false);
                onPick(it.id);
              }}
            >
              <span className="ck">{it.on && <Check />}</span>
              <span className="ell">
                {it.name}
                {it.sub && (
                  <span className="d" style={{ display: "block", fontSize: 11.5 }}>
                    {it.sub}
                  </span>
                )}
              </span>
            </button>
          ))}
          {extra}
        </div>
      )}
    </span>
  );
}

function Pickers({ tall }: { tall: boolean }) {
  const current = useView((s) => s.current);
  const composer = useView((s) => s.composer);
  const projects = useView((s) => s.projects);
  const app = useView((s) => s.app);
  if (!current) {
    return (
      <div className="cfoot">
        {tall && app && !app.cwd && (
          <button className="popup" onClick={() => act(Versta.chooseFolder())}>
            <Folder />
            {t.chooseProject()}
          </button>
        )}
      </div>
    );
  }
  const ctx = Math.round((current.context ?? 0) * 100);
  const fresh = !!composer?.fresh;
  const compactEfforts = current.efforts.filter((e) => e.id === "" || e.id === "low" || e.id === "medium" || e.id === "high");
  const model = current.models.length > 0 || current.model ? (
    <Picker
      width={240}
      label={
        <>
          {current.model || t.defaultModel()}
          {current.effortName && <span className="sub">{current.effortName}</span>}
        </>
      }
      items={current.models.map((m) => ({ id: m.id, name: m.name, on: m.id === current.modelId }))}
      onPick={(id) => act(Versta.setModel(id))}
      extra={
        compactEfforts.length > 0 ? (
          <>
            <hr />
            <div className="ph2">{t.reasoningEffort()}</div>
            <div style={{ padding: "2px 6px 6px" }}>
              <span className="seg plain" role="radiogroup" style={{ width: "100%", display: "flex" }}>
                {compactEfforts.map((e) => (
                  <button
                    key={e.id}
                    type="button"
                    role="radio"
                    aria-checked={e.id === (current.effort ?? "")}
                    className={e.id === (current.effort ?? "") ? "on" : ""}
                    style={{ flex: 1, justifyContent: "center", padding: "0 6px" }}
                    onClick={() => act(Versta.setEffort(e.id))}
                  >
                    {e.name}
                  </button>
                ))}
              </span>
            </div>
          </>
        ) : undefined
      }
    />
  ) : null;
  const mode = (
    <Picker
      width={250}
      danger={current.mode === "full"}
      label={modes.find((m) => m.id === current.mode)?.name() ?? current.mode}
      items={modes.map((m) => ({ id: m.id, name: m.name(), sub: m.sub(), on: m.id === current.mode, danger: m.id === "full" }))}
      onPick={(id) => act(Versta.setMode(id))}
    />
  );
  const plan = composer?.plan ? (
    <button className="popup on" title={t.planModeOff()} onClick={() => act(Versta.setPlan(false))}>
      <ListChecks />
      {t.planMode()}
      <X className="ud" />
    </button>
  ) : null;
  if (fresh && composer) {
    const folders = projects ? projects.order.map((id) => projects.byId[id]!).filter(Boolean) : [];
    return (
      <div className="cfoot">
        {model}
        {mode}
        {plan}
        <span className="grow" />
        <Picker
          right
          icon={<Folder />}
          label={composer.project}
          items={[...folders.map((p) => ({ id: p.cwd, name: p.name, on: p.cwd === current.cwd })), { id: "", name: t.otherFolder() }]}
          onPick={async (cwd) => {
            const dir = cwd || (await Versta.pickFolder());
            if (dir && dir !== current.cwd) act(Versta.moveNewSession(dir));
          }}
        />
        {composer.branch && (
          <Picker
            right
            icon={<GitBranch />}
            label={composer.branch}
            items={(composer.branches?.length ? composer.branches : [composer.branch]).map((b) => ({ id: b, name: b, on: b === composer.branch }))}
            onPick={(b) => b !== composer.branch && act(Versta.checkout(b))}
          />
        )}
        {composer.canWorktree && (
          <button className="ck" role="checkbox" aria-checked={!!composer.worktree} title={t.worktreeNote()} onClick={() => act(Versta.setWorktree(!composer.worktree))}>
            <i>{composer.worktree && <Check />}</i>
            {t.separateWorktree()}
          </button>
        )}
      </div>
    );
  }
  return (
    <div className="cfoot">
      {model}
      {mode}
      {plan}
      <span className="grow" />
      <ContextPopover current={current} pct={ctx} />
    </div>
  );
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(n);
}

/** ContextPopover opens on clicking the context pie to show token and quota usage. */
function ContextPopover({ current, pct }: { current: CurrentView; pct: number }) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const u = current.usage;
  const limit = u?.limit ?? 0;
  const used = u?.used ?? 0;
  const free = limit > 0 ? Math.max(0, limit - used) : 0;
  const cached = u?.cached ?? 0;
  const input = u?.input ?? 0;
  const output = u?.output ?? 0;
  const cachedPct = limit > 0 ? Math.min(100, (cached / limit) * 100) : 0;
  const usedPct = limit > 0 ? Math.min(100, (used / limit) * 100) : pct;
  const en = document.documentElement.lang.startsWith("en");
  return (
    <span style={{ position: "relative" }}>
      <button
        type="button"
        className={`ctx popup ${open ? "open" : ""}`}
        title={t.contextUsage()}
        aria-expanded={open}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => setOpen((v) => !v)}
      >
        <Pie f={current.context ?? 0} />
        {pct}%
      </button>
      {pop.shown && (
        <div
          className="pop lg ctxpop m-pop r"
          ref={pop.ref}
          hidden={pop.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <div className="ctxh">{t.contextUsage()}</div>
          <div className="ctxrow strong">
            <span>{en ? `${pct}% used` : `已用 ${pct}%`}</span>
            <span className="l2">
              {limit > 0 ? `${fmtTokens(used)} / ${fmtTokens(limit)} tokens` : `${fmtTokens(used)} tokens`}
            </span>
          </div>
          <div className="ctxbar">
            {cachedPct > 0 && <i className="a" style={{ width: `${cachedPct}%` }} />}
            <i className="b" style={{ width: `${Math.max(0, usedPct - cachedPct)}%` }} />
          </div>
          <div className="ctxrow">
            <span>
              <em className="dot a" />
              {en ? "Input" : "输入"}
            </span>
            <span>{fmtTokens(input)}</span>
          </div>
          {cached > 0 && (
            <div className="ctxrow">
              <span>
                <em className="dot b" />
                {en ? "Cached" : "缓存读取"}
              </span>
              <span>{fmtTokens(cached)}</span>
            </div>
          )}
          <div className="ctxrow">
            <span>
              <em className="dot b" />
              {en ? "Output" : "输出"}
            </span>
            <span>{fmtTokens(output)}</span>
          </div>
          {limit > 0 && (
            <div className="ctxrow">
              <span>
                <em className="dot c" />
                {en ? "Free" : "剩余"}
              </span>
              <span>{fmtTokens(free)}</span>
            </div>
          )}
          {u && u.quotaPct >= 0 && (
            <>
              <hr />
              <div className="ctxh">{u.account || (en ? "Usage" : "账号额度")}</div>
              <div className="ctxrow">
                <span>
                  {en ? "Quota remaining" : "剩余额度"}
                  {u.quotaReset && <small className="l2" style={{ display: "block", fontSize: 11 }}>{u.quotaReset}</small>}
                </span>
                <span style={{ fontWeight: 600 }}>{u.quotaPct}%</span>
              </div>
              <div className="ctxbar">
                <i className="a" style={{ width: `${u.quotaPct}%` }} />
              </div>
            </>
          )}
        </div>
      )}
    </span>
  );
}

/** Pie draws how full the context is. It changes without motion. */
function Pie({ f }: { f: number }) {
  return (
    <svg width="15" height="15" viewBox="0 0 18 18" aria-hidden>
      <circle cx="9" cy="9" r="7.25" fill="none" stroke="var(--label3)" strokeWidth="1.5" />
      <circle
        cx="9"
        cy="9"
        r="2.75"
        fill="none"
        stroke="var(--label2)"
        strokeWidth="5.5"
        strokeDasharray={`${(f * 17.28).toFixed(2)} 17.28`}
        transform="rotate(-90 9 9)"
      />
    </svg>
  );
}
