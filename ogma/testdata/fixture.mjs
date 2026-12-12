// An offline model for Ogma, for the tests: it needs no account. Loaded as
// a plugin of the test's Ogma home. What the prompt says chooses what the
// model does; anything else it echoes, in two pieces, after a thought.
//   "write PATH TEXT"     write_file
//   "edit PATH OLD NEW"   edit_file
//   "read PATH"           read_file
//   "run CMD"             shell; "run! CMD" outside the sandbox
//   "ask"                 ask_user: one question with options, one without
//   "slow"                say "working" and wait to be stopped
//   "fail"                the model call fails
//   "delegate"            a subagent echoes "child task"
export default {
  id: "versta-fixture",
  apiVersion: 1,
  setup(host) {
    const usage = { input: 1200, output: 34, cost: 0.01 };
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
        const last = messages.at(-1);
        if (last.role === "user") {
          const [word, ...rest] = last.text.split(" ");
          const tail = rest.join(" ");
          switch (word) {
            case "write":
              return yield call("write_file", { path: rest[0], content: rest.slice(1).join(" ") + "\n" });
            case "edit":
              return yield call("edit_file", { path: rest[0], oldText: rest[1], newText: rest[2] });
            case "read":
              return yield call("read_file", { path: tail });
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
