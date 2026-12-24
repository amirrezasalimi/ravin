-- Pi-Bolt discovers models, settings and commands when the ACP session opens.
ravin.adapter('pi-bolt',{
  name='Pi-Bolt',args={'--acp'},icon='pi-bolt',
  roles={mode='mode',model='model',thought_level='effort',thinking='effort'},
  modelInfo=function(id,label)
    return label~='' and label or id,id:match('^([^/]+)/') or ''
  end,
  describe=function(ctx)
    local model,thinking=ctx.agent,nil
    for _,s in ipairs(ctx.selectors) do
      if s.role=='model' then model=s.label
      elseif s.role=='effort' then thinking=s.label end
    end
    ctx.model=thinking and thinking~='' and (model..' · '..thinking) or model
  end
})
