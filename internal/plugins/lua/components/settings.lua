local ui=ravin.ui
ravin.sections={
  {'Personal','General','Appearance','Activity','Voice','Files','Shortcuts'},
  {'Devices','Providers','MCP','Devices','Projects'},
  {'Customize','Plugins','Themes','Templates'},
  {'Ravin','About & updates'}
}
ravin.component('settings',function(ctx)
  local items={ui.style(ui.heading(ctx.section),{size=21,padX=16}),ui.native('extensions')}
  if ctx.section=='Themes' then table.insert(items,ui.native('themeSearch')) end
  table.insert(items,ui.native('controls'))
  return ui.group(items)
end)

ravin.templates={
  {name='Workspace',description='Chats and conversation',hidden=false,files=false},
  {name='Focus',description='Conversation only',hidden=true,files=false},
  {name='Review',description='Conversation and project files',hidden=true,files=true}
}
ravin.component('settingsControls',function(ctx)
  local opts=ctx.options
  local function set(key,value)
    return ravin.action('option',{name=key,value=value})
  end
  local function toggle(key,name,description)
    return ui.setting(name,description,{ui.toggle('',opts[key],function(value) return set(key,value) end)})
  end
  if ctx.section=='General' then
    return ui.group({
      ui.setting('Send messages with','Shift Enter starts a new line.',{
        ui.button((opts.cmdEnter and '⌘ Enter' or 'Enter')..'   ⌄',function()
          return set('cmdEnter',not opts.cmdEnter)
        end)
      }),
      ui.setting('During a response','Queue, hold, steer or stop before sending.',{
        ui.select('Message queue',opts.queue,{'Queue','Pause','Steer','Interrupt','Off'},function(mode)
          return set('queue',mode)
        end)
      }),
      toggle('compact','Compact mode','Hide tool activity in chats.'),
      toggle('escape','Stop agent with Escape','When no dialog or menu is open.'),
      toggle('voice','Show dictation shortcut','Show the microphone in the composer.')
    })
  elseif ctx.section=='Appearance' then
    return ui.group({
      toggle('frosted','Frosted glass','Let the desktop show through the window.'),
      ui.setting('Background opacity','Adjust the frosted workspace.',{
        ui.style(ui.slider('Background opacity',opts.opacity,10,100,function(n)
          return set('opacity',math.floor(n+.5))
        end),{width=150,disabled=not opts.frosted}),
        ui.style(ui.text(string.format('%.0f%%',opts.opacity)),{width=40,color='muted'})
      }),
      toggle('light','Light appearance','Use the light palette for this window.'),
      toggle('sky','Sky backdrop','Show the illustrated sky behind the chat.'),
      ui.setting('Theme',ctx.theme,{ui.button('Themes',function() return ravin.action('settings','Themes') end)})
    })
  elseif ctx.section=='Templates' then
    local rows={}
    for _,layout in ipairs(ravin.templates) do
      table.insert(rows,ui.setting(layout.name,layout.description,{
        ui.button('Apply',function() return ravin.action('layout',layout) end)
      }))
    end
    return ui.group(rows)
  elseif ctx.section=='Voice' then
    return toggle('voice','Dictation shortcut','Focus the prompt and use macOS Dictation with the configured system shortcut.')
  elseif ctx.section=='Activity' then
    return ui.group({toggle('compact','Compact mode','Hide tools in the transcript.'),ui.native('section')})
  end
  return ui.native('section')
end)
