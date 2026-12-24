import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArrowLeft, ArrowRight, Ellipsis, ExternalLink, Globe, PencilLine, Plus, RotateCw, Search } from "lucide-react";
import { act } from "../actions";
import { useComposerActions } from "../composerActions";
import { PanelContent, useDismiss, useView } from "../hooks";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { Field, IconButton, Menu, MenuItem, TabTrack, usePresence } from "@versta/ui";
import { Versta, type BrowserPane } from "../mygo";

const blank = "about:blank";

/**
 * BrowserTab shows sites beside the session, with a tab bar after Safari's:
 * the tab in front is also the address. Go keeps the tabs. The app lays a
 * page of its own over the room left here; without one (a web preview) it
 * is a frame.
 */
export function BrowserTab() {
  const b = useContext(PanelContent)?.inspector?.browser;
  const [reloads, setReloads] = useState(0);
  const session = useView((s) => s.current?.id);
  const composer = useComposerActions(session);
  if (!b) return null;
  const empty = !b.url || b.url === blank;
  const step = (how: string) => act(Versta.stepBrowser(how));
  return (
    <div className="btab">
      <div className="tab-tools">
        {b.back && <IconButton title={t.back()} onClick={() => step("back")}><ArrowLeft /></IconButton>}
        {b.forward && <IconButton title={t.forward()} onClick={() => step("forward")}><ArrowRight /></IconButton>}
        <Tabs b={b} onReload={() => b.native ? step(b.loading ? "stop" : "reload") : setReloads(reloads + 1)} />
        <IconButton title={t.newTab() + " ⌘T"} onClick={() => act(Versta.browse("new", 0, ""))}><Plus /></IconButton>
        {b.native && session && (
          <IconButton title={t.markPage()} disabled={empty || !!b.err} aria-pressed={!!b.marking} onClick={() => act(b.marking
            ? Versta.stopMarking()
            : Versta.markPage(session).then((text) => { if (text) composer()?.appendSelection(text); }))}><PencilLine /></IconButton>
        )}
        <IconButton title={t.openOutside()} disabled={empty} onClick={() => act(Versta.openOutside(b.url))}><ExternalLink /></IconButton>
        <More native={!!b.native} />
      </div>
      {empty ? null
        : b.err ? <div className="browser-error" role="alert">
            <Globe aria-hidden />
            <strong>{t.pageFailed()}</strong>
            <span>{b.err}</span>
          </div>
        : b.native ? <Room />
        : <iframe key={`${b.tab}:${b.url}:${reloads}`} className="bframe" src={b.url} title={b.url} allow="local-network; loopback-network; clipboard-write" />}
    </div>
  );
}

/**
 * More is what is done to the browser rather than to a page. Over the app's
 * own page the menu is the system's, as one drawn here would be under it.
 */
function More({ native }: { native: boolean }) {
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const pick = (f: () => void) => () => { setOpen(false); f(); };
  return (
    <span className="more-menu" onPointerDown={(e) => e.stopPropagation()}>
      <IconButton title={t.moreBrowser()} aria-haspopup="menu" aria-expanded={open} onClick={(e) => {
        if (!native) return setOpen(!open);
        const r = e.currentTarget.getBoundingClientRect();
        const w = e.currentTarget.closest(".win")!.getBoundingClientRect();
        act(Versta.browserMenu((r.left - w.left) / w.width, (r.bottom + 6 - w.top) / w.height));
      }}><Ellipsis /></IconButton>
      {menu.shown && (
        <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden}>
          <MenuItem onClick={pick(() => act(Versta.runPalette("c:settings/browser")))}>{t.browserSettings()}…</MenuItem>
        </Menu>
      )}
    </span>
  );
}

/** Tabs are the open sites: the one in front shows whose it is, and takes an address when clicked. */
function Tabs({ b, onReload }: { b: BrowserPane; onReload: () => void }) {
  const front = b.tabs[b.tab];
  const id = front?.id ?? 0;
  const unset = !front || front.url === blank;
  // The tab whose address is being typed; an empty one asks for it at once.
  const [editing, setEditing] = useState<number | null>(null);
  useEffect(() => setEditing(unset ? id : null), [id, unset]);
  const at = (id: number) => b.tabs.findIndex((x) => x.id === id);
  return (
    <TabTrack
      tabs={b.tabs.map((x) => ({
        id: x.id,
        name: x.id === id ? x.site || t.addressPlaceholder() : x.title,
        tip: x.url === blank ? x.title : `${x.title}\n${x.url}`,
      }))}
      active={id}
      onSelect={(id) => act(Versta.browse("select", at(id), ""))}
      onClose={(id) => act(Versta.browse("close", at(id), ""))}
      onCurrent={() => setEditing(id)}
      closeTitle={t.closeTab()}
      end={!unset && (
        <button className="re" title={b.loading ? t.stop() : t.reload()} onClick={onReload}>
          {b.loading ? <span className="spin" /> : <RotateCw />}
        </button>
      )}
    >
      {editing === id && <Address key={id} url={unset ? "" : front.url} onDone={() => setEditing(null)} />}
    </TabTrack>
  );
}

/** Address takes an address or a search for the tab in front, over it. */
function Address({ url, onDone }: { url: string; onDone: () => void }) {
  const field = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => { field.current?.focus(); field.current?.select(); }, []);
  return (
    <label className="where">
      <Search aria-hidden />
      <Field
        ref={field}
        defaultValue={url}
        placeholder={t.addressPlaceholder()}
        aria-label={t.addressPlaceholder()}
        spellCheck={false}
        autoCorrect="off"
        autoCapitalize="off"
        onBlur={onDone}
        onKeyDown={(e) => {
          if (composing(e.nativeEvent)) return;
          if (e.key === "Escape") e.currentTarget.blur();
          if (e.key !== "Enter" || !e.currentTarget.value.trim()) return;
          e.preventDefault();
          act(Versta.browse("go", 0, e.currentTarget.value));
          e.currentTarget.blur();
        }}
      />
    </label>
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
