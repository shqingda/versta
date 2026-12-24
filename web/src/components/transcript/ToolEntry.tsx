import { useEffect, useState } from "react";
import { redact } from "../../errors";
import { act } from "../../actions";
import { bi } from "../../prefs";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type ToolCall, Versta } from "../../mygo";
import { Diff } from "../Code";
import { CopyButton } from "@versta/ui";

const TERMINAL_TOOLS = new Set([
  "shell",
  "bash",
  "exec",
  "execute",
  "exec_command",
  "run_command",
  "run_shell_command",
  "run_terminal_cmd",
  "run_terminal_command",
  "terminal_start",
  "terminal_read",
  "terminal_send",
  "terminal_stop",
  "terminal_run",
]);

function isTerminalToolOutput(tool: ToolCall, contentType: string): boolean {
  return (
    contentType === "terminal" ||
    tool.kind === "execute" ||
    TERMINAL_TOOLS.has(tool.name.trim().toLowerCase())
  );
}

// Preserve raw non-terminal file/diff/search contents (including literal ESC
// bytes in source code) while still masking credentials safely.
function redactSecretsOnly(text: string): string {
  return text
    .replace(/(authorization\s*:\s*(?:bearer|basic)\s+)[^\s,]+/gi, "$1•••")
    .replace(/(bearer\s+|\bsk-)[\w.+/=-]+/gi, "$1•••")
    .replace(/(["']?(?:api[_-]?key|access_token|refresh_token|token|password|secret|authorization)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s&,}]+)/gi, "$1•••")
    .replace(/(https?:\/\/)[^\s/]+@/gi, "$1•••@");
}

function formatToolOutput(text: string, terminal: boolean): string {
  return terminal ? redact(text) : redactSecretsOnly(text);
}

export function ToolEntry({ tool, turn }: { tool: ToolCall; turn: number }) {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  const live = tool.status === "in_progress" || tool.status === "pending";
  const session = useView(s => s.current?.id);
  const external = useView(s => !!s.current?.external); // 外部代理的改动 Go 没有留底，改动页是空的
  const body = tool.content ?? [];
  const path = body.find(c => c.diff)?.diff?.path ?? (tool.kind === "edit" && tool.status === "completed" ? tool.path : undefined);
  const tone = tool.resultTone === "ok" ? "ok" : tool.resultTone === "bad" ? "bad" : "";
  const toggle = () => {
    if (!body.length) return;
    if (!mounted) setMounted(true);
    setOpen((v) => !v);
  };
  return (
    <div className="m-in">
      <div className="tool-line">
        <div className={`lrow ${live ? "live" : ""}`}>
          {!!body.length && <button className="tool-toggle" aria-label={[tool.title, tool.target].join(" ")} onClick={toggle} aria-expanded={open} />}
          {live && <span className="spin" />}
          <span className="v">{tool.title}</span>
          {path && session && !external ? (
            <button className="o ell tool-path" title={bi("查看改动", "Show diff") + " · " + path}
              onClick={() => act(Versta.showEditDiff(session, path, turn))}>{tool.target || path}</button>
          ) : tool.target && <span className="o ell">{tool.target}</span>}
          {live && tool.since ? <Seconds since={tool.since} /> : null}
          {/* 转圈结束后原位换成结果。 */}
          {!live && (
            <span key={tool.status} className={`r m-swap ${tone}`}>
              {result(tool)}
            </span>
          )}
        </div>
      </div>
      {live && tool.steps && tool.steps.length > 0 && <div className="steps">{tool.steps[tool.steps.length - 1]}</div>}
      {!!tool.tasks?.length && (
        <div className="task-graph">
          {tool.tasks.map((tk) => (
            <div key={tk.id} className={`tg-node ${tk.state ?? ""}`}>
              <div className="tg-head">
                <span className="tg-id">{tk.id}</span>
                {!!tk.after?.length && <span className="tg-dep">← {tk.after.join(", ")}</span>}
                <span className="tg-state">{taskState(tk.state)}</span>
              </div>
              <div className="tg-desc">{tk.description}</div>
              {!!tk.steps?.length && <div className="steps">{tk.steps[tk.steps.length - 1]}</div>}
            </div>
          ))}
        </div>
      )}
      {body.length > 0 && (
        <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
          <div>
            {mounted &&
              body.map((c, i) =>
                c.type === "diff" && c.diff ? (
                  <Diff key={i} diff={c.diff} />
                ) : (
                  <div key={i} className="out">
                    {(() => {
                      const terminal = isTerminalToolOutput(tool, c.type);
                      return (
                        <>
                          <CopyButton
                            title={t.copyOutput()}
                            text={
                              tool.outputKey != null && session
                                ? async () => formatToolOutput(await Versta.toolOutput(session, tool.outputKey!), terminal)
                                : formatToolOutput(c.text ?? "", terminal)
                            }
                          />
                          <pre>{formatToolOutput(c.text ?? "", terminal)}</pre>
                        </>
                      );
                    })()}
                  </div>
                ),
              )}
          </div>
        </div>
      )}
    </div>
  );
}

function taskState(state = "") {
  switch (state) {
    case "run": return bi("运行中", "Running");
    case "done": return t.done();
    case "fail": return t.failed();
    case "skip": return t.skipped();
  }
  return bi("等待", "Waiting");
}

function result(tool: ToolCall) {
  const diff = tool.content?.find((c) => c.diff)?.diff;
  if (diff) {
    return (
      <>
        <span className="add">+{diff.added}</span> <span className="del">−{diff.removed}</span>
      </>
    );
  }
  return tool.result ?? "";
}

/** Seconds counts how long a running step has taken: " · 12 秒". */
export function Seconds({ since }: { since: number }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return <span className="r tnum l2">{t.stepSeconds(Math.max(0, Math.floor((now - since) / 1000)))}</span>;
}
