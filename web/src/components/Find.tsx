import { useRef, useState } from "react";
import { ChevronDown, ChevronUp, CircleX, Undo2, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type FindView } from "../mygo";
import { useControl } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";
import { Field, IconButton } from "@versta/ui";

export function Find({ find }: { find: FindView }) {
  const field = useRef<HTMLInputElement>(null);
  const [hasQuery, setHasQuery] = useState(Boolean(find.query));
  const [cleared, setCleared] = useState("");
  useControl("find", () => { field.current?.focus(); field.current?.select(); });
  const update = (query: string, previous = "") => {
    setCleared(previous);
    setHasQuery(Boolean(query));
    act(Versta.find(query, false));
  };
  const clearOrRestore = () => {
    const input = field.current;
    if (!input) return;
    const previous = input.value;
    input.value = cleared;
    input.focus();
    update(cleared, previous);
  };
  const close = () => act(Versta.find("", true));
  const step = (previous: boolean) => act(Versta.shortcut(previous ? "find-previous" : "find-next"));
  return (
    <div className="find" role="search" aria-label={t.findInSession()}>
      <Field ref={field} autoFocus defaultValue={find.query} placeholder={t.findInSession()}
        onChange={e => update(e.currentTarget.value)}
        onKeyDown={e => {
          if (composing(e.nativeEvent)) return;
          if (e.key === "Escape") close();
          if (e.key === "Enter") step(e.shiftKey);
        }} />
      {hasQuery ? (
        <IconButton title={t.clearRemarks()} aria-label={t.clearRemarks()} onClick={clearOrRestore}><CircleX /></IconButton>
      ) : cleared ? (
        <IconButton title={t.undo()} aria-label={t.undo()} onClick={clearOrRestore}><Undo2 /></IconButton>
      ) : null}
      <span className="l2">{find.index}/{find.count}</span>
      <IconButton title={t.findPrevious()} disabled={!find.count} onClick={() => step(true)}><ChevronUp /></IconButton>
      <IconButton title={t.findNext()} disabled={!find.count} onClick={() => step(false)}><ChevronDown /></IconButton>
      <IconButton title={t.closeFind()} onClick={close}><X /></IconButton>
    </div>
  );
}
