import { useContext, useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, ExternalLink, Plus, RotateCw, X } from "lucide-react";
import { act } from "../actions";
import { PanelContent } from "../hooks";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { Versta } from "../mygo";
import { Field, IconButton } from "./UI";

const blank = "about:blank";

/**
 * BrowserTab shows sites beside the session. Go keeps the tabs; the tab in
 * front is the address field. The app lays a page of its own over the room
 * left here. Without one (a web preview) it is a frame.
 */
export function BrowserTab() {
  const b = useContext(PanelContent)?.inspector?.browser;
  const [reloads, setReloads] = useState(0);
  if (!b) return null;
  const empty = !b.url || b.url === blank;
  const step = (how: string) => act(Versta.stepBrowser(how));
  return (
    <div className="btab">
      <div className="web-tools">
        {(b.back || b.forward) && (
          <>
            <IconButton title={t.back()} disabled={!b.back} onClick={() => step("back")}><ChevronLeft /></IconButton>
            <IconButton title={t.forward()} disabled={!b.forward} onClick={() => step("forward")}><ChevronRight /></IconButton>
          </>
        )}
        <div className="btabs">
          {b.tabs.map((x, i) => i === b.tab ? null : (
            <span key={i} className="bt" style={{ order: i }}>
              <button className="ell" title={x.url === blank ? x.title : x.url} onClick={() => act(Versta.browse("select", i, ""))}>{x.title}</button>
              <button className="x" title={t.closeTab()} onClick={() => act(Versta.browse("close", i, ""))}><X /></button>
            </span>
          ))}
          <span className="here" style={{ order: b.tab }}>
            <Address key={`${b.tab}:${b.tabs.length}`} url={empty ? "" : b.url} title={b.tabs[b.tab]?.title ?? ""} />
            {!empty && (
              <button className="x" title={b.loading ? t.stop() : t.reload()} onClick={() => b.native ? step(b.loading ? "stop" : "reload") : setReloads(reloads + 1)}>
                {b.loading ? <span className="spin" /> : <RotateCw />}
              </button>
            )}
            {!!b.tabs.length && <button className="x" title={t.closeTab()} onClick={() => act(Versta.browse("close", b.tab, ""))}><X /></button>}
          </span>
        </div>
        <IconButton title={t.newTab()} onClick={() => act(Versta.browse("new", 0, ""))}><Plus /></IconButton>
        <IconButton title={t.openOutside()} disabled={empty} onClick={() => act(Versta.openLink(b.url))}><ExternalLink /></IconButton>
      </div>
      {empty ? <div className="sbempty">{t.browserEmpty()}</div>
        : b.err ? <div className="sbempty" role="alert">{t.pageFailed()}<br />{b.err}</div>
        : b.native ? <Room />
        : <iframe key={`${b.tab}:${b.url}:${reloads}`} className="bframe" src={b.url} title={b.url} allow="local-network; loopback-network; clipboard-write" />}
    </div>
  );
}

/** Address shows the tab's title, and its address to change while it has the keyboard. */
function Address({ url, title }: { url: string; title: string }) {
  const [typed, setTyped] = useState<string | null>(null);
  return (
    <Field
      value={typed ?? (url && title)}
      title={url}
      autoFocus={!url}
      placeholder={t.addressPlaceholder()}
      aria-label={t.addressPlaceholder()}
      spellCheck={false}
      autoCorrect="off"
      autoCapitalize="off"
      onChange={(e) => setTyped(e.target.value)}
      onFocus={(e) => {
        const el = e.currentTarget;
        setTyped(url);
        requestAnimationFrame(() => el.select());
      }}
      onBlur={() => setTyped(null)}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Escape") e.currentTarget.blur();
        if (e.key !== "Enter" || !typed?.trim()) return;
        e.preventDefault();
        act(Versta.browse("go", 0, typed));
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
    let still = 0;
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
      still = 0;
      if (frame) return;
      const tick = () => {
        still = place() ? 0 : still + 1;
        frame = still < 12 ? requestAnimationFrame(tick) : 0;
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
