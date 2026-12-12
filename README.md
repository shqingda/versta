# Versta

Versta is a desktop app for working with coding agents. The core is Go; the
window is a [MyGo](https://github.com/egoist/mygo) app whose page is React and
TypeScript, rendered in the system's web view.

## Layout

| Path | What it is |
|---|---|
| `cmd/versta` | the app: starts the kernel, binds the view to the page, opens the window |
| `cmd/verstad` | the kernel as a headless process (`verstad rpc` speaks the JSON-lines protocol on stdio) |
| `kernel/`, `llm/`, `proto/` | the agent kernel, model adapters and the protocol between kernel and UI |
| `host/` | what needs no model, whichever kernel runs: session records, settings, git, MCP, skills, plugins, scheduled tasks |
| `client/` | the UI's state machine over the protocol (no I/O) |
| `view/` | the view model: everything the window shows, and every decision about it |
| `web/` | the page (Vite, React, TypeScript): renders the view, sends what the user did |
| `tokens/tokens.json` | the design tokens, the one source of colors, sizes, type and motion |
| `theme/` | the tokens as Go constants (generated) |
| `locales/` | message catalogs (`scripts/locales.py` writes them) |
| `design/` | the design the UI follows (`redesign-apple.html`) |

## The page and the core

All state and all logic live in Go. The page holds a copy of the view and
nothing else of its own beyond what only changes the look (a fold open, a
menu shown, the sidebar hidden).

- **Page → core**: the methods of `view.Versta`, bound with `mygo.Bind`. The
  page calls them through `web/src/mygo.ts`, which `mygo generate` writes.
  Each is something the user did; none returns what came of it.
- **Core → page**: one event, `view`, of `view.Patch`: ops on the view by ID
  (`set`, `upsert`, `remove`, `append` for streamed text, `order`), gathered
  into one patch every 30 ms. A patch whose revision does not follow makes
  the page read the whole view again (`Versta.Snapshot`).
- The view is shaped after ACP v2: messages and tool calls with IDs, tool
  calls with a kind, a status and structured content, diffs cut into hunks
  in Go, permission requests with a title, a subject and options. A prompt
  returns once the kernel has it; the turn's progress arrives as patches.
- `view/` does not use MyGo's UI, and `client/` knows nothing of `view/`
  (`view/arch_test.go`), so the page could become a native UI that calls
  the same methods and reads the same patches.

Colors, sizes and motion come from `tokens/tokens.json`: `go generate
./theme` writes `web/src/styles/tokens.gen.css` and `theme/tokens_gen.go`.
Reduced motion changes only the tokens' values (`data-motion="reduce"` on
the root, or `prefers-reduced-motion`). Motion is CSS only; see
`web/src/styles/motion.css`.

## Develop

```bash
bun install
```

```bash
scripts/demo.sh
```

runs the app against a scripted model in throwaway folders, without real
accounts; `scripts/demo.sh --dev` runs it through `mygo dev` with live
reload. `bun run dev` is `mygo dev` on your real data.

| Command | What it does |
|---|---|
| `go test ./...` | the Go tests, including a session run through the view against an in-process kernel |
| `bun run test` | the page's tests |
| `bun run typecheck` | TypeScript |
| `go generate ./theme` | the token files, after changing `tokens/tokens.json` |
| `python3 scripts/locales.py && go tool mygo generate` | the catalogs and bindings, after changing messages or `view.Versta` |
| `go test ./view -run TestSessionThroughTheView -record` | records the patch stream the page's store test replays |

In a browser tab of the dev server (`bun run dev:web`), `?preview=N` shows
that recorded session as of patch N, for working on the layout.

## Data

Versta keeps its data in `~/.versta` (database `versta.db`, MCP servers,
skills, agents) and a folder's own settings in `<folder>/.versta`.
Credentials are in the macOS keychain under the service `versta`.
