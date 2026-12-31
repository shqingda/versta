export const scenes = [
  ["commit", "inspector-commit"],
  ["diff", "inspector-commit"],
  ["pr", "inspector-commit"],
  ["model", "new"],
  ["history", "new"],
  ["image", "new"],
  ["queue", "palette"],
  ["mention", "new"],
  ["slash", "new"],
  ["rename", "new"],
  ["empty", "empty"],
  ["search", "palette"],
  ["find", "palette"],
  ["chat", "palette"],
  ["child", "palette"],
  ["question", "question"],
  ["approval", "question"],
  ["tasks", "automations"],
  ["task-edit", "automations"],
  ["files", "inspector-files"],
  ["terminal", "inspector-terminal"],
  ["browser", "inspector-browser"],
  ...["engines", "general", "look", "terminal", "keys", "perms", "browser", "ext"].map((p) => [
    "settings-" + p,
    p === "ext" ? "extensions" : "settings",
    p,
  ]),
  ["background", "settings", "general"],
  ["font", "settings", "terminal"],
  ["changes-menu", "inspector-commit"],
  ["composer-size", "new"],
  ["composer-expanded", "new"],
  ["split-remark", "inspector-commit"],
  ["pr-merge", "inspector-commit"],
];

// Evaluated inside the renderer. Only the bridge and synthetic view state are fake.
export async function exercise({ name, pane, language, small, action }) {
  const wait = (ms = 50) => new Promise((resolve) => setTimeout(resolve, ms));
  const assert = (ok, detail) => {
    if (!ok) throw Error(name + ": " + detail);
  };
  const $ = (s) => document.querySelector(s);
  const get = (s) => {
    const el = $(s);
    assert(el, "missing " + s);
    return el;
  };
  const click = async (s) => {
    const el = get(s);
    el.focus();
    el.click();
    await wait();
  };
  const type = async (s, value) => {
    const el = get(s);
    el.focus();
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value").set.call(el, value);
    el.dispatchEvent(new InputEvent("input", { bubbles: true, data: value }));
    await wait();
  };
  const key = async (el, key, options = {}) => {
    el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...options }));
    await wait(20);
  };
  const box = ".composer textarea";
  const field =
    {
      files: ".ftab .file-find input",
      font: ".fontpick input",
      "task-edit": ".task-sheet textarea",
      pr: ".pfoot [role=menuitemradio]",
      model: ".picker-search input",
      // The inspector fixture has a disabled chat composer. Exercise IME on its commit field.
      commit: ".pfoot-row textarea",
      "changes-menu": ".pfoot-row textarea",
      "pr-merge": ".pfoot-row textarea",
      "split-remark": ".idiff .tf",
      diff: ".fileblk input:not([type=checkbox])",
      queue: ".queue textarea",
      rename: ".rename",
      search: ".pal input",
      find: ".find input",
      terminal: ".ttab .file-find input",
      browser: ".btab input.address",
    }[name] || (pane ? ".settings-nav .search input" : null);
  if (action === "prepare") {
    await wait(100);
    if (pane) {
      updateView((v) => {
        v.settings.pane = pane;
        v.settings.navigation = 123;
        v.settings.backgroundDaemon = true;
        if (pane === "ext") v.settings.mcp.push({
          name: "unavailable", scope: "fixture", target: "offline", failed: true, status: "offline",
        });
      });
    }
    if (["chat", "child", "find"].includes(name))
      updateView((v) => {
        v.palette = null;
        if (name === "find") v.current.find = { query: "test", count: 2, index: 1 };
        if (name === "child") {
          const item = Object.values(v.items.byId).find((i) => i.tool);
          delete item.parent;
          Object.assign(item.tool, {
            kind: "other",
            name: "task",
            title: "Agent",
            status: "in_progress",
            tasks: [{ id: "child", state: "run", description: "Test", steps: ["go test ./..."] }],
          });
        }
      });
    if (name === "approval")
      updateView((v) => {
        const r = Object.values(v.permissions.byId)[0];
        delete r.question;
        r.title = "Fixture";
        r.label = "Shell";
        r.description = "go test ./...";
        r.options[1].kind = "reject_once";
      });
    if (name === "model") {
      updateView((v) => {
        v.current.models = Array.from({ length: 10 }, (_, i) => ({ id: "m" + i, name: "Fixture " + i }));
        v.current.efforts = [];
      });
      await wait();
      await click(".pk-model button");
    }
    if (name === "image")
      updateView((v) => {
        v.composer.imageWarning = window.imageWarning;
        v.composer.attachments = [{ id: "img", name: "image.png", kind: "image" }];
      });
    if (name === "queue") {
      updateView((v) => {
        v.palette = null;
        v.current.state = "running";
        v.composer.busy = true;
        const text = language === "en" ? "Run the tests after this change" : "改完后跑一次测试";
        v.composer.queued = [{ id: "q", text, original: text, editable: true, sendable: true }];
      });
      await wait();
      await click(".qi button");
    }
    if (name === "files") {
      const f = get(".fview");
      f.focus();
      await key(f, "f", { code: "KeyF", metaKey: true });
      await wait();
    }
    if (name === "font") {
      for (let i = 0; i < 50 && !$(".fontpick button"); i++) await wait(20);
      await click(".fontpick button");
    }
    if (name === "task-edit") await click(".tb-end button");
    if (name === "rename") get(".tb .tt b").dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
    if (name === "mention" || name === "slash") await type(box, name === "mention" ? "@src" : "/");
    if (name === "history") await type(box, "@src/main.ts S6 测试 " + "long-message".repeat(85));
    if (name.startsWith("composer-")) {
      assert(!$(".composer-size"), "expand visible on empty draft");
      const initial = get(".composer").offsetHeight;
      await type(box, "第一行");
      const input = get(".composer-field");
      const expand = get(".composer-size");
      const send = get(".composer .send");
      assert(get(".composer").offsetHeight === initial, "single line changed composer height");
      assert(input.offsetTop + input.offsetHeight + 10 <= expand.offsetTop && expand.offsetTop === send.offsetTop,
        "two-row composer");
      assert(expand.offsetWidth === 30 && send.offsetWidth === 30 &&
        send.offsetLeft - expand.offsetLeft - expand.offsetWidth === 2, "button spacing");
      if (name === "composer-expanded") {
        get(box).setSelectionRange(1, 2);
        await click(".composer-size");
        assert(get(box).selectionStart === 1 && get(box).selectionEnd === 2, "lost selection");
        get(box).setSelectionRange(3, 3);
      }
    }
    if (name === "split-remark") {
      await click(".pane-bar .more-menu > button");
      await click(".pane-bar .more-menu [role=menuitemcheckbox]");
      await click(".beside .dl.a2 button.n");
      await type(field, "review");
      assert(get(field).previousElementSibling.matches(".srow"), "split editor position");
    }
    if (name === "diff") {
      await click(".idiff .dl.a2 button.n");
      assert(get(field).previousElementSibling.matches(".dl.a2"), "unified editor position");
      await type(field, "review");
    }
    if (name === "changes-menu") {
      updateView((v) => { v.inspector.revision = "aaace7ca"; });
      await wait();
      await click(".pane-bar .more-menu > button");
      assert(get(".pane-bar .more-menu .mono").textContent === "aaace7ca", "revision missing");
    }
    if (name === "pr") await click(".pfoot .split-btn button[aria-haspopup]");
    if (name === "pr-merge") {
      updateView((v) => Object.assign(v.inspector, {
        prLink: "https://fixture.invalid/pull/11", prLabel: "PR #11", prState: "open",
        branch: "feature/search", mergeHead: "a".repeat(40),
      }));
    }
    if (name === "terminal") {
      await wait(180);
      await click(".ttab .pane-bar [data-find]");
    }
    if (name === "browser" && !$(field)) await click(".btab [role=tab]");
    await wait(small ? 90 : 250);
    if (name === "background") {
      const row = [...document.querySelectorAll(".fr")].find((x) =>
        /退出后继续运行|Keep running after quitting/.test(x.textContent),
      );
      assert(row, "daemon section");
      row.scrollIntoView({ block: "center" });
      await wait();
    }
    if (field) get(field);
    if (name === "task-edit")
      assert(get(".task-sheet .sbtns").getBoundingClientRect().bottom <= innerHeight, "clipped task actions");
    if (name === "settings-ext")
      for (const row of document.querySelectorAll(".fr"))
        assert(row.scrollWidth <= row.clientWidth + 1, "clipped server actions");
    if (small)
      assert(
        document.documentElement.dataset.motion === "reduce" && document.documentElement.style.zoom === "1.1",
        "zoom and motion preferences",
      );
    assert(document.documentElement.lang === language, "language");
    const visible = (el) => el.getClientRects().length && !el.closest("[hidden],[inert]");
    const describe = (el) => el.tagName + "." + el.className + " " + el.innerText.slice(0, 28);
    return {
      body: document.body.innerText.slice(0, 900),
      overflow: [...document.querySelectorAll("button,label,.fr,.pcol,.thumbs,.cfoot,.tb,.sheet,.pop")]
        .filter((el) => visible(el) && el.scrollWidth > el.clientWidth + 3 && el.clientWidth > 0)
        .map(describe),
      unnamed: [...document.querySelectorAll("button,input,textarea,select")]
        .filter(
          (el) =>
            visible(el) &&
            !(
              // The disclosure arrow duplicates its keyboard-accessible file button.
              (el.matches('.tw[aria-hidden=true][tabindex="-1"]') &&
                el.parentElement.querySelector("button.name[aria-expanded]:enabled:not([tabindex='-1'])")?.innerText.trim()) ||
              el.innerText.trim() ||
              el.title ||
              el.placeholder ||
              el.getAttribute("aria-label") ||
              el.getAttribute("aria-labelledby") ||
              el.labels?.length
            ),
        )
        .map(describe),
    };
  }
  const target = field ? get(field) : $(".composer textarea:enabled") || $("button:enabled");
  assert(target, "key target");
  target.focus();
  const sent = () =>
    calls.filter(([k]) =>
      /^(submit|commit|commitAndPR|setModel|reviewLine|browse|answerQuestion|respondPermission|saveAutomation|rename|cancel|runCommand)$/.test(
        k,
      ),
    );
  for (const opt of [{ isComposing: true }, { keyCode: 229 }]) {
    const before = sent().length;
    for (const k of ["ArrowDown", "Enter", "Escape", "1"]) {
      await key(target, k, { ...opt, metaKey: k === "Enter" && ["commit", "task-edit"].includes(name) });
      assert(before === sent().length, "IME " + k + " dispatched " + sent().at(-1)?.[0]);
      assert(target.isConnected && document.activeElement === target, "IME " + k + " lost focus");
    }
  }
  if (["files", "font", "terminal", "rename", "queue"].includes(name)) {
    await key(target, "Escape");
    await wait(220);
    assert(!$(field), "Escape did not close editor");
  }
  if (name === "chat") {
    await click(".tb-end button[aria-expanded]");
    await click(".tb-end [role=menuitem]");
    await type(".rename", "Edited from menu");
    get(".rename").blur();
    await wait();
    assert(sent().length === 1 && sent()[0][2] === "Edited from menu", "menu rename on blur");
  }
  if (name === "rename") {
    assert(sent().length === 0, "Escape saved a title");
    const title = get(".session-name b");
    assert(getComputedStyle(title).getPropertyValue("--app-region").trim() === "no-drag", "draggable title");
    await click(".session-name button");
    await type(field, "S6 title");
    await key(get(field), "Enter");
    assert(sent().length === 1 && sent()[0][2] === "S6 title", "title not saved");
  }
  if (name === "queue") {
    await click(".qi button");
    await type(field, "S6 queued");
    await click(".queue-edit button[type=submit]");
    assert(
      calls.some(([k, id, text]) => k === "changeQueued" && id === "q" && text === "S6 queued"),
      "queue update",
    );
  }
  if (name === "find") {
    const count = get(".find .l2").getBoundingClientRect();
    const input = target.getBoundingClientRect();
    assert(
      count.left - input.right >= 8 && Math.abs(count.top + count.height / 2 - input.top - input.height / 2) < 2,
      "find alignment",
    );
    const action = ".find input + button";
    const clear = get(action).getAttribute("aria-label");
    assert(clear && !calls.some(([k]) => k === "find" || k === "shortcut"), "IME triggered find");
    await click(action);
    assert(!target.value && document.activeElement === target, "clear lost focus");
    assert(get(action).getAttribute("aria-label") !== clear, "missing undo");
    await click(action);
    assert(target.value === "test" && document.activeElement === target, "undo lost query or focus");
    const queries = calls.filter(([k]) => k === "find").map(([, q, close]) => [q, close]);
    assert(JSON.stringify(queries) === JSON.stringify([["", false], ["test", false]]), "find bridge calls");
    await click(action);
    await type(field, "新词");
    await type(field, "");
    assert(!$(action), "stale undo after new query");
  }
  if (name === "pr-merge") {
    const buttons = ".pr-merge button";
    assert(document.querySelectorAll(buttons).length === 2, "missing merge choices");
    for (const [i, strategy] of ["merge", "squash"].entries()) {
      await click(buttons + ":nth-of-type(" + (i + 1) + ")");
      assert(calls.filter(([k]) => k === "mergePR").length === i, "merge before confirmation");
      await click('[role=alertdialog] .sbtns button:last-child');
      await wait(350);
      const requests = calls.filter(([k]) => k === "mergePR");
      const [, url, head, method] = requests.at(-1) ?? [];
      assert(requests.length === i + 1 && url === "https://fixture.invalid/pull/11" &&
        head === "a".repeat(40) && method === strategy, "wrong PR target or strategy");
    }
    updateView((v) => { v.inspector.merging = true; });
    await wait();
    assert(document.querySelectorAll(buttons + ":disabled").length === 2, "duplicate merge possible");
  }
  if (name === "settings-ext") {
    assert(get(".mcp-failure summary").textContent === (language === "zh-Hans" ? "连接失败" : "Connection failed"), "MCP status");
    await click(".mcp-failure summary");
    assert(get(".mcp-failure").open && get(".mcp-failure div").innerText.length > 0, "MCP error detail");
  }
  if (name === "history") {
    const mirror = get(".composer-hl");
    assert(target.clientWidth === mirror.clientWidth && target.scrollHeight === mirror.scrollHeight, "composer mirror wrapping");
    assert(parseFloat(getComputedStyle(target).paddingRight) >= 12, "composer scrollbar clearance");
    const edge = get(".composer").getBoundingClientRect().right - target.getBoundingClientRect().right;
    assert(edge >= 0 && edge <= 12, "composer scrollbar too far from edge");
    const send = get(".composer .send");
    const rect = send.getBoundingClientRect();
    assert(send.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)), "blocked send");
    target.scrollTop = target.scrollHeight;
    await wait();
    assert(target.scrollTop > 0 && mirror.scrollTop === target.scrollTop, "composer mirror scroll");
    await key(target, "Enter");
    assert(sent().length === 1, "send A");
    const id = sent()[0][1];
    const swap = async (id) => {
      updateView((v) => {
        v.current.id = id;
        v.composer.draftFor = id;
        v.composer.draft = "";
      });
      await wait();
    };
    await swap("B");
    await key(get(box), "ArrowUp");
    assert(!get(box).value, "history leaked to B");
    await swap(id);
    await key(get(box), "ArrowUp");
    await wait();
    assert(get(box).value === sent()[0][2], "missing A history");
  }
  if (name === "image") {
    await type(box, "test");
    await key(target, "Enter");
    assert(get(".composer .send").disabled && !sent().length, "unsupported image sent");
  }
  if (name === "task-edit") {
    await key(target, "Enter", { metaKey: true });
    assert(sent().length === 1, "task save");
  }
  if (name === "pr") {
    await key(target, "End");
    assert(
      document.activeElement === document.querySelector(".pfoot [role=menuitemradio]:last-child"),
      "PR menu navigation",
    );
  }
  if (name === "composer-expanded") {
    await key(target, "Enter");
    assert(!sent().length && target.value.includes("\n"), "expanded Enter must break line");
    await type(box, "");
    assert(get(".composer-size").getAttribute("aria-expanded") === "true", "lost collapse button");
    await type(box, "send");
    await key(target, "Enter", { metaKey: true });
    assert(sent().length === 1 && !$(".composer-size") && !$(".composer.expanded"), "expanded submit");
  }
  if (name === "composer-size") {
    await click(".composer-size");
    await click(".composer-size");
    assert(target.value === "第一行", "draft lost on collapse");
    await key(target, "Enter");
    assert(sent().length === 1, "compact submit");
  }
  if (name === "diff" || name === "split-remark") {
    if (name === "split-remark") {
      await click(".pane-bar .more-menu > button");
      await click(".pane-bar .more-menu [role=menuitemcheckbox]");
      assert(get(field).value === "review" && get(field).previousElementSibling.matches(".dl.a2"), "draft after switching view");
    }
    await key(get(field), "Enter");
    assert(sent().length === 1 && sent()[0][2] === "new" && sent()[0][3] === 1, "wrong comment side");
    await click(".idiff .dl.d2 button.n");
    await key(get(field), "Escape");
    assert(!$(field) && sent().length === 1, "comment cancel");
  }
  if (name === "commit") {
    await key(target, "Enter", { metaKey: name === "commit" });
    assert(sent().length === 1, "normal Enter");
  }
  if (name === "question" || name === "approval") {
    await key(target, "1");
    assert(sent().length === 1, "keyboard answer");
  }
  if (name === "model") {
    await type(field, "Fix");
    await key(target, "Escape");
    assert(target.isConnected && !target.value, "Escape should clear first");
    await key(target, "Escape");
    for (let i = 0; i < 25 && $(field); i++) await wait(20);
    assert(!$(field), "Escape should close");
  }
  if (name === "mention" || name === "slash") {
    get(".slash [role=option]");
    await key(target, "ArrowDown");
    await key(target, "Tab");
    await wait();
    assert(target.value.endsWith(" "), "completion");
  }
  if (name === "settings-general") {
    for (const q of ["后台", "语言", "daemon", "language", "推理", "quota"]) {
      await type(field, q);
      const rows = document.querySelectorAll(".settings-nav button.row");
      assert(rows.length === 1, "search " + q + " found " + rows.length);
      rows[0].click();
      await wait();
      assert(rows[0].classList.contains("on"), "wrong pane " + q);
    }
  }
}
