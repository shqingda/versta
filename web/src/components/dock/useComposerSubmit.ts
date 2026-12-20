import { useRef } from "react";
import { Versta } from "../../mygo";
import { reportSendFailure } from "./SendFailure";

export function useComposerSubmit(sessionId: string, text: string, sendable: boolean, busy: boolean, clear: () => void) {
  const lastSentBySession = useRef<Record<string, string>>({});
  const send = (steer = false) => {
    if (!sendable) return;
    const sent = text;
    if (sent.trim() && sessionId) lastSentBySession.current[sessionId] = sent;
    clear();
    const request = steer && busy ? Versta.steer(sessionId, sent) : Versta.submit(sessionId, sent);
    request.catch(error => reportSendFailure(sessionId, sent, error));
  };
  return { send, lastSentBySession };
}
