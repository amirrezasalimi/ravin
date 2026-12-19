# Ravin LuaJIT API

> [!NOTE]
> **Lua plugins and scripting are highly experimental.** The API may change between releases, so your scripts may need updates.

Install trusted `.lua` files in `~/.config/ravin/plugins/`. Each reload runs them in filename order in a fresh LuaJIT VM. Code runs with your local privileges. Keep callbacks quick; rendering and callbacks run on the UI thread. Top-level errors, invalid layout values, and failed `ready` hooks keep the previous VM active. Lua locals reset after a successful reload.

## Layout and appearance

Set these when the file loads. Dimensions are logical pixels.

```lua
ravin.layout.sidebar = 240     -- 205–420; 0 follows the window width
ravin.layout.files = 260       -- 190–450
ravin.layout.messageGap = 18   -- 4–60
ravin.theme.width = 720        -- 420–1200, composer width
ravin.theme.placeholder = 'Ask about this project'
ravin.theme.accent = '8b7cf6'  -- six hex digits, no #
```

## Panels and pages

`ravin.panel(slot, render)` appends a renderer to a location. `ravin.page(name, render)` registers a unique sidebar page. Return one widget tree, or `nil` to hide it.

| Slot | Location |
| --- | --- |
| `header` | Title bar after the tabs |
| `sidebar` | Between project selection and activity |
| `chat` | Top of the conversation |
| `above`, `below` | Above or below the composer |
| `files` | Top of the file pane |
| `settings` | Under the settings heading |

The render context contains `slot`, `cwd`, `provider` (registry key), `session` (empty on a fresh tab), `busy`, `draft`, and `section` (selected settings section). Rendering can happen many times per second. Change state in callbacks instead of in the renderer.

```lua
local ui, enabled = ravin.ui, false
ravin.panel('sidebar', function(ctx)
  return ui.toggle('Review mode', enabled, function(value)
    enabled = value
  end)
end)
ravin.page('Review desk', function(ctx)
  return ui.column({
    ui.heading('Review desk'),
    ui.markdown('Agent: **' .. ctx.provider .. '**'),
    ui.divider(),
    ui.row({
      ui.text(enabled and 'Enabled' or 'Paused'),
      ui.button('Prepare prompt', function(draft)
        return 'Review the current changes. ' .. draft
      end),
    }),
  })
end)
```

`button(label, onClick)` receives the current draft. `toggle(label, value, onChange)` passes the new boolean and the draft. Return a string to replace the draft or `nil` to keep it. Neither submits. Keep trees under 12 levels and 256 serialized rows. `ravin.command(label, fn)` registers a composer **+** action accepting the draft and returning replacement text.

## Built-in components

`ravin.override(name, function(ctx, original) ... end)` wraps or replaces a view. Call `original()` for the previous tree, or return `nil` to hide it. Use each native part at most once and only in its owning component. Invalid trees fall back to the bundled renderer. Define reusable widgets with `ravin.component(name, render)` and instantiate with `ui.component(name, props)`.

```lua
local ui = ravin.ui
ravin.override('status', function(ctx, original)
  if ctx.wide then return original() end
  return ui.group({ui.native('project'), ui.spacer(), ui.native('picker'), ui.native('usage'), ui.native('quota')})
end)
```

See [the bundled layouts](../internal/plugins/lua/components) for exact parts and props:

| Views | Native parts, in view order |
| --- | --- |
| `toolbar` | sidebar, navigation, menu, tabs, extensions, actions, files |
| `sidebar` | settings, new, search, pages, extensions, sessions, source, account |
| `files` / `workspacePage` | extensions, header, folder, entries / header, page |
| `dock` / `composer` | above, composer, below / add, prompt, voice, send |
| `status` / `contextUsage` | permissions, project, picker, usage, quota / ordinary widgets |
| `providerQuota` | refresh, accounts |
| `questionPanel` / `questionOption` | close, choices, answer, back, next, skip / ordinary widgets |
| `modelPicker` / `modelRow` / `selector` | tabs, search, models / mark, name, provider / models, select, slider |
| `message` / `messageActions` | bubble, markdown, actions / time, copy, regenerate, edit, branch, fork |
| `messageActions.time` | Hover footer. Optional `ctx.generation` provides `outputTokens` (0 if unknown), `elapsedMs` and `turn` (true for whole-turn timing). See [token speed](../internal/plugins/lua/plugins/token_speed.lua). |
| `activity` / `working` | disclosure, details / spinner |
| `settings` / `settingsControls` | extensions, themeSearch, controls / section |

