// Executed only by Pi-Bolt, inside its existing ACP process. No frontend runtime.
import { createReadStream } from "node:fs";
import { createInterface } from "node:readline";
import * as sdk from "@earendil-works/pi-coding-agent";
import * as componentsUI from "@earendil-works/pi-tui";

// The public extension context doesn't expose sibling registrations. Associate
// each ACP UI host with its exact runner, without reloading package factories.
const runnerKey = Symbol.for("ravin.pi.runners");
const runners = globalThis[runnerKey] ??= new WeakMap();
const proto = sdk.ExtensionRunner?.prototype;
if (proto?.getShortcuts && proto.setUIContext && !proto[runnerKey] && Object.isExtensible(proto)) {
  const bind = proto.setUIContext;
  proto.setUIContext = function (...args) {
    const result = bind.apply(this, args);
    if (args[0]) runners.set(this.createContext().ui, this);
    return result;
  };
  Object.defineProperty(proto, runnerKey, { value: true });
}

// One input reader per ACP process, even if Pi reloads the extension module.
const bus = Symbol.for("ravin.pi.input");
if (!globalThis[bus]) {
  const targets = globalThis[bus] = new Map();
  const input = createReadStream("", { fd: 3, autoClose: false });
  const lines = createInterface({ input });
  lines.on("error", () => targets.clear());
  lines.on("line", line => {
    try {
      const [session, token, key] = JSON.parse(line);
      targets.get(session)?.(token, key);
    } catch {}
  });
}
// Optional pi-mcp-adapter capability. Only export presentation fields, never
// configuration or credentials. Older/incompatible panels keep normal rendering.
function serverPanel(view) {
  try {
    const s = view?.getViewState?.();
    if (!Array.isArray(s?.servers) || !Array.isArray(s.visibleItems) || typeof s.confirmingDiscard !== 'boolean') return;
    const rows = s.visibleItems.map(({serverIndex, toolIndex}) => {
      const server = s.servers[serverIndex];
      const tool = server.tools[toolIndex];
      return tool ? {server: server.name, tool: tool.name, direct: tool.isDirect, detail: tool.description.slice(0, 180)} :
        {server: server.name, status: server.connectionStatus, disabled: server.disabled,
         expanded: server.expanded, cached: server.hasCachedData, count: server.tools.length,
         directCount: server.directCount, detail: server.failureMessage || server.ignoredSettings || server.summary};
    });
    const panel = { rows, dirty: s.dirty, discard: s.confirmingDiscard, authOnly: s.authOnly,
      canImport: s.canImportPiSignIns, info: s.noticeLines.join('\n'), notice: [s.importNotice, s.authNotice].filter(Boolean).join('\n') };
    if (Buffer.byteLength(JSON.stringify(panel)) < 48000) return panel;
  } catch {}
}

