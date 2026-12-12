import { Code } from "./Code";
import { useContext, useLayoutEffect, useEffect, useRef, useState } from "react";
import { History, Plus, Search, X } from "lucide-react";
import { PanelContent, useView } from "../hooks";
import { act } from "../actions";
import { Versta } from "../mygo";
import { messages as t } from "../locales";
import { Button, Field, IconButton, Sheet } from "./UI";
import { FormBones } from "./Bones";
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
      <div className="btabs">
        {pane.tabs.map(tab => (
          <span key={tab.id} className={`bt ${tab.id === pane.active ? "on" : ""}`}>
            <button className="ell" onClick={() => action("select", tab.id)}>{tab.name}</button>
            <button className="x" title={t.closeTerminal()} onClick={() => action("close", tab.id)}><X /></button>
          </span>
        ))}
        <IconButton title={t.newTerminal()} onClick={() => action("new")}><Plus /></IconButton>
        <span className="grow" />
        <IconButton title={t.commandHistory()} aria-pressed={!!pane.history} onClick={() => action("history")}><History /></IconButton>
        <IconButton disabled={!!pane.history} title={t.findInTerminal()} onClick={() => setFinding(!finding)}><Search /></IconButton>
      </div>
      {pane.history ? <CommandHistory /> : pane.error ? <p className="fnote bad">{pane.error}</p> : !pane.ready ? <FormBones /> : <Screen key={pane.active} id={pane.active} finding={finding} setFinding={setFinding} />}
      {pane.confirm && (
        <>
          <div className="scrim" onClick={() => action("cancel")} />
          <Sheet role="alertdialog" aria-label={t.terminateTitle()} onKeyDown={e => { if (e.key === "Escape") action("cancel"); }}>
            <h3>{t.terminateTitle()}</h3>
            <p>{t.terminateBodyAny()}</p>
            <div className="sbtns">
              <Button autoFocus onClick={() => action("cancel")}>{t.cancel()}</Button>
              <Button danger onClick={() => action("confirm", pane.confirm)}>{t.terminate()}</Button>
            </div>
          </Sheet>
        </>
      )}
    </div>
  );
}

function Screen({ id, finding, setFinding }: { id: string; finding: boolean; setFinding: (open: boolean) => void }) {
  const host = useRef<HTMLDivElement>(null);
  const search = useRef<SearchAddon | null>(null);
  useEffect(() => {
    const root = host.current!;
    const term = new Terminal({ cursorBlink: false, fontSize: 12, fontFamily: "Menlo, monospace", scrollback: 5000 });
    const fit = new FitAddon();
    term.loadAddon(fit);
    const addon = new SearchAddon();
    term.loadAddon(addon);
    search.current = addon;
    term.open(root);
    const refresh = () => {
      const css = getComputedStyle(root);
      term.options.theme = { background: css.backgroundColor, foreground: css.color, cursor: css.color, selectionBackground: css.getPropertyValue("--tint").trim() + "55" };
      if (root.clientWidth && root.clientHeight) fit.fit();
    };
    const observer = new ResizeObserver(refresh);
    observer.observe(root);
    const media = matchMedia("(prefers-color-scheme: dark)");
    media.addEventListener("change", refresh);
    term.onResize(({cols, rows}) => act(Versta.terminalResize(id,cols,rows)));
    refresh();
    if (!finding) term.focus();
    let closed = false;
    let offset = 0;
    let writes = Promise.resolve();
    term.onData(text => {
      writes = writes.then(() => Versta.terminalInput(id,text)).catch(() => {});
    });
    term.attachCustomKeyEventHandler(e => {
      if (e.metaKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        setFinding(true);
        return false;
      }
      return true;
    });
    async function read() {
      while (!closed) {
        const out = await Versta.terminalRead(id, offset);
        if (closed) return;
        offset = out.offset;
        if (out.data) await new Promise<void>(done => term.write(Uint8Array.from(atob(out.data), c => c.charCodeAt(0)), done));
        if (out.exited) {
          term.options.disableStdin = true;
          term.writeln("\r\n[" + t.terminalExited() + "]");
          return;
        }
      }
    }
    if (import.meta.env.DEV && !isMyGo()) term.write("calc % echo hello\r\nhello\r\ncalc % ");
    else void read().catch(() => { if (!closed) term.writeln(t.terminalFailed()); });
    return () => {
      closed = true;
      media.removeEventListener("change", refresh);
      observer.disconnect();
      term.dispose();
    };
  }, [id]);
  return (
    <>
      {finding && <div className="btabs">
        <Field autoFocus placeholder={t.findInTerminal()} onChange={e => search.current?.findNext(e.target.value, {incremental:true})} onKeyDown={e => {
          if (e.key === "Escape") { setFinding(false); host.current?.querySelector("textarea")?.focus(); }
          if (e.key === "Enter") {
            if (e.shiftKey) search.current?.findPrevious(e.currentTarget.value);
            else search.current?.findNext(e.currentTarget.value);
          }
        }} />
      </div>}
      <div className="terminal-screen" ref={host} />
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
              {r.running ? <span className="spin" /> : !r.mine && <span className="l3">{t.agentRan()}</span>}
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