Frame context also includes `agent`, `connected`, `asking`, `width`, `page`, `preferences`, `files`, `model`, `theme`, `light`, `options`, `capabilities`, `selectors` and `usage` (`reported`, `used`, `size`). Each selector has `id`, `category`, `role`, `name`, `label`, `value`, `count`. Message overrides receive visible row `id`, `role`, `text`, `streaming` and `hovered`. Keep the prompt and send/stop controls accessible when customizing the composer.

The [question layouts](../internal/plugins/lua/components/questions.lua) receive `source` from the requesting adapter. `questionPanel` receives `message`, `toolCallId`, `title`, `description`, `step` (1-based), `total`, `multiple`, `required`, `custom`, `count`, `valid`, optional `issue` and `pending` (including permissions). `questionOption` receives `index`, `label`, `description`, `selected` and `multiple`. Use `maxHeight` to bound a scroll area. Keep native submission and dismissal controls accessible. Typed answers and reply callbacks stay in the host.

```lua
ravin.override('questionOption', function(ctx, original)
  if not ctx.selected then return original() end
  local ui = ravin.ui
  return ui.group({ui.icon('check'), ui.style(ui.text(ctx.label), {color='mint',grow=1})})
end)
```

The `quotaCard` surface wraps `providerQuota`. The component receives `provider`, `model`, `loading`, `note` and `meters` with `label`, `remaining` and local `reset` text. Use `ui.style(ui.pixelProgress(fraction, 34), {height=9,color='mint'})` for segmented meters. `azure` and `violet` are also available. Keep `ui.native('refresh')` and `ui.native('accounts')` in custom layouts. Account names, identifiers and mutation handlers stay in native controls.

The optional `quota` adapter operation receives `{model}` and returns `{provider,note,meters,accounts}`. Each meter has `label`, `remaining` (0–100) and optional `resetsAt` (Unix milliseconds). Accounts have `id`, `label`, `active`, `readOnly`. Implement `activateAccount({id,model})` and `renameAccount({id,label})` independently; return `true` on success or raise an error. Activation reconnects ACP and refreshes models; renaming only refreshes quota data.

Additional widgets: `ui.group(children)` (no container), `scroll(children)`, `spacer()`, `icon(name)`, `progress(fraction)`, `input(label,text,change)`, `slider(label,value,min,max,change)` and `setting(title,description,children)`. Input and slider handlers receive `(value,draft)`. Store changed values in Lua locals for the next render. `ui.style(node,{...})` accepts `key`, `width`, `height`, `full`, `grow`, `gap`, `wrap`, `padX`, `padY`, `radius`, `size`, `tooltip`, `disabled`, `color` and `background`. Colors: `ink`, `muted`, `faint`, `danger`, `warning`, `glass`, `wash`, `card`, `canvas`.

Widget callbacks may return `ravin.action(name,value)` instead of draft text:

- `settings` takes a section; `page` takes a page name or `''` for chat.
- `option` takes `{name='compact',value=true}`. Other options: `escape`, `cmdEnter`, `voice`, `light`, `sky`, `frosted`, `opacity` (10–100).
- `layout` takes `{hidden=false,files=true}`. Append named layouts with descriptions to `ravin.templates`.
- `configure` takes `{id=selectorID,value=choiceID}`. Only live choices in an idle session are accepted.
- `newChat`, `toggleSidebar`, `toggleFiles` take no value.

