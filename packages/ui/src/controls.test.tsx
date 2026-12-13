import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { GlassTabs, Select } from "./index";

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
