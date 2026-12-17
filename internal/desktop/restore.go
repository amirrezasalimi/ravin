package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"ravin/internal/acp"
)

// Persist references and selector values only. The provider owns the contents.
type selection struct {
	Mode, Model, Effort string
}

type savedTab struct {
	Kind, Ref string
	ID, Dir   string
	Choice    selection
}

type savedWorkspace struct {
	Provider, Scope string
	Current         int
	Tabs            []savedTab
	Pinned          map[string]bool
	Sections        map[string]string
	Sleep           map[string]int64
	Defaults        selection
}

func (a *app) snapshotWorkspace() {
	w := savedWorkspace{Provider: a.key, Scope: a.scope, Current: a.current, Pinned: a.pinned, Defaults: a.defaults}
	w.Sections, w.Sleep = a.sections, a.sleep
	for _, t := range a.tabs {
		w.Tabs = append(w.Tabs, savedTab{Kind: t.kind, Ref: t.ref, ID: t.id, Dir: t.dir, Choice: t.choice})
	}
	a.saved = w
}

func (a *app) restoreWorkspace(conn *connection) {
	w := a.saved
	if w.Provider != conn.key {
		return
	}
	conn.defaults = w.Defaults
	valid := func(dir string) bool {
		if !filepath.IsAbs(dir) {
			return false
		}
		info, err := os.Stat(dir)
		return err == nil && info.IsDir()
	}
	if valid(w.Scope) {
		conn.scope = w.Scope
	}
	for i, t := range w.Tabs {
		if !valid(t.Dir) {
			continue
		}
		if i == w.Current {
			conn.current = len(conn.tabs)
		}
		conn.tabs = append(conn.tabs, chatTab{kind: t.Kind, ref: t.Ref, key: len(conn.tabs), id: t.ID, dir: t.Dir, cold: t.ID != "", choice: t.Choice})
	}
	if len(conn.tabs) == 0 {
		conn.tabs = []chatTab{{dir: a.launchDir}}
	}
	if a.explicitDir && conn.tabs[conn.current].dir != a.launchDir {
		conn.scope = ""
		conn.current = len(conn.tabs)
		for i, t := range conn.tabs {
			if t.dir == a.launchDir {
				conn.current = i
				break
			}
		}
		if conn.current == len(conn.tabs) {
			conn.tabs = append(conn.tabs, chatTab{key: conn.current, dir: a.launchDir})
		}
	}
	conn.serial = len(conn.tabs) - 1
	conn.trail = []int{conn.current}
	conn.pinned = w.Pinned
	conn.sections, conn.sleep = w.Sections, w.Sleep
	if conn.pinned == nil {
		conn.pinned = map[string]bool{}
	}
	tab := conn.tabs[conn.current]
	conn.sid, conn.cwd = tab.id, tab.dir
}

// Load only the selected tab; the others keep their saved choices until visited.
func (a *app) warmTab() {
	t := &a.tabs[a.current]
	if !t.cold || a.h == nil {
		return
	}
	t.cold = false
	if a.caps.Resume && acp.Providers[a.key].History != nil {
		a.startHistory()
		return
	}
	id, dir, want := t.id, t.dir, t.choice
	var events []acp.Event
	a.taskThen(func() error {
		var err error
		events, err = a.h.Load(id, dir)
		return err
	}, func() {
		a.selectSession(id, events)
		a.busy = true
		a.applySelection(a.connection, id, want, func(err error) {
			a.busy = false
			if err != nil {
				a.problem = err.Error()
			}
		})
	})
}

func (a *app) liveSelection(id string) selection {
	var pick selection
	for _, s := range a.settings[id] {
		switch a.role(s) {
		case "mode":
			pick.Mode = s.CurrentValue
		case "model":
			pick.Model = s.CurrentValue
		case "effort":
			pick.Effort = s.CurrentValue
		}
	}
	return pick
}

// A resumed session can still name a model the active account cannot use.
func (a *app) modelReady() bool {
	opts := a.settings[a.sid]
	if models := a.models[a.cwd]; a.sid == "" && len(models) > 0 {
		opts = []acp.Selector{{ID: "preloaded", Category: "model", CurrentValue: a.defaults.Model, Options: models}}
	}
	for _, s := range opts {
		if a.role(s) != "model" || s.CurrentValue == "" {
			continue
		}
		if !slices.ContainsFunc(s.Options, func(v acp.Choice) bool { return v.Value == s.CurrentValue }) {
			a.problem = "This model is unavailable. Choose a model for the active account."
			a.picker, a.query, a.starredOnly = s.ID, "", false
			return false
		}
	}
	return true
}

func (a *app) rememberChoice(id string) {
	pick := a.liveSelection(id)
	a.defaults = pick
	if i := a.findTab(id); i >= 0 {
		a.tabs[i].choice = pick
	}
	a.workspaceDirty = true
}

func (a *app) createSession(want selection, done func()) {
	conn, dir := a.connection, a.cwd
	var id string
	a.taskThen(func() error {
		var err error
		id, err = conn.h.New(dir)
		return err
	}, func() {
		a.selectSession(id, nil)
		a.tabs[a.current].choice = want
		a.busy = true
		a.applySelection(conn, id, want, func(err error) {
			a.busy = false
			a.tabs[a.current].choice = a.liveSelection(id)
			a.workspaceDirty = true
			if err != nil {
				a.problem = err.Error()
				a.picker = "summary"
				return
			}
			done()
		})
	})
}

// Apply mode, model, then effort. Each change may replace the next selector.
// Read each fresh snapshot on the UI thread, and run only the RPC off-thread.
func (a *app) applySelection(conn *connection, id string, want selection, done func(error)) {
	kind, value := "mode", want.Mode
	want.Mode = ""
	if value == "" {
		kind, value = "model", want.Model
		want.Model = ""
	}
	if value == "" {
		kind, value = "effort", want.Effort
		want.Effort = ""
	}
	if value == "" {
		done(nil)
		return
	}
	for _, s := range conn.settings[id] {
		if role(a.lua, conn.key, s) != kind {
			continue
		}
		if s.CurrentValue == value {
			a.applySelection(conn, id, want, done)
			return
		}
		for _, v := range s.Options {
			if v.Value != value {
				continue
			}
			go func() {
				err := conn.h.Configure(id, s, value)
				a.update(func() {
					if err != nil {
						done(err)
						return
					}
					if s.Legacy != "" {
						for i, opt := range conn.settings[id] {
							if opt.ID == s.ID {
								conn.settings[id][i].CurrentValue = value
							}
						}
					}
					a.applySelection(conn, id, want, done)
				})
			}()
			return
		}
	}
	done(fmt.Errorf("Saved %s %q is unavailable. Check the current selection before sending.", kind, value))
}
