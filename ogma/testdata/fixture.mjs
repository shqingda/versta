// An offline model for Ogma, for the tests: it needs no account. Loaded as
// a plugin of the test's Ogma home. What the prompt says chooses what the
// model does; anything else it echoes, in two pieces, after a thought.
//   "write PATH TEXT"     write_file
//   "edit PATH OLD NEW"   edit_file
//   "read PATH"           read_file
//   "run CMD"             shell; "run! CMD" outside the sandbox
//   "ask"                 ask_user: one question with options, one without
//   "call TOOL JSON"      that tool, an MCP server's say
//   "knows TEXT"          yes or no: whether its instructions have the text
//   "slow"                say "working" and wait to be stopped
//   "fail"                the model call fails
//   "delegate"            a subagent echoes "child task"
//   "parallel"            three subagents at once, each reading a file
//   "graph"               a task graph: read a.txt, then b.txt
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
      async *stream({ system, messages, signal }) {
        signal.throwIfAborted();
        const done = (text, more) => ({ type: "done", message: { role: "assistant", text, timestamp: 1, ...more }, usage });
        const call = (name, args) => done("", { toolCalls: [{ id: "call-" + messages.length, name, arguments: args }] });
        if (system.startsWith("You name conversations")) {
          yield { type: "text", text: "Fixture title" };
          return yield done("Fixture title");
        }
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
        if (last.role === "user" && last.text === "plan demo")
          return yield call("submit_plan", { title: "Demo", steps: ["Write file"], validation: "Check the file" });
        const request = messages.findLast(m => m.role === "user")?.text ?? "";
        if (request.startsWith("You are an independent reviewer")) {
          // Tries to write, which has to be refused, then judges demo.txt.
          const n = messages.slice(messages.findLastIndex(m => m.role === "user")).filter(m => m.role === "tool").length;
          if (n === 0) return yield call("write_file", { path: "reviewer-was-here.txt", content: "x" });
          if (n === 1) return yield call("read_file", { path: "demo.txt" });
          if (last.text.includes("wait"))
            await new Promise((_, no) => signal.addEventListener("abort", () => no(signal.reason), { once: true }));
          const text = last.text.includes("vague") ? "Looks good to me." : JSON.stringify(last.text.includes("done")
            ? { status: "approved", summary: "demo.txt matches the plan", findings: [], unverified: [] }
            : { status: "changes_requested", summary: "demo.txt is wrong", findings: [{ severity: "P1", title: "Wrong content", location: "demo.txt:1" }] });
          yield { type: "text", text };
          return yield done(text);
        }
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
