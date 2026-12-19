-- Lua 5.1 subset of the Zeron panel SDK. Keep the adapter on top of the
-- public Ravin widget/action interface; no file or module access via require.
local v=ravin
local selectors={
  ['#page-title']='toolbar.tabs',['#titlebar-actions']='toolbar.actions',
  ['.panel-tab']='panelTab',['.file-tab']='panelTab',['.file-row']='fileRow',
  ['#sidebar']='sidebarScreen',['.session-row']='sessionRow',
  ['#session-header']='toolbar',['#chat-composer']='composer',
  ['#new-chat-background']='wallpaper',['.message']='message',
  ['.md-code']='codeBlock',['slot:zeron.panel.branch']='panelBranch',
  ['slot:git.commit']='gitCommit',['#panel-home-actions']='panelActions',
  ['#panel-home-open']='panelOpen'
}
local colors={['$accent']='accent',['$text.primary']='ink',['$text.secondary']='muted',['$zeron.secondary.bg']='card'}
local sizes={['$font.size.xs']=11,['$font.size.sm']=12,['$font.size.md']=14}
local function space(value)
  if type(value)=='number' then return value end
  local n=type(value)=='string' and tonumber(value:match('^%$space%.(%d+)$'))
  if n then return n*4 end
end
function v.compatPanel(api,owner,permissions,imported)
  local z,u={},{}
  local granted={}
  for _,name in ipairs(permissions or {}) do granted[name]=true end
  local changes={}
  if type(imported)=='table' and imported.ui then
    for _,at in ipairs(imported.ui.change or {}) do changes[at]=true end
  end
  local current
  local pending,clicking
  local function state(value)
    local s=api.state(value)
    local set=s.set
    s.peek=s.get
    function s:set(nextValue) set(nextValue) end
    function s:update(fn) set(fn(s.get())) end
    return s
  end
  local shared={}
  function u.shared(key,initial)
    if not shared[key] then shared[key]=state(initial) end
    return shared[key]
  end
  u.after=api.after
  u.on_cleanup=api.dispose
  function z.every(seconds,fn) return api.interval(seconds*1000,fn) end
  function z.window()
    local ctx=v.toolContext() or {}
    return {active=ctx.focused==true,shown=ctx.focused==true or (ctx.width or 0)>0}
  end
  function z.sessions()
    assert(not permissions or granted['sessions.read'],'sessions.read permission required')
    local rows={}
    for id,r in pairs((v.toolContext() or {}).sessionsByID or {}) do
      rows[id]={id=id,title=r.title,status=r.status}
    end
    return rows
  end
  function z.toast(text)
    assert(clicking,'toast requires a button callback')
    pending=api.notice(tostring(text))
  end
  function z.compose(text,opts)
    assert(clicking and type(text)=='string','compose requires a button callback and text')
    assert(not permissions or granted.compose,'compose permission required')
    local frame=assert(v.toolContext())
    local target=frame.tab
    if opts and opts.session then
      assert(not permissions or granted['sessions.read'],'sessions.read permission required')
      target=nil
      for _,tab in ipairs(frame.tabs or {}) do
        if tab.session==opts.session and tab.session~='' then
          assert(not target,'ambiguous session')
          target=tab.key
        end
      end
    end
    pending=api.compose(text,assert(target,'chat is not open'),not (opts and opts.replace))
  end
  local function scoped(ctx,fn,...)
    local previous=current
    current=ctx
    local ok,result=pcall(fn,...)
    current=previous
    if not ok then error(result) end
    return result
  end
  local function style(node,spec)
    if type(spec)~='table' then return node end
    return api.ui.style(node,{full=spec.w_full,grow=spec.h_full and 1 or spec.grow,
      gap=space(spec.gap),padX=space(spec.p),padY=space(spec.p),
      color=colors[spec.color],background=colors[spec.bg],size=sizes[spec.text_size],
      radius=spec.rounded=='$radius.xl' and 12 or nil,width=type(spec.w)=='number' and spec.w or nil,
      height=type(spec.h)=='number' and spec.h or nil,tooltip=spec.tooltip})
  end
  for _,name in ipairs({'text','markdown','heading','icon'}) do
    u[name]=function(spec)
      local value=spec
      if type(spec)=='table' then value=spec[1] or spec.name or spec.text end
      if type(value)=='function' then value=value() end
      return style(api.ui[name](tostring(value or '')),spec)
    end
  end
  for _,name in ipairs({'column','row','scroll'}) do
    u[name]=function(spec)
      local children={}
      for _,child in ipairs(spec) do children[#children+1]=child end
      return style(api.ui[name](children),spec)
    end
  end
  function u.button(spec)
    local ctx=current
    return style(api.ui.button(spec[1] or spec.label,function()
      pending,clicking=nil,true
      local ok,result=pcall(scoped,ctx,spec.on_click)
      clicking=false
      if not ok then error(result) end
      if pending then return pending end
      if not imported then return result end
    end),spec)
  end
  u.div=u.column
  u.spacer,u.divider=api.ui.spacer,api.ui.divider
  function u.badge(spec)
    return style(api.ui.badge(type(spec)=='table' and (spec[1] or spec.text) or spec),spec)
  end
  function u.progress(spec)
    local value=type(spec)=='table' and spec.value or spec
    if type(value)=='function' then value=value() end
    return style(api.ui.progress(math.max(0,math.min(1,value))),spec)
  end
  for _,name in ipairs({'input','toggle'}) do
    u[name]=function(spec)
      local ctx=current
      local value=spec.value
      if type(value)=='function' then value=value() end
      local change=assert(spec.on_change,'expected on_change')
      return style(api.ui[name](spec.label or spec[1] or '',value,function(nextValue)
        scoped(ctx,change,nextValue)
      end),spec)
    end
  end
  u.switch=u.toggle
  local pictures,animations={},{}
  function u.image(spec)
    if type(spec)=='string' then spec={src=spec} end
    local key=assert(spec.src or spec[1],'expected packaged image path')
    if not pictures[key] then
      pictures[key]={}
      api.job('asset',key,function(handle,err)
        if err then error(err) end
        pictures[key].handle=handle
      end)
    end
    local handle=pictures[key].handle
    return style(handle and api.ui.image(handle,spec.alt) or api.ui.text(spec.alt or ''),spec)
  end
  function u.animation(spec)
    local frames=assert(spec.frames)
    assert(#frames>0 and #frames<=16 and type(spec.id)=='string','expected animation id and 1-16 frames')
    local state=animations[spec.id]
    if not state then
      state={frame=1};animations[spec.id]=state
      local stop=api.interval(math.max(50,spec.ms or 125),function()
        if not (v.toolContext() or {}).reducedMotion then state.frame=state.frame%#frames+1 end
      end)
      api.dispose(stop)
    end
    local i=(v.toolContext() or {}).reducedMotion and 1 or state.frame
    return style(u.image{src=frames[i] or frames[1],alt=spec.alt},spec)
  end
  function z.get(name)
    local ctx=current or v.toolContext() or {}
    if imported then
      if name=='session' and granted['sessions.read'] then
        local row=ctx.slot=='sessionRow'
        local id=row and ctx.id or ctx.session
        if id and id~='' then
          local record=(ctx.sessionsByID or {})[id]
          return {id=id,title=row and ctx.title or (record and record.title),status=record and record.status or 'done'}
        end
      elseif name=='message' and ctx.slot=='message' and granted['messages.read'] then
        return {id=ctx.id,role=ctx.role=='You' and 'user' or 'assistant',text=ctx.text}
      elseif name=='code' and ctx.slot=='codeBlock' then
        return {lang=ctx.language,source=ctx.text}
      elseif name=='appearance' then return ctx.light and 'light' or 'dark'
      elseif name=='panel' and granted['panel.tabs'] then
        local panel=api.currentPanel(ctx.side)
        local handle={id=panel.id}
        for _,key in ipairs({'open_tab','activate','close','move','home','hide'}) do
          handle[key]=function(...) panel[key](...) end
        end
        return handle
      end
      return nil
    end
    if name=='panel' then return api.currentPanel(ctx.side) end
    if name=='session' and ctx.session and ctx.session~='' then return {id=ctx.session,cwd=ctx.cwd} end
    if name=='file' then
      local path=ctx.path or (ctx.item and ctx.item.Key) or (ctx.item and ctx.item.key)
      if path then return {path=path,name=ctx.name or (ctx.item and ctx.item.title),directory=ctx.directory} end
    end
    if name=='panel_branch' or name=='git_commit' or name=='message' then return ctx end
    if name=='code' then return {lang=ctx.language,source=ctx.text} end
    return ctx[name]
  end
  z.read,z.context=z.get,z.get
  function z.context_of(name,id)
    if imported and granted['sessions.read'] and name=='session' then
      local frame=v.toolContext() or {}
      local record=(frame.sessionsByID or {})[id]
      if record then return {id=id,title=record.title,status=record.status} end
    end
    local value=z.context(name)
    if type(value)=='table' and value.id==id then return value end
  end
  function z.live(name)
    local captured=current
    return function() return scoped(current or captured,z.context,name) end
  end
  function z.need(name) return assert(z.get(name),'missing context: '..name) end
  function z.tab(kind,render)
    if imported and not granted['panel.tabs'] then return end
    api.panelTab(kind,function(tab)
      if imported and not granted['sessions.read'] then tab.session=nil end
      if imported then return scoped(tab,render,tab) end
      return scoped(setmetatable(tab,{__index=v.toolContext()}),render,tab)
    end)
  end
  function z.place(spec)
    local target=assert(spec.at)
    if target=='#page-title' or target=='#titlebar-actions' then
      assert(not spec.replace,'only insertions are supported at '..target)
    end
    if permissions then
      if spec.replace and imported then assert(changes[target],'undeclared ui.change selector: '..target) end
      if not imported and spec.replace then assert(granted['ui.change'],'ui.change permission required') end
      if not imported and (spec.before or spec.after) then assert(granted['ui.add'],'ui.add permission required') end
    end
    local lang=target:match('^%.md%-code%.lang%-([%w_+#%-]+)$')
    local role=target=='.message-user' and 'You' or target=='.message-assistant' and 'Agent' or nil
    local at=assert(lang and 'codeBlock' or role and 'message' or selectors[target],'unsupported selector: '..target)
    local placement={at=at}
    for _,op in ipairs({'before','after','replace'}) do
      local fn=spec[op]
      if fn and (not imported or granted[op=='replace' and 'ui.change' or 'ui.add']) then placement[op]=function(ctx,original)
        if (target=='#page-title' and (not ctx.session or ctx.session=='' or (imported and not granted['sessions.read']))) or (lang and ctx.language~=lang) or (role and ctx.role~=role) or (target=='.file-tab' and (not ctx.item or ctx.item.kind~='files')) then
          if original then return original() end
          return
        end
        return scoped(ctx,fn,original)
      end end
    end
    if placement.before or placement.after or placement.replace then api.place(placement) end
  end
  if imported then
    local function provider(opts)
      local frame=v.toolContext() or {}
      if opts and ((opts.device and opts.device~='local') or (opts.provider and opts.provider~=frame.provider)) then return nil end
      return frame
    end
    function z.accounts(opts)
      if not granted['accounts.read'] then return nil,'not_approved' end
      local frame=provider(opts)
      if not frame or not frame.accounts then return nil,'unavailable' end
      local list={}
      for i,a in ipairs(frame.accounts) do list[i]={index=i,active=a.active,readonly=a.readOnly} end
      return list
    end
    function z.usage(opts)
      if not granted['usage.read'] then return nil,'not_approved' end
      local frame=provider(opts)
      if not frame or not frame.usage then return nil,'unavailable' end
      local result={provider=frame.provider,used=frame.usage.used,size=frame.usage.size,reported=frame.usage.reported,meters={}}
      for i,m in ipairs(frame.meters or {}) do result.meters[i]={label=m.label,remaining=m.remaining,resetsAt=m.resetsAt} end
      return result
    end
    local events={provider='provider',connected='connected',turn='asking',accounts='accounts',usage='usage',limits='meters',model='selectors'}
    function z.on(event,fn,opts)
      local key=assert(events[event],'unsupported provider event')
      if not granted.events or (key=='accounts' and not granted['accounts.read']) or ((key=='meters' or key=='usage') and not granted['usage.read']) then return function() end end
      local failures=0
      return api.on('change:'..key,function(change)
        local frame=provider(opts)
        if not frame or failures>=3 then return end
        local data={provider=frame.provider}
        if granted['sessions.read'] then data.session=frame.session end
        if key=='accounts' then data.accounts=z.accounts()
        elseif key=='usage' or key=='meters' then data.usage=z.usage()
        elseif key=='selectors' then
          for _,item in ipairs(frame.selectors or {}) do if item.role=='model' then data.model=item.value end end
        else data.value=change.value end
        if not pcall(fn,data,event) then failures=failures+1 end
      end)
    end
  else z.on=api.on end
  local function module(name)
    if name=='./zeron' then return function(id)
      assert(id==owner or owner=='local','plugin id mismatch')
      return z
    end end
    if name=='@ds/button' then return u.button end
    if name=='@ds/text' then return u.text end
    if name=='@ds/markdown' then return u.markdown end
    error('unsupported UI module: '..tostring(name))
  end
  return z,u,module
end
zeron,ui,require=v.compatPanel(v,'local')
