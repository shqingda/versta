import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, expect, test, vi } from "vitest";
import type { TaskView } from "./mygo";

type HookHost = {
  refs: Array<{ current: unknown }>;
  states: unknown[];
  refIdx: number;
  stateIdx: number;
};

const hookState = vi.hoisted(() => ({ host: null as HookHost | null }));
const mocks = vi.hoisted(() => ({
  act: vi.fn((p: unknown) => p),
  actOnPlan: vi.fn(),
  confirmPlanCommands: vi.fn(),
  expectPlanFailure: vi.fn(),
  jumpToPlanStep: vi.fn(),
  jumpToPlanItem: vi.fn(),
}));

vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  return {
    ...actual,
    useRef: <T,>(initial: T) => {
      const h = hookState.host;
      if (!h) return actual.useRef(initial);
      const i = h.refIdx++;
      if (!(i in h.refs)) h.refs[i] = { current: initial };
      return h.refs[i] as { current: T };
    },
    useState: <T,>(initial: T | (() => T)) => {
      const h = hookState.host;
      if (!h) return actual.useState(initial);
      const i = h.stateIdx++;
      if (!(i in h.states)) {
        h.states[i] = typeof initial === "function" ? (initial as () => T)() : initial;
      }
      const set = (next: T | ((prev: T) => T)) => {
        h.states[i] = typeof next === "function" ? (next as (prev: T) => T)(h.states[i] as T) : next;
      };
      return [h.states[i] as T, set] as const;
    },
    useLayoutEffect: (fn: () => void, deps?: unknown[]) => {
      if (!hookState.host) return actual.useLayoutEffect(fn, deps);
    },
  };
});

vi.mock("./actions", () => ({ act: mocks.act }));
vi.mock("./hooks", () => ({ useView: vi.fn() }));
vi.mock("./mygo", () => ({
  Versta: {
    actOnPlan: mocks.actOnPlan,
    confirmPlanCommands: mocks.confirmPlanCommands,
    expectPlanFailure: mocks.expectPlanFailure,
    jumpToPlanStep: mocks.jumpToPlanStep,
    jumpToPlanItem: mocks.jumpToPlanItem,
  },
}));
vi.mock("./locales", () => ({
  messages: {
    plan: () => "Plan",
    taskPaused: () => "Paused",
    planVerificationTitle: () => "Verification & Blockers",
    planReviewTitle: () => "Independent Review",
    planCommands: () => "Commands",
    taskExpectFailure: () => "Expected to Fail",
    taskVerify: () => "Verify",
  },
}));

import { TaskCard } from "./components/dock/Cards";

function renderTaskElement(task: TaskView, host: HookHost = { refs: [], states: [], refIdx: 0, stateIdx: 0 }): ReactElement {
  host.refIdx = 0;
  host.stateIdx = 0;
  hookState.host = host;
  try {
    return TaskCard({ task }) as ReactElement;
  } finally {
    hookState.host = null;
  }
}

