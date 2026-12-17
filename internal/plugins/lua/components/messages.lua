local ui=ravin.ui
ravin.component('message',function(ctx)
  local body=ctx.role=='You' and 'bubble' or 'markdown'
  local node=ui.native(body)
  if body=='markdown' then node.text=ctx.text end
  return ui.group({node,ui.native('actions')})
end)
ravin.component('messageActions',function(ctx)
  local caps=ctx.capabilities
  local actions={ui.native('time'),ui.native('copy')}
  if caps.edit and caps.load then
    if ctx.role=='Agent' or ctx.retry then table.insert(actions,ui.native('regenerate')) end
    if ctx.mine then table.insert(actions,ui.native('edit')) end
    if caps.fork then table.insert(actions,ui.native('branch')) end
  elseif caps.fork then table.insert(actions,ui.native('fork')) end
  return ui.group(actions)
end)
ravin.component('working',function()
  return ui.style(ui.row({
    ui.native('spinner'),ui.style(ui.text('Working…'),{color='muted'})
  }),{gap=8})
end)
