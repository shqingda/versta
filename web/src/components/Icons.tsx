/* The panel toggles, after the shape macOS gives them: wider than tall, the
   panel narrow. The other icons are lucide's. */

function Panel({ side }: { side: "left" | "right" }) {
  return (
    <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden>
      <g transform={side === "right" ? "matrix(-1 0 0 1 24 0)" : undefined}>
        <rect x="1.5" y="4" width="21" height="16" rx="4" />
        <path d="M9 4v16M4.75 8h1.1M4.75 11h1.1M4.75 14h1.1" strokeWidth="1.75" />
      </g>
    </svg>
  );
}

export const PanelLeft = () => <Panel side="left" />;
export const PanelRight = () => <Panel side="right" />;
