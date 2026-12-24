// How an agent reads and uses a page. It runs in a world of its own, apart
// from the page's scripts, when the document starts. Go calls verstaPage.
(() => {
  const maxText = 14000;
  let refs = [], changed = performance.now();
  new MutationObserver(() => { changed = performance.now(); }).observe(document, { subtree: true, childList: true, attributes: true, characterData: true });

  const roles = new Set(["button", "link", "tab", "checkbox", "radio", "switch", "menuitem", "menuitemcheckbox", "menuitemradio", "option", "combobox", "slider", "textbox", "searchbox", "spinbutton", "treeitem"]);
  const line = s => (s || "").replace(/\s+/g, " ").trim();
  const cut = (s, n = 160) => s.length > n ? s.slice(0, n) + "…" : s;
  const seen = el => el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
  const ticks = el => el instanceof HTMLInputElement && (el.type === "checkbox" || el.type === "radio");

  function control(el) {
    if (el.matches("a[href], button, select, textarea, summary, input:not([type=hidden])")) return true;
    if (roles.has(el.getAttribute("role"))) return true;
    if (el.isContentEditable && !el.parentElement?.isContentEditable) return true;
    return el.hasAttribute("onclick") || el.hasAttribute("tabindex") && el.tabIndex >= 0 && !el.querySelector("a, button, input, select, textarea");
  }
  function name(el) {
    const by = (el.getAttribute("aria-labelledby") || "").split(/\s+/).map(id => id && document.getElementById(id)?.textContent).join(" ");
    return cut(line(by) || line(el.getAttribute("aria-label")) || line([...(el.labels || [])].map(l => l.innerText).join(" ")) ||
      (el.matches("input[type=submit], input[type=button], input[type=reset]") ? el.value : "") ||
      (el.matches("input, select, textarea") ? "" : line(el.innerText) || line([...el.querySelectorAll("img[alt], svg title")].map(x => x.alt || x.textContent).join(" "))) ||
      line(el.getAttribute("placeholder")) || line(el.title));
  }
  function kind(el) {
    const role = el.getAttribute("role");
    if (role) return role;
    if (el instanceof HTMLInputElement) return { checkbox: "checkbox", radio: "radio", submit: "button", button: "button", reset: "button", range: "slider" }[el.type] || (el.type === "text" ? "field" : el.type + " field");
    return { A: "link", BUTTON: "button", SELECT: "select", TEXTAREA: "field", SUMMARY: "summary" }[el.tagName] || (el.isContentEditable ? "field" : "clickable");
  }
  function describe(el) {
    const says = [], aria = n => el.getAttribute("aria-" + n);
    if (ticks(el) ? el.checked : aria("checked") === "true") says.push("checked");
    if (aria("selected") === "true") says.push("selected");
    if (aria("pressed") === "true") says.push("pressed");
    if (aria("expanded") || el.tagName === "SUMMARY") says.push((aria("expanded") || String(el.parentElement?.open)) === "true" ? "expanded" : "collapsed");
    if (el.disabled || aria("disabled") === "true") says.push("disabled");
    if (el.required) says.push("required");
    if (el === document.activeElement) says.push("focused");
    if (el.validity && !el.validity.valid && el.value && !ticks(el)) says.push("invalid: " + el.validationMessage);
    let value = "";
    if (el.tagName === "SELECT") value = ` = ${JSON.stringify(line(el.selectedOptions[0]?.textContent))} of ${cut([...el.options].map(o => line(o.textContent)).join(" | "), 300)}`;
    else if (el.type === "password") value = el.value ? " = (filled)" : "";
    else if (!ticks(el) && el.matches("input:not([type=submit]):not([type=button]):not([type=reset]), textarea")) value = " = " + JSON.stringify(cut(el.value, 200));
    return `[${refs.push(el)}] ${kind(el)} ${JSON.stringify(name(el))}${value}${says.length ? ` (${says.join(", ")})` : ""}`;
  }

  function read() {
    refs = [];
    const out = [];
    let text = "";
    const flush = () => { const t = line(text); if (t) out.push(t); text = ""; };
    const visit = node => {
      if (node.nodeType === Node.TEXT_NODE) { text += node.data; return; }
      if (!(node instanceof Element)) return;
      if (/^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE|HEAD)$/.test(node.tagName)) return;
      // A box or dot is often hidden under a label that is drawn for it.
      if (node.tagName === "LABEL" && node.control && ticks(node.control) && seen(node)) { flush(); if (!refs.includes(node.control)) out.push(describe(node.control)); return; }
      if (getComputedStyle(node).display === "contents") { for (const c of (node.shadowRoot || node).childNodes) visit(c); return; }
      if (!seen(node)) return;
      if (control(node)) { if (!refs.includes(node)) { flush(); out.push(describe(node)); } return; }
      if (node.tagName === "IMG") { text += ` (image ${JSON.stringify(cut(line(node.alt)))}${node.complete && !node.naturalWidth ? ", broken" : ""}) `; return; }
      if (/^(CANVAS|VIDEO|IFRAME)$/.test(node.tagName)) { text += ` (${node.tagName.toLowerCase()}) `; return; }
      if (node.tagName === "SVG" || node.tagName === "svg") { const t = line(node.getAttribute("aria-label") || node.querySelector("title")?.textContent); if (t) text += ` (image ${JSON.stringify(t)}) `; return; }
      if (node.tagName === "BR") { flush(); return; }
      const inline = getComputedStyle(node).display.startsWith("inline");
      const cell = /^T[DH]$/.test(node.tagName);
      if (!inline && !cell) flush();
      const heading = node.tagName.match(/^H([1-6])$/);
      if (heading) text += "#".repeat(+heading[1]) + " ";
      if (node.tagName === "DIALOG" || node.getAttribute("role") === "dialog") out.push("(dialog)");
      for (const c of (node.shadowRoot || node).childNodes) visit(c);
      if (cell) text += " | "; else if (!inline) flush();
    };
    if (document.body) visit(document.body);
    flush();
    const all = out.join("\n"), root = document.documentElement;
    const wide = root.scrollWidth - root.clientWidth;
    return {
      title: document.title, url: location.href, text: all.length > maxText ? all.slice(0, maxText) + "\n… (cut)" : all,
      width: innerWidth, height: innerHeight, scroll: Math.round(scrollY), full: root.scrollHeight, wide: wide > 1 ? wide : 0,
      status: performance.getEntriesByType("navigation")[0]?.responseStatus || 0,
    };
  }

  const fail = error => ({ error });
  const label = el => el ? el.tagName.toLowerCase() + (el.id ? "#" + el.id : el.classList.length ? "." + el.classList[0] : "") + (line(el.innerText) ? " " + JSON.stringify(cut(line(el.innerText), 60)) : "") : "nothing";
  const off = el => el.disabled || el.getAttribute("aria-disabled") === "true";
  function find(ref) {
    const el = refs[ref - 1];
    if (!el) return [null, fail(`There is no [${ref}] on the page. Use read for the numbers it has now.`)];
    if (!el.isConnected) return [null, fail(`[${ref}] is gone from the page. Use read for the numbers it has now.`)];
    if (off(el)) return [null, fail(`[${ref}] is disabled.`)];
    return [el];
  }
  /** spot is where a click on el lands, scrolled into view, or what is in its way. */
  function spot(el) {
    el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
    const r = [...el.getClientRects()].find(r => r.width > 0 && r.height > 0);
    if (!r) return { blocked: "it has no size" };
    const x = r.left + r.width / 2, y = r.top + r.height / 2;
    let hit = document.elementFromPoint(x, y);
    while (hit?.shadowRoot && hit !== el) { const in_ = hit.shadowRoot.elementFromPoint(x, y); if (!in_ || in_ === hit) break; hit = in_; }
    if (hit && (el.contains(hit) || hit.contains(el) && hit.tagName === "LABEL" || el.getRootNode() !== document && el.getRootNode().host?.contains(hit))) return { x, y, at: hit };
    return { blocked: hit ? "it is covered by " + label(hit) : "it is outside the window" };
  }
  function click(ref) {
    const [el, err] = find(ref);
    if (err) return err;
    let to = el, where = spot(el);
    if (where.blocked && el.labels) for (const l of el.labels) { const w = spot(l); if (!w.blocked) { to = l; where = w; break; } }
    if (where.blocked) return fail(`[${ref}] cannot be clicked: ${where.blocked}. The user could not either.`);
    const at = where.at, init = { bubbles: true, cancelable: true, composed: true, view: window, clientX: where.x, clientY: where.y, button: 0, detail: 1 };
    const pointer = { ...init, pointerId: 1, pointerType: "mouse", isPrimary: true };
    at.dispatchEvent(new PointerEvent("pointerover", pointer)); at.dispatchEvent(new MouseEvent("mouseover", init));
    at.dispatchEvent(new PointerEvent("pointerdown", { ...pointer, buttons: 1 }));
    if (at.dispatchEvent(new MouseEvent("mousedown", { ...init, buttons: 1 }))) (el.focus ? el : at).focus?.({ preventScroll: true });
    at.dispatchEvent(new PointerEvent("pointerup", pointer)); at.dispatchEvent(new MouseEvent("mouseup", init));
    if (at.isConnected) at.dispatchEvent(new MouseEvent("click", init)); else if (to.isConnected) to.click();
    return {};
  }
  function type(ref, text) {
    const [el, err] = find(ref);
    if (err) return err;
    if (ticks(el)) return fail(`[${ref}] is a ${el.type}: use click.`);
    if (el.readOnly) return fail(`[${ref}] is read-only.`);
    el.scrollIntoView({ block: "center", behavior: "instant" });
    el.focus?.({ preventScroll: true });
    if (el instanceof HTMLSelectElement) {
      const want = line(text), o = [...el.options].find(o => line(o.textContent) === want || o.value === want) || [...el.options].find(o => want && line(o.textContent).includes(want));
      if (!o) return fail(`[${ref}] has no option ${JSON.stringify(text)}.`);
      if (o.disabled) return fail(`The option ${JSON.stringify(text)} is disabled.`);
      Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(el, o.value);
    } else if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value").set.call(el, text);
      if (text && !el.value) return fail(`A ${el.type} field does not take ${JSON.stringify(text)}.`);
    } else if (el.isContentEditable) {
      getSelection().selectAllChildren(el);
      document.execCommand("insertText", false, text);
      return {};
    } else return fail(`[${ref}] takes no text.`);
    el.dispatchEvent(new InputEvent("input", { bubbles: true, composed: true, inputType: "insertText", data: text }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    return {};
  }
  function press(said) {
    const parts = said === "+" ? ["+"] : said.split("+"), key = { Space: " ", Esc: "Escape", Return: "Enter" }[parts.at(-1)] || parts.at(-1);
    const mods = new Set(parts.slice(0, -1).map(m => m.toLowerCase()));
    const has = (...n) => n.some(m => mods.has(m));
    const at = document.activeElement || document.body;
    const code = key === " " ? "Space" : /^[a-z]$/i.test(key) ? "Key" + key.toUpperCase() : /^\d$/.test(key) ? "Digit" + key : key;
    const init = { key, code, bubbles: true, cancelable: true, composed: true, metaKey: has("meta", "cmd", "command"), ctrlKey: has("ctrl", "control"), altKey: has("alt", "option"), shiftKey: has("shift") };
    const go = at.dispatchEvent(new KeyboardEvent("keydown", init));
    if (go && !init.metaKey && !init.ctrlKey && !init.altKey) {
      const press = at.matches("button, a[href], summary");
      if (key === "Enter" && at instanceof HTMLInputElement && at.form) at.form.requestSubmit(at.form.querySelector("button:not([type]), [type=submit]") || undefined);
      else if (key === "Enter" && press) at.click();
      else if (key === "Escape") document.querySelector("dialog:modal")?.close();
      else if (key === "Tab") {
        const all = [...document.querySelectorAll("a[href], button, input, select, textarea, summary, [tabindex]")].filter(e => e.tabIndex >= 0 && !e.disabled && seen(e));
        all[(all.indexOf(at) + (init.shiftKey ? all.length - 1 : 1)) % all.length]?.focus();
      } else {
        const page = innerHeight * .9, by = { PageDown: page, PageUp: -page, Home: -1e9, End: 1e9 }[key];
        if (by) scrollBy({ top: by, behavior: "instant" });
      }
    }
    at.dispatchEvent(new KeyboardEvent("keyup", init));
    if (go && key === " " && at.matches("button, summary, input[type=checkbox], input[type=radio]")) at.click();
    return {};
  }

  globalThis.verstaPage = {
    still: () => performance.now() - changed,
    run: (what, ...args) => JSON.stringify({ read, click, type, press }[what](...args)),
  };
})();
