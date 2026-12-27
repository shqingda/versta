import { Button, usePresence } from "@versta/ui";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Pencil } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type PermissionRequest } from "../mygo";
import { useView } from "../hooks";
import { act } from "../actions";
import { showRequest, typing } from "../answering";
import { composing, covered } from "../keys";
import { Diff } from "./Code";

/**
 * freeKeys is the user not writing, nor having just been, and nothing lying
 * over the card: number keys and esc then answer it.
 */
function freeKeys(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || composing(e) || covered() || typing()) return false;
  const el = e.target as HTMLElement | null;
  if (!el) return true;
  if (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) return el.value.trim() === "";
  return !el.isContentEditable;
}

/**
 * AnswerCard asks the user, right above the composer, about the first
 * request waiting: a permission (1, 2, 3 or a click; esc rejects) or a
 * question (a choice; esc skips). It rises from the composer and sinks
 * back into it. While it is away, no key answers what cannot be seen.
 */
export function AnswerCard({ away = false }: { away?: boolean }) {
  const first = useView((s) => {
    const id = s.permissions.order[0];
    return id ? s.permissions.byId[id] : undefined;
  });
  const id = first?.id ?? "";
  useLayoutEffect(() => showRequest(id), [id]);
  const card = usePresence(first);
  if (!card.shown) return null;
  return (
    <div ref={card.ref} className={`m-fold card-slot ${card.hidden ? "shut" : ""}`} inert={card.hidden}>
    <div><div className="ask raised m-card" role="dialog" aria-label={card.shown.title}>
      {card.shown.question != null && card.shown.question !== "" ? (
        <Question req={card.shown} live={!card.hidden && !away} />
      ) : (
        <Permission req={card.shown} live={!card.hidden && !away} />
      )}
    </div></div></div>
  );
}

function usePressed(): [string, (id: string) => void] {
  const [pressed, setPressed] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  return [
    pressed,
    (id) => {
      setPressed(id);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => setPressed(""), 160);
    },
  ];
}

function useResponse(req: PermissionRequest, live: boolean) {
  const [sending, setSending] = useState("");
  const active = useRef("");
  const busy = !live || !!req.answering || sending === req.id;
  function submit(call: () => Promise<unknown>) {
    if (busy || active.current === req.id) return;
    active.current = req.id;
    setSending(req.id);
    act(call().finally(() => {
      if (active.current !== req.id) return;
      active.current = "";
      setSending("");
    }));
  }
  return { busy, submit };
}

