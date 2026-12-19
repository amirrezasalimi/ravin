local handlers = {}
local sdk = { device = { name = "Local", id = "local" } }
function sdk.serve(name: string, fn)
  assert(type(name) == "string" and type(fn) == "function" and not handlers[name], "invalid or duplicate endpoint")
  handlers[name] = fn
end
function require(name: string)
  assert(name == "./zeron", "unsupported service module")
  return function(id: string)
    assert(id == pluginID, "service identity mismatch")
    return sdk
  end
end
function dispatch(name, args)
  return assert(handlers[name], "unknown service endpoint")(args, { from = sdk.device })
end
-- stdout belongs to the RPC protocol.
print = function() end
