# Ravin

A native desktop client for [OpenCode](https://opencode.ai), built with Go, [MyGo](https://github.com/egoist/mygo), and LuaJIT.

Work across project tabs, read streaming Markdown, inspect tool calls, and open a terminal beside your chat. Extend the interface with Lua plugins or expose tools over MCP. OpenCode manages sessions and conversation history.

## Install

[GitHub Releases](https://github.com/amirrezasalimi/ravin/releases) hosts versioned builds and SHA-256 checksums. All platforms require an authenticated `opencode` CLI on your `PATH`.

- **macOS** (Apple Silicon and Intel): install LuaJIT with `brew install luajit`, then open the ad-hoc signed DMG.
- **Linux** (x86-64): install the LuaJIT runtime (`libluajit-5.1.so.2`) and use the `.deb`, `.rpm`, or `.tar.gz`.
- **Windows** (x64): run the setup executable. LuaJIT is bundled.

## Run from source on macOS

Install Go, Xcode Command Line Tools, and an authenticated `opencode` CLI on your `PATH`. Then run:

```sh
brew install luajit
go build -o build/ravin .
./build/ravin /path/to/project
```

[User guide](docs/guide.md) · [Plugin API](docs/plugins.md) · [Examples](examples)

## Credits

[Zeron](https://github.com/zeronsh/zeron) inspired Ravin’s interface and interactions. Ravin’s bundled themes use color palettes adapted from Zeron © 2026 Wing, under the [MIT license](internal/theme/ZERON-LICENSE).

Persian and Arabic text uses [Vazir](https://github.com/rastikerdar/vazirmatn) under the [SIL Open Font License](internal/desktop/fonts/OFL.txt).
