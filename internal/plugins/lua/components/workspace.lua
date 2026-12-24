local ui=ravin.ui
local native=ui.native

ravin.component('toolbar',function()
  return ui.group({
    native('sidebar'),native('navigation'),native('menu'),native('tabs'),
    native('extensions'),native('actions'),native('providers'),native('files')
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

ravin.component('workspacePage',function()
  return ui.group({native('header'),native('page')})
end)
