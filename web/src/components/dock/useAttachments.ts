import { useLayoutEffect, useRef, useState } from "react";
import { reportFailure } from "../../actions";
import { failure } from "../../errors";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { getState } from "../../store";

const maxAttached = 10 << 20;
export const maxFailedSessions = 64;

export type FailedAttachmentBatch = { files: string[]; message: string };

const failedSessions = new Map<string, FailedAttachmentBatch>();
const failureListeners = new Set<(session: string) => void>();

function notifyFailureListeners(session: string) {
  for (const listener of [...failureListeners]) listener(session);
}

class AbortReadError extends Error {
  constructor() {
    super("aborted");
  }
}

type Batch = {
  session: string;
  readers: Set<FileReader>;
  tail?: Promise<void>;
  failed?: boolean;
  aborted?: boolean;
};

function recordFailedSession(session: string, info: FailedAttachmentBatch) {
  if (!session) return;
  failedSessions.delete(session);
  failedSessions.set(session, info);
  while (failedSessions.size > maxFailedSessions) {
    const oldest = failedSessions.keys().next().value;
    if (oldest === undefined) break;
    failedSessions.delete(oldest);
  }
  notifyFailureListeners(session);
}

function readFile(batch: Batch, file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    batch.readers.add(reader);
    reader.onloadend = () => batch.readers.delete(reader);
    reader.onerror = () => reject(reader.error ?? new Error(`failed to read ${file.name}`));
    reader.onabort = () => reject(new AbortReadError());
    reader.onload = () => resolve(String(reader.result).split(",")[1] ?? "");
    reader.readAsDataURL(file);
  });
}

export function useAttachments(session: string, mention: (paths: string[]) => void) {
  const latest = useRef(mention);
  useLayoutEffect(() => {
    latest.current = mention;
  });
  const current = useRef<Batch>({
    session,
    readers: new Set(),
    failed: !!session && failedSessions.has(session),
  });
  const [failedBatch, setFailedBatch] = useState<FailedAttachmentBatch | null>(() =>
    session ? (failedSessions.get(session) ?? null) : null,
  );
  const [pending, setPending] = useState(false);

  useLayoutEffect(() => {
    const saved = session ? (failedSessions.get(session) ?? null) : null;
    const owned: Batch = { session, readers: new Set(), failed: !!saved };
    current.current = owned;
    setPending(false);
    setFailedBatch(saved);
    const sync = (changedSession: string) => {
      if (!session || changedSession !== session || current.current !== owned) return;
      const next = failedSessions.get(session) ?? null;
      owned.failed = !!next;
      setFailedBatch(next);
    };
    failureListeners.add(sync);
    return () => {
      failureListeners.delete(sync);
      owned.aborted = true;
      current.current = { session: "", readers: new Set() };
      for (const reader of owned.readers) reader.abort();
    };
  }, [session]);

  // Serialize batches, but read files within one batch in parallel. The ref
  // also gates Enter pressed before React has rendered the disabled button.
  function enqueue(
    files: string[],
    run: (batch: Batch, active: () => boolean, markInvoked: () => void) => Promise<void>,
  ) {
    const targetSession = session;
    const batch = current.current;
    const active = () =>
      !!targetSession &&
      current.current === batch &&
      getState()?.current?.id === targetSession;
    if (!active() || batch.failed || failedSessions.has(targetSession)) return;
    setPending(true);
    const start = async () => {
      if (!active() || batch.failed || failedSessions.has(targetSession)) return;
      let invoked = false;
      const markInvoked = () => {
        invoked = true;
      };
      try {
        await run(batch, active, markInvoked);
      } catch (error) {
        // Ignore only client-side unmount aborts before Go was invoked.
        if (error instanceof AbortReadError || (batch.aborted && !invoked)) return;
        const message = failure(error).message || (error instanceof Error ? error.message : String(error));
        const info: FailedAttachmentBatch = { files: [...files], message };
        recordFailedSession(targetSession, info);
        batch.failed = true;
        if (current.current.session === targetSession && getState()?.current?.id === targetSession) {
          current.current.failed = true;
          setFailedBatch(info);
          reportFailure(error);
        }
      }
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
    if (!files.length) return;
    const names = files.map((f) => f.name);
    return enqueue(names, async (batch, active, markInvoked) => {
      const large = files.reduce((sum, f) => sum + f.size, 0) > maxAttached;
      // 视频和大文件不读进来，由 Agent 按原路径读取。
      if (large || files.some((f) => f.type?.startsWith("video/"))) {
        markInvoked();
        if (await Versta.attachDropped(session, names)) return;
      }
      if (large) {
        throw new Error(t.attachedTooMuch(String(maxAttached >> 20)));
      }
      const data = await Promise.all(files.map((file) => readFile(batch, file)));
      if (!active()) return;
      markInvoked();
      await Versta.attachImages(session, names, data);
    });
  }

  function attachFiles() {
    return enqueue([], async (_, active, markInvoked) => {
      if (!active()) return;
      markInvoked();
      const paths = await Versta.attachFiles(session);
      if (paths?.length && active()) latest.current(paths);
    });
  }

  function dismissFailure() {
    current.current.failed = false;
    setFailedBatch(null);
    if (session) {
      failedSessions.delete(session);
      notifyFailureListeners(session);
    }
  }

  const failed = failedBatch !== null;
  return {
    attachImages,
    attachFiles,
    pending,
    failed,
    failedBatch,
    dismissFailure,
    blocked: () =>
      !!current.current.tail ||
      !!current.current.failed ||
      (!!session && failedSessions.has(session)),
  };
}
