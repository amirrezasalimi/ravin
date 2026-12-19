local z = require("./zeron")("local-counter")
local label = "Count: 0"
z.place {
  at = "#titlebar-actions",
  before = function()
    return ui.button { label, on_click = function()
      z.service():call("increment", { by = 1 }):after(function(value)
        label = value
      end, function()
        label = "Service unavailable"
      end)
    end }
  end
}
