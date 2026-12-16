-- OpenCode V2 extensions. The CLI owns discovery and authentication.
local operations={}
local function escape(value)
  return (value:gsub('[^%w%-%._~]',function(c) return string.format('%%%02X',c:byte()) end))
end
local function session(id)
  assert(type(id)=='string' and id~='','missing session ID')
  return '/api/session/'..escape(id)
end
local function get(run,json,path)
  local raw,err=run({'api','get',path})
  assert(raw,err)
  local result=json.decode(raw)
  assert(type(result.data)=='table','invalid OpenCode response')
  return result.data,(result.cursor or {}).next or ''
end
local function modelID(m)
  if m and m.providerID and m.id and m.providerID~='' and m.id~='' then
    return m.providerID..'/'..m.id
  end
end

function operations.reload(_,run)
  -- location.reload returns 204 with no JSON body.
  local raw,err=run({'api','post','/api/location/reload'})
  assert(raw,err)
  return true
end

function operations.manageSession(req,run,json)
  local op=req.action
  if op=='archived' or op=='children' then
    local rows,seen={},{}
    local function list(query)
      local cursor=''
      repeat
        local page,nextPage=get(run,json,'/api/session?'..query..'&limit=100'..(cursor~='' and '&cursor='..escape(cursor) or ''))
        for _,s in ipairs(page) do
          if not seen[s.id] then
            seen[s.id]=true
            table.insert(rows,{id=s.id,title=s.title,cwd=s.location.directory,updated=s.time.updated})
          end
        end
        assert(nextPage=='' or nextPage~=cursor,'repeated session cursor')
        cursor=nextPage
      until cursor==''
    end
    if op=='archived' then
      list('archived=true'..(req.value~='' and '&directory='..escape(req.value) or ''))
    else
      list('parentID='..escape(req.id))
      local i=1
      while i<=#rows do list('parentID='..escape(rows[i].id)); i=i+1 end
    end
    return rows
  end
  local args={'api','patch',session(req.id),'--data'}
  if op=='delete' then args={'api','delete',session(req.id)}
  elseif op=='rename' then args[5]=json.encode({title=req.value})
  elseif op=='archive' or op=='restore' then args[5]=json.encode({archived=op=='archive'})
  else error('unknown session action') end
  local raw,err=run(args)
  assert(raw,err)
  return {}
end

function operations.models(_,run,json)
  local models={}
  local raw=run({'api','get','/api/model'})
  if raw then
    local ok,catalog=pcall(json.decode,raw)
    if ok and type(catalog)=='table' and type(catalog.data)=='table' then
      for _,m in ipairs(catalog.data) do
        local id=modelID(m)
        if m.enabled and id then
          table.insert(models,{value=id,name=m.name and m.name~='' and m.name or m.id,
            contextWindow=(m.limit or {}).context})
        end
      end
    end
  end
  if #models==0 then
    local text,err=run({'models'})
    assert(text,err)
    for line in text:gmatch('[^\r\n]+') do
      local id=line:match('^%s*(.-)%s*$')
      local provider,name=id:match('^([^/]+)/(.+)$')
      if provider then table.insert(models,{value=id,name=provider..' / '..name}) end
    end
  end
  return models
end

-- Only the latest completed generation measures context; session totals
-- count the same input repeatedly. Skip in-flight or empty records.
local function generation(message)
  local t=message.tokens or {}
  local cache=t.cache or {}
  local used=(t.input or 0)+(t.output or 0)+(t.reasoning or 0)+(cache.read or 0)+(cache.write or 0)
  if used==0 then return end
  local usage={used=used,model=modelID(message.model),reported=true}
  local time=message.time or {}
  local finish=time.streamed or time.completed
  if (t.output or 0)>0 and time.created and finish and finish>time.created then
    usage.generation={outputTokens=t.output,elapsedMs=finish-time.created}
  end
  return usage
end
function operations.usage(req,run,json)
  local base=session(req.id)..'/message?type=assistant&'
  local messages=get(run,json,base..'order=desc&limit=12')
  for i,m in ipairs(messages) do
    local u=generation(m)
    if u then
      if i>1 then u.generation=nil end
      return u
    end
  end
  return {reported=false}
end

local kinds={shell='execute',bash='execute',grep='search',glob='search',
  patch='edit',write='edit',apply_patch='edit'}
local function tool(part)
  local s=part.state or {}
  local input,output,status=s.input,s.content,s.status
  if type(input)=='table' and input.command and input.command~='' then input=input.command end
  if type(output)=='table' and (output[1] or not next(output)) then
    local lines={}
    for _,block in ipairs(output) do
      if type(block)=='table' and block.text and block.text~='' then table.insert(lines,block.text) end
    end
    output=table.concat(lines,'\n')
  end
  if s.error and s.error~='' then
    output=type(s.error)=='table' and s.error.message or s.error
    status='failed'
  end
  return {id=part.id,kind=kinds[part.name] or part.name,status=status,input=input,output=output}
