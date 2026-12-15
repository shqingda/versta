import type { Terminal } from "@xterm/xterm";

// ZLE moves up and erases the previous prompt using its old physical row
// count, then paints at the new width. Resizing before the erase reflows
// the old prompt under the cursor. Resizing after the whole chunk is too
// late when it contains several redraws (e.g. async git status).
const erase = /^\r+(?:\x1b\[\d*A)+(?:\x1b\[[\d;]*m)*\x1b\[0?J/;
const incomplete = /^\r+(?:\x1b\[[\d;]*[Am])*(?:\x1b(?:\[[\d;]*)?)?$/;

// Input is the binary string from atob. Keep xterm's streaming UTF-8 decoder
// and wait for its write queue before changing the grid, including on replay.
export function terminalOutput(term: Terminal) {
  let prefix = "";
  let pendingCols = 0;
  const write = (data: string) => new Promise<void>(done => {
    term.write(Uint8Array.from(data, c => c.charCodeAt(0)), done);
  });
  return async (data: string, cols: number, rows: number) => {
    if (pendingCols !== cols) prefix = "";
    pendingCols = cols;
    if (cols !== term.cols) {
      // A PTY read may split even the first CSI. Prefix bytes have already
      // been written at the old width, so only send the new part.
      const start = prefix + data.slice(0, 128);
      if (data && start.length < 128 && incomplete.test(start)) {
        prefix = start;
        return write(data);
      }
      const split = (erase.exec(start)?.[0].length ?? 0) - prefix.length;
      prefix = "";
      if (split > 0) {
        await write(data.slice(0, split));
        data = data.slice(split);
      }
    }
    if (cols !== term.cols || rows !== term.rows) term.resize(cols, rows);
    if (data) await write(data);
  };
}