Use `ravin.palettes.Zeron.dark.popover='#202124'` for an opaque overlay color. Other palette keys: `canvas`, `window`, `card`, `frost`, `ink`, `muted`, `faint`, `warning`, `danger`.

## Provider boundary

[OpenCode](../internal/plugins/lua/harnesses/opencode.lua) supplies the launch arguments, icon, selector roles, model labels, catalog, usage, paginated history, tool mapping, turns and boundary forks. `internal/acp/harness.go` registers the executable. Each extension operation runs in a fresh worker VM using embedded code only. It yields argument arrays to the host, which runs the registered executable in the project with cancellation and a 20-second timeout per call. Standard ACP transport, permission prompts and native widget state stay in Go. UI plugins can customize presentation; they do not register executables or run inside adapter workers.

## Hooks

`ravin.on(event, fn)` calls `fn(value)` in registration order. A returned string feeds the next callback. `prompt` changes the submitted text; return `""` to cancel. Other hooks are notifications.

| Event | Value |
| --- | --- |
| `ready`, `project` | Initial or newly active working directory, also `ravin.cwd` |
| `session`, `refresh`, `fork` | Active, refreshed, or child session ID |
| `config` | Accepted `optionID=value` |
| `prompt` | Draft before submission |
| `you`, `agent`, `thought`, `tool` | Incoming text or tool title, including replay |
| `tool_update` | Updated tool status |
| `done`, `error` | Empty string on prompt completion, or provider error text |

Keep permissions and session storage with the provider. This API does not expose automatic permission replies. Ravin scripts use LuaJIT, not Zeron's Luau runtime.

## Message queue

The [bundled queue](../internal/plugins/lua/plugins/queue.lua) owns the `messageQueue` component, ordering and per-session state. `ravin.turn.running()` reports generation. `ravin.queue.list()` returns copies of pending `{id,text,chips}` records in delivery order. Call from a callback after the first frame.

Return one queue action: `add(text,chips?)`, `edit(id,text?)` (omit text to edit in the composer), `save()`, `cancel()` (cancel edit), `move(id,position)` (one-based), `remove(id)`, `pause()`, `resume()`, `steer(id?)` (defaults to newest) or `interrupt(id)`. `add` may send immediately in an idle connected chat. Steer prioritizes the item if the adapter lacks live steering. Interrupt waits for cancellation before delivery. An error pauses the queue; check the conversation before retrying.

```lua
ravin.use('submit',function(message,next)
  if message.asking then message.mode='Pause' end
  return next(message)
end)
```

`submit` receives queued composer submissions with `text`, `chips`, `session`, `asking` and `mode` (`Queue`, `Pause`, `Steer`, `Interrupt`). Return nil to keep the draft. `prompt` still runs at delivery. The Off setting disables new queued submissions. Packages can expose queue actions through `ravin.tool` when explicitly granted.

## Package and ACP controls

Available to trusted scripts and packages. Read state directly and **return** one action from a command, widget or granted tool. Actions dispatch after the callback returns.

```lua
ravin.command('Refresh sessions', function()
  local s = ravin.acp.status()
  if s.connected and not s.busy then return ravin.acp.refresh() end
end)
ravin.command('Review removal', function()
  if ravin.plugins.status('example').version then
    return ravin.plugins.delete('example')
  end
end)
```

`ravin.plugins.list()` returns installed package records including paths, version, state, grants and dependencies. `status(id)` returns one record or `{id=id,state='not_installed'}`. `manage(id,action)` requests `enable`, `disable`, `permissions`, `update` (folder), `archive` or `delete`. `delete(id)` requests permanent removal of the installed directory and grants, keeping earlier archives and preferences. `update(id,version,mainLua)` proposes replacement source with existing declared permissions and dependencies. `propose{id=…,version=…,mainLua=…,permissions=…,requires=…}` allows new packages and changes to those declarations. All changes require native review. Direct MCP equivalents: `list_plugins`, `plugin_status`, `manage_plugin`, `propose_plugin`.

