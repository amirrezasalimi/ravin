-- Lua 5.1 subset of the Zeron panel SDK. Keep the adapter on top of the
-- public Ravin widget/action interface; no file or module access via require.
local v=ravin
local selectors={
  ['.panel-tab']='panelTab',['.file-tab']='panelTab',['.file-row']='fileRow',
  ['#sidebar']='sidebarScreen',['.session-row']='sessionRow',
  ['#session-header']='toolbar',['#chat-composer']='composer',
  ['#new-chat-background']='wallpaper',['.message']='message',
  ['.md-code']='codeBlock',['slot:zeron.panel.branch']='panelBranch',
  ['slot:git.commit']='gitCommit',['#panel-home-actions']='panelActions',
  ['#panel-home-open']='panelOpen'
}
function v.compatPanel(api,owner,permissions)
  local z,u={},{}
  local granted={}
  for _,name in ipairs(permissions or {}) do granted[name]=true end
  local current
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
    local gap=spec.gap
    if type(gap)=='string' then gap=tonumber(gap:match('(%d+)$')) end
    return api.ui.style(node,{full=spec.w_full,grow=spec.h_full and 1 or spec.grow,
      gap=gap,width=type(spec.w)=='number' and spec.w or nil,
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
      return scoped(ctx,assert(spec.on_click,'expected on_click'))
    end),spec)
  end
  u.div=u.column
  function z.get(name)
    local ctx=current or v.toolContext()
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
  function z.need(name) return assert(z.get(name),'missing context: '..name) end
  function z.tab(kind,render)
    api.panelTab(kind,function(tab)
      return scoped(setmetatable(tab,{__index=v.toolContext()}),render,tab)
    end)
  end
  function z.place(spec)
    if permissions then
      if spec.replace then assert(granted['ui.change'],'ui.change permission required') end
      if spec.before or spec.after then assert(granted['ui.add'],'ui.add permission required') end
    end
    local at=assert(selectors[spec.at],'unsupported selector: '..tostring(spec.at))
    local placement={at=at}
    for _,op in ipairs({'before','after','replace'}) do
      local fn=spec[op]
      if fn then placement[op]=function(ctx,original)
        if spec.at=='.file-tab' and ctx.item.kind~='files' then
          if original then return original() end
          return
        end
        return scoped(ctx,fn,original)
      end end
    end
    api.place(placement)
  end
  z.on=api.on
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
