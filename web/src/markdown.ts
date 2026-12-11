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