end

function operations.history(req,run,json)
  local query='limit=12&order=desc'
  if req.cursor~='' then query='limit=24&cursor='..escape(req.cursor) end
  local messages,older=get(run,json,session(req.id)..'/message?'..query)
  assert(older=='' or older~=req.cursor,'repeated message cursor')
  local events,usage={},nil
  -- Cursor order is descending; present each page oldest first.
  for i=#messages,1,-1 do
    local m=messages[i]
    local function emit(role,text,call)
      if call or (text and text~='') then
        table.insert(events,{messageID=m.id,nextID=(messages[i-1] or {}).id,
          millis=(m.time or {}).created,role=role,text=text,tool=call})
      end
    end
    if m.type=='user' then emit('You',m.text)
    elseif m.type=='assistant' then
      local current=generation(m)
      usage=current or usage
      local lastText
      for _,part in ipairs(m.content or {}) do
        if part.type=='text' and part.text and part.text~='' then
          emit('Agent',part.text)
          lastText=events[#events]
        elseif part.type=='reasoning' then emit('Thought',part.text)
        elseif part.type=='tool' then emit('Tool',part.name,tool(part)) end
      end
      if lastText and current then lastText.generation=current.generation end
    end
  end
  return {events=events,older=older,usage=usage}
end

function operations.turns(req,run,json)
  local base=session(req.id)..'/message?type=user&limit=100&'
  local turns,seen,query={},{},'order=asc'
  while true do
    local messages,cursor=get(run,json,base..query)
    for _,m in ipairs(messages) do
      if m.id and m.id~='' and m.text and m.text~='' then
        table.insert(turns,{id=m.id,text=m.text})
      end
    end
    if cursor=='' then return turns end
    assert(not seen[cursor],'repeated turn cursor')
    seen[cursor]=true
    query='cursor='..escape(cursor)
  end
end
-- OpenCode accepts an exclusive "before". For an inclusive fork use the
-- immediately following raw record, even if it has no visible transcript row.
local function boundary(req,run,json)
  if req.edit and req.messageID~='' then return req.messageID end
  if not req.edit and req.nextID~='' then return req.nextID end
  local base=session(req.id)..'/message?limit=24&'
  local query,newer,seen='order=desc',nil,{}
  local function matches(m)
    if req.messageID~='' then return m.id==req.messageID end
    -- ACP streaming chunks may omit message IDs. Count matching occurrences
    -- from the newest end so repeated prompts remain distinct.
    if req.role=='You' then return m.type=='user' and m.text==req.text end
    if m.type=='assistant' then
      for _,part in ipairs(m.content or {}) do
        if part.type=='text' and part.text==req.text then return true end
      end
    end
    return false
  end
  while true do
    local rows,cursor=get(run,json,base..query)
    for _,m in ipairs(rows) do
      if matches(m) then
        if req.skip==0 then
          if req.edit then return assert(m.id) end
          return newer
        end
        req.skip=req.skip-1
      end
      newer=assert(m.id)
    end
    assert(cursor~='' and not seen[cursor],'Selected message not found. Refresh this chat and try again.')
    seen[cursor]=true
    query='cursor='..escape(cursor)
  end
end
function operations.forkMessage(req,run,json)
  local before=boundary(req,run,json)
  local data=before and json.encode({before=before}) or '{}'
  local raw,err=run({'api','post',session(req.id)..'/fork','--data',data})
  assert(raw,err)
  local id=(json.decode(raw).data or {}).id
  assert(id and id~='' and id~=req.id,'expected a distinct branch')
  return id
end

-- Preserve live selector IDs and values, including custom selectors.
ravin.adapter('opencode',{
  name='OpenCode',args={'acp'},operations=operations,
  icon='opencode',
  roles={mode='mode',model='model',thought_level='effort',permission='permissions',permissions='permissions'},
  modelInfo=function(id,label)
    local source=id:match('^([^/]+)/') or ''
    local prefix=source..' / '
    if label:sub(1,#prefix)==prefix then label=label:sub(#prefix+1) end
    return label~='' and label or id,source
  end,
  selectorName=function(label) return label:match('.* / (.+)') or label end,
  describe=function(ctx)
    local model,effort=ctx.agent,nil
    for _,s in ipairs(ctx.selectors) do
      if s.role=='model' then model=ravin.adapters[ctx.provider].selectorName(s.label)
      elseif s.role=='effort' then effort=s.label
      elseif s.role=='permissions' then ctx.permission=s.label end
    end
    if ctx.session=='' and not effort then effort='Model' end
    ctx.model=effort and effort~='' and (model..' · '..effort) or model
  end
})