`ravin.acp.status()` returns the current provider, connection, tab, session, project (`cwd`), busy/asking flags, capabilities, selectors and usage. Return `ravin.acp.new()`, `open(id)`, `refresh()`, `fork()`, `prompt(text)`, `cancel()`, `configure(id,value)`, `rename(text)`, `archive()` or `delete()` using the same `ravin.acp.` prefix. Prompts preserve the composer draft. Session management requires `capabilities.manage`; deletion opens confirmation. No automatic permission responses.

For direct MCP calls, use `acp_status` (optional `sessions:true` for cached project sessions) for the target and current selector choices. Pass `provider`, `tab`, `session` (including an empty string for a fresh tab) and `action` to `acp_action`. Use `id` for open, `id` and `value` for configure, `text` for prompt or rename. Stale targets are rejected. Only cancel is available during generation. Acceptance is asynchronous; recheck status or listen to hooks.

## Agent tools

Declare `"permissions":["tools"]` in `plugin.json` and grant it in Settings → Plugins. Register tools at package load. Names are exposed as `package-id__name`.

```lua
ravin.tool('show', {
  description='Open the review panel on the left or right.',
  input={side='string'},
  run=function(ctx,args)
    assert(args.side=='left' or args.side=='right','Expected left or right')
    return {side=args.side},ravin.showDock('review-desk.panel',args.side)
  end
})
```

- `input` defaults to no arguments. Fields are required; supported types are `string`, `boolean`, `integer`, `number`, `array`, `object`. Extra fields are rejected.
- `run` runs synchronously on the UI thread with a fresh snapshot of the **active desktop**, even for a background caller. Use plugin state, services or callbacks directly. Return JSON data, a `ravin.action` helper, or data followed by one action. Objects pass through; other values become `{value=…}`. No value returns `{ok=true}`. Errors reach the caller.
- Any local MCP client running as your user can invoke granted tools. They can affect the active tab; they are not bound to the requesting session. Keep handlers short. Other job grants still apply.
- ACP sessions receive a stdio server named `ravin`. Clients that ignore ACP-supplied servers can launch the absolute desktop executable with `["-mcp"]` while one instance is running. For multiple instances add the specific `~/.config/ravin/mcp-*/tools.sock` path as a second argument. Safe mode disables the bridge. Reload sends a tool-list change notification; clients that cache the list may require reconnection.

### Calling another package

`ravin.tools()` lists published tools as `{owner,name,description,input}` records. Declare and grant `callTools` to invoke them directly in Lua, without MCP or ACP. Call from a callback after the first frame. If the other package is required, add its ID to `requires`.

```lua
ravin.command('Show review on left',function()
  local result,action=ravin.callTool('review-desk__show',{side='left'})
  return action
end)
```

Calls return `value, action`. Return the action to the UI for dispatch, or forward both from a tool handler. State changes inside handlers take effect immediately. Missing tools, invalid arguments, permission failures and recursive calls raise Lua errors; use `pcall` for optional integrations.

## Packages

See [Review desk](../examples/review-desk/main.lua) and its [manifest](../examples/review-desk/plugin.json). Install from **Settings → Plugins**. The installer copies only `plugin.json` and `main.lua` into `~/.config/ravin/plugins/<id>/`. The manifest requires `id`, `version` and `api: 1`; optionally declare `author`, `origin`, `requires` (package IDs) and `permissions`. Approval covers a SHA-256 digest of both files. A changed digest needs fresh approval. Update and Archive move the previous folder to `~/.config/ravin/archived-plugins/`. Names and origins are self-reported.

Only use trusted plugins. Packages get private globals and a limited standard library, not separate processes or a security sandbox. Loose scripts retain full LuaJIT privileges. `-safe-mode` skips both. Live callbacks run on the UI thread; `unload` runs before replacement or window close. Reload recreates timers, jobs and state. Adapter workers never load plugins.

### Panel tabs

