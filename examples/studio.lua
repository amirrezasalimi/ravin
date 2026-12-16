ravin.theme.accent = '524B75'
ravin.theme.placeholder = 'What should we build?'
ravin.theme.width = 700
ravin.layout.sidebar = 250
ravin.layout.messageGap = 20

local ui = ravin.ui
local tools, concise = 0, false
ravin.override('contextUsage', function(ctx, original)
  return ui.group({
    original(),
    ui.style(ui.text(ctx.model or ctx.agent), {size=11, color='muted', padX=8}),
  })
end)
ravin.page('Studio', function(ctx)
  return ui.column({
    ui.heading('Project overview'),
    ui.markdown('**Agent:** ' .. ctx.provider .. '\n\n**Directory:** `' .. ctx.cwd .. '`'),
    ui.text(tools .. ' tool calls in this view'),
    ui.button('Draft review request', function()
      return 'Review the changes in this project.'
    end),
  })
end)
ravin.panel('settings', function(ctx)
  if ctx.section ~= 'Plugins' then return end
  return ui.column({
    ui.heading('Studio · ' .. ctx.provider),
    ui.divider(),
    ui.toggle('Concise replies', concise, function(value) concise = value end),
  })
end)
ravin.on('tool', function() tools = tools + 1 end)
ravin.on('session', function() tools = 0 end)
ravin.panel('below', function(ctx)
  return ui.row({
    ui.button(concise and 'Concise: on' or 'Concise: off', function()
      concise = not concise
    end),
    ui.text(#ctx.draft .. ' bytes · ' .. tools .. ' tool events'),
  })
end)

ravin.command('Review', function(draft)
  return 'Review the current diff for correctness and missing tests. ' .. draft
end)

ravin.on('prompt', function(text)
  if concise then return 'Answer concisely: ' .. text end
  return (text:gsub('^/short ', 'Answer concisely: '))
end)
