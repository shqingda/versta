import { useEffect, useRef, useState } from "react";
import { Versta } from "../mygo";
import { within, appLimits } from "../loomkit/appVmLimits";

// A quick reset, scroll out and scroll back can overlap several host calls.
// Order them by reply, including across unmounts. Retain no completed writes.
const writes = new Map<string, Promise<void>>();

export function usePanelCheckpoint(session: string, message: string, key: string, cached: boolean) {
  const [loading, setLoading] = useState(!!key && !cached);
  const [saved, setSaved] = useState<{ state: unknown }>();
  const [error, setError] = useState(false);
  const latest = useRef<string | undefined>(undefined);
  const generation = useRef(0);

  useEffect(() => {
    if (!key || cached) return;
    let disposed = false;
    async function read() {
      try {
        await writes.get(key);
        if (disposed) return;
        const raw = await Versta.readPanelState(session, message, key);
        if (disposed || !raw) return;
        if (!within(raw, appLimits.state)) throw Error();
        setSaved({ state: JSON.parse(raw) });
        latest.current = raw;
      } catch {
        if (!disposed) setError(true);
      } finally {
        if (!disposed) setLoading(false);
      }
    }
    void read();
    return () => { disposed = true; };
  }, [session, message, key, cached]);

  function persist(raw: string) {
    if (!key || latest.current === raw) return;
    latest.current = raw;
    const version = ++generation.current;
    const write = async () => {
      // Skip intermediate slider positions while a previous write is pending.
      if (version !== generation.current) return;
      try {
        await Versta.savePanelState(session, message, key, raw);
        if (version === generation.current) setError(false);
      } catch {
        if (version === generation.current) {
          latest.current = undefined;
          setError(true);
        }
      }
    };
    const pending = writes.get(key);
    const done = pending ? pending.then(write) : write();
    writes.set(key, done);
    void done.then(() => { if (writes.get(key) === done) writes.delete(key); });
  }
  return {
    loading, saved, error,
    commit(state: unknown) { persist(JSON.stringify(state)); },
    clear() { setSaved(undefined); persist(""); },
  };
}
