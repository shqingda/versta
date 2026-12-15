import { Code } from "./Code";
import { useContext, useLayoutEffect, useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronUp, History, Settings2, Plus, Search, X } from "lucide-react";
import { PanelContent, useView } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";
import { Versta } from "../mygo";
import { messages as t } from "../locales";
import { Button, Field, IconButton, Sheet, TabTrack } from "@versta/ui";
import { FormBones } from "./Bones";
import { terminalFont } from "../fonts";
import { isMyGo } from "mygo-runtime";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { SearchAddon } from "@xterm/addon-search";
import "@xterm/xterm/css/xterm.css";

const action = (op: string, id = "") => act(Versta.terminalAction(op, id));

export function TerminalTab() {
  const pane = useContext(PanelContent)?.inspector?.terminal;
  const [finding, setFinding] = useState(false);
  const cwd = useView(s => s.current?.cwd);
  useEffect(() => { if (cwd) action("open"); }, [cwd]);
  if (!pane?.active) return <FormBones />;
  return (
    <div className="ttab">
      <div className="tab-tools">
        <TabTrack tabs={pane.tabs} active={pane.active} closeTitle={t.closeTerminal()}
          onSelect={id => action("select", id)} onClose={id => action("close", id)}
          onCurrent={() => { if (pane.history) action("select", pane.active); }} />
        <IconButton title={t.newTerminal()} onClick={() => action("new")}><Plus /></IconButton>
        <IconButton title={t.terminalSettings()} onClick={() => act(Versta.runPalette("c:settings/terminal"))}><Settings2 /></IconButton>
        <IconButton title={t.commandHistory()} aria-pressed={!!pane.history} onClick={() => action("history")}><History /></IconButton>
        <IconButton disabled={!!pane.history} title={t.findInTerminal()} onClick={() => setFinding(!finding)}><Search /></IconButton>
      </div>
      {pane.history ? <CommandHistory /> : pane.error ? <p className="fnote bad">{pane.error}</p> : !pane.ready ? <FormBones /> : <Screen key={pane.active} id={pane.active} finding={finding} setFinding={setFinding} />}
      {pane.confirm && (
        <Sheet onDismiss={() => action("cancel")} role="alertdialog" aria-label={t.terminateTitle()}>
          <h3>{t.terminateTitle()}</h3>
          <p>{t.terminateBodyAny()}</p>
          <div className="sbtns">
            <Button autoFocus onClick={() => action("cancel")}>{t.cancel()}</Button>
            <Button danger onClick={() => action("confirm", pane.confirm)}>{t.terminate()}</Button>
          </div>
        </Sheet>
      )}
    </div>
  );
}

