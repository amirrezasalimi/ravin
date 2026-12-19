local z = require("./zeron")("local-counter")
local count: number = 0
z.serve("increment", function(args: { by: number }): string
  count += args.by
  return `Count: {count}`
end)
