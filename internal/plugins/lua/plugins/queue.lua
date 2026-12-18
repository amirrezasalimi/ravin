-- In-memory only. Each event returns a small effect for the desktop to apply.
local v,ui=ravin,ravin.ui
local state={serial=0,chats={}}
function v.queueState() return state end
function v.queueRestore(saved) state=saved end
local function key(ctx) return ctx.provider..':'..ctx.session end
local function chat(ctx) return state.chats[key(ctx)] end
local function request(op,id,value)
  return v.action('queue',{op=op,id=id,value=value})
end
v.turn={running=function() return v.toolContext().asking end}
v.queue={}
for _,op in ipairs({'remove','edit','move','steer','interrupt','pause','resume','save','cancel'}) do
  v.queue[op]=function(id,value) return request(op,id,value) end
end
function v.queue.add(text,chips)
  if type(text)=='table' then chips,text=text.chips,text.text end
  return request('add',nil,{text=text,chips=chips})
end
function v.queue.list()
  local q=chat(v.toolContext())
  local out={}
  for i,m in ipairs(q and q.items or {}) do
    local chips={}
    for j,c in ipairs(m.chips or {}) do
      chips[j]={path=c.path,first=c.first,last=c.last,note=c.note}
    end
    out[i]={id=m.id,text=m.text,chips=chips}
  end
  return out
