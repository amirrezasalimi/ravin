<h1 align="center">
  <img src="resources/icon.png" width="160" height="160" alt="">
  <br>
  Ravin
</h1>

Ravin is a native desktop client for coding agents built around the [Agent Client Protocol (ACP)](https://agentclientprotocol.com/). Choose [OpenCode](https://opencode.ai) (default) or [Pi-Bolt](https://github.com/opensec-git/Pi-Bolt).

![Ravin v0.5.0 with the Workspace menu open, a mock chat about duplicate events, and an inline events.test.ts reference](docs/ravin-v0.5.0.webp)

Use `/compact` in an idle OpenCode chat to summarize context while keeping the transcript visible. The compact box opens while summarizing and collapses when it finishes; expand **Context compacted** to read OpenCode's summary. New messages wait in the queue until compaction finishes. Stopping compaction pauses the queue. The context meter estimates usage from the summary until the next reply. Choose **Compact model** in the model picker to set OpenCode’s global summary model.

Use **Steer** to send OpenCode a correction before its next model call, or **Queue** to wait until the current task finishes. Press **Esc twice** to stop the focused chat.

When the agent [asks questions](docs/guide.md#agent-questions), answer one step at a time in the composer. The [Lua layouts](internal/plugins/lua/components/questions.lua) can be overridden by plugins.

Click the second ring beside context usage to see [provider quota and accounts](docs/guide.md#provider-quota-and-accounts). Each Codex account shows its own limits when available. ChatGPT sharing accounts link to the usage dashboard. Switch accounts by clicking a name, or rename one with its pencil button.

Returning to a chat tab or refocusing Ravin checks OpenCode’s latest message page in the background. Chats don’t poll while idle. Drafts stay in place, and new replies follow the bottom only when you were already there.

Work across project tabs, read streaming Markdown, inspect tool calls, and open a terminal beside your chat. Extend the interface with Lua plugins or expose tools over MCP. Your agent manages sessions and conversation history.

**All projects** groups chats by default, showing each project's five most recent chats. Click a project name to see all its chats, then click it again to return. Hover over a group and click **+** to start a chat in that project. The icon beside Archive switches between grouped and Activity views.

Open the right panel with **⇧⌘B**. Use **F** for the file viewer, **T** for Terminal, or pin a Lua command with **Add action**. Drag panel tabs across the chat to move them between splits. See the [panel plugin example](examples/panel-notes).

Each **+ → Terminal** opens a separate shell in the chat’s project directory. Right-click a terminal tab to open another shell in either split. Moving or hiding a tab keeps its shell running. By default, closing a tab ends its shell and Ravin asks first if it detects a running command.

Use **Add action → Terminal command** to save a project command. Click it to run it in a new terminal. **Settings → Terminal** sets the shell executable and environment for new or restarted shells. Saved commands and environment values are stored in plain text in preferences.

### Persistent and shared terminals

Choose **+ → Persistent or SSH terminal**. Enter a session name such as `dev`, or leave it blank for a generated name. Leave the host blank to run locally, or enter an SSH alias or `user@host`. **Start or join** connects to the named session or starts it if missing. The host needs `tmux` on its PATH. Remote terminals use your OpenSSH configuration and the remote account’s shell and home directory.

- To keep all new local terminals running, enable **Settings → Terminal → Keep new terminals running**.
- To share a shell, connect from another device with SSH access to the same host and account using the same session name. Both devices can type and see output. **Copy attach command** also lets you join from a command line (run local attach commands on the host).
- Closing a persistent tab detaches it. Leave the tab open when quitting Ravin to reconnect when the workspace reopens. Type `exit` in the shell to end it for everyone. Sessions live in tmux on the host and do not survive a host reboot.

Click a local image, GIF or video preview in chat to open it in the right panel. Use Markdown such as `![Demo](./output/demo.mp4)` or a `file:///` URL inside the chat’s project. Animated GIFs loop in the viewer. Video playback supports MP4, MOV and other formats available through your system’s codecs.

Drag a file, file tab or media preview into the prompt to attach it. With an image open in the right panel, press **Ctrl+C** or **⌘C** to copy it at full resolution. For animated GIFs, this copies the first frame.

Drag a sidebar chat onto any edge of a conversation to group up to six chats in one tab. Hover at the top of a pane to move it. [File viewer](docs/guide.md#side-panels) supports direct editing, Markdown preview and mixed-direction paragraphs.

> [!NOTE]
> **Lua plugins and scripting are highly experimental.** The [plugin API](docs/plugins.md) may change between releases, so your scripts may need updates.

For a small Zeron-compatible example, try [Hello fence](examples/hello-fence). It replaces only Markdown blocks tagged `hello`. See [supported imports and permissions](docs/plugins.md#panel-tabs) before installing a plugin.

[Persistent counter](examples/plugin-counter) demonstrates plugin-owned SQLite storage and a read-only agent tool. See [plugin data and headless services](docs/plugins.md#plugin-data-and-headless-services) for grants, limits and examples.

[Isolated toolbar](examples/isolated-toolbar) and [Local counter](examples/local-counter) demonstrate [Luau UI and service workers](docs/plugins.md#panel-tabs). Release builds bundle the helper; source builds need a separate helper build. The desktop remains CGO-free. Run `ravin --check-zeron directory` for a read-only import check.

## Install

### 1. Set up an agent

**Extensions → Installed** lists global Pi-Bolt packages and standalone scripts in the Pi agent's `extensions` directory. Command names and UI features are source hints, not proof of activation. Select a command advertised by your current Pi-Bolt session to put it into an empty draft without sending it.

In Pi-Bolt chat, type `/` to discover commands or use the Pi icon to see installed extensions. Ravin passes a temporary adapter to the existing ACP process. Its native MyGo panel shows statuses, widgets, suggested drafts, headers, footers and interactive overlays. Drafts require confirmation. Custom dialogs accept navigation keys and text through a separate input channel, not chat prompts. Focus the dialog input for Ctrl-letter shortcuts. Pi components render offscreen with the available chat width; MyGo displays their colors and formatting. No shell or second session is opened. Extensions that access raw terminal devices directly rather than Pi's component API may not work. Installed packages are not modified.

Custom dialogs temporarily replace the composer. Ravin translates recognizable progress bars, label/value pairs, selections and shortcut hints into native controls. Choose **Keyboard** for text entry and extra keys. Components that supply only drawn text may not expose every action as a button. With a compatible `pi-mcp-adapter`, `/mcp-adapter` also provides structured server data for search, tool switches and server actions. The adapter still handles changes and sign-in.

Open **Shortcuts** above the composer to see and run registered Pi extension actions in the current session. Supported Ctrl/Alt combinations and function keys also work directly in chat. Plain typing and Command shortcuts remain reserved for Ravin. Shortcut discovery depends on Pi-Bolt’s `ExtensionRunner` API, verified with 1.6.0.

For registry packages, the Install popover offers npm, Bun and pnpm when available. The choice applies to that install only. Ravin uses a separate npm cache so it does not need elevated access to an existing cache.

Choose **Uninstall** in Marketplace or Installed and confirm the package name to remove a global registry or GitHub package from Pi and Pi-Bolt. Standalone local scripts are not removed.

**Settings → Extensions** explores Pi and Pi-Bolt extensions from [Pi.dev](https://pi.dev/packages?type=extension) (including an Official only filter) and [Awesome Pi](https://github.com/shaftoe/awesome-pi-coding-agent). Search Pi.dev online or filter the Awesome Pi index cached locally for 30 minutes. Refresh bypasses the cache. Monthly downloads and GitHub stars are separate metrics. Review the source before confirming a global install through Pi-Bolt. npm packages and GitHub repository roots support direct installation; other links require manual setup. Start a new session to load extensions.

Marketplace results are paged ten at a time. **Most installed** ranks skills by skills.sh install counts (up to 200 search matches). **GitHub stars** searches repositories tagged `mcp-server` for manual setup, separately from the official MCP Registry, which does not report installs.

The **Marketplace** tabs query the official MCP Registry and skills.sh live. Press Enter or Search to send a query to the directory. Review HTTPS server definitions or GitHub-hosted SKILL.md files before installing. Skill imports include only the Markdown file, not scripts or supporting files. Use the source links for full bundles or custom server setup. Registry listings are not endorsements.

In **Settings → MCP** or **Skills**, select OpenCode or Pi-Bolt and choose Global or Project (the current directory). Add a server from its JSON definition or install a single-file skill by pasting `SKILL.md`. Use the switches to disable and restore entries. Disabling a skill moves its bundle to the sibling `skills.ravin-disabled` directory. Shared skills affect other agents too. Uninstall removes a server definition or moves a skill to Trash after confirmation. Provider sign-in stays in the provider CLI.

Open **Settings → Providers** or the **ACP providers** popover at the top right to install, update or switch agents. Ravin checks installed versions against npm on launch and when you click refresh. Install uses Homebrew when available, otherwise npm. If neither is available, use the linked setup guide. Hover over Install or Update to see the command. Nothing is installed automatically.

**Pi-Bolt** — [install the CLI](https://github.com/opensec-git/Pi-Bolt#install), run `pi-bolt` and use `/login` to configure a model. Make sure `pi-bolt` is on your `PATH`, then skip to step 2. In Ravin choose **Settings → Providers → Pi-Bolt** or launch `ravin -agent pi-bolt`. No separate ACP bridge or OpenCode installation is required. See [Pi-Bolt setup](docs/guide.md#pi-bolt).

#### OpenCode (default)

If you already use OpenCode in your terminal and have connected a provider, skip to step 2.

**macOS** — open Terminal and run this with [Homebrew](https://brew.sh/):

```sh
brew install anomalyco/tap/opencode-v2
```

**Linux or macOS without Homebrew** — run the official installer in Terminal:

```sh
curl -fsSL https://opencode.ai/v2/install | bash
```

**Windows (x64)** — [download the OpenCode CLI ZIP](https://opencode.ai/update/api/latest/cli/opencode/opencode-windows-x64.zip). Extract it to a permanent folder. Search Start for **Edit environment variables for your account**, select **Path → Edit → New**, and add the folder containing `opencode.exe`. Click **OK** to save.

**On all platforms**, open a new terminal or PowerShell window and run:

```sh
opencode --version
opencode auth login
```

The first command should print a `2.x` version. The second lets you choose an AI provider and follow its sign-in instructions. If `opencode` isn't found, check the [official installation guide](https://opencode.ai/docs/).

### 2. Install Ravin

Download a build and its SHA-256 checksum from [GitHub Releases](https://github.com/amirrezasalimi/ravin/releases).

- **macOS** (Apple Silicon and Intel): install LuaJIT with `brew install luajit`, then open the ad-hoc signed DMG.
- **Linux** (x86-64): install the LuaJIT runtime (`libluajit-5.1.so.2`) and use the `.deb`, `.rpm`, or `.tar.gz`.
- **Windows** (x64): run the setup executable. LuaJIT is bundled.

Open Ravin, choose **New chat**, and send your first message. If Ravin was already running when you installed OpenCode, quit and reopen it.

### Optional: Launch Ravin from a terminal

Open the installed app once (on macOS, drag **Ravin** to **Applications** first), then open a new terminal. Ravin checks for the `ravin` command on launch. If it's missing, Ravin links it in `~/.local/bin` and updates your shell profile as needed on macOS and Linux, or adds its installation folder to your user `Path` on Windows.

Run `ravin` to restore your last workspace, just like opening the desktop app. Use `ravin .` to open the current directory or `ravin "path/to/project"` to open another folder. The command returns immediately, so you can close the terminal while Ravin stays open.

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