function collectElements(
  node: ReactNode,
  out: ReactElement<Record<string, unknown>>[] = [],
): ReactElement<Record<string, unknown>>[] {
  if (Array.isArray(node)) {
    for (const child of node) collectElements(child, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const el = node as ReactElement<Record<string, unknown>>;
  out.push(el);
  // Expand function components like Button to inspect their rendered buttons too.
  if (typeof el.type === "function") {
    const rendered = (el.type as (props: Record<string, unknown>) => ReactNode)(el.props);
    collectElements(rendered, out);
  } else if (el.props.children !== undefined) {
    collectElements(el.props.children as ReactNode, out);
  }
  return out;
}

function textOf(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textOf).join("");
  if (isValidElement(node)) {
    const props = node.props as { children?: ReactNode };
    return textOf(props.children);
  }
  return "";
}

beforeEach(() => {
  mocks.act.mockClear();
  mocks.actOnPlan.mockReset().mockResolvedValue(undefined);
  mocks.confirmPlanCommands.mockReset().mockResolvedValue(undefined);
  mocks.expectPlanFailure.mockReset().mockResolvedValue(undefined);
  mocks.jumpToPlanStep.mockReset().mockResolvedValue(undefined);
  mocks.jumpToPlanItem.mockReset().mockResolvedValue(undefined);
});

test("a paused plan exposes Resume and collapsed summary without opening the progress list", () => {
  const task: TaskView = {
    id: "p",
    title: "Review",
    stage: "paused",
    paused: true,
    status: "1/2",
    summary: "Stopped at step 2: turn ended before completion",
    tone: "warn",
    action: "resume",
    label: "Resume",
    rows: [
      { text: "First", status: "Done", state: "completed", target: "plan:p:1" },
      { text: "Second", status: "Paused", state: "in_progress", target: "plan:p:2" },
    ],
  };
  const html = renderToStaticMarkup(<TaskCard task={task} />);
  expect(html).toContain('aria-expanded="false"');
  const [header, list] = html.split('class="m-fold shut"');
  expect(header).toContain("Paused");
  expect(header).toContain("Resume");
  expect(header).toContain("Stopped at step 2: turn ended before completion");
  expect(list).toContain("Second");
  expect(list).not.toContain("Resume");
});

test("paused status string already prefixed with Paused does not duplicate Paused badge", () => {
  const task: TaskView = {
    id: "p-dup",
    title: "Migrate",
    stage: "paused",
    paused: true,
    status: "Paused · 1/3",
    action: "resume",
    label: "Resume",
    rows: [{ text: "Step 1", status: "Done", state: "completed", target: "plan:p-dup:1" }],
  };
  const html = renderToStaticMarkup(<TaskCard task={task} />);
  expect(html.match(/Paused/g)).toHaveLength(1);
});

test("blocked stage shows Rework + Verify with ZERO accept or waive buttons", () => {
  const task: TaskView = {
    id: "p-blk",
    title: "Strict Plan",
    stage: "blocked",
    status: "Blocked · 7/7",
    summary: "Terminal output read only; command exit unconfirmed.",
    tone: "bad",
    action: "rework",
    label: "Rework",
    secondaryAction: "verify",
    secondaryLabel: "Verify",
    rows: [{ text: "All 7 steps self-reported", status: "Done", state: "completed", target: "plan:p-blk:1" }],
    checks: [
      { id: "chk-1", title: "go test ./...", status: "Unverified", state: "unverified", target: "plan-checks:p-blk" },
    ],
  };
  const html = renderToStaticMarkup(<TaskCard task={task} />);
  const [header] = html.split('class="m-fold shut"');
  expect(header).toContain("Rework");
  expect(header).toContain("Verify");
  expect(header).toContain("Terminal output read only");
  expect(html.toLowerCase()).not.toContain("waive");
  expect(html.toLowerCase()).not.toContain("force");
  expect(html.toLowerCase()).not.toContain("skip check");
  expect(html.toLowerCase()).not.toContain("confirm acceptance");

  // Even if malformed data tries to inject accept or waive on a blocked plan, TaskCard refuses them.
  const forged: TaskView = {
    ...task,
    action: "accept",
    label: "Force Accept",
    secondaryAction: "waive",
    secondaryLabel: "Waive Checks",
  };
  const forgedHtml = renderToStaticMarkup(<TaskCard task={forged} />);
  expect(forgedHtml).not.toContain("Force Accept");
  expect(forgedHtml).not.toContain("Waive Checks");
});

test("pending_review stage exposes Independent Review primary action", () => {
  const task: TaskView = {
    id: "p-rev",
    title: "Verify & Review",
    stage: "pending_review",
    status: "Pending Review · 3/3",
    summary: "Checks passed; awaiting independent review",
    tone: "warn",
    action: "review",
    label: "Independent Review",
    secondaryAction: "rework",
    secondaryLabel: "Rework",
    rows: [{ text: "Step 1", status: "Done", state: "completed", target: "plan:p-rev:1" }],
  };
  const html = renderToStaticMarkup(<TaskCard task={task} />);
  expect(html).toContain('aria-expanded="false"');
  expect(html).toContain("Independent Review");
  expect(html).toContain("Rework");
  expect(html).toContain("Checks passed; awaiting independent review");
});

test("pending_acceptance stage renders Confirm Acceptance and Rework buttons and dispatches actOnPlan", () => {
  const task: TaskView = {
    id: "p-acc", binding: "b1", reviewId: "r1",
    title: "Release Prep",
    stage: "pending_acceptance",
    status: "Pending Acceptance · 2/2",
    summary: "Mandatory checks and independent review passed. Please confirm acceptance.",
    tone: "ok",
    action: "accept",
    label: "Confirm Acceptance",
    secondaryAction: "rework",
    secondaryLabel: "Rework",
    rows: [
      { text: "Implement fix", status: "Done", state: "completed", target: "plan:p-acc:1" },
      { text: "Run verification", status: "Done", state: "completed", target: "plan:p-acc:2" },
    ],
    checks: [
      { id: "c1", title: "go test ./...", status: "Passed (exit 0)", state: "passed", target: "plan-checks:p-acc" },
    ],
    review: {
      status: "Approved",
      state: "approved",
      summary: "Independent read-only review passed with 0 findings",
      target: "plan-review:p-acc",
    },
  };

  const html = renderToStaticMarkup(<TaskCard task={task} />);
  const [header] = html.split('class="m-fold shut"');
  expect(header).toContain("Confirm Acceptance");
  expect(header).toContain("Rework");
  expect(header).toContain("Mandatory checks and independent review passed");

  const tree = renderTaskElement(task);
  const buttons = collectElements(tree).filter((el) => el.type === "button");
  const acceptBtn = buttons.find((b) => textOf(b.props.children as ReactNode) === "Confirm Acceptance");
  const reworkBtn = buttons.find((b) => textOf(b.props.children as ReactNode) === "Rework");
  expect(acceptBtn).toBeDefined();
  expect(reworkBtn).toBeDefined();

  (acceptBtn!.props.onClick as () => void)();
  expect(mocks.actOnPlan).toHaveBeenCalledWith("p-acc", "accept", "b1", "r1");
  (reworkBtn!.props.onClick as () => void)();
  expect(mocks.actOnPlan).toHaveBeenCalledWith("p-acc", "rework", "b1", "r1");
});

test("accepted stage renders accepted badge without mutating buttons", () => {
  const task: TaskView = {
    id: "p-done",
    title: "Done Plan",
    stage: "accepted",
    accepted: true,
    status: "Accepted · 2/2",
    tone: "ok",
    rows: [{ text: "Step 1", status: "Done", state: "completed", target: "plan:p-done:1" }],
  };
  const html = renderToStaticMarkup(<TaskCard task={task} />);
  expect(html).toContain("Accepted · 2/2");
  expect(html).not.toContain('class="task-actions"');
});

test("clicking step rows calls jumpToPlanStep and clicking check/review rows calls jumpToPlanItem", () => {
  const task: TaskView = {
    id: "p-jump",
    title: "Jump Test",
    stage: "pending_acceptance",
    status: "Pending Acceptance · 2/2",
    action: "accept",
    label: "Confirm Acceptance",
    rows: [
      { text: "Step one", status: "Done", state: "completed", target: "plan:p-jump:1" },
      { text: "Step two", status: "Done", state: "completed", target: "plan:p-jump:2" },
    ],
    checks: [
      { id: "chk-unit", title: "bun run test", status: "Passed", state: "passed", target: "plan-checks:p-jump" },
    ],
    review: {
      status: "Approved",
      state: "approved",
      summary: "All good",
      target: "plan-review:p-jump",
    },
  };

  const tree = renderTaskElement(task);
  const buttons = collectElements(tree).filter((el) => el.type === "button");

  const step2Btn = buttons.find((b) => textOf(b.props.children as ReactNode).includes("Step two"));
  expect(step2Btn).toBeDefined();
  (step2Btn!.props.onClick as () => void)();
  expect(mocks.jumpToPlanStep).toHaveBeenCalledWith("p-jump", 2);

  const checkBtn = buttons.find((b) => textOf(b.props.children as ReactNode).includes("bun run test"));
  expect(checkBtn).toBeDefined();
  (checkBtn!.props.onClick as () => void)();
  expect(mocks.jumpToPlanItem).toHaveBeenCalledWith("p-jump", "plan-checks:p-jump");

  const reviewBtn = buttons.find((b) => textOf(b.props.children as ReactNode).includes("All good"));
  expect(reviewBtn).toBeDefined();
  (reviewBtn!.props.onClick as () => void)();
  expect(mocks.jumpToPlanItem).toHaveBeenCalledWith("p-jump", "plan-review:p-jump");
});

const press = (tree: ReactElement, label: string) => {
  const button = collectElements(tree).find((el) => el.type === "button" && textOf(el.props.children as ReactNode) === label);
  expect(button, label).toBeDefined();
  (button!.props.onClick as () => void)();
};

test("approving sends the commands as they are in the box", () => {
  const task: TaskView = {
    id: "p", title: "Fix", stage: "review_plan", status: "Review", action: "approve", label: "Approve",
    rows: [], commands: ["go test ./..."], editCommands: true,
  };
  const host: HookHost = { refs: [], states: [], refIdx: 0, stateIdx: 0 };
  const box = collectElements(renderTaskElement(task, host)).find((el) => el.type === "textarea");
  expect(box?.props.value).toBe("go test ./...");
  (box!.props.onChange as (e: unknown) => void)({ target: { value: "go vet ./...\nmake" } });
  press(renderTaskElement(task, host), "Approve");
  expect(mocks.confirmPlanCommands).toHaveBeenCalledWith("p", "approve", "go vet ./...\nmake");
});

test("verifying shows unconfirmed commands before it runs them, and never runs none", () => {
  const task: TaskView = {
    id: "p", title: "Fix", stage: "blocked", status: "Blocked", action: "rework", label: "Rework",
    secondaryAction: "verify", secondaryLabel: "Verify", rows: [], commands: ["make"], editCommands: true,
  };
  const host: HookHost = { refs: [], states: [], refIdx: 0, stateIdx: 0 };
  press(renderTaskElement(task, host), "Verify");
  expect(mocks.confirmPlanCommands).not.toHaveBeenCalled();
  press(renderTaskElement(task, host), "Verify");
  expect(mocks.confirmPlanCommands).toHaveBeenCalledWith("p", "verify", "make");

  mocks.confirmPlanCommands.mockClear();
  const none = { refs: [], states: [], refIdx: 0, stateIdx: 0 };
  press(renderTaskElement({ ...task, commands: [] }, none), "Verify");
  press(renderTaskElement({ ...task, commands: [] }, none), "Verify");
  expect(mocks.confirmPlanCommands).not.toHaveBeenCalled();
});

test("a failed command can be marked, and running work can be stopped", () => {
  const task: TaskView = {
    id: "p", title: "Fix", stage: "blocked", status: "Blocked", action: "stop", label: "Stop", pending: true,
    rows: [], commands: ["make"], confirmed: true, failures: [{ callId: "c1", command: "go test -run Bug" }],
  };
  const tree = renderTaskElement(task);
  press(tree, "Expected to Fail");
  expect(mocks.expectPlanFailure).toHaveBeenCalledWith("p", "c1");
  const stop = collectElements(tree).find((el) => el.type === "button" && textOf(el.props.children as ReactNode) === "Stop");
  expect(stop?.props.disabled).toBe(false);
  press(tree, "Stop");
  expect(mocks.actOnPlan).toHaveBeenCalledWith("p", "stop", "", "");
});