function Screen({ id, finding, setFinding }: { id: string; finding: boolean; setFinding: (open: boolean) => void }) {
  const style = useContext(PanelContent)?.inspector?.terminal?.style;
  const look = useRef(style);
  look.current = style;
  const apply = useRef<() => void>(() => {});
  const host = useRef<HTMLDivElement>(null);
  const search = useRef<SearchAddon | null>(null);
  const field = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    const root = host.current!;
    const term = new Terminal({ scrollback: look.current?.scrollback ?? 5000, minimumContrastRatio: 4.5 });
    const fit = new FitAddon();
    term.loadAddon(fit);
    const addon = new SearchAddon();
    term.loadAddon(addon);
    search.current = addon;
    term.open(root);
    // 只有面板实际尺寸改变才通知 PTY。回放时 xterm 的临时列宽不能反过来调整 shell。
    // 面板展开、切换页签时有过渡动画，ResizeObserver 会报出一串中间宽度；每个都
    // 发给 PTY 的话，shell 会按每个宽度重画一次多行提示符，留下残片。所以 PTY
    // 只在尺寸稳定 150ms 后收到一次，过渡中的极小尺寸直接忽略。
    let cols = 0, rows = 0, sent = "";
    let writing = false;
    let settle = 0, fallback = 0;
    // live：历史已回放完。此后宽度变化时 xterm 先保持旧宽度，等 shell 按新尺寸重画的
    // 输出到了，按旧宽度写完再改宽度：zsh 的“上移擦除”要落在旧排版上，否则多行提示符
    // 被先行折行后会留下残片。shell 一直没输出则 400ms 后直接改宽度。
    let live = false;
    const fitPanel = () => {
      if (!root.clientWidth || !root.clientHeight) return;
      const size = fit.proposeDimensions();
      if (!size || size.cols < 20 || size.rows < 3 || (cols === size.cols && rows === size.rows)) return;
      cols = size.cols;
      rows = size.rows;
      if (!writing && !live) term.resize(cols, rows);
      clearTimeout(settle);
      const send = () => {
        const key = `${cols}x${rows}`;
        if (key === sent) return;
        sent = key;
        act(Versta.terminalResize(id, cols, rows));
        clearTimeout(fallback);
        fallback = window.setTimeout(() => {
          if (!writing && (term.cols !== cols || term.rows !== rows)) term.resize(cols, rows);
        }, 400);
      };
      // 第一次立刻发：新 shell 赶在画第一个提示符之前拿到面板尺寸，历史里就不会
      // 先有一个按默认宽度画、再被重画留下的残片。之后的过渡尺寸合并 60ms 再发。
      if (!sent) send();
      else settle = window.setTimeout(send, 60);
    };
    const refresh = () => {
      const css = getComputedStyle(root);
      // A variable may hold a pair for light and dark, which only using it settles.
      const probe = root.appendChild(document.createElement("i"));
      const color = (name: string, alpha?: number) => {
        probe.style.color = `var(--term-${name})`;
        const c = getComputedStyle(probe).color;
        return alpha ? c.replace("rgb(", "rgba(").replace(")", `, ${alpha})`) : c;
      };
      const cursor = root.dataset.cursor;
      term.options = {
        cursorBlink: root.dataset.blink === "true",
        cursorStyle: cursor === "bar" || cursor === "underline" ? cursor : "block",
        fontSize: parseFloat(css.fontSize), fontFamily: css.fontFamily,
        theme: {
          background: css.backgroundColor, foreground: css.color,
          cursor: color("cursor"), cursorAccent: css.backgroundColor,
          selectionBackground: color("blue", .33),
          black: color("black"), red: color("red"), green: color("green"), yellow: color("yellow"),
          blue: color("blue"), magenta: color("magenta"), cyan: color("cyan"), white: color("white"),
          brightBlack: color("dim"), brightRed: color("red"), brightGreen: color("green"), brightYellow: color("yellow"),
          brightBlue: color("blue"), brightMagenta: color("magenta"), brightCyan: color("cyan"), brightWhite: color("white"),
        },
        lineHeight: (look.current?.lineHeight ?? 115) / 100,
        macOptionIsMeta: !!look.current?.optionMeta,
      };
      probe.remove();
      fitPanel();
    };
    apply.current = refresh;
    const observer = new ResizeObserver(fitPanel);
    const theme = new MutationObserver(refresh);
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    observer.observe(root);
    const media = matchMedia("(prefers-color-scheme: dark)");
    media.addEventListener("change", refresh);
    refresh();
    if (!finding) term.focus();
    let closed = false;
    let offset = 0;
    let writes = Promise.resolve();
    // Copying needs the press that selected.
    const copy = () => {
      const text = look.current?.copyOnSelect && term.getSelection();
      if (text) void navigator.clipboard.writeText(text).catch(() => {});
    };
    root.addEventListener("mouseup", copy);
    term.onData(text => {
      writes = writes.then(() => Versta.terminalInput(id,text)).catch(() => {});
    });
    term.attachCustomKeyEventHandler(e => {
      if (e.metaKey && !e.ctrlKey && !e.altKey) {
        const k = e.key.toLowerCase();
        if (k === "f") {
          e.preventDefault();
          setFinding(true);
          return false;
        }
        if (k === "w" || k === "t" || (!e.shiftKey && k === "z")) {
          return false;
        }
      }
      return true;
    });
    // 打开或切回终端时会从头回放历史，历史里每段输出按当时的列宽写入，xterm 要
    // 跟着来回改列宽，行数会忽多忽少地闪。回放期间画面先藏起来，追上最新输出
    // （后台说后面没有现成数据）再显示。
    root.style.visibility = "hidden";
    const reveal = () => { root.style.visibility = ""; live = true; };
    async function read() {
      while (!closed) {
        const out = await Versta.terminalRead(id, offset);
        if (closed) return;
        offset = out.offset;
        if (!out.data && !out.more) reveal();
        if (out.data) {
          // zsh 先用空格填满一行，再回车擦除行尾标记。按更窄的列宽回放会把标记留在上一行。
          writing = true;
          if (!live && out.cols && out.cols !== term.cols) term.resize(out.cols, term.rows);
          const bytes = Uint8Array.from(atob(out.data), c => c.charCodeAt(0));
          await new Promise<void>(done => term.write(bytes, done));
          if (closed) return;
          writing = false;
          // 只有 PTY 已是本窗口的列宽才改回来。另一个窗口占着终端（或尺寸还没生效）时
          // 保持 PTY 的列宽，否则每段输出都要按两种列宽各折行一次，画面忽多忽少地闪。
          if (cols && (!out.cols || out.cols === cols) && (term.cols !== cols || term.rows !== rows)) term.resize(cols, rows);
          if (!out.more) reveal();
        }
        if (out.exited) {
          term.options.disableStdin = true;
          term.writeln("\r\n[" + t.terminalExited() + "]");
          return;
        }
      }
    }
    if (import.meta.env.DEV && !isMyGo()) { reveal(); term.write("calc % echo hello\r\nhello\r\ncalc % "); }
    else void read().catch(() => { reveal(); if (!closed) term.writeln(t.terminalFailed()); });
    return () => {
      closed = true;
      root.removeEventListener("mouseup", copy);
      media.removeEventListener("change", refresh);
      observer.disconnect();
      clearTimeout(settle);
      clearTimeout(fallback);
      theme.disconnect();
      term.dispose();
    };
  }, [id]);
  useLayoutEffect(() => apply.current(), [style]);
  const step = (by: number) => {
    const query = field.current?.value ?? "";
    if (by < 0) search.current?.findPrevious(query);
    else search.current?.findNext(query);
  };
  const close = () => {
    setFinding(false);
    host.current?.querySelector("textarea")?.focus();
  };
  return (
    <>
      {finding && (
        <div className="file-find" role="search" onKeyDown={e => { if (e.key === "Escape" && !composing(e.nativeEvent)) close(); }}>
          <span className="query">
            <Field ref={field} autoFocus placeholder={t.findInTerminal()} aria-label={t.findInTerminal()} spellCheck={false}
              onChange={e => search.current?.findNext(e.target.value, { incremental: true })}
              onKeyDown={e => { if (e.key === "Enter" && !composing(e.nativeEvent)) step(e.shiftKey ? -1 : 1); }} />
          </span>
          <span className="steps">
            <IconButton title={t.findPrevious() + " ⇧↩"} onClick={() => step(-1)}><ChevronUp /></IconButton>
            <IconButton title={t.findNext() + " ↩"} onClick={() => step(1)}><ChevronDown /></IconButton>
            <IconButton title={t.closeFind() + " esc"} onClick={close}><X /></IconButton>
          </span>
        </div>
      )}
      <div className="terminal-screen" ref={host} data-terminal={style?.theme ?? "versta"}
        data-cursor={style?.cursor} data-blink={style?.blink}
        style={{ fontFamily: terminalFont(style?.font ?? "Menlo"), fontSize: style?.size ?? 13 }} />
    </>
  );
}

