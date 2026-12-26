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

-- Only replace known session presets. Never flatten custom rules or edit
-- the project/global configuration. The service enforces every decision.
function operations.sessionAccess(req,run,json)
  local schema=json.decode(assert(run({'api','get','/openapi.json'})))
  local node=schema
  for _,k in ipairs({'paths','/api/session/{sessionID}','patch','requestBody','content','application/json','schema','properties','permissions'}) do
    node=type(node)=='table' and node[k]
    assert(node,'Session permissions unavailable')
  end
  local function rules(shell,edit)
    return {{action='shell',resource='*',effect=shell},{action='edit',resource='*',effect=edit}}
  end
  local modes={supervised=rules('ask','ask'),edits=rules('ask','allow'),full=rules('allow','allow')}
  local path=session(req.id)
  local function read()
    local info=get(run,json,path)
    assert(info.id==req.id,'Unexpected permission session')
    local list=info.permissions
    if list==nil or next(list)==nil then return 'default' end
    for mode,preset in pairs(modes) do
      local match=#list==#preset
      for i,r in ipairs(list) do
        local p=preset[i]
        if not p or r.action~=p.action or r.resource~=p.resource or r.effect~=p.effect then match=false end
      end
      if match then return mode end
    end
    return 'custom'
  end
  local current=read()
  if req.next=='' then return current end
  assert(current~='custom' and current==req.current,'Session permissions changed. Reopen Access to refresh.')
  local body=req.next=='default' and '{"permissions":[]}' or json.encode({permissions=assert(modes[req.next])})
  local raw,err=run({'api','patch',path,'--data',body})
  assert(raw,err)
  assert(read()==req.next,'Could not verify session permissions')
  return req.next
end

function operations.canSteer(_,run,json)
  local version=run({'--version'})
  if not version then return false end
  version=version:gsub('^%s*opencode%s+','')
  if not version:match('^%s*v?2%.%d+%.%d+') then return false end
  -- V2 builds may expose different inbox APIs. Check the connected service
  -- once, without submitting a message or relying on a guessed minor version.
  local raw=run({'api','get','/openapi.json'})
  if not raw then return false end
  local api=json.decode(raw)
  local delivery=api
  for _,key in ipairs({'paths','/api/session/{sessionID}/prompt','post','requestBody',
    'content','application/json','schema','properties','delivery'}) do
    delivery=delivery[key]
    if type(delivery)~='table' then return false end
  end
  local schemas=(api.components or {}).schemas or {}
  for _,option in ipairs(delivery.anyOf or {delivery}) do
    local ref=option['$ref']
    local schema=ref and schemas[ref:match('^#/components/schemas/(.+)$')] or option
    for _,mode in ipairs(schema.enum or {}) do
      if mode=='steer' then return true end
    end
  end
  return false
end

function operations.steer(req,run,json)
  local body=json.encode({text=req.text,delivery='steer'})
  local raw,err=run({'api','post',session(req.id)..'/prompt','--data',body})
  assert(raw,err)
  local item=json.decode(raw).data
  assert(item and item.type=='user' and item.sessionID==req.id and item.delivery=='steer'
    and type(item.id)=='string' and item.id~='','invalid steering receipt')
  return item.id
end

function operations.compact(req,run,json)
  local raw,err=run({'api','post',session(req.id)..'/compact','--data','{}'})
  assert(raw,err)
  local item=json.decode(raw).data
  assert(item and item.type=='compaction' and item.sessionID==req.id,'invalid compaction response')
  -- The inbox receipt precedes the actual compaction message. Both times
  -- come from the service, so a previous summary cannot satisfy this request.
  return item.time.created
end

function operations.stopCompact(req,run,json)
  local raw,err=run({'api','post',session(req.id)..'/interrupt?resume=false'})
  assert(raw,err)
  return json.decode(raw).interrupted==true
end

