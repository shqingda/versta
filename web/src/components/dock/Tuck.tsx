import { type CSSProperties, type RefObject, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useView } from "../../hooks";
import { composing } from "../../keys";
import { messages as t } from "../../locales";
import { State } from "../State";
import { useSendFailure } from "./SendFailure";

/** How long the pill stays when the pointer has left it, in ms. */
const LINGER = 300;

export type Tuck = {
  open: boolean;
  /** What the agent waits for, "" for nothing. */
  waiting: string;
  show: () => void;
  hide: () => void;
};

/**
 * useTuck is the composer under a maximized pane: put away until it is
 * wanted. It only changes the look, so the page decides it. Undefined while
 * no pane is maximized.
 */
export function useTuck(dock: RefObject<HTMLElement | null>): Tuck | undefined {
  const full = !!useView((s) => s.inspector?.maximized);
  const session = useView((s) => s.current?.id) ?? "";
  const waiting = useView((s) => {
    const first = s.permissions.order[0];
    if (first) return s.permissions.byId[first]?.question ? t.needsAnswer() : t.needsApproval();
    return s.composer?.task?.review ? t.needsApproval() : "";
  }) ?? "";
  // The session it is open for: another one starts with it put away.
  const [shown, setShown] = useState<string | null>(null);
  const open = full && shown === session;
  const back = useRef<HTMLElement | null>(null);
  const field = () => dock.current?.querySelector<HTMLTextAreaElement>(".composer textarea");

  const show = useCallback(() => {
    const at = document.activeElement;
    back.current = at instanceof HTMLElement && at !== document.body && !dock.current?.contains(at) ? at : null;
    setShown(session);
  }, [session]); // eslint-disable-line react-hooks/exhaustive-deps
  const hide = useCallback(() => {
    setShown(null);
    if (back.current?.isConnected) back.current.focus();
    back.current = null;
  }, []);

  useLayoutEffect(() => { if (!full) setShown(null); }, [full]);
  // A request is answered with the card; what is written is for the composer.
  useLayoutEffect(() => { if (open && (!waiting || field()?.value)) field()?.focus(); }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
  // Answered: nothing more to do here, unless the user is writing.
  const waited = useRef(false);
  useEffect(() => {
    if (waited.current && !waiting && !field()?.value) hide();
    waited.current = !!waiting;
  }, [waiting, hide]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!open) return;
    const away = () => { back.current = null; setShown(null); };
    const down = (e: PointerEvent) => { if (e.target instanceof Element && !dock.current?.contains(e.target) && !e.target.closest(".pop, .scrim, .m-sheet")) away(); };
    // A page in a frame keeps its clicks to itself; it only takes the focus.
    const blur = () => { if (document.activeElement instanceof HTMLIFrameElement && document.activeElement.closest(".insp")) away(); };
    // Last, after the menus, the card and the composer have had the key.
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented || composing(e) || !(e.target === document.body || dock.current?.contains(e.target as Node))) return;
      if (waiting && !field()?.value) return;
      e.preventDefault();
      hide();
    };
    window.addEventListener("pointerdown", down, true);
    window.addEventListener("blur", blur);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("pointerdown", down, true);
      window.removeEventListener("blur", blur);
      window.removeEventListener("keydown", key);
    };
  }, [open, waiting, hide]); // eslint-disable-line react-hooks/exhaustive-deps

  return useMemo(() => (full ? { open, waiting, show, hide } : undefined), [full, open, waiting, show, hide]);
}

/**
 * TuckedComposer is what is left of the composer over a maximized pane: a
 * line at the bottom, a pill when the pointer is near or something waits,
 * and the ground of the composer once open. One shape goes from one to the
 * next. How much room the pane leaves for it is in data-tuck (tuck.css).
 */
export function TuckedComposer({ tuck, session, draft, alert, placeholder }: {
  tuck: Tuck; session: string; draft: string; alert: string; placeholder: string;
}) {
  const { open, waiting, show } = tuck;
  // The browser's page covers all but the line itself.
  const browser = useView((s) => s.inspector?.tab === "browser");
  const failed = useSendFailure(session);
  const [near, setNear] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const point = (on: boolean) => {
    clearTimeout(timer.current);
    if (on) setNear(true);
    else timer.current = setTimeout(() => setNear(false), LINGER);
  };

  const wrong = alert || (failed ? t.sendUnconfirmed() : "");
  const held = wrong || waiting || draft;
  const state = open ? "open" : held || (near && !browser) ? "pill" : "line";
  const text = held || placeholder;
  const label = useRef<HTMLSpanElement>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => setWidth(label.current!.offsetWidth), [text, !!wrong, !!waiting]); // eslint-disable-line react-hooks/exhaustive-deps
  useLayoutEffect(() => {
    const win = label.current!.closest<HTMLElement>(".win")!;
    win.dataset.tuck = state;
    return () => { delete win.dataset.tuck; };
  }, [state]);

  return (
    <>
      <button className="tuck" inert={open} aria-label={text} aria-expanded={open} style={{ "--pill": width + "px" } as CSSProperties}
        onPointerEnter={() => point(true)} onPointerLeave={() => point(false)}
        onFocus={(e) => e.currentTarget.matches(":focus-visible") && point(true)} onBlur={() => point(false)}
        onClick={show}>
        <span ref={label} className={held && !waiting && !wrong ? "written" : ""}>
          {wrong ? <State mark="fail" /> : waiting && <State mark="ask" />}
          <span className="ell">{text}</span>
        </span>
      </button>
      <i className="tuck-ground" style={{ "--pill": width + "px" } as CSSProperties} aria-hidden="true" />
    </>
  );
}
