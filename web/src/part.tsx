import { useLayoutEffect, useState, type ComponentType } from "react";

/**
 * part is a component whose code loads on its own, like React.lazy but
 * without Suspense: React keeps a Suspense fallback up for at least 300 ms,
 * however soon the code is there, and nothing here takes that long. Until
 * it is loaded it shows Wait, if given; load fetches it ahead of its first
 * use.
 */
export function part<P extends object>(get: () => Promise<ComponentType<P>>, Wait?: ComponentType): ComponentType<P> & { load: () => Promise<void> } {
  let C: ComponentType<P> | null = null;
  let loading: Promise<void> | null = null;
  const load = () =>
    (loading ??= get().then(
      (c) => {
        C = c;
      },
      (err: unknown) => {
        loading = null; // the next use tries again
        throw err;
      },
    ));
  function Part(props: P) {
    const [, loaded] = useState(false);
    useLayoutEffect(() => {
      if (!C) void load().then(() => loaded(true));
    }, []);
    return C ? <C {...props} /> : Wait ? <Wait /> : null;
  }
  return Object.assign(Part, { load });
}
