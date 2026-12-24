<h1 align="center">
  <img src="resources/icon.png" width="100" height="100" alt="">
  <br>
  Ravin
</h1>

Ravin is a native desktop app for **OpenCode** and **Pi-Bolt**. Keep your chats, project files, and terminals side by side on macOS, Windows, or Linux.

**[Download Ravin](https://github.com/amirrezasalimi/ravin/releases/latest)** · [User guide](docs/guide.md) · [Plugin API](docs/plugins.md) · [Examples](examples)

![Ravin showing a coding chat with an inline file reference and the workspace menu open](docs/ravin-v0.5.0.webp)

## Features

- **Project tabs** — Switch between projects and pick up recent chats where you left off.
- **Interactive chat** — Follow replies as they stream, inspect tool calls, and answer questions without leaving the conversation.
- **Split panels** — Read files and run commands in multiple terminals alongside your chat.
- **OpenCode controls** — Steer a task in progress or queue your next request.
- **Pi-Bolt extensions** — Browse, install, and remove extensions. Run their commands directly in chat.
- **Customization** — Choose a theme, add tools with MCP, or build panels with Lua plugins.

Your agent manages credentials and chat history. Ravin doesn’t save a separate copy of your conversations.

## Get started

1. Install [OpenCode](https://opencode.ai) or [Pi-Bolt](https://github.com/opensec-git/Pi-Bolt#install) and connect a model provider.
2. [Download Ravin](https://github.com/amirrezasalimi/ravin/releases/latest) for your platform:
   - **macOS:** Run `brew install luajit`, then open the `.dmg`.
   - **Windows:** Run the `.exe` installer. LuaJIT is included.
   - **Linux:** Install the LuaJIT runtime (`libluajit-5.1.so.2`), then install the `.deb` or `.rpm`.
3. Open Ravin and choose **New chat**. OpenCode is the default. To use Pi-Bolt, select it under **Settings → Providers**.

## Credits

[Zeron](https://github.com/zeronsh/zeron) inspired Ravin’s interface and interactions. Ravin’s bundled themes use color palettes adapted from Zeron © 2026 Wing, under the [MIT license](internal/theme/ZERON-LICENSE).

Persian and Arabic text uses [Vazir](https://github.com/rastikerdar/vazirmatn) under the [SIL Open Font License](internal/desktop/fonts/OFL.txt).
