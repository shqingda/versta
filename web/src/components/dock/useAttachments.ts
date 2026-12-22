import { useLayoutEffect, useRef } from "react";
import { act, reportFailure } from "../../actions";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { getState } from "../../store";

/** 一次最多附这么多（同 view/attach.go 的 maxAttached）。先看大小再读，几百 MB 的文件不进内存。 */
const maxAttached = 10 << 20;

export function useAttachments(session: string, mention: (paths: string[]) => void) {
  const latest = useRef(mention);
  useLayoutEffect(() => { latest.current = mention; });
  const readers = useRef(new Set<FileReader>());
  useLayoutEffect(() => {
    const owned = readers.current = new Set<FileReader>();
    return () => {
      for (const reader of owned) reader.abort();
      owned.clear();
      readers.current = new Set();
    };
  }, [session]);
  const active = () => !!session && getState()?.current?.id === session;
  function attachImages(files: File[]) {
    if (!active()) return;
    if (files.reduce((sum, f) => sum + f.size, 0) > maxAttached) {
      reportFailure(new Error(t.attachedTooMuch(String(maxAttached >> 20))));
      return;
    }
    for (const f of files) {
      const read = new FileReader();
      const pending = readers.current;
      pending.add(read);
      read.onloadend = () => pending.delete(read);
      read.onerror = () => reportFailure(read.error);
      read.onload = () => {
        if (active()) act(Versta.attachImage(session, f.name, String(read.result).split(",")[1] ?? ""));
      };
      read.readAsDataURL(f);
    }
  }
  async function attachFiles() {
    if (!active()) return;
    const pending = readers.current;
    try {
      const paths = await Versta.attachFiles(session);
      if (paths?.length && pending === readers.current && active()) latest.current(paths);
    } catch (error) { if (active()) reportFailure(error); }
  }
  return { attachImages, attachFiles };
}
