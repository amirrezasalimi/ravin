<h1 align="center">
  <img src="resources/icon.png" width="160" height="160" alt="">
  <br>
  Ravin
</h1>

Ravin is a native desktop client for coding agents built around the [Agent Client Protocol (ACP)](https://agentclientprotocol.com/). [OpenCode](https://opencode.ai) is the first supported agent.

![Ravin showing a mock webhook retry fix, the workspace switcher, Supervised access, and an inline retry.test.ts file reference](docs/ravin.webp)

Use `/compact` in an idle OpenCode chat to summarize context while keeping the transcript visible. Expand **Context compacted** to read OpenCode’s summary when available. Choose **Compact model** in the model picker to set OpenCode’s global summary model.

Use **Steer** to send OpenCode a correction before its next model call, or **Queue** to wait until the current task finishes. Press **Esc twice** to stop the focused chat.

When the agent [asks questions](docs/guide.md#agent-questions), answer one step at a time in the composer. The [Lua layouts](internal/plugins/lua/components/questions.lua) can be overridden by plugins.

Click the second ring beside context usage to see [provider quota and accounts](docs/guide.md#provider-quota-and-accounts). Each Codex account shows its own limits when available. ChatGPT sharing accounts link to the usage dashboard. Switch accounts by clicking a name, or rename one with its pencil button.

Returning to a chat tab or refocusing Ravin checks OpenCode’s latest message page in the background. Chats don’t poll while idle. Drafts stay in place, and new replies follow the bottom only when you were already there.

Work across project tabs, read streaming Markdown, inspect tool calls, and open a terminal beside your chat. Extend the interface with Lua plugins or expose tools over MCP. Your agent manages sessions and conversation history.

Open the right panel with **⇧⌘B**. Use **F** for the file viewer, **T** for Terminal, or pin a Lua command with **Add action**. Drag panel tabs across the chat to move them between splits. See the [panel plugin example](examples/panel-notes).

Click a local image, GIF or video preview in chat to open it in the right panel. Use Markdown such as `![Demo](./output/demo.mp4)` or a `file:///` URL inside the chat’s project. Animated GIFs loop in the viewer. Video playback supports MP4, MOV and other formats available through your system’s codecs.

Drag a file, file tab or media preview into the prompt to attach it. With an image open in the right panel, press **Ctrl+C** or **⌘C** to copy it at full resolution. For animated GIFs, this copies the first frame.

Drag a sidebar chat onto any edge of a conversation to group up to six chats in one tab. Hover at the top of a pane to move it. [File viewer](docs/guide.md#side-panels) supports direct editing, Markdown preview and mixed-direction paragraphs.

> [!NOTE]
> **Lua plugins and scripting are highly experimental.** The [plugin API](docs/plugins.md) may change between releases, so your scripts may need updates.

## Install

Download a build and its SHA-256 checksum from [GitHub Releases](https://github.com/amirrezasalimi/ravin/releases). To use the OpenCode adapter, install and authenticate the `opencode` CLI and put it on your `PATH`.

- **macOS** (Apple Silicon and Intel): install LuaJIT with `brew install luajit`, then open the ad-hoc signed DMG.
- **Linux** (x86-64): install the LuaJIT runtime (`libluajit-5.1.so.2`) and use the `.deb`, `.rpm`, or `.tar.gz`.
- **Windows** (x64): run the setup executable. LuaJIT is bundled.

From a terminal, `ravin` or `ravin .` opens the current directory. Use `ravin "path/to/project"` for another folder. Desktop launches restore your last workspace. Put the executable on your `PATH` first:

- **macOS:** for an app in Applications, add `alias ravin='/Applications/Ravin.app/Contents/MacOS/Ravin'` to `~/.zshrc` and reopen Terminal.
- **Linux:** use the installed `ravin` command or add the binary's directory to `PATH`.
- **Windows:** add the folder containing `Ravin.exe` to your user `Path` and reopen PowerShell or Command Prompt.

Release builds [check for updates](docs/guide.md#updates) on launch and every 30 minutes. Click the download icon beside **Settings** to read the release notes and update.

## Run from source on macOS

Install Go and Xcode Command Line Tools. Then run:

```sh
brew install luajit
go build -o build/ravin .
./build/ravin /path/to/project
```

[User guide](docs/guide.md) · [Plugin API](docs/plugins.md) · [Ravin vs. Zeron plugin APIs](docs/zeron/README.md) · [Examples](examples)

## Credits

[Zeron](https://github.com/zeronsh/zeron) inspired Ravin’s interface and interactions. Ravin’s bundled themes use color palettes adapted from Zeron © 2026 Wing, under the [MIT license](internal/theme/ZERON-LICENSE).

Persian and Arabic text uses [Vazir](https://github.com/rastikerdar/vazirmatn) under the [SIL Open Font License](internal/desktop/fonts/OFL.txt).
