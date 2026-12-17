import { describe, expect, it } from "vitest";
import { matchSettingsPane, type SettingsPaneId } from "./components/settings/search";

describe("S6 settings search targeting", () => {
  const panes: { id: SettingsPaneId; name: string }[] = [
    { id: "accounts", name: "账号与模型" },
    { id: "engines", name: "外部引擎" },
    { id: "general", name: "通用" },
    { id: "look", name: "外观" },
    { id: "terminal", name: "终端" },
    { id: "keys", name: "快捷键" },
    { id: "perms", name: "权限" },
    { id: "browser", name: "浏览器" },
    { id: "ext", name: "扩展" },
  ];

  const find = (q: string) => panes.filter((p) => matchSettingsPane(p.id, p.name, q)).map((p) => p.id);

  it("keeps the visible account page searchable by legacy keywords", () => {
    for (const q of ["推理", "额度", "quota", "fallback"]) {
      expect(matchSettingsPane("engines", "Agents", q)).toBe(true);
    }
  });

  it("locates general pane for 后台 / daemon / background", () => {
    expect(find("后台")).toEqual(["general"]);
    expect(find("daemon")).toEqual(["general"]);
    expect(find("background")).toEqual(["general"]);
  });

  it("locates general pane (not look) for 语言 / language", () => {
    expect(find("语言")).toEqual(["general"]);
    expect(find("language")).toEqual(["general"]);
  });
});
