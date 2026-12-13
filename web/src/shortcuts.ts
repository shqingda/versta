import { act } from "./actions";
import { composing, covered } from "./keys";
import { Versta } from "./mygo";
import { getState } from "./store";

const commands: Record<string, string> = {
  KeyP: "findfile", KeyO: "folder",
  BracketLeft: "previous", BracketRight: "following", KeyJ: "next", KeyL: "focus",
  KeyF: "find", KeyG: "find-next", KeyW: "close", Equal: "larger", Minus: "smaller",
  Digit0: "reset", Period: "stop", KeyN: "new", KeyK: "palette", KeyB: "sidebar",
};
const shifted: Record<string, string> = {
  KeyM: "model", KeyE: "files", KeyD: "changes", KeyF: "palette-search", KeyL: "effort", KeyB: "browser",
  KeyP: "palette", KeyU: "unread", KeyA: "archive", KeyG: "find-previous", Equal: "larger",
};

// Elsewhere ⇧⇥ goes back to the control before, as ⇥ goes to the next.
function inComposer() {
  const el = document.activeElement;
  return !el || el === document.body || !!el.closest(".composer textarea");
}

export function shortcutFor(e: KeyboardEvent) {
  if (e.defaultPrevented || composing(e)) return;
  if (e.ctrlKey && !e.metaKey && !e.altKey && e.code === "Backquote") return "terminal";
  if (!e.metaKey && e.shiftKey && !e.ctrlKey && !e.altKey && e.code === "Tab" && !covered() && inComposer()) return "permissions";
  if (!e.metaKey || e.ctrlKey) return;
  if (e.altKey) return e.code === "KeyI" ? "inspector" : e.code === "KeyC" ? "copy" : undefined;
  if (e.shiftKey) return shifted[e.code];
  if (/^Digit[1-9]$/.test(e.code)) return e.code.slice(-1);
  return commands[e.code];
}

export function dispatchShortcut(key: string, toggle: () => void) {
  const state = getState();
  if (key === "find" && document.activeElement?.closest(".ttab")) {
    document.querySelector<HTMLButtonElement>(".ttab .btabs .ib:last-child")?.click();
    return;
  }
  if (key === "close" && !state?.palette && covered()) {
    const el = document.activeElement ?? document.body;
    el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    return;
  }
  if (key === "palette") return act(Versta.showPalette(!state?.palette));
  if (key === "palette-search") return act(Versta.showPalette(true));
  if (key === "findfile" && state?.palette) return act(Versta.shortcut(key));
  if (covered()) return;
  switch (key) {
    case "folder": return act(Versta.chooseFolder());
    case "sidebar": return toggle();
    case "new": return act(Versta.newSession(""));
    case "inspector": return act(Versta.showInspector(!state?.inspector, state?.inspector?.scope ?? ""));
    case "copy": return act(Versta.lastReply().then(text => text ? navigator.clipboard.writeText(text) : undefined));
    default: return act(Versta.shortcut(key));
  }
}
