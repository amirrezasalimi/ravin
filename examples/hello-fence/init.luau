local zeron = require("./zeron")("hello-fence")
local greeting = require("./views/greeting")
local function checkHeading()
  if zeron.setting("heading"):peek():match("^%s*$") then
    zeron.set_status("heading", { badge = "Empty", text = "Enter a heading or hide it." })
  else
    zeron.set_status("heading", nil)
  end
end
checkHeading()
zeron.on_setting(function(id)
  if id == "heading" then checkHeading() end
end)

zeron.place {
  at = ".md-code.lang-hello",
  replace = function(): Node
    local block = zeron.need("code")
    return greeting(block.source)
  end,
}
