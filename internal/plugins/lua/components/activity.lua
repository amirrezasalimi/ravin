local ui=ravin.ui
ravin.component('activity',function(ctx)
  local parts={}
  if ctx.thought then table.insert(parts,'Thought process') end
  local function add(n,verb,noun)
    if n==0 then return end
    if n>1 then noun=noun..(noun=='search' and 'es' or 's') end
    table.insert(parts,verb..' '..n..' '..noun)
  end
  add(ctx.searches,'ran','search')
  add(ctx.reads,'read','file')
  add(ctx.commands,'ran','command')
  add(ctx.edits,'edited','file')
  add(ctx.other,'called','tool')
  if ctx.failed>0 then table.insert(parts,ctx.failed..' failed') end
  local title=table.concat(parts,' · '):gsub('^%l',string.upper)
  return ui.group({ui.style(ui.native('disclosure'),{title=title}),ui.native('details')})
end)
