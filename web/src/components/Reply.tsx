import { useMemo } from "react";
import { Versta } from "../mygo";
import { toHTML } from "../markdown";
import { act } from "../actions";

/** Reply is the model's text; it streams in without motion. */
export function Reply({ text, streaming }: { text: string; streaming: boolean }) {
  const html = useMemo(() => toHTML(text), [text]);
  return (
    <div
      className="a m-in"
      onClick={(e) => {
        const link = (e.target as HTMLElement | null)?.closest<HTMLAnchorElement>("a[href]");
        if (!link) return;
        const href = link.getAttribute("href");
        if (href && /^https?:\/\//i.test(href)) {
          e.preventDefault();
          act(Versta.openLink(href));
        }
      }}
    >
      <div dangerouslySetInnerHTML={{ __html: html }} />
      {streaming && <span className="caret" />}
    </div>
  );
}