With `panel.tabs`, register `ravin.panelTab(kind, render)` and use `ravin.currentPanel(side)` in a callback. The panel exposes `left` and `right` stacks, `open_tab{kind=...,title=...,icon=...,data=...}`, `activate(id)`, `close(id)`, `move(id,side,index)`, `home(side)` and `hide(side)`. Each tab renderer receives `id`, `kind`, `title`, `data`, `side` and `session`. Set `data.key` to distinguish multiple instances with the same title.

Settings → Plugins also accepts [Zeron panel packages](../examples/panel-notes) with `zeron-plugin.json` and `init.luau` (128 KiB each). Before staging, Ravin checks manifest fields, permissions, literal module imports, selectors, direct `zeron.*` and `ui.*` calls, and syntax together. This static check cannot resolve dynamic calls or aliases. The installed manifest retains original metadata under `Zeron`. The importer handles simple zero-argument callback return annotations (`Node`, `string`, `number`, `boolean`) and local `{ [string]: string }` annotations. Remaining UI code must compile as LuaJIT.

**UI helpers.** `zeron.sessions()` returns open chat records with `sessions.read`. `zeron.window()` reports focus and estimated visibility. `ui.shared(key, initial)` shares state within one package, `ui.after(ms, fn)` schedules once, `zeron.every(seconds, fn)` repeats, and `ui.on_cleanup(fn)` runs on VM disposal, not per component. `zeron.store(key, default)` uses Ravin’s asynchronous, debounced preference storage with the `settings` grant (8 KiB per record). Use `:get()`, `:set(value)` or `:update(fn)` on shared or stored values. Use only plugin-owned data, not transcripts. In a button callback, `zeron.toast(text)` shows a notice or `zeron.compose(text, {replace=false})` appends to the draft with `compose` permission. Explicit `session` targets require `sessions.read` and exactly one matching open chat. Only the last requested action is returned.

## Plugin data and headless services

The following are Ravin extensions for imported **LuaJIT UI** packages, not the isolated toolbar runtime. Static preflight is not proof of upstream compatibility.

- **SQLite** (`db` grant): `zeron.db.exec(sql, params):after(success, failure)` returns changes and lastInsertRowId to the callback. `zeron.db.query(sql, params):after(success, failure)` returns named rows; SQL null fields are omitted. Chain dependent operations inside callbacks. One statement per call, up to 8 KiB SQL, 64 positional scalar parameters, 256 rows and 64 KiB output. Databases are keyed by package ID in `plugin-db` under the config directory and retained across removal. Each connection limits the database to 1024 pages. No ATTACH, PRAGMA, extensions or arbitrary filenames. Use only plugin-owned data, never chats or credentials. See [Persistent counter](../examples/plugin-counter).
- **Tools** (`tools` grant): declare `tools` in the manifest with name, description and object input schema. The schema subset includes optional and required fields, nested objects and array items up to eight levels deep. Register `zeron.tool { name = "count", run = function(args, call) return {count = 1} end }`. The published name is `package-id__count`. `call.chat` requires `sessions.read`. Registration does not approve execution on the user's behalf.
- **Packaged images**: declare `"assets":["assets/a.png","assets/b.png"]`. Use `ui.image {src="assets/a.png", alt="Status"}` or `ui.animation {id="status", frames={"assets/a.png","assets/b.png"}, ms=150}`. Reduced motion shows the first frame. PNG/JPEG only, up to 16 files, 512 KiB each and 2 MiB combined. The desktop currently caches up to 16 plugin images overall. Other helpers include `ui.badge`, `ui.progress(0.5)`, `ui.divider()`, `ui.spacer()`, `ui.input` and `ui.toggle` with `label`, `value` and `on_change`.
- **Provider snapshots**: `zeron.accounts()` (`accounts.read`) returns anonymous positions, active and read-only flags from the current quota view. `zeron.usage()` (`usage.read`) returns context usage and available meters. Missing snapshots return nil and a reason. Neither method refreshes credentials. Only native controls can switch accounts. With `events`, use `zeron.on("turn", function(data, event) ... end)` for changes in the focused view's asking state. Other events: `connected`, `provider`, `model`, `accounts`, `usage`, `limits`. Account and usage events also require their read grants. These are frame changes, not a complete provider event stream.

