local ui=ravin.ui
local native=ui.native
ravin.component('sidebar',function(ctx)
  if ctx.preferences then return ui.group({native('settings'),native('account')}) end
  return ui.group({
    native('new'), native('search'), native('pullRequests'),
    native('pages'), native('extensions'), native('sessions'),
    native('source'), native('account')
  })
end)