function Permission({ req, live }: { req: PermissionRequest; live: boolean }) {
  const total = useView((s) => s.permissions.order.length) ?? 0;
  const allow = req.options.filter((o) => o.kind !== "reject_once" && o.kind !== "reject_always");
  const reject = req.options.find((o) => o.kind === "reject_once");
  const [editing, setEditing] = useState(false);
  const [command, setCommand] = useState(req.subject.command ?? "");
  const [pressed, press] = usePressed();
  const { busy, submit } = useResponse(req, live);

  useEffect(() => {
    setEditing(false);
    setCommand(req.subject.command ?? "");
  }, [req.id, req.subject.command]);

  // A rule covers the command as asked, so a changed one is allowed only once.
  const edited = editing && command.trim() !== (req.subject.command ?? "").trim() ? command : "";
  const respond = (optionId: string) => {
    if (busy) return;
    press(optionId);
    submit(() => Versta.respondPermission(req.id, optionId, edited, ""));
  };

  useEffect(() => {
    if (!live) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || e.repeat) return;
      if (e.key === "Escape" && freeKeys(e)) {
        if (!editing && !reject) return;
        e.preventDefault();
        if (editing) setEditing(false);
        else respond(reject!.optionId);
        return;
      }
      const n = Number(e.key);
      if (!editing && n >= 1 && n <= allow.length && freeKeys(e)) {
        e.preventDefault();
        respond(allow[n - 1]!.optionId);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  return (
    <>
      <div className="q">
        <span className="ell">{req.title}</span>
        {req.where && <span className="where ell">{req.where}</span>}
        <span className="grow" />
        {req.diff && <span className="counts"><span className="add">+{req.diff.added}</span> <span className="del">−{req.diff.removed}</span></span>}
        {total > 1 && <span className="l2 tnum">1/{total}</span>}
      </div>
      <From req={req} />
      {req.description && <div className="why">{req.description}</div>}
      {req.subject.type === "command" ? (
        editing ? (
          <textarea
            className="cmd"
            autoFocus
            value={command}
            onChange={(e) => setCommand(e.target.value)}
            onKeyDown={(e) => {
              if (composing(e.nativeEvent)) return;
              if (e.key === "Escape") {
                // Back to the command as asked; another esc rejects it.
                e.preventDefault();
                setEditing(false);
              } else if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                if (allow[0] && command.trim()) respond(allow[0].optionId);
              }
            }}
            aria-label={t.editCommandHint()}
          />
        ) : (
          <pre>{req.subject.command}</pre>
        )
      ) : req.diff ? (
        <Diff diff={req.diff} />
      ) : req.subject.text ? (
        <pre>{req.subject.text}</pre>
      ) : null}
      {allow.map((o, i) => (
        <button
          key={o.optionId}
          className={`opt ${i === 0 ? "on" : ""} ${pressed === o.optionId ? "press" : ""}`}
          disabled={busy || (i > 0 && !!edited) || (editing && !command.trim())}
          onClick={() => respond(o.optionId)}
        >
          <kbd>{i + 1}</kbd>
          {o.name}
          {o.description && <span className="d">{o.description}</span>}
        </button>
      ))}
      <div className="foot">
        {req.editable && !editing && (
          <Button disabled={busy} onClick={() => setEditing(true)}>
            <Pencil />
            {t.editCommand()}
          </Button>
        )}
        {editing && <span>{t.editCommandHint()}</span>}
        <span className="grow" />
        {reject && (
          <Button disabled={busy} onClick={() => respond(reject.optionId)}>
            {reject.name} <kbd>esc</kbd>
          </Button>
        )}
      </div>
    </>
  );
}

/** 是哪个子任务要的。 */
function From({ req }: { req: PermissionRequest }) {
  if (!req.task) return null;
  return <div className="why from" title={req.task}><span>{t.toolTask()}</span><span className="ell">{req.task}</span></div>;
}

function Question({ req, live }: { req: PermissionRequest; live: boolean }) {
  const [pressed, press] = usePressed();
  const { busy, submit } = useResponse(req, live);
  const total = useView((s) => s.permissions.order.length) ?? 0;
  const answer = (optionId: string) => {
    if (busy) return;
    if (optionId) press(optionId);
    submit(() => Versta.answerQuestion(req.id, optionId, ""));
  };
  useEffect(() => {
    if (!live) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || e.repeat || !freeKeys(e)) return;
      if (e.key === "Escape") {
        e.preventDefault();
        answer("");
        return;
      }
      const n = Number(e.key);
      if (n >= 1 && n <= req.options.length) {
        e.preventDefault();
        answer(req.options[n - 1]!.optionId);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });
  return (
    <>
      <div className="q question">{req.question}</div>
      <From req={req} />
      {req.options.map((o, i) => (
        <button
          key={o.optionId}
          className={`opt ${i === 0 ? "on" : ""} ${pressed === o.optionId ? "press" : ""}`}
          disabled={busy}
          onClick={() => answer(o.optionId)}
        >
          <kbd>{i + 1}</kbd>
          {o.name}
          {o.description && <span className="d">{o.description}</span>}
        </button>
      ))}
      <div className="foot">
        {total > 1 && <span className="tnum">1/{total}</span>}
        <span className="grow" />
        <Button disabled={busy} onClick={() => answer("")}>
          {t.skip()} <kbd>esc</kbd>
        </Button>
      </div>
    </>
  );
}
