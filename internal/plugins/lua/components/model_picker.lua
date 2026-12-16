local ui=ravin.ui
local native=ui.native
ravin.component('modelPicker',function(ctx)
  return ui.group({native('tabs'),native('search'),native('models')})
end)

ravin.component('modelRow',function(ctx)
  local children={native('mark'),ui.style(native('name'),{title=ctx.name})}
  if ctx.source~='' then table.insert(children,ui.style(native('provider'),{title=ctx.source})) end
  return ui.group(children)
end)

ravin.component('selector',function(ctx)
  if ctx.role=='effort' and ctx.count>0 then return ui.native('slider') end
  if ctx.role=='model' then
    local adapter=ravin.adapters[ctx.provider]
    local label=adapter.selectorName and adapter.selectorName(ctx.label) or ctx.label
    return ui.style(native('models'),{title=label})
  end
  return ui.native('select')
end)
