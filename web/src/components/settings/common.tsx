import type { ReactNode } from "react";
import { reportFailure } from "../../actions";
import { bi } from "../../prefs";
import { failure } from "../../errors";
import { type SettingsPatch, Versta } from "../../mygo";

/** 把改动作为补丁交给 Go。读取、校验和保存都在 Go，页面只等新状态回来。 */
export const save = (p: SettingsPatch) => {
  Versta.updateSettings(p).catch(error => {
    reportFailure(bi("设置保存未确认，请核对当前值。", "Save unconfirmed. Check the current value.") + " " + failure(error).message);
  });
};

/** 一组设置：标题、表单和下方说明。 */
export function Group({ head, foot, children }: { head?: string; foot?: string; children: ReactNode }) {
  return (
    <>
      {head && <div className="gh">{head}</div>}
      <div className="form">{children}</div>
      {foot && <div className="gfoot">{foot}</div>}
    </>
  );
}