**Window-independent services.** Install and approve a service on the host first. Run `ravin --service-stdio local-counter` and send one JSON object per line, e.g. `{"name":"increment","version":"1.0.0","args":{"by":2}}`. The process checks approval before each request and ends at EOF. Each invocation has its own state. An optional version mismatch returns `version_mismatch`. Use `ssh my-host ravin --service-stdio local-counter` for an explicit remote session on a trusted SSH host with Ravin installed. No discovery, network listener, automatic device routing or always-on daemon is provided.

**Luau helper.** Release packaging stages `ravin-luau` beside the executable (in `Contents/Resources` for macOS apps). For source builds use a C++17 compiler and CGO: `go -C cmd/ravin-luau build -o ../../ravin-luau .` (add `.exe` on Windows), then `go build .` rather than `go run .`. Run `ravin --check-zeron directory` to preflight without installing or executing a plugin. Static checks cannot guarantee runtime compatibility. Workers use a separate process per granted package until runtime reload or exit, with a 16 MiB Luau allocator limit and 250 ms per invocation. Only install trusted packages.

**Opt-in isolated UI.** [Isolated toolbar](../examples/isolated-toolbar) uses Ravin’s `"runtime":"luau"` manifest extension with only `ui.add`. This mode runs the original typed entry point outside LuaJIT. It supports one `#titlebar-actions` insertion via `before`, `./zeron`, appearance context, text, heading, icon, button, row, column and div. Rendering is asynchronous on first display, appearance changes and clicks. Keep trees within 64 nodes, eight levels and 512 bytes per single-line label. No settings, services, extra modules or session data in this mode. Without the field, the normal LuaJIT adapter still applies.

**Local Luau services.** [Local counter](../examples/local-counter) demonstrates `"service":"service.luau"` with the `service` grant. Import compiles the service without running it. Approval binds its source alongside the entry point. The service worker does not isolate its accompanying LuaJIT UI.

Register `zeron.serve(name, function(args, call) ... end)` in the service. From a UI callback, `zeron.service():call(name, args):after(success, failure)` schedules a local request and returns a cancellation function. Use an object for arguments and return a string, number, boolean or nil. Calls are serialized; cancelling an in-flight request can stop the worker until reload. The worker exposes no shell, network, file access or remote routing.

Use literal relative imports such as `require("./views/greeting")`. The importer resolves `.luau` files relative to the caller, checks for cycles, and embeds source in the reviewed manifest under `Modules` (63 modules maximum, 128 KiB each, 1 MiB total including the entry). Modules return one non-nil value and are cached per package. Parent paths, absolute paths and runtime filesystem searches are unsupported. `./zeron` always resolves to the built-in adapter. Reimport to update a module.

Use `require("./zeron")(id)`, `tab`, `place`, `get`, `read`, `context` and `need`. `context_of("session", id)` reads open chats by ID; `live` returns a reader for the current or captured placement, not a cross-session subscription. `sessions.read` provides session IDs, titles and open-chat status (`working`, `approval`, `input`, `failed`, `done`). `#page-title` inserts around the chat tab strip for a selected session with this grant; `#titlebar-actions` inserts around session actions. Neither can replace the controls. `messages.read` provides message text and roles, and `panel.tabs` enables panel operations. Imported packages use the compatibility interface, not the native `ravin` or `veyr` globals. They still share the LuaJIT VM: install trusted code only.

Use `ui.add` for insertions. For replacements request `ui.change` **and** declare exact targets, e.g. `"ui":{"change":[".md-code.lang-hello"]}`. Nonmatching languages retain native rendering. Code placements can read `zeron.need("code").source` and `.lang`. Message placements support `.message`, `.message-user` and `.message-assistant`. See [the fence example](../examples/hello-fence).

