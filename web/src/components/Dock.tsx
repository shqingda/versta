import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArrowUp, Check, ChevronsUpDown, Plus, Square, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type SlashCommand } from "../mygo";
import { useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";
import { AnswerCard } from "./AnswerCard";
import { SlashMenu, matching, slashQuery } from "./SlashMenu";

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
      <button className="send" style={{ background: "var(--fill2)", color: "var(--label2)" }} disabled>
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
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            send(e.metaKey);
          } else if (e.key === "Tab" && !ready && composer?.suggestion) {
            e.preventDefault();
            setText(composer.suggestion);
          } else if (e.key === "Escape" && busy && !ready && !current?.state.startsWith("requires")) {
            e.preventDefault();
            act(Versta.cancel(sessionId));
          }
        }}
      />
      {busy && !ready ? (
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

function Pickers({ tall }: { tall: boolean }) {
  const current = useView((s) => s.current);
  const app = useView((s) => s.app);
  const [menu, setMenu] = useState(false);
  const pop = usePresence(menu ? true : null);
  useEffect(() => {
    if (!menu) return;
    const close = () => setMenu(false);
    const key = (e: KeyboardEvent) => e.key === "Escape" && close();
    window.addEventListener("pointerdown", close);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", key);
    };
  }, [menu]);
  if (!current) return <div className="cfoot" />;
  const mode = modes.find((m) => m.id === current.mode);
  const ctx = Math.round((current.context ?? 0) * 100);
  return (
    <div className="cfoot">
      {tall && app?.project && (
        <span className="popup v">
          {app.project}
        </span>
      )}
      <span className="popup v" title={current.model}>
        {current.model}
        {current.effort && <span className="sub">{current.effort}</span>}
      </span>
      <button className={`popup ${menu ? "open" : ""}`} onClick={() => setMenu(!menu)} aria-expanded={menu}>
        {mode?.name() ?? current.mode}
        <ChevronsUpDown className="ud" />
      </button>
      {pop.shown && (
        <div className="pop lg menu m-pop" style={{ left: 60, width: 250 }} ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
          {modes.map((m) => (
            <button
              key={m.id}
              className="pi"
              style={{ height: 40 }}
              onClick={() => {
                setMenu(false);
                act(Versta.setMode(m.id));
              }}
            >
              <span className="ck">{m.id === current.mode && <Check />}</span>
              <span>
                {m.name()}
                <span className="d" style={{ display: "block", fontSize: 11.5 }}>
                  {m.sub()}
                </span>
              </span>
            </button>
          ))}
        </div>
      )}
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
