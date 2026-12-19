local z = require("./zeron")("hello-fence")
local heading = z.setting("heading")
local visible = z.setting("visible")
local color = z.setting("color")
local padding = z.setting("padding")
return function(text)
  if not visible:get() then return ui.text { text } end
  return ui.column {
    p = padding:get(), bg = "$zeron.secondary.bg", rounded = "$radius.xl",
    ui.heading { heading:get(), color = color:get() },
    ui.text { text },
  }
end
