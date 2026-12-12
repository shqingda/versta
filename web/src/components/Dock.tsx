import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ArrowUp, Check, ChevronsUpDown, Folder, GitBranch, Plus, Square, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type SlashCommand } from "../mygo";
import { useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";
import { AnswerCard } from "./AnswerCard";
import { SlashMenu, matching, slashQuery } from "./SlashMenu";
import { useDismiss } from "./Inspector";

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
        <AnswerCard />
        <Queue />
        <Composer tall={tall} />
        <Pickers tall={tall} />
      </div>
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
 * prompt. Enter sends, ⇧↩ breaks the line, ⌘↩ steers a running turn.
 */
function Composer({ tall }: { tall: boolean }) {
  const composer = useView((s) => s.composer);
  const current = useView((s) => s.current);
  const sessionId = current?.id ?? "";
  const [text, setText] = useState("");
  const area = useRef<HTMLTextAreaElement>(null);
  const loaded = useRef("");

  // Take the session's kept draft when it opens.
  useEffect(() => {
    if (!composer || composer.draftFor === loaded.current) return;
    loaded.current = composer.draftFor ?? "";
    setText(composer.draft ?? "");
    area.current?.focus();
  }, [composer?.draftFor, composer?.draft]); // eslint-disable-line react-hooks/exhaustive-deps

  // Keep the draft in Go, a moment after typing stops.
  useEffect(() => {
    if (!sessionId || loaded.current !== sessionId) return;
    const id = setTimeout(() => act(Versta.setDraft(sessionId, text)), 400);
    return () => clearTimeout(id);
  }, [text, sessionId]);

  const busy = !!composer?.busy;
  const ready = text.trim() !== "";
  const canSend = !!composer?.canSend && !!sessionId;

  const returnBreaks = useView((s) => s.app.returnKey === "newline");
  const send = (steer = false) => {
    if (!canSend || !ready) return;
    const sent = text;
    setText("");
    act(steer && busy ? Versta.steer(sessionId, sent) : Versta.submit(sessionId, sent));
  };

  // The / menu, while the draft is a / word and Esc has not put it away.
  const [sel, setSel] = useState(0);
  const [shut, setShut] = useState("");
  const q = slashQuery(text);
  const items = text === shut ? [] : matching(composer?.commands, q);
  useEffect(() => setSel(0), [q]);
  const pick = (c: SlashCommand) => {
    setText("");
    if (c.page) {
      // Commands that open part of the page.
      if (c.name === "changes") act(Versta.showInspector(true, "session"));
      else if (c.name === "search" || c.name === "find") act(Versta.showPalette(true));
      return;
    }
    if (c.args) {
      setText("/" + c.name + " ");
      return;
    }
    act(Versta.runCommand(sessionId, c.name, ""));
  };

  return (
    <>
    <SlashMenu items={items} sel={sel} onPick={pick} />
    <div className={`composer lg ${tall ? "tall" : ""} ${canSend ? "" : "dis"}`}>
      <button className="plus" title="附件、Agent、计划模式" disabled>
        <Plus />
      </button>
      <textarea
        ref={area}
        rows={1}
        value={text}
        placeholder={composer?.placeholder}
        disabled={!canSend}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (items.length && !e.nativeEvent.isComposing) {
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              const d = e.key === "ArrowDown" ? 1 : -1;
              setSel((i) => (i + d + items.length) % items.length);
              return;
            }
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              pick(items[sel]!);
              return;
            }
            if (e.key === "Tab") {
              e.preventDefault();
              setText("/" + items[sel]!.name + " ");
              return;
            }
            if (e.key === "Escape") {
              e.preventDefault();
              setShut(text);
              return;
            }
          }
          // Return sends, or with "newline" breaks the line and ⌘↩ sends.
          const sends = returnBreaks ? e.metaKey : !e.shiftKey;
          if (e.key === "Enter" && sends && !e.nativeEvent.isComposing) {
            e.preventDefault();
            send(!returnBreaks && e.metaKey);
          } else if (e.key === "Tab" && !ready && composer?.suggestion) {
            e.preventDefault();
            setText(composer.suggestion);
          } else if (e.key === "Escape" && busy && !ready && !current?.state.startsWith("requires")) {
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
    </>
  );
}

const modes = [
  { id: "ask", name: () => t.modeAsk(), sub: () => t.modeAskShort() },
  { id: "auto", name: () => t.modeAuto(), sub: () => t.modeAutoShort() },
  { id: "full", name: () => t.modeFull(), sub: () => t.modeFullShort() },
];

type Item = { id: string; name: string; sub?: string; on?: boolean };

/**
 * Picker is a pop-up button of the composer's footer and its menu, which
 * grows from the button.
 */
function Picker({ label, icon, items, onPick, right, strong, width = 220, extra }: {
  label: ReactNode;
  icon?: ReactNode;
  items: Item[];
  onPick: (id: string) => void;
  right?: boolean;
  strong?: boolean;
  width?: number;
  extra?: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  return (
    <span style={{ position: "relative" }}>
      <button className={`popup ${strong ? "v" : ""} ${open ? "open" : ""}`} onClick={() => setOpen(!open)} aria-expanded={open}>
        {icon}
        {label}
        <ChevronsUpDown className="ud" />
      </button>
      {pop.shown && (
        <div className={`pop lg menu m-pop ${right ? "r" : ""}`} style={{ width }} ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
          {items.map((it) => (
            <button
              key={it.id}
              className="pi"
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
          <button className="popup v" onClick={() => act(Versta.chooseFolder())}>
            <Folder />
            {t.chooseProject()}
          </button>
        )}
      </div>
    );
  }
  const ctx = Math.round((current.context ?? 0) * 100);
  const fresh = !!composer?.fresh;
  const model = (
    <Picker
      right={fresh}
      label={
        <>
          {current.model}
          {current.effortName && <span className="sub">{current.effortName}</span>}
        </>
      }
      items={[
        ...current.models.map((m) => ({ id: "m:" + m.id, name: m.name, on: m.id === current.modelId })),
        ...current.efforts.map((e) => ({ id: "e:" + e.id, name: t.reasoningEffort() + " · " + e.name, on: e.id === (current.effort ?? "") })),
      ]}
      onPick={(id) => act(id.startsWith("m:") ? Versta.setModel(id.slice(2)) : Versta.setEffort(id.slice(2)))}
    />
  );
  const mode = (
    <Picker
      right={fresh}
      width={250}
      label={modes.find((m) => m.id === current.mode)?.name() ?? current.mode}
      items={modes.map((m) => ({ id: m.id, name: m.name(), sub: m.sub(), on: m.id === current.mode }))}
      onPick={(id) => act(Versta.setMode(id))}
    />
  );
  if (tall && fresh && composer) {
    const folders = projects ? projects.order.map((id) => projects.byId[id]!).filter(Boolean) : [];
    return (
      <div className="cfoot">
        <Picker
          strong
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
            strong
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
        <span className="grow" />
        {model}
        {mode}
      </div>
    );
  }
  return (
    <div className="cfoot">
      {model}
      {mode}
      <span className="grow" />
      {!tall && (
        <span className="ctx" title={t.contextUsage()}>
          <Pie f={current.context ?? 0} />
          {ctx}%
        </span>
      )}
    </div>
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