export default function (pi) {
  const sessions = new Map();
  pi.on("session_start", (_, ctx) => {
    const session = ctx.sessionManager.getSessionId();
    const ui = ctx.ui;
    if (!session || !ui || !Object.isExtensible(ui)) return;
    const emit = (kind, key = "", value = "", token = "", servers?) => {
      if (typeof key !== "string" || typeof value !== "string") return;
      const data = { session, kind, token, key: key.slice(0, 120), text: value.slice(0, 8192), servers };
      process.stderr.write("\nRAVIN_PI_UI " + JSON.stringify(data) + "\n");
    };
    sessions.get(session)?.close();
    const components = new Map(), statuses = new Map(), listeners = new Set();
    const bindings = componentsUI.getKeybindings?.() ?? { matches: (key, action) => ({
      "tui.select.up": "\x1b[A", "tui.select.down": "\x1b[B", "tui.select.confirm": "\r",
      "tui.select.cancel": "\x1b", "tui.input.submit": "\r", "app.interrupt": "\x1b"
    })[action] === key };
    const footer = {
      getExtensionStatuses: () => new Map(statuses), getGitBranch: () => null,
      getAvailableProviderCount: () => ctx.modelRegistry.getAvailable().length,
      onBranchChange: () => () => {}
    };
    let width = 72;
    function mount(kind, key, factory, resolve?, options?) {
      const id = kind + ":" + key;
      components.get(id)?.done();
      if (!factory) return;
      const token = crypto.randomUUID();
      let component, previous, timer;
      const surface = { columns: width, rows: 20, write() {}, hideCursor() {}, showCursor() {},
        clearLine() {}, clearScreen() {}, clearFromCursor() {}, moveBy() {}, setTitle() {},
        start() {}, stop() {}, drainInput: async () => {} };
      // Use the same focus stack, layout and overlay compositor as Pi. Never
      // start the TUI's stdio loop; MyGo owns display, focus and input.
      // Pi-Bolt 1.6 exports Container but not the standalone TUI constructor.
      const tui = new componentsUI.Container();
      const overlays = [], inputs = new Set();
      tui.terminal = surface;
      tui.setFocus = target => {
        if (tui.focusedComponent) tui.focusedComponent.focused = false;
        tui.focusedComponent = target;
        if (target) target.focused = true;
      };
      tui.addInputListener = fn => { inputs.add(fn); return () => inputs.delete(fn); };
      tui.hasOverlay = () => overlays.some(entry => !entry.hidden);
      const focusTop = () => {
        tui.setFocus(overlays.findLast(entry => !entry.hidden)?.view ?? component);
        requestRender();
      };
      tui.showOverlay = (view, opts) => {
        const entry = { view, opts, hidden: false };
        overlays.push(entry);
        focusTop();
        return {
          hide() { const i = overlays.indexOf(entry); if (i >= 0) overlays.splice(i, 1); focusTop(); },
          setHidden(hidden) { entry.hidden = hidden; focusTop(); },
          isHidden: () => entry.hidden,
          focus: () => tui.setFocus(view), unfocus: () => tui.setFocus(component),
          isFocused: () => tui.focusedComponent === view
        };
      };
      tui.hideOverlay = () => { overlays.pop(); focusTop(); };
      tui.requestRender = requestRender;
      tui.requestRenderWithin = requestRender;
      function done(value?) {
        if (components.get(id)?.token !== token) return;
        components.delete(id);
        clearTimeout(timer);
        options?.signal?.removeEventListener("abort", cancel);
        try { component?.dispose?.(); } catch {}
        emit(kind, key);
        resolve?.(value);
      }
      function cancel() { done(); }
      function fail() {
        done();
        emit("status", key, "Could not display this component. Check the extension version.");
      }
      function draw() {
        timer = undefined;
        if (!component || components.get(id)?.token !== token) return;
        try {
          const overlay = overlays.findLast(entry => !entry.hidden);
          const panel = resolve && !overlay && serverPanel(component);
          if (panel) {
            const signature = JSON.stringify(panel);
            if (previous !== signature) emit(kind, key, 'MCP servers', token, panel);
            previous = signature;
            return;
          }
          const lines = (overlay?.view ?? tui).render(surface.columns);
          const text = lines.slice(0, 100).join("\n") || (resolve ? "Waiting for input…" : "");
          if (previous !== text) emit(kind, key, text, resolve ? token : "");
          previous = text;
        } catch { fail(); }
      }
      function requestRender() { if (!timer && components.has(id)) timer = setTimeout(draw, 40); }
      async function input(data) {
        if (data === "") return done();
        try {
          if (data.startsWith('\0mcp:')) {
            const panel = serverPanel(component);
            if (!panel || tui.focusedComponent !== component) return;
            const [index, server, tool, action] = JSON.parse(data.slice(5));
            const row = panel.rows[index];
            // Reject stale clicks after a refresh or expansion changed the list.
            if (!row || row.server !== server || (row.tool ?? '') !== tool || panel.discard) return;
            if (!['\r',' ', '\x01','\x04','\x12'].includes(action)) return;
            component.cursorIndex = index;
            data = action;
          }
          for (const fn of [...listeners, ...inputs]) {
            const change = fn(data);
            if (change?.consume) return requestRender();
            data = change?.data ?? data;
          }
          await (tui.focusedComponent ?? component)?.handleInput?.(data);
          requestRender();
        } catch { fail(); }
      }
      function resize(columns) {
        if (surface.columns === columns) return;
        surface.columns = columns;
        try { tui.invalidate(); } catch {}
        requestRender();
      }
      components.set(id, { token, done, input, requestRender, resize });
      if (options?.signal?.aborted) return done();
      options?.signal?.addEventListener("abort", cancel, { once: true });
      try {
        const result = factory(tui, ui.theme, resolve ? bindings : footer, done);
        Promise.resolve(result).then(value => {
          if (components.get(id)?.token !== token) { value?.dispose?.(); return; }
          component = value;
          if (!component?.render) return fail();
          tui.addChild(component);
          if (resolve && !tui.hasOverlay?.()) tui.setFocus(component);
          requestRender();
        }).catch(fail);
      } catch { fail(); }
    }
    const runner = runners.get(ui);
    // Some packages check ctx.mode before using ui.custom. Only advertise the
    // component host on extension contexts for this runner, not ACP itself.
    for (const method of ["createContext", "createCommandContext"]) {
      if (!runner || typeof runner[method] !== "function" || Object.hasOwn(runner, method)) continue;
      const create = runner[method];
      runner[method] = function (...args) {
        const context = create.apply(this, args);
        if (runners.get(context.ui) === this && (context.mode === "acp" || context.mode === "rpc")) {
          return Object.defineProperties({}, {...Object.getOwnPropertyDescriptors(context), mode: { value: "tui", enumerable: true }});
        }
        return context;
      };
    }
    const shortcutToken = crypto.randomUUID();
    let shortcuts = new Map();
    const pending = new Set();
    async function invoke(key) {
      const binding = shortcuts.get(key);
      if (!binding || pending.has(key)) return;
      pending.add(key);
      try {
        const current = runner.createContext();
        if (current.ui !== ui || current.sessionManager.getSessionId() !== session) return;
        await binding.handler(current);
      } catch (error) {
        emit("status", key, String(error));
      } finally { pending.delete(key); }
    }
    const route = (token, key) => {
      const dialog = components.get("custom:Extension dialog");
      if (token === "resize" && /^\d{2,3}$/.test(key)) {
        width = Math.min(160, Math.max(24, Number(key)));
        for (const entry of components.values()) entry.resize(width);
        return;
      }
      if (dialog) {
        if (token === dialog.token) void dialog.input(key);
      } else if (token === shortcutToken) void invoke(key);
    };
    globalThis[bus].set(session, route);
    const state = { close() {
      if (globalThis[bus].get(session) === route) globalThis[bus].delete(session);
      for (const entry of components.values()) entry.done();
      listeners.clear();
      emit("reset");
    }};
    sessions.set(session, state);
    ui.onTerminalInput = fn => { listeners.add(fn); return () => listeners.delete(fn); };
    emit("reset");
    try {
      if (runner) shortcuts = runner.getShortcuts({});
      for (const [key, shortcut] of shortcuts) {
        emit("keys", key, shortcut.description || key, shortcutToken);
      }
    } catch { emit("status", "Shortcuts", "Shortcut discovery unavailable in this Pi version."); }
    // Pi's ACP UI host has no renderer for these methods. Leave all dialogs,
    // command dispatch, tool execution and permission handling with Pi.
    const capture = (name, send) => {
      const original = ui[name];
      ui[name] = (...args) => {
        if (sessions.get(session) === state) send(...args);
        return original?.apply(ui, args);
      };
    };
    capture("setStatus", (key, text) => {
      if (text) statuses.set(key, text); else statuses.delete(key);
      emit("status", key, text ?? "");
      components.get("footer:Footer")?.requestRender();
    });
    ui.setWidget = (key, lines) => {
      mount("widget", key, typeof lines === "function" ? lines : undefined);
      if (typeof lines !== "function") emit("widget", key, Array.isArray(lines) ? lines.slice(0, 100).join("\n") : "");
    };
    ui.setFooter = factory => mount("footer", "Footer", factory);
    ui.setHeader = factory => mount("widget", "Header", factory);
    ui.custom = (factory, options) => new Promise(resolve => mount("custom", "Extension dialog", factory, resolve, options));
    capture("setEditorText", text => emit("draft", "Suggested draft", text));
    capture("setWorkingMessage", text => emit("status", "Working", text ?? ""));
    capture("setTitle", text => emit("status", "Title", text ?? ""));
  });
  pi.on("session_shutdown", (_, ctx) => {
    const session = ctx.sessionManager.getSessionId();
    sessions.get(session)?.close();
    sessions.delete(session);
  });
}
