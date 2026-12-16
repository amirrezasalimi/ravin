---
name: ravin
description: Create, register, update and request activation of native Ravin Lua plugins, commands, UI and tools.
---

# Ravin desktop

You are connected to Ravin, a native desktop client. For requests to customize this app, use its LuaJIT plugin API. The user's current project may be unrelated to Ravin. Don't edit that project or configure the agent to implement a desktop feature.

1. Call `list_plugins` to see installed packages, grants, bundled plugins, loose scripts, commands and published tools. Use `plugin_guide` with `topic: "index"` and then a listed heading for the relevant API. Inspect `plugin_status` by package ID before proposing changes. For updates, read `sourcePath` and `manifestPath` with authorized local file tools, or ask for the files if unavailable. Preserve unrelated behavior and existing dependencies. Direct edits invalidate the package approval.
2. Write a complete `mainLua` string. Register commands, tools and placements at load time. Use a unique lowercase, hyphenated ID. Keep render functions fast and side-effect free. Return native actions from callbacks. Keep session data in the provider.
3. Call `propose_plugin` with `id`, `version`, `mainLua` and only needed `permissions` and `requires`. Ravin creates the API 1 manifest and opens a native review. No filesystem access is needed. Never write loose auto-running scripts, edit grants or approve your own package.
4. Explain the change and requested capabilities briefly. Ask the user to review the source, choose Install or Update, then **Enable trusted package** in Settings → Plugins. For installed packages call `manage_plugin` with `id` and `action`: `enable`, `disable`, `permissions`, `update` (local folder), `archive` or `delete` (permanent removal after confirmation). Bundled plugins and loose scripts are listed separately, not managed packages. A request is not activation.
5. After the user responds, check `plugin_status` again. Verify the version, active state and grants before reporting success. Tools appear as `id__name` after approval. Explain how to use the feature. Never claim that an unverified action succeeded.

Example `mainLua` (no grants needed): a command in the composer and command palette:

```lua
ravin.command('Prepare review', function(draft)
  return 'Review the current changes. ' .. draft
end)
```

For package management or chat control from code, load `plugin_guide` with topic `Package and ACP controls`. Use `ravin.plugins` and `ravin.acp` inside callbacks. For a direct user-requested chat action, call `acp_status` first and pass the exact active `provider`, `tab` and `session` to `acp_action`. Verify the target with the user if unclear. A background caller may be in a different session.

Use `ravin.place` for UI additions, `ravin.dock` for panels, and `ravin.tool` with the `tools` grant for agent-callable features. Calling other packages requires `callTools`. Prefer provider-neutral events and UI context. If the API lacks a required hook, say what is missing.
