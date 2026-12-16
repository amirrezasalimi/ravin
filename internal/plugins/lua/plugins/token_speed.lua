local ui=ravin.ui

ravin.place{at='messageActions.time',after=function(ctx)
  local g=ctx.generation
  if ctx.role~='Agent' or not g or g.elapsedMs<=0 then return end
  local estimated=g.outputTokens<=0
  local tokens=estimated and math.ceil(#ctx.text/4) or g.outputTokens
  if tokens<=0 then return end
  local seconds=g.elapsedMs/1000
  local label=string.format('%.1f tok/s',tokens/seconds)
  local detail=estimated and 'estimated from reply size' or 'reported output tokens'
  local timing=g.turn and 'full turn' or 'generation including startup'
  return ui.style(ui.text(estimated and '~'..label or label),{
    size=11,color='muted',single=true,
    tooltip=string.format('%d tokens in %.2f s · %s · %s',tokens,seconds,detail,timing)
  })
end}
