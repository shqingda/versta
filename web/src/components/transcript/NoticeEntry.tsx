import { useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type Item, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { Button, CopyButton } from "@versta/ui";
import { RetryTurn } from "../RetryTurn";
import { State } from "../State";
import { redact } from "../../errors";

const ERROR_LABELS: Record<string, [string, string]> = {
  context_budget: ["上下文已满", "Context limit reached"],
  auth: ["认证失败", "Authentication Failed"],
  quota: ["额度/限流", "Quota / Rate Limit"],
  disconnected: ["连接中断", "Disconnected"],
  uncertain: ["结果待核对", "Status Uncertain"],
  conflict: ["状态冲突", "Conflict"],
  server: ["服务暂时出错", "Service Error"],
  provider: ["接入异常", "Provider Error"],
  permission: ["权限受限", "Permission Denied"],
  unknown: ["操作失败", "Action Failed"],
};

export function NoticeEntry({ item }: { item: Item }) {
  const [openSummary, setOpenSummary] = useState(false);
  const busy = useView((s) => !!s.composer?.busy);
  const canSend = useView((s) => !!s.composer?.canSend);
  const sessionId = useView((s) => s.current?.id ?? "");
  const resume = useView((s) => s.composer?.resume?.item === item.id ? s.composer.resume : undefined);
  const planned = useView((s) => s.composer?.task?.action === "resume"); // 计划卡上有自己的“继续执行”
  const goesOn = useView((s) => s.composer?.continueItem === item.id) && !planned;
  const err = item.tone === "bad" ? item.error : undefined;
  if (item.tone === "bad") item = { ...item, text: redact(item.text ?? ""), detail: item.detail && redact(item.detail) };
  if (!err) {
    if (item.detail === "continue" || item.detail === "missing_end") {
      return (
        <div className={`notice m-in ${item.tone ?? ""}`}>
          <div className="notice-row">
            <span>{item.text}</span>
            <Button
              small
              disabled={!canSend || busy || !sessionId}
              onClick={() => sessionId && act(Versta.continueTurn(sessionId))}
            >
              {t.continueAction()}
            </Button>
          </div>
        </div>
      );
    }
    if (item.detail === "stalled") {
      return (
        <div className={`notice m-in ${item.tone ?? ""}`}>
          <div className="notice-row">
            <span>{item.text}</span>
            <Button
              small
              disabled={!sessionId}
              onClick={() => sessionId && act(Versta.cancel(sessionId))}
            >
              {t.stopAction()}
            </Button>
          </div>
        </div>
      );
    }
    if (item.detail) {
      return (
        <div className={`notice m-in ${item.tone ?? ""}`}>
          <div className="notice-row">
            <span>{item.text}</span>
            <Button small onClick={() => setOpenSummary((v) => !v)}>
              {openSummary ? bi("收起摘要", "Hide Summary") : bi("查看摘要", "Show Summary")}
            </Button>
          </div>
          {openSummary && <div className="thought" style={{ marginTop: 8 }}>{item.detail}</div>}
        </div>
      );
    }
    return <div className={`notice m-in ${item.tone ?? ""}`}>{item.text}</div>;
  }
  const pair = ERROR_LABELS[err.category] ?? ERROR_LABELS.unknown!;
  const label = bi(pair[0], pair[1]);
  const detail = err.detail && redact(err.detail) !== item.text ? redact(err.detail) : "";
  const payload = `[${err.category}] ${item.text ?? ""}${detail ? "\n" + detail : ""}`;
  const verbose = (item.text?.length ?? 0) > 180 || item.text?.includes("\n");
  const summary = verbose ? item.text?.split("\n", 1)[0]?.slice(0, 150) : item.text;
  const details = verbose ? [item.text, detail].filter(Boolean).join("\n") : detail;
  return (
    <div className="notice failure m-in">
      <div className="notice-row">
        <State mark="fail" />
        <div className="notice-body">
          <span className="failure-title">{label}</span>
          <span className="sel failure-why">{summary}{verbose && "…"}</span>
        </div>
        <div className="notice-acts">
          {resume && (
            <Button small onClick={() => sessionId && act(Versta.resumeLater(sessionId, !resume.set))}>{resume.text}</Button>
          )}
          {err.action === "reconnect" && (
            <Button small onClick={() => act(Versta.reconnect())}>{bi("重新连接", "Reconnect")}</Button>
          )}
          {err.action === "settings" && (
            <Button small onClick={() => act(Versta.openSettings())}>{t.openSettings()}</Button>
          )}
          {err.action === "retry" && !busy && (
            <RetryTurn seq={item.turnSeq} />
          )}
          {goesOn && err.action !== "settings" && !busy && (
            <Button small primary disabled={!canSend || !sessionId} onClick={() => sessionId && act(Versta.continueTurn(sessionId))}>{t.continueAction()}</Button>
          )}
          <CopyButton title={t.copy()} text={payload} />
        </div>
      </div>
      {details && <details>
        <summary>{bi("查看详情", "Details")}</summary>
        <div className="failure-detail sel">{details}</div>
      </details>}
    </div>
  );
}
