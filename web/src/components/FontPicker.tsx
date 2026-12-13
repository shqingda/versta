import { useEffect, useMemo, useRef, useState } from "react";
import { Check, ChevronsUpDown } from "lucide-react";
import { act } from "../actions";
import { useDismiss } from "../hooks";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { usePresence } from "../motion";
import { type FontRow, Versta } from "../mygo";
import { Field, MenuItem, Popover } from "./UI";

/** FontPicker is a button that opens a list of the system's fonts to search, read when it is first opened. */
export function FontPicker({ value, label, onChange }: { value: string; label: string; onChange: (font: string) => void }) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  useDismiss(open, close);
  return (
    <span className="fontpick" onPointerDown={(e) => e.stopPropagation()}>
      <button ref={button} type="button" className={`popup box ${open ? "open" : ""}`} aria-label={label} aria-haspopup="listbox" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="ell">{value}</span>
        <ChevronsUpDown className="ud" />
      </button>
      {pop.shown && (
        <Popover motion ref={pop.ref} hidden={pop.hidden}>
          <Fonts value={value} onPick={(font) => { close(); if (font !== value) onChange(font); }} />
        </Popover>
      )}
    </span>
  );
}

function Fonts({ value, onPick }: { value: string; onPick: (font: string) => void }) {
  const [fonts, setFonts] = useState<FontRow[]>();
  const [query, setQuery] = useState("");
  const [sel, setSel] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    act(Versta.systemFonts().then((all) => {
      setFonts(all);
      setSel(Math.max(all.findIndex((f) => f.id === value), 0));
    }));
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const found = useMemo(() => {
    const q = query.trim().toLowerCase();
    return fonts?.filter((f) => f.name.toLowerCase().includes(q) || f.id.toLowerCase().includes(q)) ?? [];
  }, [fonts, query]);
  useEffect(() => { list.current?.querySelector(".hl")?.scrollIntoView({ block: "nearest" }); }, [sel, found]);
  return (
    <>
      <Field autoFocus value={query} placeholder={t.fontSearch()} aria-label={t.fontSearch()} spellCheck={false} role="combobox" aria-expanded aria-controls="fonts" aria-activedescendant={found.length ? `font-${sel}` : undefined}
        onChange={(e) => { setQuery(e.target.value); setSel(0); }}
        onKeyDown={(e) => {
          if (composing(e.nativeEvent)) return;
          const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
          if (by) setSel(Math.max(0, Math.min(sel + by, found.length - 1)));
          else if (e.key === "Enter" && found[sel]) onPick(found[sel].id);
          else return;
          e.preventDefault();
        }} />
      <div className="plist" id="fonts" role="listbox" aria-label={t.terminalFont()} aria-busy={!fonts} ref={list}>
        {fonts && !found.length && <div className="sbempty">{t.noFonts()}</div>}
        {found.map((f, i) => (
          <div key={f.id}>
            {(i === 0 || !!found[i - 1]!.fixed !== !!f.fixed) && <div className="ph2">{f.fixed ? t.fontsFixed() : t.fontsOther()}</div>}
            <MenuItem role="option" tabIndex={-1} id={`font-${i}`} aria-selected={f.id === value} className={i === sel ? "hl" : ""} onPointerMove={() => i !== sel && setSel(i)} onClick={() => onPick(f.id)}>
              <span className="ell">{f.name}</span>
              {f.id === value && <span className="ck"><Check /></span>}
            </MenuItem>
          </div>
        ))}
      </div>
    </>
  );
}
