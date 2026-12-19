local z = require("./zeron")("isolated-toolbar")
local count: number = 0
z.place {
  at = "#titlebar-actions",
  before = function()
    return ui.row {
      ui.text(z.need("appearance")),
      ui.button { `Clicks: {count}`, on_click = function() count += 1 end },
    }
  end,
}
