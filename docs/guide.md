# Ravin guide

Ravin connects to OpenCode and Pi-Bolt through the Agent Client Protocol (ACP). The available controls depend on the capabilities of the selected agent and its adapter.

### Pi-Bolt

Install [Pi-Bolt](https://github.com/opensec-git/Pi-Bolt#install) and select **Settings → Providers → Pi-Bolt**. For projects with local extensions or settings, review trust in Pi-Bolt first. Ravin launches `pi-bolt --acp` without automatically approving projects.

In Pi-Bolt chat, type `/login` to search registered providers, including those added by extensions. Choose **Sign in** for browser authorization or **API key** for a masked prompt when offered. Enter credentials only in the dialog, never in chat. `/login kilo` filters the list to Kilo. `/logout` removes a saved login after confirmation, not environment variables or configuration files. Pi manages credentials. Ravin requests a model refresh after changes.

Pi-Bolt owns credentials, sessions, skills and MCP configuration. Open the picker to start a session and discover modes, models and thinking levels. Use `/name` to rename a chat, `/compact` to summarize it or `/reload` to refresh resources when advertised. **Edit message** and **Regenerate response** use Pi’s session tree to continue from before a text prompt. History uses ACP replay; forks apply to the whole session. Delete is available when advertised. OpenCode-specific account management, archives, message-level forks and steering are not Pi-Bolt controls.

## Tabs

Drag a tab onto another to reorder it. Middle-click to close a tab, or right-click to close that tab, the others, or all tabs on either side. Closing the last tab opens a new chat. With a tab focused, use Left and Right to switch tabs or Home and End to jump to the first or last tab.

While a prompt runs, you can send messages in other chats, including split panes and new sessions. Each session runs one prompt at a time and has its own queue, requests, and Stop button. Working tabs stay open, including during bulk closes.

## Updates

Open **Settings → About & updates** to copy version and platform details, check for a stable release, review update progress, or restart after installation. You can also open the release notes and project repository here.

Packaged builds check GitHub’s latest stable release on launch and every 30 minutes. A download icon appears beside the sidebar’s **Settings** gear when a newer build is available for your platform. Click it to read the release notes. The check sends no chat or project content.

Choose **Update** to download and verify the signed update. Closing the panel keeps the download running in the background. When the update is ready, the download icon turns green and a small checkmark appears in its upper-right corner. Click the icon and choose **Restart** when you're ready, or reopen Ravin later.

On a read-only or system-managed installation, **Download update** opens the matching installer or package instead. Source builds skip automatic checks.

## Releases

Push a new `vMAJOR.MINOR.PATCH` tag on a committed revision (for example, `git tag v0.2.0` then `git push origin v0.2.0`). GitHub Actions passes that version to MyGo and publishes a GitHub Release with the macOS universal DMG, Windows x64 installer, Linux x86-64 packages, and `SHA256SUMS` after all three builds succeed.

The workflow also publishes `update-<platform>.json` and a signed archive for each target. The Actions secret `MYGO_UPDATER_PRIVATE_KEY` must match `updates.publicKey` in `mygo.json`. Keep a private backup: installed clients only accept updates signed by that key. Versions predating the checker, including v0.1.0, need one manual upgrade.

Upgrading from Veyr? Ravin uses `~/.config/veyr` if `~/.config/ravin` does not exist. Existing Lua scripts and session links keep working. For external MCP clients, update the executable path to `ravin` and keep the `-mcp` argument.

## Build on macOS

Install Go with toolchain auto-selection, Xcode command line tools, and Homebrew LuaJIT (`brew install luajit`). To use OpenCode, authenticate the `opencode` CLI and make sure it is on your `PATH`. Run `mygo dev .` for live development. LuaJIT loads dynamically without cgo.

```sh
go build -o build/ravin .
./build/ravin /absolute/path/to/project
```

Ravin restores the active tab, tab order, project directories, sidebar filter, pins and harness from `~/.config/ravin/preferences.json`. Launching with a directory selects that project. Each chat reconnects when selected; its saved agent mode, model and reasoning effort are checked against live ACP options. Explicit choices become defaults for new chats. Transcripts stay with the selected agent. Unsent drafts are in memory.

Persian and Arabic text in chat, Markdown and the composer uses the bundled [Vazir v30.1.0](https://github.com/rastikerdar/vazirmatn/tree/v30.1.0) Without Latin fonts ([SIL Open Font License](../internal/desktop/fonts/OFL.txt)).

Use **⌘B** to toggle the sidebar, **⇧⌘B** for the panel launcher, **⌘K** to search, and **⌘T** / **⌘W** to open or close a tab. The title bar's **…** reveals session actions. Enter submits and Shift+Enter inserts a line break.

### Side panels

The rightmost split button opens the launcher, even if Terminal was the last tab. **+** returns to the launcher without closing tabs. With the launcher focused, use **B** for an external browser link, **F** for File viewer, **T** for Terminal, **S** for a new chat in a split, **K** for Fork chat when supported, **C** for tracked changes, and **H** for Git history. **Add action** pins a plugin command for the project.

Drag a sidebar chat onto a conversation edge to split left, right, above or below. Up to six chats share a tab. Each uses the normal conversation and composer; click a pane to focus it. Hover near the top of a chat and drag its handle to another pane, another tab, or empty space on the tab strip. The workspace remembers the split sizes and layout. The provider keeps the messages.

Point at a chat or side-panel tab and press **Cmd/Ctrl +** or **Cmd/Ctrl −** to zoom just that pane. Press **Cmd/Ctrl 0** or click the reset icon at the top of the zoomed pane to return to 100%. Each tab remembers its zoom when the workspace reopens.

Select code or rendered Markdown in a file panel and click **Chat** below the selection. The adjacent chat gets a highlighted reference such as `[@main.go:12:3-14:8]` and a snapshot of the selection. Positions are one-based and inclusive. When a preview selection can't be mapped unambiguously, the reference includes the file and selected text without guessing a range. Delete the marker to remove the selection before sending.

Select text in your message or an agent reply in the active chat. **Mention** inserts a short quote that expands when sent. **Attach** adds the passage as a removable chip without changing the words in your draft.

Drag a panel tab onto another to reorder, or onto either half of the conversation to move it there. Hover to reveal close and move controls. Middle-click closes a tab. Panels belong to each chat and stay in memory while it is open.

File viewer opens project folders, images, Markdown and source files. Type directly in source and press **⌘S** or click **Save**. Use **⌘F** to find text, **⌥Z** to wrap lines, and **… → Add to chat** to attach the file or selected lines. Switch Markdown views with the eye or **Preview / Source**. Text and Markdown paragraphs automatically follow their own writing direction. Text files are limited to 4 MiB.

When an agent or another editor changes a file, the viewer refreshes automatically. If you have unsaved edits, Ravin keeps them and shows a warning. Use **… → Reload** to review the version on disk after confirming that you want to discard your edits.

Hover a reply to see `tok/s` beside the timestamp. The bundled token-speed plugin prefers generation stats, then whole-turn usage. `~` marks an estimate from reply size (four bytes per token) when counts are unavailable. Reopened replies need provider timing data.

Drag either pane divider to resize it, or double-click to reset. Ravin remembers pane visibility and widths alongside the appearance and input preferences. Scroll anywhere across the conversation pane. The prompt and each message choose text direction from the first strong Unicode character. Agent replies use native streaming Markdown; code stays left-to-right. Expand an activity summary to inspect thoughts and individual tool calls. Code blocks, shell commands and JSON tool inputs and outputs share the active syntax theme. JSON objects and arrays up to 128 KiB are indented automatically. Compact mode hides activity.

The sidebar and conversation use native virtual lists. Scroll up to pause following replies, then click **Jump to latest** to resume. OpenCode opens the newest 12 records first and buffers two older pages of 24 in memory as you read. ACP reconnects separately. Submit while connecting to queue a reply; edit the draft, switch tabs or click **Queued · Cancel** to cancel it. Older pages never trigger live message hooks. Providers without paginated history and resume use ACP replay.

## Source layout

`main.go` launches the app so `mygo dev .` works from the project root.

| Package | Responsibility |
| --- | --- |
| `internal/desktop` | Window, tabs, commands, native widgets, settings and preview builds |
| `internal/acp` | Executable registry, shared ACP transport and adapter process bridge |
| `internal/plugins` | LuaJIT bindings, hot reload, isolated adapter workers and embedded API |
| `internal/plugins/lua` | Built-in UI components, palette overrides and the OpenCode adapter |
| `internal/theme` | Embedded palettes, validation and JSON import |

## Appearance

Open Local → Appearance → Frosted glass for native macOS vibrancy. Background opacity adjusts the workspace from 10–100%; the model picker and agent menus follow the frosted setting. Themes offers 20 entries with 30 variants and independent light and dark choices. `internal/theme/palettes.json` contains color data derived from [Zeron's built-ins](https://github.com/zeronsh/zeron/blob/main/crates/theme/src/builtins.rs), under the MIT license in `internal/theme/ZERON-LICENSE`. The native reasoning control uses the levels advertised by the agent.

**Themes → Import…** accepts named JSON/JSONC [Zeron palettes](https://github.com/zeronsh/zeron/blob/main/apps/zgx/docs/themes.md) and VS Code themes with editor background and foreground. Relative color includes inside the selected folder are flattened into `~/.config/ravin/themes/`. Imports adjust low-contrast text, map common token scopes to Markdown code, and apply terminal foreground/background to commands.

For synthetic native previews, `mkdir -p build` then `go run -tags preview .`. The preview build never connects to a provider.

## Sessions and agent controls

The transcript fades at the top and bottom. Click the model name to expand the searchable list in place. Agent and other provider options open in side menus. The picker and its menus follow the frosted appearance and opacity settings.

Hover a sidebar session for details and its archive button. The archive icon in the first heading opens archived sessions; hover one to restore it. Double-click to rename (Enter or blur saves, Escape cancels). Right-click for Pin, Copy, Move to, Sleep, Archive and Delete. ⌘-click toggles selection, Shift-click selects a range, and ⌘1–9 jumps to a session. ⇧⌘P toggles a hovered pin or opens the command palette elsewhere. Paste a Ravin session link into Search and press Enter to open a listed chat.

Sections, sleep deadlines and pins are workspace preferences. OpenCode owns titles, archive state and deletion; the confirmation includes child sessions.

Use `-agent <id>` to select a registered ACP adapter. The first bundled adapter is OpenCode (`./build/ravin -agent opencode`). Its [Lua module](../internal/plugins/lua/harnesses/opencode.lua) loads project models and context limits from `/api/model`, falling back to `opencode models`. Choosing a model creates a session and validates the ID against live ACP options. If preloading is unavailable, the picker creates a session to discover those options. Changing models can replace the available reasoning choices.

Type `/` to browse the agent's advertised commands and skills, plugin commands and Ravin actions. In a blank tab this starts an ACP session for command discovery. Click a suggestion or use ↑/↓ and Tab or Enter. Agent commands insert text for you to complete and send. Ravin actions such as `/settings` run locally when selected; if a name is taken, look for `/ravin:`.

Type `@` to search project files and folders, other chats from the current provider, and attachments already in the draft. Tab and Shift+Tab switch categories, ↑/↓ navigate, Enter chooses, and Escape dismisses. Chat references include the title and session link, not a copy of the transcript.

Selected files, chats and agent commands appear inline with short labels. File selections show the filename and line range, retaining the exact columns and quoted text. Left and Right move across a label, and Backspace or Delete at its edge removes the whole reference. Sending expands the label to its full path, session reference or command.

**Work in** shows the device, project, checkout and branch. Choose the folder before starting an ACP session. Existing chats have a fixed location. Choosing a local branch opens its existing checkout or creates a sibling worktree on a fresh branch based on your choice. It never switches the branch under another chat.

**Access** can start an ACP session to discover options. On supported OpenCode versions, Supervised requests approval for shell commands and edits, Auto-accept edits allows edits, and Full access allows both. Agent default clears these session rules. Custom session rules are read-only. Plan mode appears when the agent offers it. When approval is requested, review the tool details and choose a provider-supplied action; Always allow has the scope defined by the agent.

Press **Esc twice** within one second to stop the focused chat. To stop on the first press, enable **General → Stop with a single Esc**.

During a reply, submit another message in the same chat to queue it. Expand **Queued** above the composer and hover a row to reorder, edit, remove, steer or interrupt. **⌘Enter** steers the newest item (with ⌘Enter-to-send enabled, clear the draft first). Change the default under **General → During a response**.

**Steer** sends text to OpenCode before its next model call without stopping the current task. Ravin checks the installed OpenCode version and the service’s steering support when connecting. If either check fails, or the message has attachments, Steer moves it to the front of the queue instead. **Interrupt** stops the reply first. **Stop** pauses pending messages. The [Lua queue](plugins.md#message-queue) is per chat, survives plugin reloads and clears on tab close or quit.

- **`/compact`** asks OpenCode to summarize the active chat while idle. Expand **Context compacted** in the transcript to read the summary when available. Running and failed compactions also appear in the chat, including those started by OpenCode.
- **Model picker → Compact model** sets `agents.compaction.model` in your global OpenCode configuration for manual and automatic summaries. **Use chat model** removes that override. Project settings can take precedence. Provider-native compaction uses the provider’s own mechanism.
- ACP errors appear above the composer. If the connection drops, choose **Reconnect** to reopen the agent. Ravin does not resend the failed prompt. Prompts time out after five minutes of inactivity, other ACP requests after two minutes. Waiting for your permission pauses the timer. Stop allows 15 seconds for the agent to respond.
- **`/reload`** uses OpenCode’s `location.reload` to refresh MCP servers, skills, models, agents, plugins and commands across all loaded projects. Pending permission requests and forms are cancelled. Use it while idle. Ravin refreshes the active chat’s options immediately and other tabs when selected, without sending a chat message.
- **Refresh** reloads the active conversation and recent sessions, or just recent sessions while browsing history.
- **Fork** continues the whole conversation in a new session. **Parent** returns to its source during this app run.
- **Edit message** opens the prompt in place. **Send** (⌘Enter) continues in the same tab from just before that prompt. **Cancel** (Escape) leaves the original untouched. The composer draft stays separate. **Edit prompt…** in the toolbar also lists older prompts. Editing sends text only.
- **Regenerate response** resends the preceding text prompt. Both editing and regenerating replace the selected turn and everything after it in the same session. Files stay as they are. Use **Fork** first to keep both versions.
- Click the **context circle** to see token counts and session cost when reported. Hover over a block to highlight its category or over a category to locate its blocks. Gray is unused. Category counts marked ≈ are estimates based on loaded messages and available agent metadata, not billing data. Pi-Bolt can also report system prompt and tool definition lengths. Unattributed usage appears under **Other context**. Click the circle again to close it.
- If a turn fails before a reply appears, hover over your latest message to use the same **Regenerate response** button.
- **Fork through this message** keeps the selected message and everything before it in the same tab. Return to the original with **… → Parent session**. Both actions are available on hover or right-click and require the OpenCode V2 API. Branches share the checkout; files are not rolled back.
- Lua hooks `config` (`id=value`), `fork` (child ID) and `refresh` (current ID) report successful operations.

## Attachments

Click **+** to open the file picker directly, drop files on the composer, or paste a screenshot or copied files. Ravin inserts `[Image 1]` or `[File 1]` at the cursor. Click a thumbnail to see the full image; press **Esc** or click the upper-right **×** to close the preview.

For agents that accept images, Ravin prepares images in the background as you attach them. Pasted screenshots and attached PNG, JPEG, WebP, BMP and TIFF images stay under **100 KB** each, or **200 KB** above two megapixels, before base64 encoding. Small PNG, JPEG and WebP files pass through unchanged. Ravin tries lossless WebP for screenshots, uses JPEG for photos and keeps transparency with WebP. It may reduce quality or dimensions to fit. Originals and previews stay unchanged. Other local files are shared by file URI.

Pasting at least 2,000 characters or 20 line breaks creates a `pasted-1.txt` chip above the prompt. Shorter pastes stay inline. Click a chip’s **×** to remove it, or use **Backspace** just after an inline marker. Attachments stay with their draft or queued message.

## Agent questions

When OpenCode sends an ACP form, it temporarily replaces the composer. Click a choice or press **1–9** outside the text field. Select multiple choices when offered. A typed answer replaces a single choice or adds to a multiple selection.

Use **Next** and **Back** to review your picks. **Skip** leaves an optional step unanswered. **Submit** sends the answers together. **Esc** or **×** dismisses the entire form without sending answers. The composer draft stays in place. Pending requests are shown one at a time.

## Provider quota and accounts

Click the ring beside context usage. It shows the lowest remaining percentage across applicable limits. The popover shows each limit and its local reset time. A dot means no percentage is available. Use the refresh icon to check again.

The active account is highlighted. Click another saved account to make it active across OpenCode for that integration. Ravin reconnects and refreshes the available models. If the current model is unavailable, choose one from the picker before retrying. Click the pencil to edit a label and press Enter or click the checkmark. Environment connections are read-only.

OpenCode Go and workspace budgets use OpenCode’s usage API. Ravin installs the bundled [ChatGPT quota plugin](../internal/acp/ravin-quota) in OpenCode’s global configuration directory on first connection. It checks each Codex account independently without switching accounts. Credentials stay in OpenCode. Remove its `plugins` entry and leave the directory in place to keep it disabled.

OpenAI’s **Sign in with ChatGPT** sharing method doesn’t expose remaining percentages or reset times. **View usage** opens the dashboard for the account signed in to your browser. For live meters in Ravin, use `/connect` in OpenCode, select OpenAI and choose a legacy Codex sign-in. Switching and renaming work independently of quota support.

## Live scripting

Packages with the `tools` grant can [expose Lua actions and data via MCP](plugins.md#agent-tools). Other packages can list them with `ravin.tools()` and invoke them with the `callTools` grant. Ravin supplies the bridge to ACP sessions. Standalone MCP clients can launch `ravin -mcp` while the desktop is open.

Any connected MCP client can load the [Ravin skill](SKILL.md) with `plugin_guide` or `ravin://skills/ravin/SKILL.md`. `list_plugins` shows the live inventory. `propose_plugin` syntax-checks a package and opens **Settings → Plugins** for review. Choose Install or Update, then review grants and enable the package. `manage_plugin` requests enable, disable, permissions, update, archive or permanent deletion. `plugin_status` checks the result. `acp_status` and `acp_action` inspect and control the active chat. See the [Lua and MCP examples](plugins.md#package-and-acp-controls).

Only install scripts you trust: LuaJIT includes file, process and FFI access. Ravin is not a sandbox. To try a plugin after first launch:

```sh
cp -n examples/studio.lua ~/.config/ravin/plugins/studio.lua
```

Edit the installed copy. Ravin checks `*.lua` every 250 ms and evaluates all files in filename order in a fresh shared VM. Syntax or initialization errors retain the previous VM. Successful reload resets Lua locals, not the conversation. Hooks and panel rendering run synchronously: keep them fast and avoid blocking IO.

For a packaged example, choose **Settings → Plugins → Install…**, select `examples/review-desk`, then enable the trusted package. Open **⇧⌘P** for commands, tabs and resizable panels, or **⇧⌘J** for Review desk. Packages have separate Lua globals and declared job permissions. They still share a trusted runtime. Start with `./build/ravin -safe-mode` to bypass user code. See [the extension API](plugins.md#packages).

- `ravin.theme`: `accent` (six hex digits), `width` (420–1200), `placeholder`.
- `ravin.command(label, function(draft) ... end)` adds a composer, palette and `/:` command. Return replacement text or a host action.
- `ravin.on(name, callback)` registers ordered hooks. `prompt` can return transformed text. `ready` receives the workspace path; `session` receives a selected ID or an empty string for New. `agent`, `you`, `tool` receive text chunks, including replay. `done` means the prompt RPC returned successfully, including cancellation; `error` receives prompt errors.
- `ravin.panel(slot, render)` adds a native panel, and `ravin.page(name, render)` adds a sidebar destination. See the [plugin reference](plugins.md) and [Studio example](../examples/studio.lua).
- `ravin.override(name, render)` wraps or replaces a built-in Lua component. Bundled modules are embedded at build time; installed UI overrides hot reload. The JSON bridge uses [rxi/json.lua](../internal/plugins/json.lua) v0.1.2 (MIT).

The [panel SDK subset](plugins.md#panel-tabs) accepts LuaJIT-compatible code. Permissions and transport remain native host responsibilities.
