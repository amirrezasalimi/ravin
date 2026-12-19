local v,ui=ravin,ravin.ui
v.install(function(json,slots,panels,views,pipelines)
  local places,renderers,menus,tabViews={},{},{},{}
  local icons={}
  function v.setIcons(raw) icons=json.decode(raw) end
  function ui.icons() return {unpack(icons)} end
  v.shortcuts,v.menus,v.tabs={},{},{}
  local function add(list,item) list[#list+1]=item end
  local function group(list,fn)
    local items={}
    for _,entry in ipairs(list or {}) do add(items,fn(entry)) end
    return ui.group(items)
  end
  function v.place(spec)
    local at=assert(spec.at)
    assert(spec.before or spec.after or spec.replace,'empty placement')
    if at=='codeBlock' or at=='codeBlock.body' then v.hasCode=true end
    places[at]=places[at] or {}
    add(places[at],spec)
  end
  function v.needsText()
    return places.message~=nil or places['message.markdown']~=nil or places['message.bubble']~=nil or pipelines.response~=nil
  end
  function v.placed(name) return places[name] or places[name..'.body'] end
  function v.subscriptions()
    local names={}
    for name in pairs(v.hooks) do add(names,name) end
    for name in pairs(pipelines) do add(names,name) end
    return names
  end
  v.docks={}
  local docks,headers={},{}
  function v.dock(name,spec)
    assert(type(name)=='string' and name~='' and not docks[name] and type(spec.render)=='function')
    docks[name]=spec.render
    headers[name]=spec.header
    add(v.docks,{name=name,title=spec.title or name,icon=spec.icon or 'widget'})
  end
  v.component('pluginDock',function(ctx) return docks[ctx.name](ctx) end)
  v.component('pluginDockHeader',function(ctx)
    if headers[ctx.name] then return headers[ctx.name](ctx) end
    return ui.native('title')
  end)
  function v.decorate(name,root,ctx)
    local function apply(key,node)
      if not places[key] then return node end
      local before,after={},{}
      for _,p in ipairs(places[key]) do
        if p.before then add(before,p.before(ctx)) end
        if p.replace then
          local old=node
          node=p.replace(ctx,function() return old end)
        end
        if p.after then add(after,p.after(ctx)) end
      end
      add(before,node)
      for _,item in ipairs(after) do add(before,item) end
      return ui.group(before)
    end
    local function walk(node)
      if node.kind=='native' then return apply(name..'.'..node.label,node) end
      for i,child in ipairs(node.children or {}) do node.children[i]=walk(child) end
      return node
    end
    if not next(places) then return root end
    return apply(name,walk(root))
  end
  for _,name in ipairs({'home','conversation','preferences','pageScreen','sessionRow','tabRow','fileRow','activityItem','wallpaper','pickerScreen','composerContext','commandPalette','sidebarScreen','fileScreen','inlineEditor','activityGroup','projectPicker','usageCard','quotaCard','slashMenu','notification'}) do
    v.component(name,function() return ui.native('body') end)
  end
  function v.slot(name,ctx)
    return group(panels[name],function(fn) return fn(ctx or {}) end)
  end
  function v.extend(name,fn)
    assert(name:match('^[%w_-]+%.'),'namespace required')
    slots[name]=true
    v.panel(name,fn)
  end
  function v.menu(kind,label,fn)
    local key=kind..':'..label
    assert(not menus[key],'duplicate menu entry')
    menus[key]=fn
    add(v.menus,{kind=kind,label=label,key=key})
  end
  function v.runMenu(key,ctx,draft) return assert(menus[key])(ctx,draft) end
  function ui.menu(kind,ctx)
    return group(v.menus,function(item)
      if item.kind==kind then return ui.button(item.label,function(d) return v.runMenu(item.key,ctx,d) end) end
    end)
  end
  function v.tab(kind,spec)
    assert(type(kind)=='string' and kind~='' and not tabViews[kind] and type(spec.render)=='function','invalid tab')
    add(v.tabs,{kind=kind,title=spec.title or kind,icon=spec.icon or 'widget'})
    tabViews[kind]=spec.render
  end
  function v.openTab(kind,ref,data) return v.action('openTab',{kind=kind,ref=ref or '',data=data}) end
  function v.compose(text,key,append)
    return v.action('compose',{text=text,key=key,append=append})
  end
  function v.replaceSelection(text,key)
    return v.action('compose',{text=text,key=key,selection=true})
  end
  function v.showDock(name,side) return v.action('dock',{name=name,side=side}) end
  function v.notice(text) return v.action('notice',text) end
  function v.attach(path,key)
    return v.action('compose',{chip={path=path},key=key})
  end
  function v.review(path,first,last,note,key)
    return v.action('compose',{chip={path=path,first=first,last=last,note=note},key=key})
  end
  v.component('pluginTab',function(ctx)
    local draw=tabViews[ctx.kind]
    if draw then return draw(ctx) end
    return ui.text('Unavailable plugin: '..ctx.kind)
  end)
  function v.shortcut(keys,command,scope)
    keys=keys:lower()
    local seen={}
    local key=keys:match('%+([a-z`])$')
    assert(key,'expected modifier+letter or backquote')
    for mod in keys:sub(1,-3):gmatch('[^+]+') do
      assert(mod=='cmd' or mod=='alt' or mod=='ctrl' or mod=='shift','invalid modifier')
      seen[mod]=true
    end
    keys=key
    for _,mod in ipairs({'shift','alt','ctrl','cmd'}) do if seen[mod] then keys=mod..'+'..keys end end
    local reserved={['cmd+b']=1,['cmd+k']=1,['cmd+r']=1,['cmd+t']=1,['cmd+w']=1,['cmd+n']=1,['cmd+shift+b']=1,['cmd+shift+p']=1}
    assert(not reserved[keys],'reserved shortcut: '..keys)
    scope=scope or 'global'
    for _,s in ipairs(v.shortcuts) do
      assert(s.keys~=keys or (s.scope~='global' and scope~='global' and s.scope~=scope),'duplicate shortcut: '..keys)
    end
    add(v.shortcuts,{keys=keys,command=command,scope=scope or 'global'})
  end
  function v.runCommand(e)
    local fn=assert(v.commands[e.name],'unknown command')
    return fn(e.draft,e.context) or e.draft
  end
  function v.code(language,fn)
    v.hasCode=true
    renderers[language]=fn
  end
  v.blocks={}
  local blocks={}
  function v.block(kind,fn)
    add(v.blocks,kind)
    blocks[kind]=fn
  end
  v.component('markdownBlock',function(ctx)
    local fn=blocks[ctx.kind] or blocks['*']
    return fn and fn(ctx) or ui.native('body')
  end)
  function ui.tree(children) return {kind='tree',children=children} end
  function ui.item(label,open,children,change)
    return {kind='item',label=label,checked=open,children=children,click=change}
  end
  function ui.dialog(open,children,change)
    return {kind='dialog',checked=open,children=children,click=change}
  end
  function ui.popover(label,open,children,change)
    return {kind='popover',label=label,checked=open,children=children,click=change}
  end
  function ui.list(count,row,height)
    if type(count)=='table' then
      local children=count
      count,row=#children,function(i) return children[i] end
    end
    assert(type(row)=='function' and count>=0 and count<=1000000 and count%1==0,'invalid list')
    return {kind='list',count=count,row=row,height=height or 220,full=true}
  end
  function ui.image(handle,alt) return {kind='image',label=handle,text=alt or 'Image'} end
  function ui.notice(text) return ui.style(ui.text(text),{background='glass',radius=8,padX=10,padY=6}) end
  function ui.inline(ctx,render)
    local row=group(ctx.inlines,function(run)
      return render(run) or (run.text~='' and ui.text(run.text) or nil)
    end)
    return ui.style(ui.row(row.children),{gap=0})
  end
  function ui.comment(author,body) return ui.card({ui.badge(author),ui.markdown(body)}) end
  function ui.thread(comments) return ui.column(comments) end
  function ui.diff(text) return ui.markdown('```diff\n'..text..'\n```') end
  v.component('codeBlock',function(ctx)
    local fn=renderers[ctx.language] or renderers['*']
    return fn and fn(ctx) or ui.native('body')
  end)
  function ui.badge(text) return ui.style(ui.text(text),{background='wash',radius=6,padX=6,padY=3,size=12}) end
  function ui.select(label,value,options,change)
    assert(#options>0)
    return {kind='select',label=label,text=value,options=options,click=change}
  end
  function ui.card(children) return ui.style(ui.column(children),{background='card',radius=10,padX=10,padY=8}) end
  function ui.tabs(names,current,select)
    local row=group(names,function(name)
      return ui.style(ui.button(name,function() return select(name) end),{background=name==current and 'wash' or 'canvas'})
    end)
    return ui.row(row.children)
  end
  function ui.callout(title,text) return ui.card({ui.heading(title),ui.markdown(text)}) end
  function ui.empty(icon,title) return ui.row({ui.icon(icon),ui.text(title)}) end

  local shared,services={},{}
  local cleanup={}
  function v.dispose(fn)
    assert(type(fn)=='function')
    add(cleanup,fn)
    local i=#cleanup
    return function()
      if cleanup[i] then cleanup[i]=false;fn() end
    end
  end
  function v.shutdown()
    for i=#cleanup,1,-1 do
      local fn=cleanup[i]
      cleanup[i]=nil
      if fn then pcall(fn) end
    end
  end
  function v.effect(fn,...)
    local stops,release={}
    local function refresh()
      if release then local old=release; release=nil;old() end
      release=fn()
      assert(release==nil or type(release)=='function','invalid effect cleanup')
    end
    for _,state in ipairs({...}) do add(stops,state.watch(refresh)) end
    local stop=v.dispose(function()
      for _,off in ipairs(stops) do off() end
      if release then release() end
    end)
    refresh()
    return stop
  end
  function v.state(value)
    local listeners={}
    local s={}
    function s.get() return value end
    function s.set(nextValue)
      if value==nextValue then return end
      local old=value
      value=nextValue
      for _,fn in ipairs(listeners) do if fn then fn(value,old) end end
    end
    function s.watch(fn)
      add(listeners,fn)
      local i=#listeners
      return function() listeners[i]=false end
    end
    return s
  end
  function v.shared(name,initial)
    shared[name]=shared[name] or v.state(initial)
    return shared[name]
  end
  function v.computed(fn,...)
    local result=v.state(fn())
    local stops={}
    for _,s in ipairs({...}) do add(stops,s.watch(function() result.set(fn()) end)) end
    function result.dispose() for _,stop in ipairs(stops) do stop() end end
    return result
  end
  function v.service(name,fn)
    if fn then assert(not services[name],'duplicate service'); services[name]=fn end
    return services[name]
  end
  function v.services()
    local names={}
    for name in pairs(services) do add(names,name) end
    table.sort(names)
    return names
  end
  local queue,pending,sequence,manifest={},{},0,nil
  function v.packageContext(raw) manifest=json.decode(raw) end
  function v.drain()
    if #queue==0 then return '' end
    local raw=json.encode(queue)
    queue={}
    return raw
  end
  function v.complete(raw)
    local e=json.decode(raw)
    local callback=pending[e.id]
    pending[e.id]=nil
    if callback then callback(e.text,e.error) end
  end
  local tools,handlers,active={},{},{}
  local toolContext,sealed
  local frameContext=v.toolContext
  function v.toolContext() return toolContext or frameContext() end
  function v.toolCatalog()
    sealed=true
    return json.encode(tools)
  end
  local function invoke(name,args,ctx)
    local handler=assert(handlers[name],'unavailable tool: '..tostring(name))
    assert(not active[name],'recursive tool call: '..name)
    assert(type(args)=='table','expected tool arguments')
    for key in pairs(args) do assert(handler.fields[key],'unexpected argument: '..tostring(key)) end
    local function validate(value,field,key)
      local kind=field.type
      local valid=type(value)==kind
      if kind=='integer' then valid=type(value)=='number' and value%1==0 end
      if kind=='array' or kind=='object' then
        valid=type(value)=='table'
        if valid and next(value) then
          local encoded=json.encode(value)
          valid=encoded:sub(1,1)==(kind=='array' and '[' or '{')
        end
      end
      assert(valid,'expected '..kind..' argument: '..key)
      if kind=='object' and field.properties then
        for _,name in ipairs(field.required or {}) do assert(value[name]~=nil,'missing argument: '..key..'.'..name) end
        for name,child in pairs(value) do validate(child,assert(field.properties[name],'unexpected argument: '..name),key..'.'..name) end
      elseif kind=='array' and field.items then
        for i,child in ipairs(value) do validate(child,field.items,key..'['..i..']') end
      end
    end
    if handler.schema then validate(args,handler.schema,'input') else
      for key,kind in pairs(handler.fields) do validate(args[key],{type=kind},key) end
    end
    local previous=toolContext
    active[name],toolContext=true,ctx
    local ok,result,action=pcall(handler.run,ctx,args)
    active[name],toolContext=nil,previous
    if not ok then error(result,0) end
    if v.isAction(result) then action,result=result,nil end
    assert(action==nil or v.isAction(action),'expected a Ravin action as second result')
    return result,action
  end
  function v.callTool(raw)
    local e=json.decode(raw)
    local result,action=invoke(e.name,e.args,e.context)
    return json.encode({value=result,action=action,ok=true})
  end
  local function packageAPI()
    local owner=manifest.ID
    local api={manifest=manifest,ui={}}
    for _,key in ipairs({'plugins','acp'}) do
      api[key]={}
      for name,fn in pairs(v[key]) do api[key][name]=fn end
    end
    api.queue={}
    for name,fn in pairs(v.queue) do api.queue[name]=fn end
    api.turn={running=v.turn.running}
    local grants={}
    for _,key in ipairs(manifest.Granted or {}) do grants[key]=true end
    api.panelTab,api.currentPanel=v.panelAPI(owner,grants['panel.tabs'])
    function api.tools()
      local list={}
      for _,t in ipairs(tools) do
        local fields={}
        for _,field in ipairs(t.input) do fields[field.name]=field.kind end
        add(list,{name=t.name,owner=t.owner,description=t.description,input=fields})
      end
      return list
    end
    function api.callTool(name,args)
      assert(grants.callTools,'callTools permission required')
      local ctx=assert(toolContext or v.toolContext(),'call tools after the first frame')
      local result,action=invoke(name,json.decode(json.encode(args or {})),json.decode(json.encode(ctx)))
      if result~=nil then result=json.decode(json.encode(result)) end
      return result,action
    end
    function api.tool(name,spec)
      if not grants.tools then return end
      assert(not sealed,'register tools during package load')
      assert(type(name)=='string' and name:match('^[%w_-]+$'),'invalid tool name')
      assert(type(spec.run)=='function' and type(spec.description)=='string','expected tool description and run')
      local id=owner..'__'..name
      assert(not handlers[id] and #id<=128,'duplicate or oversized tool name: '..id)
      local input={}
      for key,kind in pairs(spec.input or {}) do
        assert(type(key)=='string' and ({string=true,number=true,integer=true,boolean=true,array=true,object=true})[kind],'invalid tool input')
        add(input,{name=key,kind=kind})
      end
      add(tools,{owner=owner,name=id,description=spec.description,input=input})
      local fields={}
      for _,field in ipairs(input) do fields[field.name]=field.kind end
      handlers[id]={run=spec.run,fields=fields,schema=spec.schema}
    end
    for name,fn in pairs(ui) do api.ui[name]=fn end
    for _,name in ipairs({'command','on','use','emit','page','panel','component','override','action','place','slot','extend','menu','tab','openTab','compose','replaceSelection','attach','review','dock','showDock','notice','shortcut','block','code','state','shared','computed','service','services','effect','dispose','send','trigger','after','interval','debounce','throttle','translate'}) do
      api[name]=v[name]
    end
    local keyed={}
    function api.keyed(key,initial)
      assert(type(key)=='string')
      keyed[key]=keyed[key] or v.state(initial)
      return keyed[key]
    end
    function api.job(op,path,callback,options)
      assert(type(callback)=='function' and type(path)=='string' and type(op)=='string' and op~='cancel')
      sequence=sequence+1
      local id=sequence
      pending[id]=callback
      options=options or {}
      add(queue,{owner=owner,id=id,op=op,path=path,args=options.args,value=options.value})
      return function()
        if pending[id] then pending[id]=nil;add(queue,{op='cancel',id=id}) end
      end
    end
    function api.watch(path,fn)
      local last,cancel
      local function check()
        if cancel then return end
        cancel=api.job('stat',path,function(stamp,err)
          cancel=nil
          stamp=err or stamp
          local changed=last and last~=stamp
          last=stamp
          if changed then fn(path,err) end
        end)
      end
      check()
      local stop=v.interval(500,check)
      return function() stop();if cancel then cancel() end end
    end
    function api.preference(key,spec)
      local state=v.state(spec.default)
      local revision=0
      local function valid(value)
        return type(value)==type(spec.default) and (not spec.validate or spec.validate(value))
      end
      local function report(_,err) if err then error(err) end end
      local function save(value)
        api.job('save',key,report,{value={version=spec.version or 1,data=value}})
      end
      api.job('load',key,function(text,err)
        report(nil,err)
        if text=='' or revision>0 then return end
        local record=json.decode(text)
        local value=record.data
        if record.version~=(spec.version or 1) then
          if not spec.migrate then return end
          value=spec.migrate(value,record.version)
          if valid(value) then save(value) end
        end
        if valid(value) then state.set(value) end
      end)
      local write=v.debounce(150,save)
      function state.update(value)
        assert(valid(value),'invalid preference '..key)
        revision=revision+1
        state.set(value)
        write(value)
      end
      function state.reset() state.update(spec.default) end
      return state
    end
    return api
  end
  local settingListeners,settingStatus={},{}
  function v.settingStatus(owner) return json.encode(settingStatus[owner] or {}) end
  function v.changeSetting(raw)
    local event=json.decode(raw)
    local update=assert(settingListeners[event.owner],'unknown settings owner')
    update(event.id,event.value)
  end
  local function exposeSettings(z,owner,values)
    local listeners={}
    local statuses={}
    settingStatus[owner]=statuses
    function z.set_status(id,status)
      assert(values[id]~=nil,'unknown setting: '..tostring(id))
      if status==nil then statuses[id]=nil;return end
      statuses[id]={badge=tostring(status.badge or ''),text=tostring(status.text or '')}
    end
    function z.setting(id)
      assert(values[id]~=nil,'unknown setting: '..tostring(id))
      local function read() return values[id] end
      return {get=read,peek=read}
    end
    function z.on_setting(fn)
      assert(type(fn)=='function')
      local i=#listeners+1
      listeners[i]=fn
      return function() listeners[i]=false end
    end
    settingListeners[owner]=function(id,value)
      local old=values[id]
      values[id]=value
      local failure
      for i=1,#listeners do
        if listeners[i] then
          local ok,err=pcall(listeners[i],id,value,old)
          if not ok then failure=owner..': '..tostring(err) end
        end
      end
      if failure then error(failure) end
    end
  end
  -- Isolate package globals and library mutations. This is a cooperative
  -- boundary in the UI VM, not a sandbox for untrusted Lua.
  function v.loadIsolatedUI()
    local api=packageAPI()
    local z,u=v.compatPanel(api,manifest.ID,manifest.Granted,manifest.Zeron)
    local tree,busy,last
    local function request(op,args)
      if busy then return end
      busy=true
      api.job('luauUI',op,function(raw,err)
        busy=false
        tree=nil
        if err then error(err) end
        local revision,body=json.decode(raw):match('^(%d+)\n(.*)$')
        assert(revision and #body<=40000,'invalid UI response')
        local records={}
        for line in body:gmatch('[^\n]+') do
          assert(#records<64,'too many widgets')
          records[#records+1]=line
        end
        if #records==0 then return end
        local index=0
        local function parse(depth)
          assert(depth<=8,'widget depth exceeded')
          index=index+1
          local action=index
          local kind,label=assert(records[index]):match('^(%a+):(.*)$')
          assert(label and #label<=512,'invalid widget')
          if kind=='row' or kind=='column' then
            local children={}
            assert(label:match('^%d+$') and tonumber(label)<=64)
            for i=1,tonumber(label) do children[i]=parse(depth+1) end
            return function()
              local nodes={}
              for i,child in ipairs(children) do nodes[i]=child() end
              return u[kind](nodes)
            end
          end
          if kind=='button' then return function()
            return u.button{label,on_click=function()
              request('click',{action=action,revision=tonumber(revision)})
            end}
          end end
          assert(kind=='text' or kind=='icon' or kind=='heading','unsupported widget')
          return function() return u[kind](label) end
        end
        local result=parse(1)
        assert(index==#records,'unexpected extra widgets')
        tree=result
      end,{value=args})
    end
    z.place{at='#titlebar-actions',before=function()
      local appearance=z.get('appearance')
      if not busy and appearance~=last then
        last=appearance
        request('render',{appearance=appearance})
      end
      if tree then return tree() end
    end}
  end
  function v.loadPackage(chunk)
    local env={ravin=packageAPI(),assert=assert,error=error,ipairs=ipairs,pairs=pairs,
      next=next,pcall=pcall,select=select,tonumber=tonumber,tostring=tostring,
      type=type,unpack=unpack,xpcall=xpcall}
    env.veyr=env.ravin
    local imported=manifest.Zeron or manifest.Origin=='Zeron panel import'
    env.zeron,env.ui,env.require=v.compatPanel(env.ravin,manifest.ID,manifest.Granted or {},imported)
    if imported then exposeSettings(env.zeron,manifest.ID,manifest.Values or {}) end
    if imported then
      local api,z=env.ravin,env.zeron
      z.db={}
      for _,op in ipairs({'exec','query'}) do
        z.db[op]=function(sql,params)
          assert(type(sql)=='string' and (not params or type(params)=='table'),'expected SQL and parameter list')
          return {after=function(_,resolve,reject)
            assert(type(resolve)=='function')
            return api.job('db',op,function(raw,err)
              if err then if reject then reject(err) else error(err) end
              else resolve(json.decode(raw)) end
            end,{value={sql=sql,params=params or {}}})
          end}
        end
      end
      local declared={}
      for _,spec in ipairs(manifest.Zeron and manifest.Zeron.tools or {}) do declared[spec.name]=spec end
      local sessions=false
      for _,grant in ipairs(manifest.Granted or {}) do if grant=='sessions.read' then sessions=true end end
      function z.tool(tool)
        local spec=assert(declared[tool.name],'undeclared tool')
        local run=assert(tool.run,'missing tool callback')
        local input={}
        for name,field in pairs(spec.input.properties or {}) do input[name]=field.type end
        api.tool(tool.name,{description=spec.description,input=input,schema=spec.input,run=function(ctx,args)
          local result=run(args,{chat=sessions and ctx and ctx.session or nil})
          if result~=nil then return json.decode(json.encode(result)) end
        end})
      end
    end
    if imported then
      local preference=env.ravin.preference
      local stores={}
      function env.zeron.store(key,default)
        assert(type(key)=='string' and default~=nil,'expected key and default')
        if not stores[key] then
          local item=preference(key,{default=default})
          stores[key]={get=item.get,peek=item.get,set=function(_,value) item.update(value) end,
            update=function(_,fn) item.update(fn(item.get())) end}
        end
        return stores[key]
      end
    end
    if imported and manifest.Service then
      local job=env.ravin.job
      function env.zeron.service(device)
        assert(not device or device=='local','only local services are supported')
        return {call=function(_,name,args)
          local success,failure
          local cancel=job('service',name,function(raw,err)
            if err then
              if failure then failure(err) else error(err) end
            elseif success then success(json.decode(raw)) end
          end,{value=args or {}})
          return {after=function(_,fn,fail) success,failure=fn,fail;return cancel end}
        end}
      end
    end
    if imported then env.ravin,env.veyr=nil,nil end
    for name,lib in pairs({math=math,string=string,table=table}) do
      env[name]={}
      for k,fn in pairs(lib) do env[name][k]=fn end
    end
    if imported and manifest.Modules then
      local sources,sdk,cache,loading=manifest.Modules,env.require,{},{}
      local function loader(dir)
        return function(name)
          if name=='./zeron' or name:sub(1,2)~='./' then return sdk(name) end
          local key=dir..name:sub(3):gsub('%.luau$','')..'.luau'
          if cache[key]~=nil then return cache[key] end
          assert(not loading[key],'circular import: '..key)
          local source=assert(sources[key],'module not staged: '..key)
          local fn=assert(loadstring(source,'@'..key,'t'))
          setfenv(fn,setmetatable({require=loader(key:match('^.*/') or '')},{__index=env}))
          loading[key]=true
          local ok,value=pcall(fn)
          loading[key]=nil
          if not ok then error(value,0) end
          assert(value~=nil,'expected module return value: '..key)
          cache[key]=value
          return value
        end
      end
      env.require=loader('')
    end
    setfenv(chunk,env)
    chunk()
  end
  function v.translate(strings,locale)
    return function(key) return (strings[locale] or {})[key] or (strings.en or {})[key] or key end
  end
  function v.send(name,data) return v.emit('message:'..name,data) end
  function v.trigger(name,options,fn)
    local stop
    stop=v.on(name,function(e)
      if options.when and not options.when(e) then return end
      if options.once then stop() end
      return fn(e)
    end)
    return stop
  end
  function v.changed(old,new)
    if not old then return end
    for _,key in ipairs({'provider','connected','draft','page','section','preferences','files','theme','light','width','height','busy','asking','tab','session','cwd','focused','dock','reducedMotion'}) do
      if old[key]~=new[key] then v.emit('change:'..key,{value=new[key],old=old[key],session=new.session,tab=new.tab}) end
    end
    for _,key in ipairs({'accounts','meters','options','usage','selectors','tabs','docks','panel','selection','chips'}) do
      if (v.hooks['change:'..key] or pipelines['change:'..key]) and json.encode(old[key])~=json.encode(new[key]) then
        v.emit('change:'..key,{value=new[key],old=old[key]})
      end
    end
  end
  function v.event(raw)
    local e=json.decode(raw)
    local value=v.emit(e.name,e.value)
    return json.encode({cancelled=value==nil,value=value})
  end

  local timers,now,serial={},0,0
  local function schedule(ms,fn,repeating)
    assert(ms>=0 and type(fn)=='function')
    serial=serial+1
    local id=serial
    timers[id]={delay=math.max(10,ms),fn=fn,repeating=repeating}
    return function() timers[id]=nil end
  end
  function v.after(ms,fn) return schedule(ms,fn,false) end
  function v.interval(ms,fn) return schedule(ms,fn,true) end
  function v.debounce(ms,fn)
    local stop
    return function(...)
      if stop then stop() end
      local args={...}
      stop=v.after(ms,function() fn(unpack(args)) end)
    end
  end
  function v.throttle(ms,fn)
    local last=-math.huge
    return function(...)
      if now-last>=ms then last=now;return fn(...) end
    end
  end
  function v.tick(time)
    now=tonumber(time)
    local ready={}
    for id,t in pairs(timers) do
      t.due=t.due or now+t.delay
      if now>=t.due then add(ready,id) end
    end
    table.sort(ready)
    for _,id in ipairs(ready) do
      local t=timers[id]
      if t then
        if t.repeating then t.due=now+t.delay else timers[id]=nil end
        t.fn()
      end
    end
    local wait
    for _,t in pairs(timers) do
      t.due=t.due or now+t.delay
      wait=math.min(wait or math.huge,t.due-now)
    end
    return #ready>0 and 1 or wait
  end
end)
