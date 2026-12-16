local v,ui=ravin,ravin.ui
local name='ravin.terminal'
local function header(ctx)
  local project=ctx.cwd:match('([^/]+)$') or ctx.cwd
  local theme=ctx.options.terminalTheme
  local nextTheme=({Auto='Midnight',Midnight='Paper',Paper='Auto'})[theme] or 'Auto'
  return ui.group({
    ui.style(ui.text(project),{grow=1,size=12.5,single=true,tooltip='Terminal · '..ctx.cwd}),
    ui.iconButton(({Auto='palette',Midnight='moon',Paper='sun'})[theme] or 'palette',
      'Terminal theme: '..theme..' · Switch to '..nextTheme,function()
        return v.action('option',{name='terminalTheme',value=nextTheme})
      end)
  })
end
v.dock(name,{title='Terminal',icon='terminal',header=header,render=function(ctx)
  return ui.style(ui.native('terminal'),{text=ctx.options.terminalTheme})
end})
local function toggle()
  local docks=v.toolContext().docks
  if docks.left==name then return v.showDock('','left') end
  if docks.right==name then return v.showDock('','right') end
  return v.showDock(name)
end
v.place{at='toolbar.files',before=function(ctx)
  local open=ctx.docks.left==name or ctx.docks.right==name
  return ui.style(ui.iconButton('terminal',(open and 'Hide' or 'Open')..' terminal  ⌃`',toggle),
    {checked=open,width=27,size=16})
end}
v.command('Toggle terminal',toggle)
v.shortcut('ctrl+`','Toggle terminal')