-- Connections are in resolver order: the first one is active. Only ask
-- for public integration metadata, never the stored credential values.
function operations.quota(req,run,json)
  local provider,model=req.model:match('^([^/]+)/(.+)$')
  local q={provider=provider or '',accounts={},meters={}}
  if not provider then q.note='Select a model to see its quota.'; return q end
  local integration
  for _,p in ipairs(get(run,json,'/api/provider')) do
    if p.id==provider then integration=p.integrationID; q.provider=p.name or provider; break end
  end
  if not integration then q.note='No account or quota reported for this provider.'; return q end
  local info=get(run,json,'/api/integration/'..escape(integration))
  local connections=info.connections or {}
  for i,c in ipairs(connections) do
    table.insert(q.accounts,{id=c.id,label=c.label or c.name,active=i==1,readOnly=c.type~='credential'})
  end
  local function meter(label,remaining,reset)
    table.insert(q.meters,{label=label,remaining=math.min(100,math.max(0,remaining)),resetsAt=reset})
  end
  if integration=='opencode' then
    local raw=run({'api','get','/api/experimental/usage/limits'})
    if not raw then q.note='Could not refresh workspace limits.'; return q end
    local limits=json.decode(raw).data or {}
    if provider=='opencode-go' and limits.go then
      for _,k in ipairs({'rolling','weekly','monthly'}) do
        local m=limits.go[k]
        if m then meter(k:gsub('^%l',string.upper),m.limited and 0 or 100-m.percent,m.resetsAt) end
      end
    end
    for _,b in ipairs(limits.budgets or {}) do
      local spent
      if b.coverage=='all' and provider~='opencode-go' then spent=b.spent
      else
        for _,m in ipairs(b.models or {}) do
          if m.providerID==provider and m.modelID==model then spent=b.per=='model' and (m.spent or 0) or b.spent end
        end
      end
      if spent then
        meter(b.shared and 'Shared budget' or b.per=='model' and 'Model budget' or 'Workspace budget',
          b.limit>0 and 100*(1-spent/b.limit) or 0,b.resetsAt)
      end
    end
  elseif integration=='openai' and #connections>0 then
    q.usageURL='https://chatgpt.com/codex/settings/usage'
    local raw=run({'api','post','/api/rpc/ravin-quota/read','--data','{"input":{}}'})
    local output=raw and json.decode(raw).output
    if not output then q.note='ChatGPT limits require the Ravin quota plugin in OpenCode.'
    else
      local byID={}
      for _,result in ipairs(output.accounts or {output}) do
        if result.id then byID[result.id]=result end
      end
      for i,account in ipairs(q.accounts) do
        local result=byID[account.id]
        if result then
          account.note=result.note
          account.meters=result.meters
          if account.active then
            q.note=result.shared and 'For live limits, connect OpenAI with a legacy Codex sign-in in OpenCode.' or result.note
            for _,m in ipairs(result.meters or {}) do meter(m.label,m.remaining,m.resetsAt) end
          end
        elseif connections[i].method=='oauth' then
          account.note='Quota unavailable'
        else
          account.note='API key · No subscription quota'
        end
      end
    end
  end
  return q
end

-- ACP collapses provider.auth failures to -32000. Only inspect the latest
-- turn, and never pass raw authentication responses to the UI or hooks.
function operations.authFailure(req,run,json)
  local rows=get(run,json,session(req.id)..'/message?limit=8&order=desc')
  for _,m in ipairs(rows) do
    if ((m.time or {}).created or 0)<req.since or m.type=='user' then break end
    if m.type=='idle' then
      local err=m.error or {}
      if m.outcome~='failed' or err.type~='provider.auth' then break end
      if err.status==403 then
        if (err.message or ''):lower():find('country, region, or territory not supported',1,true) then
          return 'Provider refused this request (HTTP 403): Country, region, or territory not supported.'
        end
        return 'Provider denied access (HTTP 403). Check account and model access in OpenCode.'
      end
      if err.status==401 then return 'Provider rejected authentication (HTTP 401). Check your sign-in in OpenCode.' end
      break
    end
  end
  return ''
end

function operations.activateAccount(req,run,json)
  local provider=req.model:match('^([^/]+)/')
  local integration
  for _,p in ipairs(get(run,json,'/api/provider')) do
    if p.id==provider then integration=p.integrationID; break end
  end
  assert(integration,'Cannot identify the current model provider. Refresh quota and try again.')
  local raw,err=run({'api','post','/api/credential/'..escape(req.id)..'/activate'})
  assert(raw,err)
  -- Activation returns 204. Check the effective connection, not just the exit code.
  local info=get(run,json,'/api/integration/'..escape(integration))
  local active=(info.connections or {})[1]
  assert(active and active.type=='credential' and active.id==req.id,
    'OpenCode did not select this account. Check the active connection in OpenCode.')
  return true
