local ui=ravin.ui
local style,native=ui.style,ui.native

ravin.component('questionOption',function(ctx)
  local lines={style(ui.text(ctx.label),{full=true})}
  if ctx.description~='' then
    table.insert(lines,style(ui.text(ctx.description),{full=true,color='muted',size=12}))
  end
  local row={style(ui.column(lines),{grow=1,gap=2})}
  if ctx.selected then
    table.insert(row,style(ui.icon('check'),{size=15}))
  elseif ctx.index<=9 then
    table.insert(row,style(ui.text(tostring(ctx.index)),{
      color='muted',size=11,padX=6,padY=3,radius=5,background='wash'
    }))
  end
  return ui.group(row)
end)

ravin.component('questionPanel',function(ctx)
  local title,prompt=ctx.title,ctx.description
  if prompt=='' then title,prompt=ctx.message,title end
  if prompt=='' then prompt=ctx.message end
  if title=='' or title==prompt then title='Question' end
  local header={style(ui.text(title:upper()),{grow=1,single=true,size=11,color='muted',tooltip=ctx.source})}
  if ctx.total>1 then
    table.insert(header,style(ui.text(ctx.step..' / '..ctx.total),{size=11,color='muted'}))
  end
  table.insert(header,native('close'))

  local body={style(ui.heading(prompt),{full=true,size=14,padY=3})}
  if ctx.multiple then
    table.insert(body,style(ui.text('Select all that apply'),{size=12,color='muted'}))
  end
  table.insert(body,style(native('choices'),{padX=12,padY=9,radius=10}))
  local panel={
    style(ui.row(header),{full=true,wrap=false}),
    style(ui.scroll({style(ui.column(body),{full=true,gap=5})}),{
      key='step:'..ctx.step,full=true,maxHeight=math.max(100,ctx.height*.43)
    })
  }
  if ctx.custom or ctx.count==0 then
    local hint='Type your answer'
    if ctx.custom then
      table.insert(panel,ui.divider())
      hint=ctx.multiple and 'Add your own answer' or 'Type your own answer, or pick an option above'
    end
    table.insert(panel,style(native('answer'),{text=hint,padX=4,padY=4}))
  end
  if ctx.issue and ctx.issue~='' then
    table.insert(panel,style(ui.text(ctx.issue),{size=12,color='warning'}))
  end
  local actions={}
  if ctx.step>1 then table.insert(actions,style(native('back'),{text='Back'})) end
  table.insert(actions,style(native('next'),{
    text=ctx.step==ctx.total and 'Submit' or 'Next',radius=8,background='ink',color='canvas'
  }))
  if not ctx.required and ctx.total>1 then table.insert(actions,style(native('skip'),{text='Skip'})) end
  table.insert(panel,ui.row(actions))
  return style(ui.column(panel),{full=true,padX=14,padY=14,gap=9})
end)
