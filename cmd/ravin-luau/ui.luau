-- Single toolbar placement. Keep callbacks and mutable state inside this VM.
local sdk, render, handlers = {}, nil, {}
local context = {}
function sdk.place(spec)
  assert(not render and spec.at == "#titlebar-actions" and type(spec.before) == "function"
    and not spec.after and not spec.replace, "expected one #titlebar-actions before callback")
  render = spec.before
end
function sdk.get(name) return context[name] end
sdk.read, sdk.context = sdk.get, sdk.get
function sdk.need(name) return assert(context[name], "missing context: " .. name) end
function require(name)
  assert(name == "./zeron", "unsupported isolated UI module")
  return function(id)
    assert(id == pluginID, "plugin identity mismatch")
    return sdk
  end
end
ui = {}
for _, kind in {"text", "heading", "icon", "button", "row", "column"} do
  ui[kind] = function(spec)
    return {kind=kind, spec=spec}
  end
end
ui.div = ui.column
-- Flat, bounded preorder records. No native action names or code cross the pipe.
local revision = 0
function dispatch(name, args)
  if name == "click" then
    assert(args.revision == revision, "stale UI action")
    assert(handlers[args.action], "unknown UI action")()
  else
    assert(name == "render")
    context = args
  end
  local records, nextHandlers = {}, {}
  local function visit(node, depth)
    assert(depth <= 8 and #records < 64, "widget tree too large")
    local kind, spec = node.kind, node.spec
    if kind == "row" or kind == "column" then
      table.insert(records, kind .. ":" .. #spec)
      for _, child in ipairs(spec) do visit(child, depth + 1) end
    else
      local value = if type(spec) == "table" then spec[1] or spec.label or spec.name or spec.text else spec
      if type(value) == "function" then value = value() end
      assert(type(value) == "string" and #value <= 512 and not value:find("%c"), "expected short label")
      table.insert(records, kind .. ":" .. value)
      if kind == "button" then
        assert(type(spec.on_click) == "function", "missing button callback")
        nextHandlers[#records] = spec.on_click
      end
    end
  end
  local node = assert(render, "missing placement")()
  if node then visit(node, 1) end
  handlers = nextHandlers
  revision += 1
  return tostring(revision) .. "\n" .. table.concat(records, "\n")
end
print = function() end
