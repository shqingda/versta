import { expect, it } from "vitest";
import { Terminal } from "@xterm/xterm";
import { terminalOutput } from "./terminalOutput";

const path = "/var/folders/xt/" + "a".repeat(30) + "/T/versta-demo/calc";
const prompt = path + " main  1 file  +48\r\n\r> ";
const redraw = (up: number) => "\r\r" + "\x1b[A".repeat(up) + "\x1b[0m\x1b[27m\x1b[24m\x1b[J" + prompt;

it.each([5, 65536])("keeps one multiline prompt across width changes with %i-byte reads", async chunk => {
  const term = new Terminal({ cols: 120, rows: 12 });
  try {
    const output = terminalOutput(term);
    await output("previous command\r\n" + prompt, 120, 12);
    for (const [cols, up, next] of [[48, 1, 2], [32, 2, 3], [120, 3, 1]]) {
      const data = redraw(up) + redraw(next);
      for (let i = 0; i < data.length; i += chunk) await output(data.slice(i, i + chunk), cols, 12);
      const screen = Array.from({ length: term.rows }, (_, i) => term.buffer.active.getLine(i)?.translateToString(true));
      expect(screen.join("")).toBe("previous command" + path + " main  1 file  +48> ");
      expect(term.cols).toBe(cols);
    }
  } finally {
    term.dispose();
  }
});

it("applies the PTY dimensions on an idle read", async () => {
  const term = new Terminal();
  await terminalOutput(term)("", 52, 30);
  expect([term.cols, term.rows]).toEqual([52, 30]);
  term.dispose();
});