function CommandHistory() {
  const term = useContext(PanelContent)?.inspector?.terminal?.history;
  const sessionId = useView((s) => s.current?.id) ?? "";
  const [cmd, setCmd] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const runs = term?.runs.length ?? 0;
  const last = term?.runs[runs - 1]?.output;
  useLayoutEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [runs, last]);
  if (!term) return null;
  return (
    <div className="ttab">
      <div className="tout">
        {runs === 0 && <div className="sbempty">{t.noRuns()}</div>}
        {term.runs.map((r) => (
          <div key={r.id} className={`trun ${r.failed ? "bad" : ""}`}>
            <div className="tcmd">
              <span className="pr">{r.mine ? "$" : "›"}</span>
              <span className="grow">
                <Code text={r.command} toks={r.commandToks} />
              </span>
              {r.running ? <span className="spin" /> : !r.mine && <span className="l2">{t.agentRan()}</span>}
            </div>
            {r.output && (
              <pre>
                {r.outputToks?.length
                  ? r.output.split("\n").map((line, i, arr) => (
                      <span key={i}>
                        <Code text={line} toks={r.outputToks?.[i]} />
                        {i + 1 < arr.length ? "\n" : ""}
                      </span>
                    ))
                  : r.output}
              </pre>
            )}
          </div>
        ))}
        <div ref={end} />
      </div>
      <form
        className="tin"
        onSubmit={(e) => {
          e.preventDefault();
          if (!cmd.trim() || !term.canRun) return;
          act(Versta.runShell(sessionId, cmd));
          setCmd("");
        }}
      >
        <span className="pr">$</span>
        <input className="mono" value={cmd} onChange={(e) => setCmd(e.target.value)} placeholder={t.runPlaceholder()} disabled={!term.canRun} aria-label={t.runPlaceholder()} spellCheck={false} />
      </form>
    </div>
  );
}
