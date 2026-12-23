import { useLayoutEffect, useRef, useState } from "react";
import { reportFailure } from "../../actions";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { getState } from "../../store";

const maxAttached = 10 << 20;
type Batch = { readers: Set<FileReader>; tail?: Promise<void> };

function readFile(batch: Batch, file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    batch.readers.add(reader);
    reader.onloadend = () => batch.readers.delete(reader);
    reader.onerror = () => reject(reader.error);
    reader.onabort = () => reject(new Error("aborted"));
    reader.onload = () => resolve(String(reader.result).split(",")[1] ?? "");
    reader.readAsDataURL(file);
  });
}

export function useAttachments(session: string, mention: (paths: string[]) => void) {
  const latest = useRef(mention);
  useLayoutEffect(() => { latest.current = mention; });
  const current = useRef<Batch>({ readers: new Set() });
  const [pending, setPending] = useState(false);
  useLayoutEffect(() => {
    const owned: Batch = { readers: new Set() };
    current.current = owned;
    setPending(false);
    return () => {
      current.current = { readers: new Set() };
      for (const reader of owned.readers) reader.abort();
    };
  }, [session]);

  // Serialize batches, but read files within one batch in parallel. The ref
  // also gates Enter pressed before React has rendered the disabled button.
  function enqueue(run: (batch: Batch, active: () => boolean) => Promise<void>) {
    const batch = current.current;
    const active = () => !!session && current.current === batch && getState()?.current?.id === session;
    if (!active()) return;
    setPending(true);
    const start = async () => {
      if (!active()) return;
      try { await run(batch, active); }
      catch (error) { if (active()) reportFailure(error); }
    };
    const work = batch.tail ? batch.tail.then(start) : start();
    batch.tail = work;
    return work.finally(() => {
      if (current.current === batch && batch.tail === work) {
        batch.tail = undefined;
        setPending(false);
      }
    });
  }
  function attachImages(files: File[]) {
    return enqueue(async (batch, active) => {
      if (files.reduce((sum, f) => sum + f.size, 0) > maxAttached) {
        throw new Error(t.attachedTooMuch(String(maxAttached >> 20)));
      }
      const data = await Promise.all(files.map(file => readFile(batch, file)));
      if (active()) await Versta.attachImages(session, files.map(f => f.name), data);
    });
  }
  function attachFiles() {
    return enqueue(async (_, active) => {
      const paths = await Versta.attachFiles(session);
      if (paths?.length && active()) latest.current(paths);
    });
  }
  return { attachImages, attachFiles, pending, blocked: () => !!current.current.tail };
}
