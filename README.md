# Ravin

Ravin is a native desktop client for coding agents built around the [Agent Client Protocol (ACP)](https://agentclientprotocol.com/). [OpenCode](https://opencode.ai) is the first supported agent.

Work across project tabs, read streaming Markdown, inspect tool calls, and open a terminal beside your chat. Extend the interface with Lua plugins or expose tools over MCP. Your agent manages sessions and conversation history.

## Install

Download a build and its SHA-256 checksum from [GitHub Releases](https://github.com/amirrezasalimi/ravin/releases). To use the OpenCode adapter, install and authenticate the `opencode` CLI and put it on your `PATH`.

- **macOS** (Apple Silicon and Intel): install LuaJIT with `brew install luajit`, then open the ad-hoc signed DMG.
- **Linux** (x86-64): install the LuaJIT runtime (`libluajit-5.1.so.2`) and use the `.deb`, `.rpm`, or `.tar.gz`.
- **Windows** (x64): run the setup executable. LuaJIT is bundled.

## Run from source on macOS

Install Go and Xcode Command Line Tools. Then run:

```sh
brew install luajit
go build -o build/ravin .
./build/ravin /path/to/project
```

[User guide](docs/guide.md) · [Plugin API](docs/plugins.md) · [Examples](examples)

## Credits

[Zeron](https://github.com/zeronsh/zeron) inspired Ravin’s interface and interactions. Ravin’s bundled themes use color palettes adapted from Zeron © 2026 Wing, under the [MIT license](internal/theme/ZERON-LICENSE).

Persian and Arabic text uses [Vazir](https://github.com/rastikerdar/vazirmatn) under the [SIL Open Font License](internal/desktop/fonts/OFL.txt).
