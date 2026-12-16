local ui=ravin.ui
local native=ui.native

ravin.component('toolbar',function()
  return ui.group({
    native('sidebar'),native('navigation'),native('menu'),native('tabs'),
    native('extensions'),native('actions'),native('files')
  })
end)

ravin.component('files',function()
  return ui.group({
    native('extensions'),native('header'),native('folder'),native('entries'),
    ui.style(ui.text('Select a file to insert its path.'),{size=12,color='muted'})
  })
end)

ravin.component('dock',function()
  return ui.group({native('above'),native('composer'),native('below')})
end)

ravin.component('workspacePage',function(ctx)
  local items={native('header')}
  if ctx.page=='Pull requests' then table.insert(items,native('pullRequests'))
  else table.insert(items,native('page')) end
  return ui.group(items)
end)
