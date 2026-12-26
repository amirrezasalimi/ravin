package desktop

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
	"ravin/internal/background"
)

func (a *app) disconnected() bool {
	h, ok := a.h.(interface{ Disconnected() bool })
	return ok && h.Disconnected()
}

func (a *app) reconnect() {
	if a.busy || len(a.activeTurns) != 0 || a.resuming != nil || a.loading != nil {
		return
	}
	if a.disconnected() {
		go a.h.Close()
		for i := range a.tabs {
			t := &a.tabs[i]
			if t.kind == "" && t.id != "" {
				t.cold = true
				if t.pages != nil {
					t.pages.ready = false
					t.pages.queued = ""
				}
			}
		}
	}
	a.connect(a.key)
}

func (a *app) connect(key string) {
	a.providerOpen = false
	if a.busy || len(a.activeTurns) != 0 {
		return
	}
	spec, ok := acp.Providers[key]
	if !ok {
		return
	}
	next := a.connections[key]
	if next == nil {
		next = &connection{key: key, name: spec.Name, cwd: a.launchDir, models: make(map[string][]acp.Choice)}
		a.restoreWorkspace(next)
	}
	a.preloadModels(next, next.cwd)
	if a.bridge != nil {
		if exe, err := os.Executable(); err == nil {
			spec.MCPServers = append(slices.Clone(spec.MCPServers), acp.MCPServer{Name: "ravin", Command: exe, Args: []string{"-mcp", a.bridge.Socket}, Env: []acp.EnvVar{}})
		}
	}
	h, caps := next.h, next.caps
	if next == a.connection && a.disconnected() {
		h = nil
	}
	a.task(func() error {
		var err error
		if h == nil {
			if spec.InstallQuota != nil {
				if installErr := spec.InstallQuota(); installErr != nil {
					a.update(func() { a.notice, a.noticeUntil = "Quota plugin: "+installErr.Error(), time.Now().Add(6*time.Second) })
				}
			}
			h, err = spec.Connect(a.ctx, next.cwd, func(e acp.Event) {
				a.update(func() {
					if a.connection == next {
						a.receive(e)
					} else if e.Extension != nil {
						next.extensionUpdate(e.SessionID, *e.Extension)
					}
				})
			})
			if err != nil {
				return err
			}
			caps = h.Capabilities()
			go func() { <-a.ctx.Done(); h.Close() }()
		}
		var rows []acp.Session
		listStarted := time.Now()
		if caps.List {
			rows, err = h.List(next.scope)
		}
		a.update(func() {
			if a.ctx.Err() != nil {
				return // The window can close while the initial list is in flight.
			}
			next.h, next.caps = h, caps
			a.connections[key] = next
			if a.connection != next {
				if a.h == nil && a.draft != "" {
					next.draft = a.draft
				}
				a.connection = next
				a.picker, a.filter, a.page = "", "", ""
				a.changeDirectory(next.cwd)
				a.initWorkspace()
				a.reveal = true
				a.workspaceDirty = true
				a.hook("session", next.sid)
			}
			if err == nil {
				a.installList(rows, listStarted)
			}
			a.warmTab()
		})
		return err
	})
}

func (a *app) resourcesChanged(key, dir string, project bool) {
	conn := a.connections[key]
	if conn == nil || conn.h == nil {
		return
	}
	if conn.pendingReload == nil {
		conn.pendingReload = map[string]bool{}
	}
	for _, t := range conn.tabs {
		if t.kind == "" && (!project || t.dir == dir) {
			conn.pendingReload[t.id] = true
		}
	}
}

func (a *app) reloadWhenIdle() {
	if !a.pendingReload[a.sid] || a.h == nil || a.busy || a.turn != nil || len(a.activeTurns) != 0 || a.resuming != nil || a.loading != nil || len(a.permissions) > 0 || a.presentation.Queue.Editing || a.tabs[a.current].cold {
		return
	}
	spec := acp.Providers[a.key]
	id := a.sid
	if spec.Reload != nil {
		for _, tab := range a.tabs {
			if tab.dir == a.cwd {
				delete(a.pendingReload, tab.id)
			}
		}
		delete(a.pendingReload, id)
		a.runHarnessReload(false)
		return
	}
	delete(a.pendingReload, id)
	if id == "" || spec.ReloadCommand == "" {
		return
	}
	h, ok := a.h.(interface{ ReloadSession(string, string) error })
	if !ok || !slices.ContainsFunc(a.commands[id], func(cmd acp.Command) bool { return cmd.Name == spec.ReloadCommand }) {
		a.notice, a.noticeUntil = "Settings saved. Start a new session to apply changes.", time.Now().Add(5*time.Second)
		return
	}
	a.taskThen(func() error { return h.ReloadSession(id, spec.ReloadCommand) }, func() { a.notice, a.noticeUntil = a.name+" configuration reloaded", time.Now().Add(3*time.Second) })
}

