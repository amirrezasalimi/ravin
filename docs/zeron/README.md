# Ravin vs. Zeron: scripting and plugin APIs

Both clients let plugins change the desktop UI, work with chat drafts, and publish tools to agents. Ravin now imports a [subset of Zeron panel plugins](../plugins.md#panel-tabs) written in LuaJIT-compatible syntax. Zeron uses Luau and selectors to target UI nodes. Ravin uses LuaJIT and named components to build native MyGo views.

For a port, start with the UI and callbacks. Check the host features separately: Zeron can run services without a window and across devices, while Ravin exposes the active desktop, its ACP session, and its message queue.

This comparison covers the public plugin APIs in [Zeron `59afbb4`](https://github.com/zeronsh/zeron/blob/59afbb46be384c57673d6c3aa258a3f5a2667d44/apps/zgx/docs/plugins.md) and [Ravin `db81e7c`](https://github.com/amirrezasalimi/ravin/blob/db81e7c7fd8d888f6b5df358f8bac9ccfd020b55/docs/plugins.md). A missing equivalent means the documented API doesn't expose it, even if the desktop itself supports it.

## UI and scripting

| Task | Zeron | Ravin |
| --- | --- | --- |
| Load a plugin | `zeron-plugin.json`, `init.luau`, and the `zeron.luau` SDK. Packages can include modules and assets. | Install `plugin.json` and `main.lua`, or put a trusted loose `.lua` script in `~/.config/ravin/plugins/`. |
| Change an existing view | `zeron.place` targets selectors such as `#chat-composer`. Replacements need declared selectors or screens and matching grants. | `ravin.place` targets a component or part such as `composer.prompt`. `ravin.override` wraps or replaces a view; `original()` keeps the previous layout. |
| Add workspace UI | Pages, chat panel tabs, menus, and slots offered by other plugins. | `ravin.page`, `tab`, left/right `dock`, `panel`, `menu`, and `slot`/`extend`. |
| Render messages | Select Markdown nodes, including fenced blocks by language. Custom drawing is available through `ui.canvas`. | `ravin.code` and `ravin.block` receive parsed content. Return native widgets or `nil` for the default renderer. No general drawing canvas. |
| Handle events | `zeron.on` reports events such as turn completion, usage thresholds, and model changes. | `ravin.on`, `trigger`, and `use` observe or intercept events. `prompt` can rewrite or cancel a submission; `response` changes only what the desktop displays. |
| Configure a plugin | Manifest settings generate controls, including shortcuts and folder pickers. Locale files supply translations. | Build controls in the `settings` panel. `ravin.preference` supports validation and migration; `ravin.translate` uses a dictionary. |

## Chat and agent controls

| Task | Zeron | Ravin |
| --- | --- | --- |
| Edit a draft | `zeron.compose` and `compose_comment` target a chat. `take_draft`, `put_draft`, and `swap_draft` move whole drafts with attachments. | `ravin.compose`, `replaceSelection`, `attach`, and `review` target a tab. `attach` adds a path mention. The host keeps pasted images and file payloads; there is no whole-draft swap API. |
| Send and queue | `zeron.send_message` accepts a chat, text, optional attachments, and queue or steer mode. `new_chat` starts a chat with a prompt. | Return `ravin.acp.prompt(text)` for the active chat. `ravin.queue` can list, edit, reorder, pause, steer, or interrupt. Live steering depends on the adapter. |
| Manage sessions | Read sessions and projects, open chats, and start chats on a selected device. | `ravin.acp.status()` reports the active target and capabilities. Actions include open, refresh, fork, cancel, rename, archive, and confirmed deletion where supported. The agent owns history. |
| Handle questions and approvals | With `messages.send`, `zeron.answer` can answer a pending question or approval. | Plugins can override `questionPanel` and `questionOption`. The host retains typed answers and submission callbacks. Plugins cannot automatically approve permission requests. |
| Choose models and accounts | Read usage, switch or pin accounts, and set chat or default models with the corresponding grants. | `ravin.acp.configure` selects live choices in an idle session. Plugins can render quota meters, but account switching stays in native controls. |
| Publish agent tools | Declare JSON Schema inputs in the manifest and implement `zeron.tool` in a window or service. A package can also supply a native MCP server. | Grant `tools` and register `ravin.tool` with typed fields. The desktop MCP bridge publishes `package-id__name`. Handlers see the active desktop, which may differ from the calling session. |

## Execution, storage, and trust

| Task | Zeron | Ravin |
| --- | --- | --- |
| Run background work | `service.luau` can run headlessly, watch directory trees, and serve requests from other devices. | `ravin.job` runs bounded asynchronous work. `ravin.watch` polls project file metadata. Callbacks run on the UI thread. |
| Communicate | `zeron.send` reaches the same plugin on another device. `zeron.service(device):call(...)` invokes a service method. | `ravin.send` emits a local event. `ravin.service` registers a local function. `ravin.callTool` invokes another package's tool with the `callTools` grant. |
| Persist data | `zeron.store` and a plugin SQLite database. | `state`, `keyed`, and `shared` live in memory. The `settings` grant enables namespaced JSON preferences. Keep session content and secrets out of preferences. |
| Access programs and networks | `zeron.run` uses declared program names on `PATH`. Fetch supports methods, headers, bodies, and host rules. | Package jobs use exact `process:/absolute/program` and `https:example.org` grants. HTTP access is HTTPS GET without redirects. |
| Review and reload | Signed packages, per-plugin Luau sandboxes, and permission checks. Granted programs run with user privileges. | Approval covers the digest of both package files. Packages have private globals and a limited library, **not a security sandbox**. Loose scripts run with local privileges. `-safe-mode` skips both. |

## Porting example: a fenced code block

Suppose a plugin displays `review` blocks as notes. In Zeron, declare `.md-code.lang-review` in `ui.change`, then read the matched node's source:

```lua
local zeron = require("./zeron")("review-notes")

zeron.place {
  at = ".md-code.lang-review",
  replace = function()
    return ui.text { zeron.need("code").source }
  end,
}
```

In Ravin, register the language directly. Returning `nil` leaves empty blocks to the native renderer:

```lua
ravin.code('review', function(ctx)
  if ctx.text == '' then return nil end
  return ravin.ui.callout('Review', ctx.text)
end)
```

For a complete package, see [Review desk](../../examples/review-desk). For placement targets and callback arguments, see the [Ravin plugin API](../plugins.md) and [bundled component layouts](../../internal/plugins/lua/components).
