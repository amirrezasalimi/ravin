local ui=ravin.ui
local native=ui.native

ravin.component('composer',function(ctx)
  local controls={native('add'),native('prompt'),native('interactive')}
  table.insert(controls,native('send'))
  return ui.group(controls)
end)

ravin.component('status',function(ctx)
  return ui.group({
    native('permissions'),native('project'),ui.spacer(),
    native('picker'),native('usage'),native('quota')
  })
end)
