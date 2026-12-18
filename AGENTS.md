# Ravin development rules

- Native Go and MyGo `ui` only. No webview, HTML, CSS, JS or frontend toolchain. Preserve the inset workspace, collapsible sidebar, session tabs, centered new chat and bottom conversation composer. Verify with `CGO_ENABLED=0 go build .` for MyGo dev compatibility.
- Keep chats in the selected ACP provider. Never persist local transcripts or copy session data to a client database. Preserve each tab's project directory across navigation and replay.
- Keep `main.go` for wiring, `app.go` for session state, `view.go` for native views and `sky.go` for artwork. Use `c.Key(id)` before constructing stateful MyGo widgets.
- Ravin is a desktop client, not an agent harness. The selected external harness owns inference, tool execution, permissions, credentials and session history.
- Register new ACP commands in `harness.go`. Share `acp.go` transport and `config.go` option discovery. Keep provider-only extensions like OpenCode's message-boundary fork in separate adapters. Gate UI by capabilities, never provider names. Never hardcode model, reasoning or mode lists.
- Use the selected working directory and the active agent's own MCP, skills, credentials and session storage. Never copy user secrets or silently approve permission requests.
- Keep blocking transport work off the UI thread. Apply background results through `Window.Update`. Allow one prompt per session, with independent cancellation and permissions.
- Keep LuaJIT interop in `scripts.go`, plugin API in `runtime.lua`, native widget translation in `panels.go`. Prefer reusable hooks and slots over hardcoded plugin features. Keep examples and README in sync.
- Only load user-installed, trusted scripts. Never auto-run repository Lua. A failed load must leave the previous VM and active session intact. Don't share a live VM across goroutines.
- Do not add tests unless explicitly requested. Format changed Go files with `gofmt`, run `go build .`, and manually check the affected flow. Report what wasn't verified.
- Preview splits with `RAVIN_PREVIEW_PANEL=splits go run -tags preview .` → `build/panel-splits.png`. Use temporary Go overlays for `ui.NewTester` profiling; headless redraw counts aren't desktop CPU measurements.
- For ACP concurrency, use a local simulator: pause chat A for permission, finish B, then cancel A. Verify replies and permissions stay in their own chats. Remove temporary overlays and artifacts afterward.
