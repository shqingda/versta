import { isMyGo } from "mygo-runtime";
import { useControl } from "../hooks";
import { useEffectEvent, useEffect } from "react";
import { events, Versta } from "../mygo";
import { act } from "../actions";
import { shortcutFor, dispatchShortcut } from "../shortcuts";

export function useWindowShortcuts(toggle: () => void) {
  const dispatch = useEffectEvent((key: string) => dispatchShortcut(key, toggle));
  useControl("close-window", () => act(Versta.closeWindow()));
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const key = shortcutFor(e);
      if (!key) return;
      e.preventDefault();
      if (!e.repeat || key === "larger" || key === "smaller") dispatch(key);
    };
    const off = isMyGo() ? events.menuAction.on(key => dispatch(key)) : undefined;
    window.addEventListener("keydown", onKey);
    return () => { off?.(); window.removeEventListener("keydown", onKey); };
  }, []);
}
