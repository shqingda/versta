import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { GlassTabs, Select } from "./index";
import { nextItem } from "./Layers";

test("玻璃标签组只有当前项进入 Tab 顺序", () => {
  const html = renderToStaticMarkup(
    <GlassTabs tabs={[{ id: "a", name: "文件" }, { id: "b", name: "终端" }]} active="b" onSelect={() => {}} />
  );
  expect(html).toContain('aria-selected="false" tabindex="-1"');
  expect(html).toContain('aria-selected="true" tabindex="0"');
});

test("原生选择器保留选项顺序，只合并相邻同组项", () => {
  const options = ["常用", "其他", "常用"].map((group, i) => ({ group, name: String(i), id: String(i) }));
  const html = renderToStaticMarkup(<Select options={options} value="1" onChange={() => {}} />);
  expect(html.match(/<optgroup label="常用">/g)).toHaveLength(2);
  expect(html).toContain('<option value="1" selected="">1</option>');
});

test("浮层里按键移动焦点，焦点在容器上时从两端开始", () => {
  const press = (key: string, i: number, shiftKey = false, menu = true) => nextItem({ key, shiftKey }, i, 4, menu);
  expect([press("ArrowUp", -1), press("ArrowUp", 0), press("ArrowUp", 2)]).toEqual([3, 3, 1]);
  expect([press("ArrowDown", -1), press("ArrowDown", 3)]).toEqual([0, 0]);
  expect([press("Tab", -1, true), press("Tab", -1)]).toEqual([3, 0]);
  // 弹窗里只管 Tab，方向键留给输入框。
  expect(press("ArrowUp", 1, false, false)).toBeUndefined();
});
