import { useRef } from "react";
import { ChevronDown, ChevronUp, X } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type FindView } from "../mygo";
import { useControl } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";
import { Field, IconButton } from "@versta/ui";

export function Find({ find }: { find: FindView }) {
  const field = useRef<HTMLInputElement>(null);
  useControl("find", () => { field.current?.focus(); field.current?.select(); });
  const close = () => act(Versta.find("", true));
  const step = (previous: boolean) => act(Versta.shortcut(previous ? "find-previous" : "find-next"));
  return (
    <div className="find" role="search" aria-label={t.findInSession()}>
      <Field ref={field} autoFocus defaultValue={find.query} placeholder={t.findInSession()}
        onChange={e => act(Versta.find(e.currentTarget.value, false))}
        onKeyDown={e => {
          if (composing(e.nativeEvent)) return;
          if (e.key === "Escape") close();
          if (e.key === "Enter") step(e.shiftKey);
        }} />
      <span className="l2">{find.index}/{find.count}</span>
      <IconButton title={t.findPrevious()} disabled={!find.count} onClick={() => step(true)}><ChevronUp /></IconButton>
      <IconButton title={t.findNext()} disabled={!find.count} onClick={() => step(false)}><ChevronDown /></IconButton>
      <IconButton title={t.closeFind()} onClick={close}><X /></IconButton>
    </div>
  );
}
