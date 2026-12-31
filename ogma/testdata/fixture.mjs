// An offline model for Ogma, for the tests: it needs no account. Loaded as
// a plugin of the test's Ogma home. What the prompt says chooses what the
// model does; anything else it echoes, in two pieces, after a thought.
//   "write PATH TEXT"     write_file
//   "edit PATH OLD NEW"   edit_file
//   "read PATH"           read_file
//   "run CMD"             shell; "run! CMD" outside the sandbox
//   "ask"                 ask_user: one question with options, one without
//   "call TOOL JSON"      that tool, an MCP server's say
//   "page [STEP, ...]"    Versta's page tool, a step at a time; then says all it said
//   "knows TEXT"          yes or no: whether its instructions have the text
//   "slow"                say "working" and wait to be stopped
//   "fail"                the model call fails
//   "flaky"               the model call fails twice, then echoes
//   "spin"                the same call without end
//   "delegate"            a subagent echoes "child task"
//   "parallel"            three subagents at once, each reading a file
//   "graph"               a task graph: read a.txt, then b.txt
//   "script JSON"         one reply after another from a list: text to end
//                         with, [TOOL, ARGS] a call, [[TOOL, ARGS], ...] several
//                         at once, {"fail": TEXT} a model call that fails.
//                         $id in the arguments is the last ID a result named.
//                         Goes on where it was at any later message.
//   "marathon NAME ROUNDS MS"  long work, MS between its calls: each round
//                         writes a part, checks it, mends it, checks it again
//                         and notes in NAME.progress that it is done; some
//                         have subagents, much output or a silent command.
//                         In plan mode it proposes that first. Any
//                         word from the user has it check NAME.progress
//                         and the first unfinished file before changing it.
let flaky = 0;
const scripts = new Map();
const marathons = new Map(), heard = new Map();
const pause = (ms, signal) => new Promise((ok, no) => {
  const t = setTimeout(ok, ms);
  signal.addEventListener("abort", () => (clearTimeout(t), no(signal.reason)), { once: true });
});

/** marathon is the next call of the long work, or what it says at its end. */
function marathon(name, rounds, plan, last) {
  let m = marathons.get(name);
  if (!m) {
    marathons.set(name, { round: 0, step: 0 });
    return ["read_file", { path: `${name}.progress` }];
  }
  const missing = last.isError && last.text === "File does not exist";
  if (!m.round) {
    const progress = missing ? 0 : Number(last.text.match(/^1: (\d+)\n2: $/)?.[1]);
    if (!Number.isInteger(progress) || progress > rounds)
      throw Error(`Cannot verify ${name}.progress: ${last.text}`);
    // The part before may be done and not yet said to be, in the plan.
    m.inspect = progress + 1;
    m.round = plan && progress ? progress : m.inspect;
    m.step = m.round === progress ? -1 : 0;
  }
  if (m.verifying) {
    if (last.isError || last.text.trim() !== "passed")
      throw Error(`Part ${m.round} did not pass: ${last.text}`);
    m.verifying = false;
  }
  while (m.round <= rounds) {
    const k = m.round, file = `${name}-${k}.txt`;
    const draft = `part ${k}\nvalue = wrong\n`, finished = `part ${k}\nvalue = ${k}\n`;
    if (m.inspect === k) {
      if (!m.reading) {
        m.reading = true;
        return ["read_file", { path: file }];
      }
      // read_file returns numbered lines. Refuse to replace any other content.
      if (!missing) {
        if (last.text === `1: part ${k}\n2: value = wrong\n3: `) m.draft = true;
        else if (last.text !== `1: part ${k}\n2: value = ${k}\n3: `)
          throw Error(`Unexpected local changes in ${file}`);
        m.found = true;
      }
      m.inspect = undefined;
    }
    const append = `echo "round ${k}" >> ${name}.log`;
    let record = `grep -q "value = ${k}$" ${file} && ${append}`;
    if (m.found) {
      // A crash can fall between appending the log and updating progress.
      // Accept exactly the previous or current log, and compare the entire file.
      const matches = n => n === 0 ? `test ! -e ${name}.log` :
        `seq 1 ${n} | sed 's/^/round /' | cmp -s - ${name}.log`;
      record = `printf '%s' '${finished}' | cmp -s - ${file} && { ${matches(k)} || { ${matches(k - 1)} && ${append}; }; }`;
    }
    const verify = ["shell", { command: `${record} && echo ${k} > ${name}.progress && echo passed` }];
    const steps = [
      plan && ["update_plan_step", { plan_id: plan, step: k, status: "in_progress" }],
      !m.found && ["write_file", { path: file, content: draft }],
      !m.found && ["shell", { command: `grep -q "value = ${k}$" ${file} && echo ok || (echo "FAIL ${file}: want ${k}"; exit 1)` }],
      !m.found && ["edit_file", { path: file, oldText: "value = wrong", newText: "value = " + k }],
      m.draft && ["write_file", { path: file, expected: draft, content: finished }],
      !m.found && k % 4 === 0 && ["shell", { command: "seq 1 3000" }],
      !m.found && k % 6 === 0 && ["read_file", { path: file }],
      !m.found && k % 10 === 0 && ["shell", { command: "sleep 3" }],
      verify,
      plan && ["update_plan_step", { plan_id: plan, step: k, status: "completed" }],
    ].filter(Boolean);
    if (m.step < 0) m.step = steps.length - 1;
    if (m.step < steps.length) {
      const next = steps[m.step++];
      m.verifying = next === verify;
      return next;
    }
    m.round++;
    m.step = 0;
    m.found = m.draft = false;
  }
  if (m.told) return;
  m.told = true;
  return `All ${rounds} rounds of ${name} are done.`;
}

