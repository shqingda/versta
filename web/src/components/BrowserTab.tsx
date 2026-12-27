import { useContext, useEffect, useRef, useState } from "react";
import { ArrowLeft, ArrowRight, ExternalLink, Globe, PencilLine, RotateCw, Settings2, X } from "lucide-react";
import { act } from "../actions";
import { useComposerActions } from "../composerActions";
import { PanelContent, useView } from "../hooks";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { Field, IconButton, MenuItem } from "@versta/ui";
import { Versta } from "../mygo";
import { More, Pane } from "./inspector/Pane";

const blank = "about:blank";

/**
 * BrowserTab shows a site beside the session, under its address. Go keeps
 * the tabs. The app lays a page of its own over the room left here; without
 * one (a web preview) it is a frame.
 */
export function BrowserTab() {
  const b = useContext(PanelContent)?.inspector?.browser;
  const [reloads, setReloads] = useState(0);
  const session = useView((s) => s.current?.id);
  const composer = useComposerActions(session);
  if (!b) return null;
  const empty = !b.url || b.url === blank;
  const step = (how: string) => act(Versta.stepBrowser(how));
  const bar = (
    <>
      {(b.back || b.forward) && <>
        <IconButton title={t.back()} disabled={!b.back} onClick={() => step("back")}><ArrowLeft /></IconButton>
        <IconButton title={t.forward()} disabled={!b.forward} onClick={() => step("forward")}><ArrowRight /></IconButton>
      </>}
      <IconButton title={b.loading ? t.stop() : t.reload()} disabled={empty}
        onClick={() => b.native ? step(b.loading ? "stop" : "reload") : setReloads(reloads + 1)}>{b.loading ? <X /> : <RotateCw />}</IconButton>
      <Address key={b.tabs[b.tab]?.id} url={empty ? "" : b.url} />
      {b.native && session && (
        <IconButton data-mark title={t.markPage()} disabled={empty || !!b.err} aria-pressed={!!b.marking} onClick={() => act(b.marking
          ? Versta.stopMarking()
          : Versta.markPage(session).then((text) => { if (text) composer()?.appendSelection(text); }))}><PencilLine /></IconButton>
      )}
      <IconButton title={t.openOutside()} disabled={empty} onClick={() => act(Versta.openOutside(b.url))}><ExternalLink /></IconButton>
      <More native={b.native ? (button) => { // the page would be over one drawn here
        const r = button.getBoundingClientRect();
        const w = button.closest(".win")!.getBoundingClientRect();
        act(Versta.browserMenu((r.left - w.left) / w.width, (r.bottom + 6 - w.top) / w.height));
      } : undefined}>
        <MenuItem onClick={() => act(Versta.runPalette("c:settings/browser"))}><Settings2 />{t.browserSettings()}…</MenuItem>
      </More>
    </>
  );
  return (
    <Pane kind="btab" bar={bar}>
      {empty ? null
        : b.err ? <div className="browser-error" role="alert">
            <Globe aria-hidden />
            <strong>{t.pageFailed()}</strong>
            <span>{b.err}</span>
          </div>
        : b.native ? <Room />
        : <iframe key={`${b.tab}:${b.url}:${reloads}`} className="bframe" src={b.url} title={b.url} allow="local-network; loopback-network; clipboard-write" />}
    </Pane>
  );
}

/** Address is where the page is, and takes an address or a search to go to. */
function Address({ url }: { url: string }) {
  const [typed, setTyped] = useState<string | null>(null);
  return (
    <Field
      small
      className="address"
      autoFocus={!url}
      value={typed ?? url}
      placeholder={t.addressPlaceholder()}
      aria-label={t.addressPlaceholder()}
      spellCheck={false}
      autoCorrect="off"
      autoCapitalize="off"
      onFocus={(e) => e.currentTarget.select()}
      onChange={(e) => setTyped(e.target.value)}
      onBlur={() => setTyped(null)}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Escape") e.currentTarget.blur();
        if (e.key !== "Enter" || !e.currentTarget.value.trim()) return;
        e.preventDefault();
        act(Versta.browse("go", 0, e.currentTarget.value));
        e.currentTarget.blur();
      }}
    />
  );
}

/**
 * Room is where the app's own page goes: it tells Go where that is, and to
 * hide the page while a menu or a sheet is over it, as the page is above
 * all that is drawn here.
 */
function Room() {
  const room = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = room.current!;
    const win = el.closest(".win")!;
    let sent = "";
    let frame = 0;
    let moved = 0;
    const place = () => {
      const w = win.getBoundingClientRect();
      const r = el.getBoundingClientRect();
      const covered = !!el.closest("[data-leaving]") || [...document.querySelectorAll(".scrim:not([hidden]), .pop:not([hidden]):not([role=status]), .m-sheet:not([hidden])")].some((o) => {
        const q = o.getBoundingClientRect();
        return q.width > 0 && q.left < r.right && q.right > r.left && q.top < r.bottom && q.bottom > r.top;
      });
      const at: [number, number, number, number] = covered ? [0, 0, 0, 0] : [(r.left - w.left) / w.width, (r.top - w.top) / w.height, r.width / w.width, r.height / w.height];
      const now = at.map((n) => n.toFixed(5)).join();
      if (now === sent) return false;
      sent = now;
      void Versta.placeBrowser(...at);
      return true;
    };
    // Follow it until it rests, as while the panel slides in.
    const follow = () => {
      moved = performance.now();
      if (frame) return;
      const tick = () => {
        if (place()) moved = performance.now();
        frame = performance.now() - moved < 200 ? requestAnimationFrame(tick) : 0;
      };
      frame = requestAnimationFrame(tick);
    };
    const size = new ResizeObserver(follow);
    size.observe(el);
    size.observe(win);
    // Menus and sheets come into the window, or are shown again in it.
    const over = new MutationObserver((all) => {
      if (all.some((m) => m.type === "attributes" || [...m.addedNodes, ...m.removedNodes].some((n) => n instanceof Element && (n.matches(".pop, .scrim, .m-sheet") || n.querySelector(".pop, .scrim, .m-sheet"))))) follow();
    });
    over.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["hidden", "data-leaving"] });
    follow();
    return () => {
      size.disconnect();
      over.disconnect();
      cancelAnimationFrame(frame);
      void Versta.placeBrowser(0, 0, 0, 0);
    };
  }, []);
  return <div className="bframe room" ref={room} />;
}
