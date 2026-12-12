import type { Tok } from "../mygo";

/** Code is a line of code in the code theme's colors; Go cut it into runs. */
export function Code({ text, toks }: { text: string; toks?: Tok[] | null }) {
  if (!toks?.length) return <>{text}</>;
  return (
    <>
      {toks.map((k, i) => (k.k ? <span key={i} className={`tk-${k.k}`}>{k.t}</span> : k.t))}
    </>
  );
}
