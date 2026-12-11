# Versta

Versta is a desktop app for working with coding agents. The backend is Go;
the window is a [MyGo](https://github.com/egoist/mygo) app.

## Layout

| Path | What it is |
|---|---|
| `cmd/versta` | the app |
| `cmd/verstad` | the kernel as a headless process (`verstad rpc` speaks the JSON-lines protocol on stdio) |
| `kernel/`, `llm/`, `proto/` | the agent kernel, model adapters and the protocol between kernel and UI |
| `client/` | the UI's state machine over the protocol (no I/O) |
| `locales/` | message catalogs (`scripts/locales.py` writes them) |

## Develop

```bash
scripts/demo.sh
```

runs the app against a scripted model in throwaway folders, without real
accounts. `go test ./...` runs the tests.

## Data

Versta keeps its data in `~/.versta` (database `versta.db`, MCP servers,
skills, agents) and a folder's own settings in `<folder>/.versta`.
Credentials are in the macOS keychain under the service `versta`.
