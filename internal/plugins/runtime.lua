local json = ravin_json
ravin_json = nil
local v = {
  theme={accent='9579BB',placeholder='Ask anything, @ to mention…',width=660},
  layout={sidebar=0,files=226,messageGap=26},
  commands={}, hooks={}, pages={}, ui={}, adapters={}, palettes={}
}
ravin = v
veyr = v -- Compatibility for existing loose scripts.
local ui = v.ui
local panels, views, defaults, actions = {}, {}, {}, {}
local slots={header=true,sidebar=true,files=true,settings=true,chat=true,above=true,below=true}
local context
local pendingPanel
local rows={}

local function valid(name)
  assert(type(name)=='string' and #name>0 and not name:find('[\r\n]'),'invalid name')
end
function v.command(name,fn)
  valid(name)
  assert(type(fn)=='function')
  v.commands[name]=fn
end
function v.on(name,fn)
  assert(type(fn)=='function')
  local hooks=v.hooks[name] or {}
  table.insert(hooks,fn)
  v.hooks[name]=hooks
  local i=#hooks
  return function() hooks[i]=false end
end
local pipelines={}
function v.use(name,fn)
  valid(name)
  local list=pipelines[name] or {}
  pipelines[name]=list
  table.insert(list,fn)
  local i=#list
  return function() list[i]=false end
end
function v.emit(name,s)
  local list=pipelines[name] or {}
  local function run(i,value)
    while list[i]==false do i=i+1 end
    if list[i] then
      local called=false
      return list[i](value,function(nextValue)
        assert(not called,'next called twice')
        called=true
        return run(i+1,nextValue==nil and value or nextValue)
      end)
    end
    for _,fn in ipairs(v.hooks[name] or {}) do
      if fn then value=fn(value) or value end
    end
    return value
  end
  local ok,out=pcall(run,1,s)
  if not ok then
    if name~='middleware.error' then pcall(v.emit,'middleware.error',{event=name,error=tostring(out)}) end
    error(out)
  end
  return out
end
function v.page(name,render)
  valid(name)
  for _,label in ipairs(v.pages) do assert(label~=name,'duplicate page name') end
  table.insert(v.pages,name)
  local slot='page'..#v.pages
  slots[slot]=true
  v.panel(slot,render)
end
function v.panel(slot,render)
  assert(slots[slot],'invalid panel slot')
  assert(type(render)=='function')
  panels[slot]=panels[slot] or {}
  table.insert(panels[slot],render)
end
function v.component(name,fn)
  valid(name)
  assert(not views[name] and type(fn)=='function','invalid or duplicate component: '..name)
  views[name],defaults[name]=fn,fn
end
function v.override(name,fn)
  local previous=assert(views[name],'unknown component: '..name)
  assert(type(fn)=='function')
  views[name]=function(ctx) return fn(ctx,function() return previous(ctx) end) end
end
function v.adapter(name,spec)
  valid(name)
  assert(type(spec)=='table')
  v.adapters[name]=spec
end
function v.metadata()
  local adapters={}
  for name,s in pairs(v.adapters) do
    valid(s.icon)
    for key,role in pairs(s.roles) do
      valid(key)
      assert(role=='mode' or role=='model' or role=='effort' or role=='permissions' or role=='select','bad selector role')
    end
    local operations={}
    for op,fn in pairs(s.operations or {}) do
      assert(type(fn)=='function','invalid adapter operation')
      table.insert(operations,op)
    end
    adapters[name]={icon=s.icon,roles=s.roles,name=s.name,args=s.args,operations=operations}
  end
  for _,group in ipairs(v.sections) do
    assert(#group>1,'empty settings group')
    for _,name in ipairs(group) do valid(name) end
  end
  for _,variants in pairs(v.palettes) do
    for _,colors in pairs(variants) do
      for _,color in pairs(colors) do assert(color:match('^#%x%x%x%x%x%x$'),'invalid palette color') end
    end
  end
  local custom={}
  for name,fn in pairs(views) do
    if fn~=defaults[name] or v.placed(name) then table.insert(custom,name) end
  end
  return json.encode({sections=v.sections,adapters=adapters,customMessage=views.message~=defaults.message or v.needsText(),
    shortcuts=v.shortcuts,menus=v.menus,tabs=v.tabs,docks=v.docks,custom=custom,code=v.hasCode,blocks=v.blocks,subscriptions=v.subscriptions()})
end

-- A worker yields argv only. The host owns the executable, working directory,
-- cancellation and timeouts. Command output is data, never Lua source.
local worker
function v.start(input)
  local req=json.decode(input)
  local adapter=assert(v.adapters[req.provider],'unknown adapter')
  local operation=assert(adapter.operations[req.operation],'unsupported operation')
  worker=coroutine.create(function()
    return operation(req.params,coroutine.yield,json)
  end)
  return v.resume()
end
function v.resume(...)
  local ok,value=coroutine.resume(worker,...)
  if not ok then error(value) end
  local prefix=coroutine.status(worker)=='dead' and '=' or '>'
  return prefix..json.encode(value)
end

function ui.text(label) return {kind='text',label=label} end
function ui.heading(label) return {kind='heading',label=label} end
function ui.markdown(label) return {kind='markdown',label=label} end
function ui.icon(label) return {kind='icon',label=label} end
function ui.divider() return {kind='divider'} end
function ui.spacer() return {kind='spacer'} end
function ui.progress(value) return {kind='progress',value=value} end
function ui.pixelProgress(value,count) return {kind='progress',value=value,count=count or 32} end
function ui.native(name) return {kind='native',label=name} end
function ui.group(children) return {kind='group',children=children} end
function ui.component(name,props)
  local ctx=setmetatable(props or {},{__index=context})
  return assert(views[name],'unknown component '..name)(ctx)
end
function ui.setting(label,description,children)
  return {kind='setting',label=label,text=description,children=children or {}}
end
function ui.row(children) return {kind='row',children=children,gap=6,wrap=true} end
function ui.column(children) return {kind='column',children=children,gap=6} end
function ui.scroll(children) return {kind='scroll',children=children,gap=6} end
function ui.button(label,click)
  assert(type(click)=='function')
  return {kind='button',label=label,click=function(_,draft) return click(draft) end}
end
function ui.iconButton(icon,tip,click)
  return {kind='iconButton',label=icon,tooltip=tip,click=function(_,draft) return click(draft) end}
end
function ui.toggle(label,value,change)
  assert(type(change)=='function')
  return {kind='toggle',label=label,checked=not not value,click=change}
end
function ui.input(label,text,change)
  assert(type(change)=='function')
  return {kind='input',label=label,text=text,click=change}
end
function ui.slider(label,value,lo,hi,change)
  assert(type(change)=='function' and lo<hi)
  return {kind='slider',label=label,value=value,lo=lo,hi=hi,click=change}
end
function ui.style(node,style)
  for k,value in pairs(style) do node[k]=value end
  return node
end
local actionsCreated=setmetatable({},{__mode='k'})
function v.action(name,value)
  valid(name)
  local result={action=name,value=value}
  actionsCreated[result]=true
  return result
end
function v.isAction(value) return actionsCreated[value] end
function v.toolContext() return context end

-- Panel kinds are namespaced by package. Instances belong to the host chat,
-- not to a Lua closure, so reloading a renderer keeps its open tabs.
local panelViews={}
function v.panelAPI(owner,allowed)
  local prefix=owner..':'
  local function send(op,id,side,index,tab)
    assert(allowed,'panel.tabs permission required')
    local action=v.action('panelTab',{op=op,id=id,side=side,index=index,tab=tab})
    pendingPanel=action
    return action
  end
  local function tab(kind,render)
    assert(allowed,'panel.tabs permission required')
    valid(kind)
    assert(not panelViews[prefix..kind] and type(render)=='function','invalid or duplicate panel tab')
    panelViews[prefix..kind]=render
  end
  local function panel(side)
    local p=assert(v.toolContext().panel,'no active panel')
    return {id=p.id,session=p.session,left=p.left,right=p.right,
      open_tab=function(spec)
        valid(spec.kind)
        valid(spec.title)
        local key=type(spec.data)=='table' and spec.data.key
        return send('open',nil,spec.side or side,nil,{kind=prefix..spec.kind,title=spec.title,
          icon=spec.icon,key=key and tostring(key) or spec.title,data=spec.data})
      end,
      activate=function(id) return send('activate',id) end,
      close=function(id) return send('close',id) end,
      move=function(id,to,index) return send('move',id,to,index) end,
      home=function(to) return send('home',nil,to or side) end,
      hide=function(to) return send('hide',nil,to or side) end}
  end
  return tab,panel
end
v.panelTab,v.currentPanel=v.panelAPI('local',true)
v.component('pluginPanelTab',function(ctx)
  local render=panelViews[ctx.kind]
  if not render then return ui.text('Unavailable panel: '..ctx.title) end
  return render({kind=ctx.kind:match('^[^:]+:(.*)$'),title=ctx.title,data=ctx.data,
    id=ctx.id,side=ctx.side,session=ctx.session})
end)
for _,name in ipairs({'panelTab','panelHome','panelBody','panelBranch','panelChoice',
  'panelActions','panelOpen','fileViewer','fileViewerHeader','gitCommit'}) do
  v.component(name,function() return ui.native('body') end)
end
local inventory='[]'
function v.setInventory(raw) inventory=raw end
v.plugins={}
function v.plugins.list() return json.decode(inventory) end
function v.plugins.status(id)
  for _,p in ipairs(v.plugins.list()) do if p.id==id then return p end end
  return {id=id,state='not_installed'}
end
function v.plugins.manage(id,action)
  return v.action('plugin',{id=id,action=action})
end
function v.plugins.delete(id) return v.plugins.manage(id,'delete') end
function v.plugins.propose(p) return v.action('plugin',{proposal=p}) end
function v.plugins.update(id,version,mainLua)
  local p=v.plugins.status(id)
  assert(p.version,'expected installed package')
  assert(type(mainLua)=='string' and type(version)=='string','expected version and source')
  return v.plugins.propose{id=id,version=version,mainLua=mainLua,permissions=p.permissions,requires=p.requires}
end
v.acp={}
function v.acp.status()
  local ctx=assert(v.toolContext(),'call after the first frame')
  local out={}
  for _,k in ipairs({'provider','agent','session','tab','cwd','busy','asking','connected','capabilities','selectors','usage'}) do
    out[k]=ctx[k]
  end
  return json.decode(json.encode(out))
end
function v.acp.request(action,args)
  local ctx=assert(v.toolContext(),'call after the first frame')
  args=args or {}
  return v.action('acp',{action=action,provider=ctx.provider,session=ctx.session,tab=ctx.tab,
    id=args.id,value=args.value,text=args.text})
end
function v.acp.prompt(text) return v.acp.request('prompt',{text=text}) end
function v.acp.rename(text) return v.acp.request('rename',{text=text}) end
function v.acp.open(id) return v.acp.request('open',{id=id}) end
function v.acp.configure(id,value) return v.acp.request('configure',{id=id,value=value}) end
for _,op in ipairs({'new','cancel','refresh','fork','archive','delete'}) do
  v.acp[op]=function() return v.acp.request(op) end
end
function v.queueEvent(raw)
  return json.encode(v.queueDispatch(json.decode(raw)))
end
function v.queueSnapshot(raw)
  if raw~='' then v.queueRestore(json.decode(raw));return end
  return json.encode(v.queueState())
end

-- Keep one snapshot and a bounded set of callbacks for this frame only.
local focused_context
function v.end_pane()
  if focused_context then
    context,focused_context=focused_context,nil
    v.cwd=context.cwd
  end
end
function v.frame(input, pane)
  local previous=context
  context=json.decode(input)
  if pane then
    focused_context=previous
  else
    actions={}
    rows={}
  end
  v.cwd=context.cwd
  if not pane then v.changed(previous,context) end
  local adapter=v.adapters[context.provider]
  if adapter and adapter.describe then adapter.describe(context) end
  local theme=v.palettes[context.theme]
  for k,value in pairs(theme and theme[context.light and 'light' or 'dark'] or {}) do context.colors[k]=value end
  return json.encode({model=context.model,permission=context.permission,queue=v.queueStatus(context),
    colors=theme and theme[context.light and 'light' or 'dark']})
end
function v.render(input)
  local args=json.decode(input)
  local name=args.name
  local ctx=setmetatable(args.props or {},{__index=context})
  ctx.slot=name
  if not args.fallback and name=='message' and ctx.role=='Agent' and pipelines.response then
    ctx.text=v.emit('response',ctx.text)
    if not ctx.text then return '' end
  end
  if name=='modelRow' then
    local adapter=v.adapters[ctx.provider]
    ctx.source=''
    if adapter and adapter.modelInfo then ctx.name,ctx.source=adapter.modelInfo(ctx.id,ctx.name) end
  end
  local root
  if args.row then
    root=assert(rows[args.row],'expired list')(args.index)
    if not root then return '' end
  elseif args.panel then
    if not panels[name] then return '' end
    local children={}
    for _,fn in ipairs(panels[name]) do
      local item=fn(ctx)
      if item then table.insert(children,item) end
    end
    if #children==0 then return '' end
    root=ui.group(children)
  else
    local fn=(args.fallback and defaults or views)[name]
    root=assert(fn,'missing component '..name)(ctx)
    if not root then return '' end
    if not args.fallback then root=v.decorate(name,root,ctx) end
  end
  local count=0
  local function visit(node,depth)
    count=count+1
    assert(depth<12 and count<=256,'component too large')
    assert(type(node)=='table' and type(node.kind)=='string','invalid widget')
    local out={}
    for k,value in pairs(node) do
      if k=='row' then
        assert(node.kind=='list' and type(value)=='function')
        table.insert(rows,value)
        out.row=#rows
      elseif k=='click' then
        assert(type(value)=='function')
        table.insert(actions,value)
        out.action=#actions
      elseif k=='children' then
        out.children={}
        for i,child in ipairs(value) do out.children[i]=visit(child,depth+1) end
      else out[k]=value end
    end
    return out
  end
  return json.encode(visit(root,0))
end
function v.click(input)
  pendingPanel=nil
  local e=json.decode(input)
  local result
  if e.command then
    local command=v.emit('command',{name=e.command,draft=e.draft,context=e.context})
    if command then result=v.runCommand(command) end
  elseif e.menu then result=v.runMenu(e.menu,e.context,e.draft)
  else result=assert(actions[e.action],'expired action')(e.value,e.draft) end
  if pendingPanel and (result==nil or result==e.draft) then result=pendingPanel end
  pendingPanel=nil
  if type(result)=='table' and result.action then return json.encode(result) end
  assert(result==nil or type(result)=='string','return draft text, an action or nil')
  return json.encode({action='draft',value=result or e.draft})
end

-- Install the UI extension layer without exposing the host JSON bridge globally.
function v.install(fn)
  fn(json,slots,panels,views,pipelines)
  v.install=nil
end
