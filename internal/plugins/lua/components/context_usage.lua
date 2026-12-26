local ui=ravin.ui
local function count(n)
  local s=string.format('%.0f',math.max(n,0))
  return (s:reverse():gsub('(%d%d%d)','%1,'):reverse():gsub('^,',''))
end
ravin.component('contextUsage',function(ctx)
  local u=ctx.usage
  local known=u.reported and u.size>0
  local heading={ui.style(ui.text('Context usage'),{size=13,grow=1})}
  local body={}
  local first,second='Usage not reported by the agent',nil
  if known then
    local f=math.min(1,math.max(0,u.used/u.size))
    local color=f>=.9 and 'danger' or f>=.75 and 'warning' or 'muted'
    local percent=f>0 and f<.01 and '<1%' or math.floor(f*100+.5)..'%'
    table.insert(heading,ui.style(ui.text(percent),{size=13,color=color}))
    table.insert(body,{kind='capacity'})
    first=count(u.used)..' of '..count(u.size)..' tokens used'
    second=count(u.size-u.used)..' tokens left'
  elseif u.reported then
    first,second=count(u.used)..' tokens used','Context limit not reported'
  elseif u.size>0 then
    first,second=count(u.size)..' token context window','Waiting for usage'
  end
  if u.estimated and u.reported then first='≈ '..first end
  local lines={ui.style(ui.text(first),{size=12})}
  if second then table.insert(lines,ui.style(ui.text(second),{size=12,color='faint'})) end
  if (u.cacheInput or 0)>0 then
    local rate=string.format('Avg. cache hit rate: %.1f%%',100*u.cacheRead/u.cacheInput)
    table.insert(lines,ui.style(ui.text(rate),{size=12,color='faint',tooltip='Cached share of input tokens in recent messages'}))
  end
  if type(u.cost)=='table' and u.cost.Currency~='' then
    table.insert(lines,ui.style(ui.text(string.format('Session cost: %.4f %s',u.cost.Amount,u.cost.Currency)),{size=12,color='faint'}))
  end
  table.insert(body,ui.style(ui.column(lines),{gap=2}))
  return ui.group({
    ui.style(ui.row(heading),{full=true,height=24,padX=8,wrap=false}),
    ui.style(ui.column(body),{full=true,gap=8,padX=8,padY=6})
  })
end)
