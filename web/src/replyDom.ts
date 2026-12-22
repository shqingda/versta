import type { Tok } from "./mygo";

function parse(html: string) {
  const box = document.createElement("template");
  box.innerHTML = html;
  return box.content;
}

/** 代码块上色后 DOM 和 markdown 的输出不同，内容没变就留着。复制按钮是 React 加在 pre 里的，只比较 code。 */
function patchCode(old: Element, now: Element) {
  const a = old.firstElementChild!, b = now.firstElementChild!;
  if (a.textContent === b.textContent && a.className === b.className) return;
  a.className = b.className;
  delete (a as HTMLElement).dataset.lit;
  patchNodes(a, b, a.firstChild);
}

/** 从 at 开始，把 root 的子节点改成 now 的，没变的节点原样留下，用户选中的文字才不会丢。 */
function patchNodes(root: Node, now: Node, at: ChildNode | null) {
  let old = at;
  for (const node of [...now.childNodes]) {
    if (!old) {
      root.appendChild(node);
      continue;
    }
    const next: ChildNode | null = old.nextSibling;
    if (old instanceof Text && node instanceof Text) {
      // 只改不同的部分，前面选中的字就不动。
      let same = 0;
      while (same < old.length && old.data[same] === node.data[same]) same++;
      if (same < old.length || same < node.length) old.replaceData(same, old.length - same, node.data.slice(same));
    } else if (old instanceof Element && node instanceof Element && old.tagName === node.tagName) {
      if (old.tagName === "PRE") patchCode(old, node);
      else if (!old.isEqualNode(node)) {
        for (const { name } of [...old.attributes]) if (!node.hasAttribute(name)) old.removeAttribute(name);
        for (const { name, value } of [...node.attributes]) if (old.getAttribute(name) !== value) old.setAttribute(name, value);
        patchNodes(old, node, old.firstChild);
      }
    } else root.replaceChild(node, old);
    old = next;
  }
  while (old) {
    const next: ChildNode | null = old.nextSibling;
    old.remove();
    old = next;
  }
}

/** 一条回复画到哪了：前 nodes 个子节点是已经写完的部分，不再重画。 */
export type Drawn = { stable: string; nodes: number };

/**
 * 把回复画进 root。生成中只重画还没写完的尾巴，写完后整篇对一遍。
 * 返回写完的代码块，可以上色。
 */
export function drawReply(root: HTMLElement, drawn: Drawn, stable: string, tail: string, toHTML: (text: string) => string) {
  if (!stable.startsWith(drawn.stable) || !stable) {
    drawn.stable = "";
    drawn.nodes = 0;
  }
  const more = parse(stable === drawn.stable ? "" : toHTML(stable.slice(drawn.stable.length)));
  const nodes = drawn.nodes + more.childNodes.length;
  more.append(parse(tail && toHTML(tail)));
  patchNodes(root, more, root.childNodes[drawn.nodes] ?? null);
  drawn.stable = stable;
  drawn.nodes = nodes;
}

/** 用 Go 分好的颜色给一段代码上色。文字正被选中时不动它。 */
export function lightUp(code: HTMLElement, lines: Tok[][] | null) {
  if (code.dataset.lit) return;
  const picked = getSelection();
  if (picked && !picked.isCollapsed && picked.containsNode(code, true)) return;
  code.dataset.lit = "1";
  if (!lines) return;
  const out = document.createDocumentFragment();
  lines.forEach((line, i) => {
    if (i) out.append("\n");
    for (const { k, t } of line) {
      if (!k) {
        out.append(t);
        continue;
      }
      const run = document.createElement("span");
      run.className = `tk-${k}`;
      run.textContent = t;
      out.append(run);
    }
  });
  out.append("\n");
  if (out.textContent === code.textContent) code.replaceChildren(out);
}
