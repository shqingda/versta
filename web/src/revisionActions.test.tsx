import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import type { InspectorView } from "./mygo";

vi.mock("./actions", () => ({ act: vi.fn() }));
vi.mock("./mygo", () => ({ Versta: {} }));
vi.mock("./locales", () => ({ messages: {
  checkRevision: () => "Test commit", runNow: () => "Run", close: () => "Close", publishChecked: () => "Publish",
} }));

import { RevisionActions } from "./components/inspector/RevisionActions";

const html = (insp: Partial<InspectorView>) =>
  renderToStaticMarkup(<RevisionActions insp={insp as InspectorView} close={() => {}} />);

test("a stale result identifies the old commit and the new test target separately", () => {
  const markup = html({
    revision: "abcdef012345", testSummary: "Retest needed, tests passed on 12345678", testStale: true,
    result: { head: "12345678abcd", command: "make test", passed: true, output: "ok" },
  });
  expect(markup).toContain("Retest needed, tests passed on 12345678");
  expect(markup).toContain("Test commit abcdef01");
  expect(markup).toContain("make test");
  expect(markup).not.toContain("Publish");
});

test("a restored receipt has no previous command or publication action", () => {
  const markup = html({ revision: "12345678abcd", testSummary: "Tests passed on 12345678" });
  expect(markup).toContain("Tests passed on 12345678");
  expect(markup).not.toContain("<pre");
  expect(markup).not.toContain("Publish");
});

test("a failed workspace read exposes no runnable command", () => {
  const markup = html({ testSummary: "Retest needed", testStale: true });
  expect(markup).toContain("Retest needed");
  expect(markup).not.toContain("<form");
});
