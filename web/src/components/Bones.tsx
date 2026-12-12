/**
 * Bones stand in for what is on its way, where it will be. They are still
 * blocks that show only after a moment (.bone in base.css), so what comes at
 * once is not preceded by a flash of them. index.html draws the same for a
 * window whose page is not running yet.
 */
export function Bone({ w }: { w: number | string }) {
  return <span className="bone" style={{ width: w }} aria-hidden />;
}

/** RowBones stand in for the sidebar's sessions. */
export function RowBones() {
  return (
    <div aria-hidden>
      {[132, 168, 108, 150].map((w) => (
        <div key={w} className="ses">
          <Bone w={w} />
        </div>
      ))}
    </div>
  );
}

/** TranscriptBones stand in for a session's messages. */
export function TranscriptBones() {
  return (
    <div className="scroll" aria-hidden>
      <div className="col bones">
        <span className="bone me" />
        <Bone w="92%" />
        <Bone w="84%" />
        <Bone w="56%" />
      </div>
    </div>
  );
}

/** FormBones stand in for a grouped form. */
export function FormBones({ rows = 3 }: { rows?: number }) {
  return (
    <div className="form" aria-hidden>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="frbone">
          <Bone w={110 + ((i * 37) % 60)} />
          <Bone w={180 + ((i * 53) % 70)} />
        </div>
      ))}
    </div>
  );
}