func (a *app) reloadHarness() { a.runHarnessReload(true) }

func (a *app) runHarnessReload(manual bool) {
	conn, dir, id := a.connection, a.cwd, a.sid
	spec := acp.Providers[conn.key]
	if spec.Reload == nil || conn.h == nil || a.busy || len(a.activeTurns) != 0 || a.resuming != nil || a.loading != nil || len(a.permissions) > 0 || a.presentation.Queue.Editing {
		a.notice, a.noticeUntil = "Wait for the agent to be idle before reloading", time.Now().Add(4*time.Second)
		return
	}
	want := a.tabs[a.current].choice
	if manual {
		a.draft = ""
		a.focusPrompt = true
	}
	a.taskThen(func() error {
		return spec.Reload(a.ctx, dir)
	}, func() {
		conn.models = make(map[string][]acp.Choice)
		a.preloadModels(conn, dir)
		conn.commands = nil
		// Rebind background sessions lazily, using their own project and choices.
		for i := range conn.tabs {
			t := &conn.tabs[i]
			if i == conn.current || t.id == "" || t.kind != "" {
				continue
			}
			if conn.caps.Load || conn.caps.Resume && spec.History != nil {
				t.cold = true
				if t.pages != nil {
					t.pages.ready = false
				}
			}
		}
		finish := func(err error) {
			a.busy = false
			if err != nil {
				a.problem = "Configuration reloaded; " + err.Error()
				return
			}
			a.notice, a.noticeUntil = conn.name+" configuration reloaded", time.Now().Add(3*time.Second)
		}
		if id == "" || !conn.caps.Resume && !conn.caps.Load {
			finish(nil)
			return
		}
		// Resume publishes new selectors and slash commands without replaying
		// the conversation. Load-only providers can discard the replay here.
		a.taskThen(func() error {
			if conn.caps.Resume {
				return conn.h.Resume(id, dir)
			}
			_, err := conn.h.Load(id, dir)
			return err
		}, func() {
			a.busy = true
			a.applySelection(conn, id, want, finish)
		})
	})
}

func (a *app) preloadModels(conn *connection, dir string) {
	discover := acp.Providers[conn.key].Models
	if _, started := conn.models[dir]; started || discover == nil {
		return
	}
	cache := conn.models
	cache[dir] = nil
	go func() {
		models, err := discover(a.ctx, dir)
		a.update(func() {
			if err != nil || len(models) == 0 {
				delete(cache, dir)
				return
			}
			cache[dir] = models
		})
	}()
}

func (a *app) chooseFolder() {
	dir := a.cwd
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Open project", Directory: true, DefaultPath: dir})
		a.update(func() {
			if err != nil {
				a.problem = err.Error()
			} else if len(paths) > 0 {
				a.selectScope(paths[0])
			}
		})
	}()
}

// A title can arrive before the first chunk, or after the final session/list.
func (a *app) updateSessionInfo(info acp.Session) {
	id := info.SessionID
	if id == "" || !a.caps.List {
		return
	}
	if a.index == nil {
		a.index = make(map[string]acp.Session)
	}
	row := a.index[id]
	if info.Title != "" {
		row.Title = info.Title
	}
	if info.UpdatedAt != "" {
		row.UpdatedAt = info.UpdatedAt
	}
	a.index[id] = row
	for i := range a.sessions {
		if a.sessions[i].SessionID == id {
			a.sessions[i] = row
			a.sidebarRows = nil
			break
		}
	}
}

