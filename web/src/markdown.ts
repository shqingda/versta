// Markdown of the model's replies, rendered to HTML. What the model writes
// is not trusted: raw HTML is shown as text, and links and images keep only
// web and mail addresses, so nothing in a reply can run script in the page.
import { Marked, type Tokens } from "marked";

const esc = (s: string) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

const safeHref = (href: string) => (/^(https?:|mailto:)/i.test(href.trim()) ? href.trim() : "");

const md = new Marked({
  gfm: true,
  breaks: false,
  renderer: {
    html(token: Tokens.HTML | Tokens.Tag) {
      return esc(token.text);
    },
    link(token: Tokens.Link) {
      const text = this.parser.parseInline(token.tokens);
      const href = safeHref(token.href);
      if (!href) return text;
      return `<a href="${esc(href)}" rel="noreferrer" target="_blank">${text}</a>`;
    },
    image(token: Tokens.Image) {
      const href = safeHref(token.href);
      const alt = esc(token.text || token.href);
      return href ? `<a href="${esc(href)}" rel="noreferrer" target="_blank">${alt}</a>` : alt;
    },
  },
});

/** toHTML renders markdown to HTML that is safe to put in the page. */
export function toHTML(text: string): string {
  return md.parse(text, { async: false }) as string;
}

const FENCE_OPEN = /^[ ]{0,3}(`{3,}|~{3,})(.*)$/;
const UNSAFE_NEXT = /^(?:[ ]{4}|\t|[-*+] |\d+[.)] |>|\||={3,}|-{3,}|\[[^\]]+\]:)/;

/**
 * splitStableMarkdown splits a streaming markdown string into a stable prefix
 * of completed top-level blocks and an active tail. Only splits on blank lines
 * outside fenced code blocks when the following line starts a new standalone
 * block, so streaming parses only the tail in O(tail) time instead of O(total).
 */
export function splitStableMarkdown(text: string): [string, string] {
  let fenceChar = "";
  let fenceLen = 0;
  let splitAt = 0;
  let pos = 0;
  const n = text.length;

  while (pos < n) {
    let end = text.indexOf("\n", pos);
    if (end === -1) end = n;
    const line = text.slice(pos, end);
    const nextPos = end < n ? end + 1 : n;

    if (!fenceChar) {
      const m = FENCE_OPEN.exec(line);
      if (m) {
        const marker = m[1]!;
        const info = m[2] ?? "";
        if (marker[0] !== "`" || !info.includes("`")) {
          fenceChar = marker[0]!;
          fenceLen = marker.length;
        }
      } else if (nextPos < n && /^[ \t]*$/.test(line)) {
        const nextEnd = text.indexOf("\n", nextPos);
        const nextLine = text.slice(nextPos, nextEnd === -1 ? n : nextEnd);
        if (nextLine && !/^[ \t]*$/.test(nextLine) && !UNSAFE_NEXT.test(nextLine)) {
          splitAt = nextPos;
        }
      }
    } else {
      const trimmed = line.replace(/^[ ]{0,3}/, "");
      if (
        trimmed.length >= fenceLen &&
        trimmed[0] === fenceChar &&
        new RegExp(`^\\${fenceChar}{${fenceLen},}[ \\t]*$`).test(trimmed)
      ) {
        fenceChar = "";
        fenceLen = 0;
      }
    }

    pos = nextPos;
  }

  return splitAt > 0 ? [text.slice(0, splitAt), text.slice(splitAt)] : ["", text];
}
