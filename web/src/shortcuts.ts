import { act } from "./actions";
import { composing, covered } from "./keys";
import { Versta } from "./mygo";
import { getState } from "./store";
import { readingAt } from "./reading";

const commands: Record<string, string> = {
  KeyP: "findfile", KeyO: "folder",
  BracketLeft: "previous", BracketRight: "following", KeyJ: "next", KeyL: "focus",
  KeyF: "find", KeyG: "find-next", KeyW: "close", Equal: "larger", Minus: "smaller",
  Digit0: "reset", Period: "stop", KeyN: "new", KeyK: "palette", KeyB: "sidebar", KeyT: "new-tab", KeyU: "usage", Semicolon: "btw",
};
const shifted: Record<string, string> = {
  KeyM: "model", KeyE: "files", KeyD: "changes", KeyF: "palette-search", KeyL: "effort", KeyB: "inspector",
  KeyP: "palette", KeyU: "unread", KeyA: "archive", KeyG: "find-previous", Equal: "larger", Enter: "maximize-inspector",
};

// Elsewhere ⇧⇥ goes back to the control before, as ⇥ goes to the next.
function inComposer() {
  const el = document.activeElement;
  return !el || el === document.body || !!el.closest(".composer textarea");
}

/** findInFile reaches the search of the file shown, which the page keeps. */
export const findInFile = {
  on: undefined as ((key: string) => void) | undefined,
  listen(on: (key: string) => void) {
    this.on = on;
    return () => { if (this.on === on) this.on = undefined; };
  },
};

const inFile = () => !!document.activeElement?.closest(".ftab");

export function shortcutFor(e: KeyboardEvent) {
  if (e.defaultPrevented || composing(e)) return;
  if (e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && e.code === "KeyF" && inFile()) return "find";
  if (e.ctrlKey && !e.metaKey && !e.altKey && e.code === "Backquote") return e.shiftKey ? "new-terminal" : "terminal";
  if (!e.metaKey && e.shiftKey && !e.ctrlKey && !e.altKey && e.code === "Tab" && !covered() && inComposer()) return "permissions";
  if (!e.metaKey || e.ctrlKey) return;
  if (e.altKey && !e.shiftKey && (e.code === "ArrowUp" || e.code === "ArrowDown")) return e.code === "ArrowUp" ? "prompt-previous" : "prompt-next";
  if (e.altKey) return e.code === "KeyI" ? "inspector" : e.code === "KeyB" ? "browser" : e.code === "KeyC" ? "copy" : undefined;
  if (e.shiftKey) return shifted[e.code];
  if (e.code === "KeyZ") {
    const el = document.activeElement as HTMLElement | null;
    const inInsp = !!el?.closest(".insp");
    const isTextEdit = (el?.tagName === "INPUT" || el?.tagName === "TEXTAREA") && !el.classList.contains("xterm-helper-textarea");
    if (inInsp && !isTextEdit) return "undo-tab";
    return undefined;
  }
  if (/^Digit[1-9]$/.test(e.code)) return e.code.slice(-1);
  return commands[e.code];
}

export function dispatchShortcut(key: string, toggle: () => void) {
  const state = getState();
  if (key === "find" && document.activeElement?.closest(".ttab")) {
    document.querySelector<HTMLButtonElement>(".ttab [data-find]")?.click();
    return;
  }
  const full = state?.inspector?.maximized;
  if ((key === "find" || key === "find-next" || key === "find-previous") && !covered() && (full || inFile())) {
    // With the panel over the session, the session has nothing to find in.
    if (findInFile.on) return findInFile.on(key);
    if (full) return;
  }
  if (key === "close" && !state?.palette && covered()) {
    const el = document.activeElement ?? document.body;
    el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    return;
  }
  if (key === "palette") return act(Versta.showPalette(!state?.palette));
  if (key === "palette-search") return act(Versta.showPalette(true));
  if (key === "findfile" && state?.palette) return act(Versta.shortcut(key));
  const settings = document.querySelector<HTMLElement>(".settings:not([hidden])");
  if (settings && key === "find") return settings.querySelector<HTMLElement>(".search input")?.focus();
  if (settings && ["larger", "smaller", "reset"].includes(key)) return act(Versta.shortcut(key));
  if (covered()) return;
  switch (key) {
    case "prompt-previous": case "prompt-next": {
      const at = readingAt();
      return at ? act(Versta.jumpPrompt(at.id, at.on, key === "prompt-next")) : undefined;
    }
    case "folder": return act(Versta.chooseFolder());
    case "sidebar": return toggle();
    case "new": return act(Versta.newSession(""));
    case "inspector": return act(Versta.showInspector(!state?.inspector, state?.inspector?.scope ?? ""));
    case "maximize-inspector": return state?.inspector ? act(Versta.maximizeInspector(!state.inspector.maximized)) : undefined;
    case "copy": return act(Versta.lastReply().then(text => text ? navigator.clipboard.writeText(text) : undefined));
    default: return act(Versta.shortcut(key));
  }
}
