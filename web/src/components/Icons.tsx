/* The panel toggles, after the shape macOS gives them: wider than tall, the
   panel narrow. The other icons are lucide's. */

function Panel({ side }: { side: "left" | "right" }) {
  return (
    <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <g transform={side === "right" ? "matrix(-1 0 0 1 24 0)" : undefined}>
        <rect x="2" y="4" width="20" height="16" rx="4" />
        <path d="M9 4v16M5.25 8h1.2M5.25 11.25h1.2M5.25 14.5h1.2" strokeWidth="1.6" />
      </g>
    </svg>
  );
}

export const PanelLeft = () => <Panel side="left" />;
export const PanelRight = () => <Panel side="right" />;