export default {
  id: "versta-fixture",
  apiVersion: 1,
  setup(host) {
    const usage = { input: 1200, output: 34, cost: 0.01 };
    const checkpoints = new Set();
    let reads = 0;
    host.registerProvider("fixture", async () => ({
      id: "fixture",
      model: "m",
      contextWindow: 32000,
      supportsImages: true,
      async *stream({ system, messages, tools, signal, sessionId }) {
        signal.throwIfAborted();
        const done = (text, more) => ({ type: "done", message: { role: "assistant", text, timestamp: 1, ...more }, usage });
        const call = (name, args) => done("", { toolCalls: [{ id: "call-" + messages.length, name, arguments: args }] });
        if (system.startsWith("You name conversations")) {
          yield { type: "text", text: "Fixture title" };
          return yield done("Fixture title");
        }
        const told = messages.findLastIndex(m => m.role === "user" && m.text.startsWith("script ["));
        const line = messages[told]?.text.split("\n")[0];
        if (line && scripts.get(sessionId)?.line !== line)
          scripts.set(sessionId, { line, replies: JSON.parse(line.slice(7)), at: messages.slice(told).filter(m => m.role === "assistant").length });
        // A session made by a compaction goes on where the old one was.
        const from = messages[0]?.text.match(/^Continuation summary from session ([0-9a-f-]{36})/)?.[1];
        const script = scripts.get(sessionId) ?? scripts.get(from);
        if (scripts.size && system.startsWith("Create a faithful continuation summary"))
          return yield done("The user asked for the script. Go on with it.");
        if (script && !system.startsWith("You suggest the next prompt")) {
          const next = script.replies[script.at++] ?? "script over";
          if (next.fail) throw Error(next.fail);
          await pause(5, signal);
          if (typeof next === "string") {
            yield { type: "text", text: next };
            return yield done(next);
          }
          if ("cut" in next) {
            if (next.cut) yield { type: "text", text: next.cut };
            return yield { ...done(next.cut), truncated: true };
          }
          const id = messages.map(m => (m.role === "tool" ? /[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/ : /(?<=^- )[0-9a-f-]{36}(?=: )/m).exec(m.text)?.[0]).findLast(Boolean);
          const calls = (Array.isArray(next[0]) ? next : [next]).map(([name, args], i) =>
            ({ id: `s${script.at}-${i}`, name, arguments: JSON.parse(JSON.stringify(args).replaceAll("$id", id)) }));
          return yield done("", { toolCalls: calls });
        }
        const works = messages.flatMap(m => m.role === "user" ? [...m.text.matchAll(/marathon ([a-z]+) (\d+) (\d+)/g)] : []).at(-1);
        if (system.startsWith("Create a faithful continuation summary") && works)
          return yield done("The user asked: " + works[0] + ". Go on with it.");
        if (system.startsWith("Create a faithful continuation summary") && reads)
          return yield done("Completed earlier reads. Continue from the next file.");
        const last = messages.at(-1);
        if (messages.some(m => m.role === "user" && m.text === "rolling fixture")) {
          if (messages[0].text.startsWith("Continuation summary"))
            checkpoints.add(messages[0].text);
          if (reads < 7) {
            const path = "part-" + (++reads) + ".txt";
            return yield done("", { toolCalls: [{ id: "read-" + reads, name: "read_file", arguments: { path } }] });
          }
          const text = "rolling complete " + checkpoints.size;
          yield {type:"text", text};
          return yield done(text);
        }
        if (works) {
          const [, name, rounds, ms] = works;
          const approved = messages.flatMap(m => m.role === "user" ? [...m.text.matchAll(/approved plan ([0-9a-f-]{36})/g)] : []).at(-1)?.[1];
          if (last.role === "user" && last.text.startsWith("plan marathon"))
            return yield call("submit_plan", { title: last.text.slice(5), steps: Array.from({ length: +rounds }, (_, i) => "Part " + (i + 1)), validation: "Every part passes" });
          // What was cut off is looked up again rather than taken as done.
          // After a compaction the same words come last again.
          if (last.role === "user" && heard.get(name) !== last.text) {
            heard.set(name, last.text);
            if (!marathons.get(name)?.told) marathons.delete(name);
          }
          const proposed = !approved && messages.some(m => m.role === "user" && m.text.startsWith("plan marathon"));
          const next = !proposed && marathon(name, +rounds, approved, last);
          if (next) {
            const m = marathons.get(name);
            const words = Array.isArray(next) ? (m?.step === 2 ? `Working on part ${m.round} of ${rounds}: write it, check it, then mend what the check finds. ` : "") : next;
            for (const piece of words.match(/\S+\s*/g) ?? []) {
              yield { type: "text", text: piece };
              await pause(Math.min(20, +ms), signal);
            }
            await pause(+ms, signal);
            if (!Array.isArray(next)) return yield done(next);
            return yield { type: "done", usage, message: { role: "assistant", text: words, timestamp: 1,
              toolCalls: [{ id: `${name}-${m?.round ?? 0}-${m?.step ?? 0}-${Date.now()}`, name: next[0], arguments: next[1] }] } };
          }
        }
        if (last.role === "user" && last.text === "plan demo")
          return yield call("submit_plan", { title: "Demo", steps: ["Write file"], validation: "Check the file" });
        const request = messages.findLast(m => m.role === "user")?.text ?? "";
        const plan = request.match(/^(?:The user reviewed and approved plan|Continue approved plan) ([0-9a-f-]{36})/);
        if (plan) {
          const step = status => call("update_plan_step", {plan_id: plan[1], step: 1, status});
          if (request.startsWith("The user")) {
            if (last.role === "user") return yield step("in_progress");
            await new Promise((_, reject) => signal.addEventListener("abort", () => reject(signal.reason), { once: true }));
          } else {
            if (last.role === "user") return yield call("write_file", {path:"demo.txt",content:"done"});
            if (!last.text.includes("recorded as completed")) return yield step("completed");
          }
        }
        if (last.role === "user" && last.text.includes("Side question: slow"))
          await new Promise((_, no) => signal.addEventListener("abort", () => no(signal.reason), { once: true }));
        const asked = messages.findLastIndex(m => m.role === "user");
        if (messages[asked]?.text === "Check v3 export compatibility") {
          // A deterministic model. Decisions come from the real question and
          // test results, not from the test's expected answer.
          const results = messages.slice(asked + 1).filter(m => m.role === "tool");
          function* say(text) { yield { type: "text", text }; yield done(text); }
          switch (results.length) {
            case 0: return yield call("read_file", { path: "export.mjs" });
            case 1: return yield call("edit_file", { path: "export.mjs", oldText: "./v2.mjs", newText: "./v3.mjs" });
            case 2: return yield call("shell", { command: "node verify.mjs" });
            case 3:
              if (!last.text.includes("userId") || !last.text.includes("user_id")) return yield* say("Unexpected result");
              return yield call("ask_user", {questions: [{id: "csv", question: "两个接收方必须共用一份 CSV 吗？", options: ["分别导出", "共用一份"]}]});
            case 4:
              if (!last.text.includes("分别导出")) return yield call("read_file", {path: "server.mjs"});
              return yield call("edit_file", {path: "export.mjs", oldText: "return header()", newText: 'return target === "finance" ? "user_id,amount" : header()'});
            case 5:
              if (!results[3].text.includes("分别导出"))
                return yield* say(last.text.includes("userId") ? "服务端需要 userId，修改前需要确认。" : "未确认服务端格式。");
              return yield call("shell", {command: "node verify.mjs"});
            default: return yield* say(last.text.includes("both passed") ? "分别导出，两项通过。" : "复测失败。");
          }
        }
        if (messages[asked]?.text === "spin") return yield call("list_files", {});
        if (messages[asked]?.text.startsWith("page [")) {
          const steps = JSON.parse(messages[asked].text.slice(5)), said = messages.slice(asked + 1).filter(m => m.role === "tool" && !m.text.includes('"name":"mcp'));
          const tool = tools.find(t => t.name.endsWith("_versta_page"))?.name;
          if (!tool && last.role === "user") return yield call("tool_search", { query: "versta_page" });
          if (tool && said.length < steps.length) return yield call(tool, steps[said.length]);
          const text = tool ? said.map(m => m.text + (m.images?.length ? "\n(pictures: " + m.images.map(i => i.data.length) + ")" : "")).join("\n=====\n") : "no page tool in " + tools.map(t => t.name).join(" ");
          if (globalThis.pictured) globalThis.pictured(messages[asked].text, said.flatMap(m => m.images ?? []));
          yield { type: "text", text };
          return yield done(text);
        }
        if (last.role === "user") {
          const [word, ...rest] = last.text.split(" ");
          const tail = rest.join(" ");
          switch (word) {
            case "write":
              return yield call("write_file", { path: rest[0], content: rest.slice(1).join(" ") + "\n" });
            case "edit":
              return yield call("edit_file", { path: rest[0], oldText: rest[1], newText: rest[2] });
            case "read":
              return yield call("read_file", { path: tail.split("\n")[0] });
            case "run":
              return yield call("shell", { command: tail });
            case "run!":
              return yield call("shell", { command: tail, unrestricted: true });
            case "ask":
              return yield call("ask_user", {
                questions: [
                  { id: "color", question: "Pick a color", options: ["red", "blue"] },
                  { id: "name", question: "Your name?" },
                ],
              });
            case "call":
              return yield call(rest[0], JSON.parse(rest.slice(1).join(" ")));
            case "knows": {
              const text = system.includes(tail) ? "yes" : "no";
              yield { type: "text", text };
              return yield done(text);
            }
            case "parallel":
              return yield done("", { toolCalls: ["a", "b", "c"].map(n =>
                ({ id: "sub-" + n, name: "subagent", arguments: { task: "late " + n + ".txt" } })) });
            case "graph":
              return yield call("task_graph", { tasks: [
                { id: "one", task: "read a.txt" },
                { id: "next", task: "read b.txt", dependsOn: ["one"] },
              ] });
            case "late":
              await new Promise(ok => setTimeout(ok, 100 + Math.random() * 200));
              return yield call("read_file", { path: rest[0].split("\n")[0] });
            case "delegate":
              return yield call("subagent", { task: "child task" });
            case "flaky":
              if (flaky++ < 2)
                throw Object.assign(Error("503 busy"), { unavailable: true, retryable: true, retryAfterMs: 5 });
              break;
            case "fail":
              throw Error("fixture failure");
            case "slow":
              yield { type: "text", text: "working" };
              await new Promise((ok, no) => {
                const t = setTimeout(ok, 60000);
                signal.addEventListener("abort", () => (clearTimeout(t), no(signal.reason)), { once: true });
              });
          }
          yield { type: "thinking", text: "The user wrote to me." };
        }
        const text = last.role === "tool" ? "tool said: " + last.text.split("\n")[0] : "echo: " + last.text;
        const half = Math.ceil(text.length / 2);
        yield { type: "text", text: text.slice(0, half) };
        yield { type: "text", text: text.slice(half) };
        yield done(text);
      },
    }));
  },
};
