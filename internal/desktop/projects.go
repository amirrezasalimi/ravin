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
				a.installList(rows)
			}
			a.warmTab()
		})
		return err
	})
}

func (a *app) reloadHarness() {
	conn, dir, id := a.connection, a.cwd, a.sid
	spec := acp.Providers[conn.key]
	if spec.Reload == nil || conn.h == nil || a.busy || len(a.activeTurns) != 0 || a.resuming != nil || a.loading != nil || len(a.permissions) > 0 || a.presentation.Queue.Editing {
		a.notice, a.noticeUntil = "Wait for the agent to be idle before reloading", time.Now().Add(4*time.Second)
		return
	}
	want := a.tabs[a.current].choice
	a.draft = ""
	a.focusPrompt = true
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

// A successful prompt can precede the agent's session/list index update.
// Use the confirmed ID until the provider supplies its title and ordering.
func (a *app) showNewSession(id, dir string) {
	if id == "" {
		return
	}
	for i := range a.sessions {
		if a.sessions[i].SessionID == id {
			return
		}
	}
	row := a.index[id]
	row.SessionID, row.Cwd = id, dir
	row.UpdatedAt = time.Now().Format(time.RFC3339)
	if a.index == nil {
		a.index = make(map[string]acp.Session)
	}
	a.index[id] = row
	a.sessions = append([]acp.Session{row}, a.sessions...)
	a.sidebarRows = nil
	a.sidebarReveal = id
}

// Only the agent owns saved chats and their titles.
func (a *app) installList(rows []acp.Session) {
	a.sessions = rows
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
	for _, r := range rows {
		a.index[r.SessionID] = r
		dirs[r.Cwd] = true
	}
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
	a.providerOpen = false
	a.projectQuery = ""
	if a.busy || a.h == nil || !a.caps.List {
		return
	}
	a.task(func() error {
		rows, err := a.h.List(dir)
		if err == nil {
			a.update(func() {
				a.scope = dir
				a.archiveOpen, a.marked, a.renaming = false, nil, ""
				a.workspaceDirty = true
				a.filter = ""
				a.preferences = false
				a.page = ""
				a.installList(rows)
				if dir != "" && dir != a.cwd {
					a.visit("")
				}
			})
		}
		return err
	})
}

func (a *app) sourcePicker(c *ui.Context) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(3).Children(func() {
		agent := flat(c, a.name+"  ⌄").Tooltip("ACP agent").Disabled(a.busy)
		if agent.Clicked() {
			a.providerOpen = !a.providerOpen
		}
		popover(c, agent, &a.providerOpen, func() {
			ui.Column(c).Width(202).Children(func() {
				ui.Text(c, "ACP agent").TextColor(muted).FontSize(11)
				for _, key := range slices.Sorted(maps.Keys(acp.Providers)) {
					if nav(c.Key(key), "monitor", acp.Providers[key].Name, key == a.key && a.h != nil) {
						a.connect(key)
					}
				}
			})
		})
		label := "All projects"
		if a.scope != "" {
			label = filepath.Base(a.scope)
		}
		project := flat(c, label+"  ⌄").Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(a.scope).Disabled(a.busy || !a.caps.List)
		project.ContextMenu(func(m *ui.Menu) { a.pluginMenu(c, m, "project", props{"cwd": a.scope}) })
		if project.Clicked() {
			a.projectOpen = !a.projectOpen
		}
		popover(c, project, &a.projectOpen, func() {
			ui.Column(c).Width(296).Gap(4).Children(func() {
				ui.TextInput(c.Key("scope"), &a.projectQuery).AutoFocus().FillWidth().Placeholder("Search projects")
				if nav(c, "grid", "All projects", a.scope == "") {
					a.selectScope("")
				}
				if nav(c, "plus", "Open folder…", false) {
					a.projectOpen = false
					a.chooseFolder()
				}
				ui.Scroll(c.Key(a.projectQuery)).FillWidth().Height(225).Children(func() {
					for _, dir := range a.projects {
						if !strings.Contains(strings.ToLower(dir), strings.ToLower(a.projectQuery)) {
							continue
						}
						if nav(c.Key(dir), "folder", filepath.Base(dir)+"  ·  "+filepath.Dir(dir), dir == a.scope) {
							a.selectScope(dir)
						}
					}
				})
			})
		})
	})
}