// A response can precede the agent's session/list index update. Keep only
// the confirmed IDs missing from that index, across project switches.
func (a *app) showNewSession(id, dir string) {
	row := a.index[id]
	if id == "" || row.SessionID != "" {
		return
	}
	row.SessionID, row.Cwd = id, dir
	if row.UpdatedAt == "" {
		row.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	if a.index == nil {
		a.index = make(map[string]acp.Session)
	}
	a.index[id] = row
	a.unlisted = append(a.unlisted, id)
	if a.scope != "" && a.scope != dir {
		return
	}
	a.sessions = append([]acp.Session{row}, a.sessions...)
	a.sidebarRows = nil
	if a.sid == id {
		a.sidebarReveal = id
	}
}

func (a *app) visibleSessions(rows []acp.Session) []acp.Session {
	var recent []acp.Session
	for _, id := range slices.Backward(a.unlisted) {
		if row := a.index[id]; a.scope == "" || row.Cwd == a.scope {
			recent = append(recent, row)
		}
	}
	if len(recent) == 0 {
		return rows
	}
	return append(recent, rows...)
}

// A slower, older request must not undo a newer list that confirmed a chat.
func (a *app) installList(rows []acp.Session, started time.Time) {
	if started.Before(a.lastList) {
		return
	}
	a.lastList = started
	a.sidebarRows = nil
	if a.index == nil {
		a.index = map[string]acp.Session{}
	}
	dirs := map[string]bool{a.launchDir: true, a.cwd: true, a.scope: true}
	for _, t := range a.tabs {
		dirs[t.dir] = true
	}
	if a.scope != "" {
		for _, d := range a.projects {
			dirs[d] = true
		}
	}
	for i, r := range rows {
		if len(a.unlisted) > 0 && slices.Contains(a.unlisted, r.SessionID) {
			a.unlisted = slices.DeleteFunc(a.unlisted, func(id string) bool { return id == r.SessionID })
			if r.Title == "" {
				r.Title = a.index[r.SessionID].Title
				rows[i] = r
			}
		}
		a.index[r.SessionID] = r
		dirs[r.Cwd] = true
	}
	a.sessions = a.visibleSessions(rows)
	a.projects = nil
	for d := range dirs {
		if filepath.IsAbs(d) {
			a.projects = append(a.projects, d)
		}
	}
	sort.Strings(a.projects)
}

func (a *app) changeDirectory(dir string) {
	a.cwd = dir
	a.preloadModels(a.connection, dir)
	if a.files && a.folder != dir {
		a.entries = nil
		a.files = false
		a.browse(dir)
	}
	a.ref = "No ref"
	if edit := acp.Providers[a.key].Edit; edit != nil {
		a.editor = edit(a.ctx, dir)
	}
	if _, err := a.lua.Run(`ravin.cwd=...;ravin.emit('project',...)`, "project", dir); err != nil {
		a.scriptError = err.Error()
	}
	go func() {
		b, err := background.Command("git", "-C", dir, "branch", "--show-current").Output()
		if err == nil && len(b) > 1 {
			a.update(func() {
				if a.cwd == dir {
					a.ref = strings.TrimSpace(string(b))
				}
			})
		}
	}()
}

func (a *app) selectScope(dir string) {
	a.projectOpen = false
	a.sourceOpen = false
	a.providerOpen = false
	a.projectQuery = ""
	if a.tabsLocked() || a.h == nil || !a.caps.List {
		return
	}
	// Navigation must not use taskThen: it clears the selected turn's permissions.
	a.scopeRequest++
	request, conn, h := a.scopeRequest, a.connection, a.h
	a.scope = dir
	a.archiveOpen, a.marked, a.renaming = false, nil, ""
	a.workspaceDirty = true
	a.filter, a.page, a.preferences = "", "", false
	a.sessions, a.sidebarRows = a.visibleSessions(nil), nil
	if dir != "" && dir != a.cwd {
		a.visit("")
	}
	go func() {
		started := time.Now()
		rows, err := h.List(dir)
		a.update(func() {
			if request != a.scopeRequest || conn != a.connection || a.scope != dir {
				return
			}
			if err != nil {
				a.notice, a.noticeUntil = err.Error(), time.Now().Add(5*time.Second)
				return
			}
			a.installList(rows, started)
		})
	}()
}

func (a *app) sourcePicker(c *ui.Context) {
	label := "All projects"
	if a.scope != "" {
		label = filepath.Base(a.scope)
	}
	trigger := ui.Row(c.Key("workspace")).FillWidth().Height(30).PaddingX(7).Gap(7).AlignItems(ui.Center).Radius(8).Focusable().Label("Switch workspace").Tooltip(a.name + " / " + label).Cursor(ui.CursorPointer).Disabled(a.tabsLocked())
	trigger.ContextMenu(func(m *ui.Menu) { a.pluginMenu(c, m, "project", props{"cwd": a.scope}) })
	if trigger.Clicked() {
		a.sourceOpen = !a.sourceOpen
		a.providerOpen, a.projectOpen, a.projectQuery = false, false, ""
	}
	if trigger.Hovered() || trigger.FocusVisible() || a.sourceOpen {
		trigger.Background(wash)
	}
	trigger.Children(func() {
		a.harnessIcon(c, 16, muted)
		ui.Text(c, a.name).FontSize(13).FontWeight(500).TextColor(ink).Shrink(0)
		ui.Text(c, "/").FontSize(13).TextColor(faint)
		ui.Text(c, label).FontSize(13).TextColor(muted).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		glyph(c, "alt-arrow-down").Size(12, 12).TextColor(muted)
	})
	ui.PopoverBase(c.Key("workspace-menu"), trigger, &a.sourceOpen, func(panel ui.Element) {
		a.pickerSurface(panel.MarginTop(6), 258)
		panel.Padding(5).Children(func() {
			completionHeading(c, "Workspace")
			section := func(title, value string, open *bool, enabled bool, draw func()) {
				r := ui.Row(c.Key(title)).FillWidth().Height(34).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label(title).Disabled(!enabled)
				if r.Clicked() {
					next := !*open
					a.providerOpen, a.projectOpen, a.projectQuery = false, false, ""
					*open = next
				}
				if *open || r.Hovered() || r.FocusVisible() {
					r.Background(wash)
				}
				r.Children(func() {
					if open == &a.providerOpen {
						a.harnessIcon(c, 16, muted)
					} else {
						glyph(c, "folder").Size(14, 14).TextColor(muted)
					}
					ui.Text(c, title).FontSize(13).TextColor(ink).Grow(1)
					ui.Text(c, value).FontSize(12).TextColor(muted).MaxWidth(122).MaxLines(1).Ellipsis("…")
					glyph(c, "alt-arrow-right").Size(12, 12).TextColor(faint)
				})
				ui.PopoverBase(c.Key(title+"-choices"), r, open, func(sub ui.Element) {
					a.pickerSurface(sub.AttachTo(r, ui.AnchorTopRight, ui.AnchorTopLeft).MarginLeft(7), 268)
					sub.Padding(5).Gap(3).Children(func() {
						ui.TextInput(c.Key(title+"-search"), &a.projectQuery).AutoFocus().FillWidth().Placeholder("Search " + strings.ToLower(title) + "s…")
						ui.Scroll(c.Key(title + a.projectQuery)).FillWidth().MaxHeight(224).Children(draw)
					})
				})
			}
			matches := func(s string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(a.projectQuery)) }
			section("Agent", a.name, &a.providerOpen, !a.busy && len(a.activeTurns) == 0, func() {
				found := false
				for _, key := range slices.Sorted(maps.Keys(acp.Providers)) {
					name := acp.Providers[key].Name
					if !matches(name) {
						continue
					}
					found = true
					if nav(c.Key(key), a.lua.Adapters[key].Icon, name, key == a.key && a.h != nil) {
						a.sourceOpen = false
						a.connect(key)
						return
					}
				}
				if !found {
					completionHeading(c, "No matching agents")
				}
			})
			canList := a.caps.List && !a.tabsLocked()
			section("Project", label, &a.projectOpen, canList, func() {
				found := false
				for _, dir := range a.projects {
					if !matches(dir) {
						continue
					}
					found = true
					if nav(c.Key(dir), "folder", filepath.Base(dir)+"  ·  "+filepath.Dir(dir), dir == a.scope) {
						a.selectScope(dir)
						return
					}
				}
				if !found {
					completionHeading(c, "No matching projects")
				}
			})
			if canList {
				ui.Row(c).Height(1).FillWidth().Background(edge).MarginY(4)
				if nav(c, "plus", "Open project…", false) {
					a.sourceOpen = false
					a.chooseFolder()
				}
				if nav(c, "grid", "All projects", a.scope == "") {
					a.selectScope("")
				}
			}
		})
	})
}
