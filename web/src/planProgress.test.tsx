import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import type { TaskView } from "./mygo";

vi.mock("./actions", () => ({ act: vi.fn() }));
vi.mock("./hooks", () => ({ useView: vi.fn() }));
vi.mock("./mygo", () => ({ Versta: {} }));
vi.mock("./locales", () => ({ messages: { plan: () => "Plan", planStoppedAt: () => "Stopped at", planCheck: () => "Check" } }));

import { TaskCard } from "./components/dock/Cards";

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
