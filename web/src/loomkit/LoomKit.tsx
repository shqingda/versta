import { useMemo, type ComponentType, type ReactNode } from "react";
import { parts } from "./core";
import { PanelView, type PanelOptions } from "./PanelView";

export interface LoomKitProps extends PanelOptions {
  content: string;
  streaming?: boolean;
  pending?: ReactNode;
  Markdown?: ComponentType<{ text: string; streaming: boolean }>;
}

function PlainText({ text }: { text: string }) {
  return <div style={{ whiteSpace: "pre-wrap" }}>{text}</div>;
}

export function LoomKit({ content, streaming = false, pending = <span role="status">Loading…</span>,
  Markdown = PlainText, ...options }: LoomKitProps) {
  const segments = useMemo(() => parts(content, streaming), [content, streaming]);
  return <>{segments.map((segment, i) => {
    if (typeof segment === "string") {
      return segment && <Markdown key={i} text={segment} streaming={streaming && i === segments.length - 1} />;
    }
    if (segment === null) return <div key={i}>{pending}</div>;
    const key = i + ":" + segment.title;
    return <PanelView key={key} panelKey={key} panel={segment} streamingApp={streaming} {...options} />;
  })}</>;
}
