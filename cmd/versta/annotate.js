// The user's marks on a page, put into it in a world of its own (WKContentWorld):
// the page's scripts reach neither this nor what it says. Called with the
// words of its tools; what it tells the app is JSON.
(words) => {
  const say = (message) => webkit.messageHandlers.verstaMarks.postMessage(JSON.stringify(message));
  globalThis.verstaMarks?.end();
  const host = document.createElement("versta-marks");
  host.style.cssText = "all:initial;position:fixed;inset:0;width:100%;height:100%;max-width:none;max-height:none;margin:0;padding:0;border:0;background:none;overflow:visible;z-index:2147483647";
  const root = host.attachShadow({ mode: "closed" });
  const icon = (d) => `<svg viewBox="0 0 24 24" aria-hidden="true">${d}</svg>`;
  const tools = {
    pick: icon('<path d="M4.04 4.69a.5.5 0 0 1 .65-.65l16 6.5a.5.5 0 0 1-.06.95l-6.13 1.58a2 2 0 0 0-1.43 1.43l-1.58 6.13a.5.5 0 0 1-.95.06z"/>'),
    pen: icon('<path d="M21.17 6.81a1 1 0 0 0-3.98-3.98L3.84 16.17a2 2 0 0 0-.5.83l-1.32 4.35a.5.5 0 0 0 .62.62l4.35-1.32a2 2 0 0 0 .83-.5z"/>'),
    box: icon('<rect width="18" height="18" x="3" y="3" rx="2"/>'),
    text: icon('<path d="M12 4v16M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2M9 20h6"/>'),
  };
  root.innerHTML = `<style>
    :host { color-scheme: light dark }
    * { box-sizing: border-box }
    .sheet { position: absolute; inset: 0; touch-action: none; cursor: crosshair }
    .sheet[data-tool=pick] { cursor: default }
    svg.marks { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; pointer-events: none }
    .marks path, .marks rect { fill: none; stroke: #e5342b; stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round }
    .marks .picked { stroke: #2f6fed; stroke-width: 2; fill: #2f6fed1f }
    .hover { position: absolute; border: 2px solid #2f6fed; background: #2f6fed1f; border-radius: 3px; pointer-events: none }
    .n { position: absolute; translate: -50% -50%; min-width: 20px; height: 20px; padding: 0 5px; border-radius: 10px; background: #e5342b; color: #fff; font: 600 12px/20px -apple-system, sans-serif; text-align: center; pointer-events: none; box-shadow: 0 0 0 1.5px #fff }
    .n.picked { background: #2f6fed }
    .note { position: absolute; max-width: min(280px, 80vw); padding: 5px 9px; border-radius: 8px; background: #e5342b; color: #fff; font: 13px/1.4 -apple-system, sans-serif; white-space: pre-wrap; overflow-wrap: anywhere; pointer-events: none }
    input { position: absolute; width: min(240px, 80vw); height: 30px; padding: 0 9px; border: 2px solid #e5342b; border-radius: 8px; outline: 0; background: Canvas; color: CanvasText; font: 13px -apple-system, sans-serif }
    .bar { position: absolute; left: 50%; bottom: 16px; translate: -50% 0; display: flex; align-items: center; gap: 2px; max-width: calc(100% - 16px); padding: 5px; border-radius: 14px; background: light-dark(#fff, #2c2c2e); color: light-dark(#1d1d1f, #f2f2f4); box-shadow: 0 0 0 .5px light-dark(#0002, #fff3), 0 6px 24px #0004 }
    button { all: unset; box-sizing: border-box; display: grid; place-items: center; min-width: 32px; height: 32px; border-radius: 9px; font: 500 13px -apple-system, sans-serif; cursor: default }
    button:hover { background: light-dark(#0000000d, #ffffff1a) }
    button:focus-visible { outline: 2px solid #2f6fed }
    button[aria-pressed=true] { background: light-dark(#0000001a, #ffffff2e) }
    button:disabled { opacity: .35 }
    button.done { padding: 0 12px; white-space: nowrap; background: light-dark(#1d1d1f, #f2f2f4); color: light-dark(#fff, #1c1c1e) }
    button svg { width: 17px; height: 17px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round }
    hr { width: 1px; height: 18px; margin: 0 4px; border: 0; background: light-dark(#0002, #fff3) }
    [hidden] { display: none !important }
  </style><div class="sheet"></div><svg class="marks"></svg><div class="labels"></div><div class="hover" hidden></div><div class="bar" role="toolbar"></div>`;
  const $ = (q) => root.querySelector(q);
  const sheet = $(".sheet"), lines = $(".marks"), labels = $(".labels"), hover = $(".hover"), bar = $(".bar");
  const marks = [];
  let tool = "pick", drawing, field;

  const button = (html, title, run, className = "") => {
    const b = bar.appendChild(document.createElement("button"));
    b.innerHTML = html;
    b.title = title;
    b.setAttribute("aria-label", title);
    b.className = className;
    b.onclick = run;
    return b;
  };
  const picks = Object.fromEntries(Object.entries(tools).map(([id, svg]) => [id, button(svg, words[id], () => use(id))]));
  bar.append(document.createElement("hr"));
  const undo = button(icon('<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>'), words.undo, () => { marks.pop(); draw(); });
  button(icon('<path d="M18 6 6 18M6 6l12 12"/>'), words.close, () => { end(); say({ type: "cancel" }); });
  const done = button("", words.done, finish, "done");
  done.textContent = words.done;

  function use(id) {
    write();
    tool = id;
    sheet.dataset.tool = id;
    hover.hidden = true;
    for (const [k, b] of Object.entries(picks)) b.setAttribute("aria-pressed", k === id);
  }

  // Marks are kept where they are on the page, and drawn where that is in the window.
  const X = () => scrollX, Y = () => scrollY;
  function draw() {
    const svg = "http://www.w3.org/2000/svg";
    lines.replaceChildren();
    labels.replaceChildren();
    marks.concat(drawing ?? []).forEach((m, i) => {
      const x = m.x - X(), y = m.y - Y();
      if (m.kind === "pen") {
        const p = lines.appendChild(document.createElementNS(svg, "path"));
        p.setAttribute("d", "M" + m.points.map(([a, b]) => (a - X()) + " " + (b - Y())).join("L"));
      } else if (m.kind !== "text") {
        const r = lines.appendChild(document.createElementNS(svg, "rect"));
        for (const [k, v] of Object.entries({ x, y, width: m.w, height: m.h, rx: 4 })) r.setAttribute(k, v);
        if (m.kind === "pick") r.setAttribute("class", "picked");
      } else {
        const t = labels.appendChild(document.createElement("div"));
        t.className = "note";
        t.textContent = m.note;
        t.style.left = x + "px";
        t.style.top = y + "px";
      }
      const n = labels.appendChild(document.createElement("div"));
      n.className = m.kind === "pick" ? "n picked" : "n";
      n.textContent = i + 1;
      n.style.left = Math.min(Math.max(x, 12), innerWidth - 12) + "px";
      n.style.top = Math.max(y, 12) + "px";
    });
    undo.disabled = done.disabled = !marks.length;
  }

  /** at is the page's own element at a place in the window. */
  const at = (x, y) => document.elementsFromPoint(x, y).find((el) => el !== host) ?? document.documentElement;
  function name(el) {
    const parts = [];
    for (let e = el; e && e !== document.documentElement && parts.length < 3; e = e.parentElement) {
      if (e.id) { parts.unshift("#" + CSS.escape(e.id)); break; }
      let s = e.localName + [...e.classList].slice(0, 2).map((c) => "." + CSS.escape(c)).join("");
      const like = [...(e.parentElement?.children ?? [])].filter((o) => o.localName === e.localName);
      if (like.length > 1) s += `:nth-of-type(${like.indexOf(e) + 1})`;
      parts.unshift(s);
    }
    return parts.join(" > ") || el.localName;
  }
  const about = (el) => ({ selector: name(el), text: (el.innerText || el.getAttribute("alt") || el.getAttribute("aria-label") || "").slice(0, 200) });

  /** write keeps the note being typed. */
  function write() {
    if (!field) return;
    const { input, x, y } = field;
    field = undefined;
    const note = input.value.trim();
    input.remove();
    if (note) marks.push({ kind: "text", x, y, note: note.slice(0, 1000), ...about(at(x - X(), y - Y())) });
    draw();
  }

  function extend(m, e) {
    const x = e.clientX + X(), y = e.clientY + Y();
    if (m.kind === "pen") {
      const last = m.points.at(-1);
      if (x !== last[0] || y !== last[1]) m.points.push([x, y]);
    } else {
      const [x0, y0] = m.from;
      Object.assign(m, { x: Math.min(x, x0), y: Math.min(y, y0), w: Math.abs(x - x0), h: Math.abs(y - y0) });
    }
  }
  sheet.addEventListener("pointermove", (e) => {
    if (drawing) {
      extend(drawing, e);
      return draw();
    }
    hover.hidden = tool !== "pick";
    if (hover.hidden) return;
    const r = at(e.clientX, e.clientY).getBoundingClientRect();
    hover.style.cssText = `left:${r.left}px;top:${r.top}px;width:${r.width}px;height:${r.height}px`;
  });
  sheet.addEventListener("pointerleave", () => { hover.hidden = true; });
  sheet.addEventListener("pointerdown", (e) => {
    if (e.button) return;
    e.preventDefault();
    if (field) return write();
    if (marks.length >= 40) return;
    const x = e.clientX + X(), y = e.clientY + Y();
    if (tool === "pick") {
      const el = at(e.clientX, e.clientY), r = el.getBoundingClientRect();
      marks.push({ kind: "pick", x: r.left + X(), y: r.top + Y(), w: Math.round(r.width), h: Math.round(r.height), ...about(el) });
      return draw();
    }
    if (tool === "text") {
      const input = root.appendChild(document.createElement("input"));
      input.style.left = Math.max(0, Math.min(e.clientX, innerWidth - 250)) + "px";
      input.style.top = Math.max(0, Math.min(e.clientY, innerHeight - 40)) + "px";
      input.setAttribute("aria-label", words.text);
      field = { input, x, y };
      return requestAnimationFrame(() => input.focus());
    }
    sheet.setPointerCapture(e.pointerId);
    drawing = { kind: tool, x, y, w: 0, h: 0, from: [x, y], points: [[x, y]] };
  });
  const lift = (e) => {
    const m = drawing;
    drawing = undefined;
    if (!m) return;
    // WebKit can coalesce the last move of a quick drag. The release
    // position still belongs to the stroke, even if no move arrived.
    extend(m, e);
    if (m.kind === "pen") {
      const xs = m.points.map((p) => p[0]), ys = m.points.map((p) => p[1]);
      Object.assign(m, { x: Math.min(...xs), y: Math.min(...ys) });
      Object.assign(m, { w: Math.max(...xs) - m.x, h: Math.max(...ys) - m.y });
    }
    if (m.w > 4 || m.h > 4) {
      m.w = Math.round(m.w);
      m.h = Math.round(m.h);
      marks.push({ ...m, ...about(at(m.x + m.w / 2 - X(), m.y + m.h / 2 - Y())) });
    }
    draw();
  };
  sheet.addEventListener("pointerup", lift);
  sheet.addEventListener("pointercancel", () => { drawing = undefined; draw(); });

  const key = (e) => {
    if (e.isComposing || e.keyCode === 229) return;
    if (e.key === "Escape") {
      e.preventDefault();
      if (field) { field.input.remove(); field = undefined; }
      else if (drawing) drawing = undefined;
      else { end(); say({ type: "cancel" }); return; }
      draw();
    } else if (e.key === "Enter" && field) {
      e.preventDefault();
      write();
    } else if (e.key === "z" && e.metaKey && !field) {
      e.preventDefault();
      marks.pop();
      draw();
    }
    e.stopImmediatePropagation(); // not for the page
  };
  addEventListener("keydown", key, true);
  addEventListener("scroll", draw, true);
  addEventListener("resize", draw);

  function finish() {
    write();
    if (!marks.length) return;
    hover.hidden = true;
    bar.style.display = "none";
    const notes = marks.map(({ kind, selector, text, note, w, h }) => ({ kind, selector, text, note, w: w || 0, h: h || 0 }));
    // The picture is of what is on screen: without the tools, once that is drawn.
    requestAnimationFrame(() => requestAnimationFrame(() => say({ type: "done", notes })));
  }
  function end() {
    removeEventListener("keydown", key, true);
    removeEventListener("scroll", draw, true);
    removeEventListener("resize", draw);
    host.remove();
    globalThis.verstaMarks = undefined;
  }
  globalThis.verstaMarks = { end };
  document.documentElement.append(host);
  // Above the page's own dialogs too.
  host.popover = "manual";
  host.showPopover?.();
  use("pick");
  draw();
}
