local z = require("./zeron")("panel-notes")
local Button = require("@ds/button")

z.place {
  at = "#panel-home-open",
  after = function()
    local panel = z.need("panel")
    return Button { "Review notes", on_click = function()
      panel.open_tab {
        kind = "notes", title = "Review notes", icon = "file-markdown",
        data = { key = "review", body = "Check the diff before committing." }
      }
    end }
  end
}

z.tab("notes", function(tab)
  return ui.column {
    w_full = true,
    ui.heading { tab.title },
    ui.text { tab.data.body },
    Button { "Move to other side", on_click = function()
      return z.need("panel").move(tab.id, tab.side == "left" and "right" or "left")
    end }
  }
end)
