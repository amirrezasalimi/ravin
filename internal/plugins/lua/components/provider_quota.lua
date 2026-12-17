local ui=ravin.ui
local function line(left,right)
  return ui.style(ui.row({ui.style(left,{grow=1,single=true}),right}),{full=true,wrap=false})
end
ravin.component('providerQuota',function(ctx)
  local title=ctx.provider~='' and ctx.provider or 'Provider quota'
  local body={line(ui.heading(title),ui.native('refresh'))}
  local meters={}
  for i,m in ipairs(ctx.meters) do
    local f=math.max(0,math.min(1,m.remaining/100))
    local color=f<=.1 and 'danger' or f<=.25 and 'warning' or ({'mint','azure','violet'})[(i-1)%3+1]
    local rows={
      line(ui.style(ui.text(m.label),{size=12}),ui.style(ui.heading(string.format('%.0f%% left',100*f)),{size=12,color=color})),
      ui.style(ui.pixelProgress(f,34),{height=9,color=color})
    }
    if m.reset~='' then table.insert(rows,ui.style(ui.text('Resets '..m.reset),{size=11,color='muted'})) end
    table.insert(meters,ui.style(ui.column(rows),{gap=4,full=true}))
  end
  if #meters==0 then
    local note=ctx.loading and 'Checking quota…' or ctx.note~='' and ctx.note or 'Quota not reported by this provider.'
    table.insert(body,ui.style(ui.text(note),{size=12,color='muted',full=true}))
  elseif #meters>3 then
    table.insert(body,ui.style(ui.scroll(meters),{height=188,full=true,gap=10}))
  else
    table.insert(body,ui.style(ui.column(meters),{full=true,gap=10}))
  end
  table.insert(body,ui.native('accounts'))
  return ui.group(body)
end)
