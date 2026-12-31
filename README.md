# Versta

Versta is a desktop app for working with coding agents. The core is Go; the
window is a [MyGo](https://github.com/egoist/mygo) app whose page is React and
TypeScript, rendered in the system's web view.

[产品](docs/PRODUCT.md) · [路线图](docs/ROADMAP.md) · [架构](docs/ARCHITECTURE.md) · [验收](docs/ACCEPTANCE.md)

[隐私与恢复](docs/data-and-recovery.md) · [反馈问题](https://github.com/shqingda/versta/issues)

## Install

- **Versta Desktop (macOS Apple Silicon)**: download `versta-*-arm64.dmg` from [GitHub Releases](https://github.com/shqingda/versta/releases), drag `Versta.app` to `Applications`. (Ad-hoc signed builds: allow once in *System Settings → Privacy & Security* on first open.)
- **Ogma TUI / CLI (macOS Apple Silicon)**:
  ```sh
  curl -fsSL https://github.com/shqingda/ogma/releases/latest/download/install.sh | sh
  ```

## Agent connections

Ogma is Versta's built-in coding agent and the default for new sessions. In Settings → Agents, enable Codex CLI or choose a local ACP v2 executable. Codex uses [app-server](https://developers.openai.com/codex/app-server/). Custom executables must speak ACP v2 on stdio without arguments and support session resume. The [ACP registry](https://agentclientprotocol.com/get-started/registry) lists available agents. Check compatibility before use.

Click New Session in the sidebar to choose an enabled agent. ⌘N uses the default. In the account menu, changing providers within the same agent keeps the conversation. Choosing another agent opens a new session in the same folder. External agents use their own login and configuration. Disabling an agent leaves history intact and blocks new prompts until it is enabled again.

Select part of one message and open the account menu to prepare a review or handoff draft for another agent. Review opens outside the project. Handoff keeps the project folder. Only the selected text and the instruction are placed in the new draft. Neither action sends a prompt or copies attachments, history or approvals. Review is a draft, not a read-only sandbox.

The [interactive reply renderer](web/src/loomkit) and its tests are part of this repository. Numeric controls are local preferences. Generated tools run only after a click, with no filesystem, command or network interface. See [the reply format](docs/inline-ui.md).

## Release

Releases bundle the Ogma commit in `scripts/ogma.ref`, which CI tests too. To
ship Ogma changes, push them first and put the new commit there. Commit the
version in `mygo.config.ts` and its `CHANGELOG.md` section to Versta's `main` and push. Run
`./scripts/release.sh -upload` once CI starts. It waits for CI, pushes the
version tag and follows the [Release workflow](https://github.com/shqingda/versta/actions/workflows/release.yml).
GitHub Actions builds, signs, uploads and verifies the draft on macOS.
If a run fails, inspect its logs and rerun the failed jobs on the same tag.

Review the draft and the successful workflow before publishing. With release
approval, run `gh release edit vX.Y.Z --repo shqingda/versta --draft=false --latest`
using the actual tag.

For a self-contained local build, install Versta's dependencies with `bun install --frozen-lockfile`.
Check out the revision in `scripts/ogma.ref` in a sibling `../ogma` checkout and run
`pnpm install --frozen-lockfile` there. Then run these in Versta.

```sh
./scripts/bundle-ogma.sh
go tool mygo build -platform darwin/arm64
```

The first command bundles Ogma, a checksum-verified standalone ripgrep for
Apple Silicon, and third-party notices. To build offline with the dependencies
already cached, set `RG_BIN` to a standalone arm64 ripgrep. Rebuild the bundle
when changing Go, web or engine dependencies. The installed app opens the
notices from Help → Third-Party Notices.

Updates are signed in CI with the `MYGO_UPDATER_PRIVATE_KEY` secret. Running,
testing and building Versta need no key; without one a local build is not
offered as an update. The key is kept only
there: do not replace or delete the secret, as installed apps accept no other key.

## Layout

| Path | What it is |
|---|---|
| `cmd/versta` | the app: starts the kernel, binds the view to the page, opens the window |
| `ogma/` | runs [Ogma](https://github.com/shqingda/ogma), the agent engine, as a child process over ACP v2 |
| `proto/` | the protocol between the back end and the UI |
| `host/` | what needs no model: session records, settings, git, MCP, skills, plugins, scheduled tasks |
| `client/` | the UI's state machine over the protocol (no I/O) |
| `view/` | the view model: everything the window shows, and every decision about it |
| `web/` | the page (Vite, React, TypeScript): renders the view, sends what the user did |
| `tokens/tokens.json` | the design tokens, the one source of colors, sizes, type and motion |
| `theme/` | the tokens as Go constants (generated) |
| `locales/` | message catalogs: `zh-Hans.json` is the source, with each message's placeholders, `en.json` the translation |
| `design/` | the source of the app and menu bar icons |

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
scripts/demo.sh --offline   # Default, also scripts/demo.sh
scripts/demo.sh --real      # Original demo accounts and settings, may incur charges
```

Both modes share the example projects under `${TMPDIR:-/tmp}/versta-demo`.
Offline mode uses the bundled fixture and `.versta-offline`. Real mode opens
the original `.versta-data` in place without forcing a model. Each store has
its own sessions, settings, terminal layout and background socket. Switching
modes does not migrate or delete data. The system may clean temporary folders.
Pass an explicit folder to reuse a different project root, or `--fresh` for
a new temporary root without previous settings.

Add `--dev` (alias `--adhoc`) to either mode for live reload with ad hoc
signing. `bun run dev` runs the regular app with its own data.

| Command | What it does |
|---|---|
| `go test ./...` | the Go tests; with `VERSTA_E2E_OGMA=<ogma>/dist/ogma.mjs` also those that run Ogma itself |
| `bun run test` | the page's tests |
| `bun run typecheck` | TypeScript |
| `go generate ./theme` | the token files, after changing `tokens/tokens.json` |
| `go tool mygo generate` | the catalogs and bindings, after changing messages or `view.Versta` |

In a browser tab of the dev server (`bun run dev:web`), `?preview=N` shows
that recorded session as of patch N, for working on the layout.

## Data

Versta keeps its data in `~/.versta` (database `versta.db`, MCP servers,
skills, agents) and a folder's own settings in `<folder>/.versta`.
Sign-ins are files in `~/.versta/ogma` that only you can read; sandboxed
commands cannot open that folder. Versta does not use the keychain.

Help → Diagnostic Summary previews version information before you copy it.
Reporting an issue opens GitHub without attaching logs or conversation data.
See [data, backups and recovery](docs/data-and-recovery.md) before sharing a report.