end
function v.queueStatus(ctx)
  local q=chat(ctx)
  return {count=q and #q.items or 0,editing=q and q.editing~=nil or false}
end
local function find(q,id)
  for i,m in ipairs(q.items) do if m.id==id then return i,m end end
end
local function nextItem(q,e,out)
  if q.paused or q.editing or q.flight or q.steering or e.busy or not e.ready or not q.items[1] then return end
  q.flight=table.remove(q.items,1)
  out.deliver=q.flight
end
local function hasContent(d)
  return type(d.text)=='string' and (d.text:match('%S') or (d.files and #d.files>0))
end
local function dispatch(e)
  local k=key(e)
  local q=state.chats[k]
  local op=e.op
  local out={handled=true}
  if op=='close' then state.chats[k]=nil;return out end
  if not q then
    if op~='submit' and op~='add' and op~='pause' then return {handled=false} end
    q={items={}}
    state.chats[k]=q
  end
  if op=='cancelFailed' then q.interrupt=nil;q.paused=true;return out end
  if op=='finish' or op=='failed' or op=='stopped' then
    if op=='failed' and q.flight then table.insert(q.items,1,q.flight) end
    q.flight=nil
    if e.mode=='Off' or (op~='finish' and not (q.interrupt and op=='stopped')) then q.paused=true end
    q.interrupt=nil
    if #q.items==0 then state.chats[k]=nil else nextItem(q,e,out) end
    return out
  end
  if op=='steered' or op=='steerFailed' then
    local i=find(q,q.steering)
    q.steering=nil
    if i and op=='steered' then table.remove(q.items,i) end
    if op=='steerFailed' then q.paused=true;out.notice='Steering failed · message kept' end
    nextItem(q,e,out)
    return out
  end
  if q.steering or q.interrupt then return {handled=true,notice='Waiting for the current turn'} end
  if q.editing then
    if op=='save' or op=='submit' or op=='cancel' then
      if op~='cancel' then
        if not hasContent(e.draft) then return {handled=true,notice='Enter a message'} end
        local _,item=find(q,q.editing)
        item.text,item.chips=e.draft.text,e.draft.chips
        item.files=e.draft.files
      end
      out.draft=q.saved
      q.saved,q.editing=nil,nil
      nextItem(q,e,out)
    end
    return out
  end
  if op=='submit' or op=='add' then
    local draft=op=='submit' and e.draft or e.value
    assert(hasContent(draft),'empty queue message')
    local mode=e.mode
    if op=='submit' then
      local submission=v.emit('submit',{mode=mode,text=draft.text,chips=draft.chips,session=e.session,asking=e.asking})
      if not submission then return out end
      if submission.action=='queue' and submission.value.op=='add' then
        draft=submission.value.value
        mode='Queue'
      else
        draft,mode=submission,submission.mode
      end
      draft.files=e.draft.files
      assert(hasContent(draft),'empty queue message')
      out.draft={text=''}
    end
    state.serial=state.serial+1
    local m={id=state.serial,text=draft.text,chips=draft.chips,files=draft.files}
    table.insert(q.items,m)
    if mode=='Pause' or not e.ready or (e.busy and not e.asking and op=='add') then q.paused=true end
    if not e.asking or op=='add' or (mode~='Steer' and mode~='Interrupt') then
      nextItem(q,e,out)
      return out
    end
    op,e.id=mode:lower(),m.id
  end
  if op=='toggle' then q.open=not q.open;return out end
  if op=='pause' or op=='resume' then
    q.paused=op=='pause'
    nextItem(q,e,out)
    return out
  end
  if not e.id and op=='steer' then
    for _,m in ipairs(q.items) do e.id=math.max(e.id or 0,m.id) end
  end
  local i,m=find(q,e.id)
  if not i then return {handled=false} end
  if op=='remove' then
    table.remove(q.items,i)
    if #q.items==0 and not q.flight then state.chats[k]=nil end
  elseif op=='move' then
    assert(type(e.value)=='number' and e.value%1==0,'expected an integer queue position')
    local to=math.max(1,math.min(#q.items,e.value))
    table.remove(q.items,i)
    table.insert(q.items,to,m)
  elseif op=='edit' then
    if e.value then
      assert(type(e.value)=='string' and e.value:match('%S'),'empty queue message')
      m.text=e.value
    else
      q.saved,q.editing=e.draft,m.id
      out.draft=m
    end
  elseif op=='steer' or op=='interrupt' then
    if op=='steer' and e.asking and e.canSteer and not (m.files and m.files[1]) then
      q.steering=m.id
      out.steer=m
    else
      table.remove(q.items,i)
      table.insert(q.items,1,m)
      q.paused=false
      if op=='interrupt' and e.asking then q.interrupt=true;out.interrupt=true
      elseif e.asking then out.notice='Live steering unavailable · sending next'
      else nextItem(q,e,out) end
    end
  end
  return out
end

-- Report only references still held by this chat. The host owns the bytes.
function v.queueDispatch(e)
  local out=dispatch(e)
  local q=chat(e)
  if q then
    local function keep(m)
      for _,key in ipairs(m and m.files or {}) do
        out.retained=out.retained or {}
        table.insert(out.retained,key)
      end
    end
    keep(q.saved)
    keep(q.flight)
    for _,m in ipairs(q.items) do keep(m) end
  end
  return out
end

local icons={['↑']='arrow-up',['↓']='arrow-down',Edit='pen',['×']='queue-close',Interrupt='stop',Send='queue-send'}
local function button(label,tip,op,id,value)
  if icons[label] then return ui.iconButton(icons[label],tip,function() return request(op,id,value) end) end
  return ui.style(ui.button(label,function() return request(op,id,value) end),
    {tooltip=tip,height=23,padX=6,color='muted'})
end
v.component('messageQueue',function(ctx)
  local q=chat(ctx)
  if not q or #q.items==0 then return end
  local count=#q.items
  local head={button((q.open and '⌄  ' or '›  ')..'Queued ('..count..')','Toggle queued messages','toggle'),ui.spacer()}
  if q.editing then
    head[#head+1]=button('Cancel','Cancel edit · Esc','cancel')
    head[#head+1]=button('Save to queue','Save to queue','save')
  else
    head[#head+1]=q.paused and button('Resume','Resume queue','resume') or button('Pause','Pause queue','pause')
  end
  local items={ui.style(ui.row(head),{wrap=false,full=true,gap=4})}
  if q.open then
    items[2]=ui.list(count,function(i)
      local m=q.items[i]
      if not m then return end
      local title=i..'. '..m.text:gsub('%s+',' ')
      local count=#(m.chips or {})+#(m.files or {})
      if count>0 then title=title..'  ·  '..count..' attached' end
      local row={ui.style(ui.text(title),{grow=1,size=12,single=true,tooltip=m.text})}
      if not q.editing then
        local controls={}
        if i>1 then table.insert(controls,button('↑','Move up','move',m.id,i-1)) end
        if i<count then table.insert(controls,button('↓','Move down','move',m.id,i+1)) end
        table.insert(controls,button('Edit','Edit queued message','edit',m.id))
        table.insert(controls,button(ctx.asking and 'Steer' or 'Send','Steer or send next · ⌘Enter','steer',m.id))
        if ctx.asking then table.insert(controls,button('Interrupt','Stop this turn and send','interrupt',m.id)) end
        table.insert(controls,button('×','Remove from queue','remove',m.id))
        row[2]=ui.style(ui.row(controls),{hoverOnly=true,wrap=false,gap=2})
      end
      return ui.style(ui.row(row),{key=tostring(m.id),wrap=false,height=28,full=true,padX=4})
    end,math.min(4,count)*28)
  end
  return ui.style(ui.column(items),{gap=3,full=true,padX=6,padY=4,background='card',radius=12})
end)
