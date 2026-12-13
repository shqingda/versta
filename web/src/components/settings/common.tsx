import type { ReactNode } from "react";
import { act } from "../../actions";
import { type SettingsPatch, Versta } from "../../mygo";

/** 把改动作为补丁交给 Go。读取、校验和保存都在 Go，页面只等新状态回来。 */
export const save = (p: SettingsPatch) => act(Versta.updateSettings(p));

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
