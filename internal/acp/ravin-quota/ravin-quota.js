// Resolve only OpenCode's ChatGPT connections. Credentials stay inside OpenCode.
export default {
  id: "ravin-quota",
  async setup(ctx) {
    const account = {
      type: "object",
      properties: {
        id: { type: "string" },
        note: { type: "string" },
        shared: { type: "boolean" },
        meters: {
          type: "array",
          items: {
            type: "object",
            properties: {
              label: { type: "string" },
              remaining: { type: "number" },
              resetsAt: { type: "number" },
            },
            required: ["label", "remaining"],
            additionalProperties: false,
          },
        },
      },
      required: ["id", "meters"],
      additionalProperties: false,
    }
    const rpc = {
      id: "ravin-quota",
      events: {},
      methods: {
        read: {
          errors: {},
          input: { type: "object", properties: {}, additionalProperties: false },
          output: {
            type: "object",
            properties: { accounts: { type: "array", items: account } },
            required: ["accounts"],
            additionalProperties: false,
          },
        },
      },
    }
    async function usage(connection) {
      const id = connection.id
      const meters = []
      try {
        const auth = await ctx.integration.connection.resolve(connection)
        if (auth?.type !== "oauth" || !auth.access || auth.expires <= Date.now()) {
          return { id, meters, note: "Refresh sign-in in OpenCode." }
        }
        // Direct sharing tokens are scoped to the public API, not Codex usage.
        if (auth.methodID === "chatgpt-token-sharing" || auth.metadata?.scopes?.includes("chatgpt.tokens.use.direct")) {
          return { id, meters, shared: true, note: "ChatGPT sharing · No quota API" }
        }
        const headers = { Authorization: `Bearer ${auth.access}`, Accept: "application/json", originator: "opencode" }
        if (auth.metadata?.accountID) headers["ChatGPT-Account-ID"] = auth.metadata.accountID
        const response = await fetch("https://chatgpt.com/backend-api/wham/usage", {
          headers,
          redirect: "error",
          signal: AbortSignal.timeout(8000),
        })
        if (response.status === 401) return { id, meters, note: "Refresh Codex sign-in in OpenCode." }
        if (!response.ok) return { id, meters, note: `Usage unavailable (${response.status}).` }
        const { rate_limit } = await response.json()
        for (const key of ["primary_window", "secondary_window"]) {
          const window = rate_limit?.[key]
          if (!Number.isFinite(window?.used_percent)) continue
          const hours = window.limit_window_seconds / 3600
          const label = hours === 168 ? "Weekly" : hours > 0 ? `${hours} hours` : key === "primary_window" ? "Session" : "Extended"
          const meter = { label, remaining: Math.min(100, Math.max(0, 100 - window.used_percent)) }
          if (window.reset_at > 0) meter.resetsAt = window.reset_at * 1000
          meters.push(meter)
        }
        return { id, meters }
      } catch {
        return { id, meters, note: "Could not reach ChatGPT usage." }
      }
    }
    await ctx.rpc.register(rpc, {
      async read() {
        const result = await ctx.integration.list()
        const info = (result.data ?? result).find(item => item.id === "openai")
        const connections = (info?.connections ?? []).filter(c => c.type === "credential" && c.method === "oauth")
        return { accounts: await Promise.all(connections.map(usage)) }
      },
    })
  },
}
