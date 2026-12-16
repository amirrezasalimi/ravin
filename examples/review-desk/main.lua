local v,ui=ravin,ravin.ui
local enabled=v.preference('concise',{default=false})
local elapsed=v.state(0)
local clock=v.computed(function()
  local s=elapsed.get()
  return string.format('%02d:%02d',math.floor(s/60),s%60)
end,elapsed)
v.interval(1000,function() elapsed.set(elapsed.get()+1) end)
v.trigger('change:tab',{when=function(e) return e.value~=e.old end},function() elapsed.set(0) end)
v.use('prompt',function(text,next)
  if enabled.get() then text=text..'\nKeep the review concise.' end
  return next(text)
end)
v.panel('header',function(ctx)
  if ctx.width>850 then return ui.row({ui.icon('clock-circle'),ui.text(clock.get())}) end
end)
v.place{at='sessionRow',after=function(ctx)
  if ctx.active then return ui.badge('Open') end
end}
v.menu('message','Quote in draft',function(ctx,draft)
  return draft..'\n> '..ctx.text:gsub('\n','\n> ')..'\n'
end)
v.code('review',function(ctx)
  if not ctx.open then return ui.card({ui.heading('Review'),ui.text(ctx.text)}) end
end)
local function desk(ctx)
  return ui.card({
    ui.row({ui.icon('checklist'),ui.heading('Review desk'),ui.spacer(),ui.badge(clock.get())}),
    ui.text(ctx.cwd),
    ui.toggle('Concise reviews',enabled.get(),enabled.update),
    ui.row({
      ui.button('Reset timer',function() elapsed.set(0);return v.notice('Timer reset') end),
      ui.button('Open panel',function() return v.showDock('review-desk.panel') end),
      ui.button('Open tabs',function() return v.showDock('review-desk.tabs','left') end)
    }),
    ui.markdown('```review\nCheck the diff before publishing.\n```'),
    v.slot('review-desk.footer',ctx)
  })
end
v.tab('review-desk.tab',{title='Review desk',icon='checklist',render=desk})
v.dock('review-desk.panel',{title='Review panel',icon='side-chat',render=desk})
v.dock('review-desk.tabs',{title='Open tabs',icon='split-columns',render=function(ctx)
  return ui.list(#ctx.tabs,function(i)
    local tab=ctx.tabs[i]
    local title=tab.kind~='' and tab.kind or 'Chat '..i
    return ui.style(ui.button(title,function() return v.action('activateTab',{key=tab.key}) end),
      {key=tostring(tab.key),tooltip=tab.cwd,full=true})
  end)
end})
v.command('Open review',function() return v.openTab('review-desk.tab') end)
v.shortcut('cmd+shift+j','Open review')
v.tool('status',{
  description='Read the review timer and panel state.',
  run=function(ctx)
    return {seconds=elapsed.get(),right=ctx.docks.right,left=ctx.docks.left}
  end
})
v.tool('show',{
  description='Show the review panel on the left or right.',
  input={side='string'},
  run=function(ctx,args)
    assert(args.side=='left' or args.side=='right','Expected left or right')
    return {side=args.side},v.showDock('review-desk.panel',args.side)
  end
})
