local z = require("./zeron")("plugin-counter")
local label, busy = "Loading", true
local function failed(err)
  label, busy = "Storage unavailable", false
end
local function refresh()
  z.db.query("SELECT coalesce(sum(value),0) AS total FROM counter"):after(function(rows)
    label, busy = tostring(rows[1].total), false
  end, failed)
end
z.db.exec("CREATE TABLE IF NOT EXISTS counter (id INTEGER PRIMARY KEY, value INTEGER)"):after(refresh, failed)
z.tool { name = "count", run = function() return { count = tonumber(label), busy = busy } end }
z.place {
  at = "#titlebar-actions",
  before = function()
    return ui.row {
      ui.badge(label),
      ui.button { "Add", on_click = function()
        if busy then return end
        busy = true
        z.db.exec("INSERT INTO counter VALUES (1, ?) ON CONFLICT(id) DO UPDATE SET value=value+excluded.value", {1}):after(refresh, failed)
      end }
    }
  end
}
