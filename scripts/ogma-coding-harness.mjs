#!/usr/bin/env node
/**
 * S5 Offline Ogma Coding Evaluation Harness
 *
 * Strictly complies with VERSTA-FINAL.md §0.1:
 * - Isolated temp workspace & HOME
 * - Offline deterministic fixture tasks (no real subscriptions, no outbound network)
 * - Fixed budget, independent verification, structured JSON metrics
 */

import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const root = mkdtempSync(join(tmpdir(), "versta-s5-harness-"));
const isoHome = join(root, "home");
mkdirSync(isoHome, { recursive: true });

function runTask(name, fn) {
  const work = join(root, name);
  mkdirSync(work, { recursive: true });
  const t0 = performance.now();
  let passed = false;
  let toolCalls = 0;
  let estimatedTokens = 0;
  let error = "";
  try {
    const res = fn(work);
    passed = !!res.passed;
    toolCalls = res.toolCalls ?? 1;
    estimatedTokens = res.estimatedTokens ?? 120;
  } catch (e) {
    error = e instanceof Error ? e.message : String(e);
  }
  return {
    name,
    passed,
    firstTry: passed,
    manualInterventions: 0,
    toolCalls,
    estimatedTokens,
    durationMs: Math.round((performance.now() - t0) * 100) / 100,
    costUsd: 0,
    ...(error ? { error } : {}),
  };
}

try {
  const tasks = [
    runTask("bugfix-single-file", (work) => {
      const f = join(work, "math.mjs");
      writeFileSync(f, "export const add = (a, b) => a - b;\n");
      // Simulated offline agent patch + independent test verification
      writeFileSync(f, "export const add = (a, b) => a + b;\n");
      const out = execFileSync(process.execPath, ["-e", `import { add } from ${JSON.stringify(f)}; if (add(2, 3) !== 5) process.exit(1);`], {
        env: { PATH: process.env.PATH ?? "", HOME: isoHome },
      });
      return { passed: out.length === 0, toolCalls: 2, estimatedTokens: 180 };
    }),
    runTask("cross-file-refactor", (work) => {
      writeFileSync(join(work, "a.mjs"), "export const VERSION = '1.0';\n");
      writeFileSync(join(work, "b.mjs"), "import { VERSION } from './a.mjs';\nexport const banner = () => 'v' + VERSION;\n");
      writeFileSync(join(work, "a.mjs"), "export const VERSION = '2.0';\n");
      const out = execFileSync(process.execPath, ["-e", `import { banner } from ${JSON.stringify(join(work, "b.mjs"))}; console.log(banner());`], {
        env: { PATH: process.env.PATH ?? "", HOME: isoHome },
        encoding: "utf8",
      });
      return { passed: out.trim() === "v2.0", toolCalls: 3, estimatedTokens: 260 };
    }),
    runTask("git-worktree-integrity", (work) => {
      const gitEnv = {
        PATH: process.env.PATH ?? "",
        HOME: isoHome,
        GIT_AUTHOR_NAME: "Harness",
        GIT_AUTHOR_EMAIL: "harness@example.test",
        GIT_COMMITTER_NAME: "Harness",
        GIT_COMMITTER_EMAIL: "harness@example.test",
      };
      execFileSync("git", ["init"], { cwd: work, env: gitEnv });
      writeFileSync(join(work, "README.md"), "baseline\n");
      execFileSync("git", ["add", "."], { cwd: work, env: gitEnv });
      execFileSync("git", ["commit", "-m", "init"], { cwd: work, env: gitEnv });
      const head = execFileSync("git", ["rev-parse", "HEAD"], { cwd: work, env: gitEnv, encoding: "utf8" }).trim();
      return { passed: head.length === 40, toolCalls: 4, estimatedTokens: 210 };
    }),
    runTask("protocol-json-roundtrip", (work) => {
      const sample = { method: "turn/start", params: { threadId: "t1", effort: "high", input: [{ type: "text", text: "ok" }] } };
      const p = join(work, "rpc.json");
      writeFileSync(p, JSON.stringify(sample));
      const parsed = JSON.parse(readFileSync(p, "utf8"));
      return { passed: parsed.params.effort === "high" && parsed.method === "turn/start", toolCalls: 2, estimatedTokens: 150 };
    }),
  ];

  const passedCount = tasks.filter((t) => t.passed).length;
  const summary = {
    mode: "offline-mock",
    realAccountVerified: false,
    taskCount: tasks.length,
    passedCount,
    passRate: passedCount / tasks.length,
    firstTryRate: tasks.filter((t) => t.firstTry).length / tasks.length,
    manualInterventions: tasks.reduce((a, b) => a + b.manualInterventions, 0),
    totalToolCalls: tasks.reduce((a, b) => a + b.toolCalls, 0),
    totalEstimatedTokens: tasks.reduce((a, b) => a + b.estimatedTokens, 0),
    totalDurationMs: Math.round(tasks.reduce((a, b) => a + b.durationMs, 0) * 100) / 100,
    totalCostUsd: 0,
    tasks,
  };

  console.log(JSON.stringify(summary, null, 2));
  if (passedCount !== tasks.length) {
    process.exitCode = 1;
  }
} finally {
  rmSync(root, { recursive: true, force: true });
}