end
function operations.renameAccount(req,run,json)
  local raw,err=run({'api','patch','/api/credential/'..escape(req.id),'--data',json.encode({label=req.label})})
  assert(raw,err)
  return true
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
  local default
  local rawDefault=run({'api','get','/api/model/default'})
  if rawDefault then
    local ok,result=pcall(json.decode,rawDefault)
    if ok and type(result)=='table' then default=modelID(result.data) end
  end
  local raw=run({'api','get','/api/model'})
  if raw then
    local ok,catalog=pcall(json.decode,raw)
    if ok and type(catalog)=='table' and type(catalog.data)=='table' then
      for _,m in ipairs(catalog.data) do
        local id=modelID(m)
        if m.enabled and id then
          local effort,seen={},{}
          for _,v in ipairs(m.variants or {}) do
            if v.id and not seen[v.id] then
              seen[v.id]=true
              table.insert(effort,{value=v.id,name=v.id})
            end
          end
          -- ACP uses "default" to clear a variant override.
          if #effort>0 and not seen.default then table.insert(effort,{value='default',name='Default'}) end
          table.insert(models,{value=id,name=m.name and m.name~='' and m.name or m.id,
            contextWindow=(m.limit or {}).context,default=id==default,effort=effort})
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
-- Compaction input is the old transcript, not the new context. Until the
-- next generation, use the summary output as an estimate, never the old turn.
local function compactUsage(m)
  local n=(m.tokens or {}).output or 0
  if n==0 then n=math.ceil(#(m.summary or '')/4) end
  return {used=n,reported=n>0,estimated=true}
end
-- Weight by input tokens, not by the number of replies. Never treat an
-- absent cache counter as a reported miss.
local function recentCache(usage,messages)
  if not usage then return end
  local hits,total=0,0
  for i=1,math.min(12,#messages) do
    local m=messages[i]
    local t=m.type=='assistant' and m.tokens
    if t and t.cache and t.cache.read and t.input then
      hits=hits+t.cache.read
      total=total+t.input+t.cache.read+(t.cache.write or 0)
    end
  end
  usage.cacheRead,usage.cacheInput=hits,total
  return usage
end
function operations.usage(req,run,json)
  local base=session(req.id)..'/message?'
  local messages=get(run,json,base..'order=desc&limit=12')
  local seenAssistant=false
  for _,m in ipairs(messages) do
    if m.type=='compaction' and m.status=='completed' then return recentCache(compactUsage(m),messages) end
    local u=m.type=='assistant' and generation(m)
    if u then
      if seenAssistant then u.generation=nil end
      return recentCache(u,messages)
    end
    if m.type=='assistant' then seenAssistant=true end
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
  local events,usage,pending={},nil,nil
  -- Cursor order is descending; present each page oldest first.
  for i=#messages,1,-1 do
    local m=messages[i]
    local function emit(role,text,call)
      if call or role=='Compaction' or (text and text~='') then
        table.insert(events,{messageID=m.id,nextID=(messages[i-1] or {}).id,
          millis=(m.time or {}).created,role=role,text=text,tool=call})
      end
    end
    if m.type=='user' then
      emit('You',m.text)
      pending=m.text and m.text~='' and events[#events] or nil
    elseif m.type=='idle' then
      if pending and m.outcome=='failed' then pending.failedPrompt=true end
      pending=nil
    elseif m.type=='compaction' then
      emit('Compaction',m.status=='failed' and (m.error or {}).message or m.summary or '')
      events[#events].compaction=m.status
      if m.status=='completed' then usage=compactUsage(m) end
    elseif m.type=='assistant' then
      local current=generation(m)
      usage=current or usage
      local lastText
      for _,part in ipairs(m.content or {}) do
        if part.type=='text' and part.text and part.text~='' then
          emit('Agent',part.text)
          pending=nil
          lastText=events[#events]
        elseif part.type=='reasoning' then emit('Thought',part.text)
        elseif part.type=='tool' then emit('Tool',part.name,tool(part)) end
      end
      if lastText and current then lastText.generation=current.generation end
    end
  end
  return {events=events,older=older,usage=recentCache(usage,messages)}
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
      -- A rejected prompt may exist only in Ravin. Never search past a
      -- different last prompt and rewind an older occurrence of the text.
      if req.failed and req.skip==0 and m.type=='user' then
        if (m.time or {}).created and m.time.created<req.sentAt then return nil end
        assert(matches(m),'Chat changed. Refresh before retrying.')
      end
      if matches(m) then
        if req.skip==0 then
          if req.edit then return assert(m.id) end
          return newer
        end
        req.skip=req.skip-1
      end
      newer=assert(m.id)
    end
    if cursor=='' and req.failed and req.skip==0 then return nil end
    assert(cursor~='' and not seen[cursor],'Selected message not found. Refresh this chat and try again.')
    seen[cursor]=true
    query='cursor='..escape(cursor)
  end
end
function operations.revertMessage(req,run,json)
  assert(req.role=='You' and req.edit,'expected a user prompt')
  local id=boundary(req,run,json)
  if not id then return true end
  local path=session(req.id)..'/revert'
  local info=get(run,json,session(req.id))
  assert(not info.revert,'This chat already has a pending undo. Resolve it in OpenCode first.')
  local raw,err=run({'api','post',path..'/stage','--data',json.encode({messageID=id,files=false})})
  assert(raw,err)
  local staged=json.decode(raw).data
  assert(staged and staged.messageID==id,'Unexpected undo boundary. Check the chat in OpenCode.')
  local committed,problem=run({'api','post',path..'/commit'})
  if not committed then
    local current=get(run,json,session(req.id))
    if current.revert and current.revert.messageID==id then run({'api','delete',path}) end
    error(problem)
  end
  return true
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
  roles={mode='mode',model='model',thought_level='effort',effort='effort',permission='permissions',permissions='permissions'},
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
