import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import type { TaskView } from "./mygo";

vi.mock("./actions", () => ({ act: vi.fn() }));
vi.mock("./hooks", () => ({ useView: vi.fn() }));
vi.mock("./mygo", () => ({ Versta: {} }));
vi.mock("./locales", () => ({ messages: { language: () => "Language", plan: () => "Plan", planStoppedAt: () => "Stopped at", planCheck: () => "Check" } }));

import { TaskCard } from "./components/dock/Cards";
import { Tail } from "./components/transcript/Tail";

const rows = [
  { text: "First", status: "Done", state: "completed" },
  { text: "Second", status: "Done", state: "completed" },
];
const html = (task: Partial<TaskView>) =>
  renderToStaticMarkup(<TaskCard task={{ id: "p", title: "Fix", rows, done: 2, now: -1, ...task }} />);

test("a proposed plan is open, with its approval", () => {
  const got = html({ review: true, open: true, check: "Run it", action: "approve", label: "Approve" });
  expect(got).toContain('aria-expanded="true"');
  expect(got).toContain("Approve");
  expect(got).toContain("Run it");
});

test("a paused plan says why without being opened", () => {
  const got = html({ paused: true, done: 1, now: 1, summary: "Out of steps", action: "resume", label: "Resume" });
  const [header, list] = got.split('class="m-fold shut"');
  expect(header).toContain("Stopped at </span>Second");
  expect(header).toContain("1/2");
  expect(header).toContain("Out of steps");
  expect(header).toContain("Resume");
  expect(list).toContain("Second");
});

test("a plan that is over has only its list", () => {
  expect(html({}).match(/<button/g)).toHaveLength(1);
});

test("beside the conversation a plan shows every step under its name", () => {
  const task = { id: "p", title: "Fix", rows, done: 1, now: 1 } as TaskView;
  const side = renderToStaticMarkup(<TaskCard task={task} rail onRail={() => {}} />);
  expect(side).toContain('aria-expanded="true"');
  expect(side).toContain('class="plan-title">Fix<');
  // Folded, it is over the composer again with the step it is at.
  const folded = renderToStaticMarkup(<TaskCard task={{ ...task, open: true }} onRail={() => {}} />);
  expect(folded).toContain('aria-expanded="false"');
  expect(folded).not.toContain("plan-title");
});

test("what a command says is marked, not changed", () => {
  const said = "  ✓ a.spec.ts > keeps (x) (41 ms)\n✗ b.spec.ts\n\nDone in 1.2s\n< plain";
  const got = renderToStaticMarkup(<Tail text={said} />);
  expect(got.replace(/<[^>]+>/g, "").replace(/&gt;/g, ">").replace(/&lt;/g, "<")).toBe(said + "\n");
  expect(got).toContain('<b class="add">✓</b>');
  expect(got).toContain('<b class="del">✗</b>');
  expect(got).toContain("<i>(41 ms)</i>");
});

test("the next pending step has no running highlight", () => {
  const got = html({ now: -1, done: 0, next: "Next: First", rows: [{ text: "First", state: "pending", status: "Waiting" }] });
  expect(got).toContain("Next: First");
  expect(got).not.toContain("aria-current");
  expect(got).not.toContain("is-run");
});

test("approval keeps the current step with a stationary timer and a question mark", () => {
  const task = { now: 0, done: 0, rows: [{ text: "First", state: "asking", status: "Approve", took: "0:12" }] };
  const got = html({ ...task, open: true });
  expect(got).toContain('class="asking"');
  expect(got).toContain('aria-current="step"');
  expect(got).toContain('0:12');
  expect(got).not.toContain('role="timer"');
  expect(html(task).split('class="m-fold')[0]).toContain("is-ask");
});