Enabled imports can declare up to 64 `settings` entries (`id`, `label`, `kind`, optional `default`, `description` and `section`). Settings → Plugins shows `switch`, `text` (2,000 characters), `number` (`min`, `max`, `step`, `unit`) and `choice` (`options` with string `value` and `label`). Text and number edits commit on Save or Enter. Validated values persist separately under `plugin-settings/<id>.json`. Use `zeron.setting(id):get()` or `:peek()` to read, `zeron.on_setting(function(id,value,old) ... end)` to subscribe (returns an unsubscribe function), and `zeron.set_status(id,{badge="…",text="…"})` to annotate a control. Pass `nil` to clear the annotation. Unsupported control kinds block import.

### Surfaces, placements and commands

- `ravin.place{at='toolbar.tabs',before=fn,after=fn,replace=function(ctx,original) ... end}` targets a component or `component.nativePart` from the table above. Registration order controls placement; omit unused callbacks. Whole-view replacements can use `ravin.override` as before. Additional views with a `body` part: `home`, `conversation`, `preferences`, `pageScreen`, `wallpaper`, `pickerScreen`, `tabRow`, `sessionRow`, `fileRow`, `activityItem`. Permission decisions stay native.
- `ravin.tab(kind,{title=...,icon=...,render=fn})` registers a tab. Return `ravin.openTab(kind,ref,data)` from a button or command. `ref` is an opaque non-sensitive string, restored alongside kind and directory. Never put content or credentials in references. Optional JSON-compatible `data` is visible to plugins as `ctx.data` in the tab and in `ctx.tabs` entries. Reopening the same kind and reference in the same directory replaces data if supplied. Data stays in memory and is absent after restart. `activateTab`, `closeTab`, `moveTab` take `{key=...,index=...}`; `index` is a zero-based destination for moves. Right-click tabs to move them.
- `ravin.dock(name,{title=...,icon=...,render=fn})` registers a panel. Return `ravin.showDock(name,'left'|'right')` to open or move it, or `ravin.showDock('',side)` to hide the stack. The default side is right. `ctx.docks.left/right` hold visible dock names, `ctx.side` identifies the rendered panel. Narrow windows overlay panels.
- Frame additions: `ctx.tab` (key), `tabs` (key, kind, ref, session, cwd, draft), `height`, `focused`, `dock`, `reducedMotion`, `colors`. `ui.icons()` lists the native SVG names during rendering. [Zeron](https://github.com/zeronsh/zeron/tree/83e151355fd61f063cc3ab758b50d16f6ae5eb08) UI names take precedence over same-name root assets; see [license](../internal/theme/ZERON-LICENSE). `build/icon-catalog.png` is generated by the preview build.
- `ravin.extend('owner.slot',fn)` contributes to `ravin.slot('owner.slot',ctx)`. `ravin.menu(kind,label,function(ctx,draft) ... end)` extends `session`, `file`, `project`, `tab`, `message`, or `selection` menus; `ui.menu('owner.menu',ctx)` renders a custom menu's buttons.
- **⇧⌘P** opens the plugin palette. `ravin.shortcut('cmd+shift+j','Open review',scope)` accepts modified letters and scopes `global`, `chat`, `settings`, `page` or a tab kind. Built-in and duplicate chords are rejected. `/:Open-review arguments` runs a composer command with the argument text.
- Return `ravin.compose(text,tabKey,append)` or `ravin.replaceSelection(text,tabKey)`; `ctx.selection.start` and `ctx.selection['end']` are zero-based rune offsets. `ravin.attach(path,tabKey)` and `ravin.review(path,first,last,note,tabKey)` add removable, in-memory `ctx.chips`, expanded to path mentions or review text on send. Omit the key for the active chat. `ravin.action('send')` submits the active draft; `ravin.action('cancel')` cancels a queued send or generation.
- `ui.list(count,renderRow,height)` builds visible rows on demand (one-based index, 220px default). Return `ravin.notice(text)` for a dismissible four-second notification. Additional placement targets: `sidebarScreen`, `fileScreen`, `projectPicker`, `commandPalette`, `inlineEditor`, `composerContext`, `slashMenu`, `usageCard`, `activityGroup`, `notification`.
- `ravin.keyed(key,initial)` is package-local state. `ravin.effect(fn,...states)` runs now and on changes; return a cleanup function from `fn`. `ravin.dispose(fn)` schedules cleanup at unload. Both return an early disposer. `ravin.services()` lists service names.
- Settings exposes each requested job capability. Changing a grant reloads plugins and cancels old jobs. If reload fails after revocation, the UI falls back to built-ins until repaired. Ordinary failed reloads keep the previous runtime.

### Rendering

`ravin.code('review',fn)` receives `language`, `info`, `text`, `line`, `open`. `ravin.block('paragraph',fn)` receives `kind`, `index`, `text` and `inlines` (kind, text, dest, title and byte offsets). Use `'*'` for a fallback, return `nil` for native rendering. `ui.inline(ctx,fn)` composes widgets from inline runs. Nested Markdown uses the native renderer. `activityItem` receives `role`, `text`, `tool`, `live`.

Other widgets: `ui.badge(text)`, `card(children)`, `tabs(names,current,select)`, `select(label,value,options,change)`, `tree(children)`, `item(label,open,children,change)`, `list(children)`, `dialog(open,children,change)`, `popover(label,open,children,change)`, `callout(title,text)`, `empty(icon,title)`, `notice(text)`, `comment(author,body)`, `thread(children)`, `diff(text)` and `image(handle,alt)` with click-to-enlarge. Supply controlled open state for dialogs, tree items and popovers.

### Events and state

`ravin.use(name,function(value,next) return next(value) end)` wraps the hook chain in registration order. Call `next` at most once. Return `nil` to cancel; `middleware.error` receives `{event,error}` on exceptions. `prompt`, `edit`, `compose` and `response` accept text transforms. `response` affects presentation only. `command` takes `{name,draft,context}`. `navigate`, `beforeFork` and `regenerate` gate session opens, branching and retry. Middleware surrounds event dispatch, not the asynchronous provider RPC.

`ravin.on` and `use` return unsubscribe functions. `ravin.trigger(name,{when=predicate,once=true},fn)` filters events. `change:<field>` passes `{old,value}` for draft, page, section, preferences, files, theme, light, width, height, busy, asking, tab, session, cwd, focused, dock, reducedMotion, selectors, tabs, options and usage. `tab.open` / `tab.close` pass a key string. `stream` reports session, id, role, text, tool and replay status; `history.page` reports session, count, older and replay. `ravin.send(topic,data)` emits `message:<topic>` locally. Register/lookup a local service with `ravin.service(name,fn)` / `ravin.service(name)`.

`ravin.state(initial)` and `shared(name,initial)` expose `get()`, `set(value)` and `watch(fn)` returning an unsubscribe callback. `computed(fn,...states)` tracks explicit inputs; `dispose()` removes its listeners. `after(ms,fn)` and `interval(ms,fn)` return cancellation functions. `debounce(ms,fn)` and `throttle(ms,fn)` return wrapped callbacks. `translate(dictionary,locale)` returns a key lookup with English fallback.

### Package-only jobs

`ravin.job(op,path,function(result,err) ... end,options)` returns a cancel function. Jobs have a 15-second timeout, 16 concurrent slots and a 1 MiB output limit. Completion runs on the UI thread. Grants:

| Manifest permission | API |
| --- | --- |
| `files.read` | `read` or `stat` relative to the current project; `ravin.watch(path,fn)` polls metadata every 500 ms and returns a stop function |
| `https:example.org` | `get` with the exact HTTPS host, redirects disabled |
| `process:/absolute/program` | `process` with the exact executable path and `{args={'one','two'}}`; the program runs with local user privileges |
| `settings` | `ravin.preference(key,{default=false,version=1,validate=fn,migrate=fn})` loads asynchronously; `get()`, `update(value)`, `reset()` and `watch(fn)` |

`image` uses the corresponding file or HTTPS grant and returns a handle for `ui.image`. Preferences are small, namespaced JSON files under `~/.config/ravin/plugin-settings/`. Store only plugin settings, never messages, drafts, session content or secrets.
