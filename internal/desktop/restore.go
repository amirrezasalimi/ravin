package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ravin/internal/acp"
)

// The provider owns transcripts. Only unsent composer state belongs here.
type selection struct {
	Mode, Model, Effort string
}

type savedTab struct {
	Zoom      int `json:",omitempty"`
	Kind, Ref string
	ID, Dir   string
	Choice    selection
	Draft     *savedDraft  `json:",omitempty"`
	Panels    *savedPanels `json:",omitempty"`
}

type savedDraft struct {
	Text  string           `json:",omitempty"`
	Chips []draftChip      `json:",omitempty"`
	Files []acp.Attachment `json:",omitempty"`
}

func (t *chatTab) saveDraft(text string) *savedDraft {
	if text == "" && len(t.chips) == 0 && len(t.files.active) == 0 {
		return nil
	}
	return &savedDraft{Text: text, Chips: slices.Clone(t.chips), Files: t.files.resolve(t.files.active, t.withContext(text))}
}

func (t *chatTab) restoreDraft(d *savedDraft) {
	if d == nil {
		return
	}
	t.draft, t.chips = d.Text, slices.Clone(d.Chips)
	for _, f := range d.Files {
		if f.Marker == "" {
			continue
		}
		if t.files.items == nil {
			t.files.items = map[string]*draftFile{}
		}
		t.files.active = append(t.files.active, f.Marker)
		t.files.items[f.Marker] = &draftFile{Attachment: f}
		if strings.HasPrefix(f.Marker, "[@") && strings.Contains(t.draft, f.Marker) {
			t.draft = strings.ReplaceAll(t.draft, f.Marker, t.selectionLabel(f.Marker))
		}
	}
}

type savedWorkspace struct {
	Provider, Scope string
	Current         int
	Tabs            []savedTab
	Splits          []savedSplit           `json:",omitempty"`
	Drafts          map[string]*savedDraft `json:",omitempty"`
	Pinned          map[string]bool
	Sections        map[string]string
	Sleep           map[string]int64
	Defaults        selection
}

// Indices refer to the saved tab list. A missing project on restore can
// remove a leaf without redirecting another pane to the wrong session.
type savedSplit struct {
	Tab      int          `json:",omitempty"`
	Vertical bool         `json:",omitempty"`
	Percent  float32      `json:",omitempty"`
	Children []savedSplit `json:",omitempty"`
}

func (a *app) saveSplit(n *chatSplit) savedSplit {
	if n.first == nil {
		return savedSplit{Tab: a.chatIndex(n.key)}
	}
	return savedSplit{Vertical: n.vertical, Percent: n.percent, Children: []savedSplit{a.saveSplit(n.first), a.saveSplit(n.second)}}
}

func (s savedSplit) restore(indices map[int]int, seen map[int]bool, depth int) *chatSplit {
	if depth > 5 || len(seen) >= 6 {
		return nil
	}
	if len(s.Children) == 0 {
		key, ok := indices[s.Tab]
		if !ok || seen[key] {
			return nil
		}
		seen[key] = true
		return &chatSplit{key: key}
	}
	if len(s.Children) != 2 {
		return nil
	}
	first := s.Children[0].restore(indices, seen, depth+1)
	second := s.Children[1].restore(indices, seen, depth+1)
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return &chatSplit{first: first, second: second, vertical: s.Vertical, percent: min(95, max(5, s.Percent))}
}

func (a *app) snapshotWorkspace() {
	w := savedWorkspace{Provider: a.key, Scope: a.scope, Current: a.current, Pinned: a.pinned, Defaults: a.defaults}
	w.Sections, w.Sleep = a.sections, a.sleep
	w.Drafts = a.closedDrafts
	for i, t := range a.tabs {
		text := t.draft
		if i == a.current {
			text = a.draft
		}
		w.Tabs = append(w.Tabs, savedTab{Kind: t.kind, Ref: t.ref, ID: t.id, Dir: t.dir, Choice: t.choice, Draft: t.saveDraft(text), Panels: t.panels.snapshot(), Zoom: t.zoom})
		if g := t.group; g != nil && g.focus == t.key {
			tree := a.saveSplit(g.root)
			tree.Tab = len(w.Tabs) - 1
			w.Splits = append(w.Splits, tree)
		}
	}
	a.saved = w
}

func (a *app) restoreWorkspace(conn *connection) {
	w := a.saved
	if a.explicitDir {
		conn.scope = a.launchDir
	}
	if w.Provider != conn.key {
		return
	}
	conn.defaults = w.Defaults
	conn.closedDrafts = w.Drafts
	valid := func(dir string) bool {
		if !filepath.IsAbs(dir) {
			return false
		}
		info, err := os.Stat(dir)
		return err == nil && info.IsDir()
	}
	if !a.explicitDir && valid(w.Scope) {
		conn.scope = w.Scope
	}
	indices := map[int]int{}
	for i, t := range w.Tabs {
		if !valid(t.Dir) {
			continue
		}
		if i == w.Current {
			conn.current = len(conn.tabs)
		}
		if t.Kind == "" {
			indices[i] = len(conn.tabs)
		}
		tab := chatTab{kind: t.Kind, ref: t.Ref, key: len(conn.tabs), id: t.ID, dir: t.Dir, cold: t.ID != "", choice: t.Choice, panels: a.restorePanels(t.Dir, t.Panels)}
		tab.restoreDraft(t.Draft)
		tab.zoom = clampZoom(t.Zoom)
		conn.tabs = append(conn.tabs, tab)
	}
	if len(conn.tabs) == 0 {
		conn.tabs = []chatTab{{dir: a.launchDir}}
	}
	if a.explicitDir && (conn.tabs[conn.current].dir != a.launchDir || conn.tabs[conn.current].kind != "") {
		conn.current = len(conn.tabs)
		for i, t := range conn.tabs {
			if t.dir == a.launchDir && t.kind == "" {
				conn.current = i
				break
			}
		}
		if conn.current == len(conn.tabs) {
			conn.tabs = append(conn.tabs, chatTab{key: conn.current, dir: a.launchDir})
		}
	}
	conn.serial = len(conn.tabs) - 1
	for _, tree := range w.Splits {
		seen := map[int]bool{}
		root := tree.restore(indices, seen, 0)
		if root == nil || root.first == nil {
			continue
		}
		focus, ok := indices[tree.Tab]
		if !ok || !seen[focus] {
			n := root
			for n.first != nil {
				n = n.first
			}
			focus = n.key
		}
		if seen[conn.current] {
			focus = conn.current
		}
		group := &chatGroup{root: root, focus: focus}
		for key := range seen {
			conn.tabs[key].group = group
		}
		for i, key := range indices {
			if seen[key] {
				delete(indices, i)
			}
		}
	}
	conn.trail = []int{conn.current}
	conn.pinned = w.Pinned
	conn.sections, conn.sleep = w.Sections, w.Sleep
	if conn.pinned == nil {
		conn.pinned = map[string]bool{}
	}
	tab := conn.tabs[conn.current]
	conn.sid, conn.cwd, conn.draft = tab.id, tab.dir, tab.draft
}

// Load only the selected tab; the others keep their saved choices until visited.
func (a *app) warmTab() {
	t := &a.tabs[a.current]
	if !t.cold || a.h == nil {
		return
	}
	if a.caps.Resume && acp.Providers[a.key].History != nil {
		t.cold = false
		a.startHistory()
		return
	}
	if a.turn != nil {
		return
	}
	t.cold = false
	id, dir, want := t.id, t.dir, t.choice
	var events []acp.Event
	a.taskThen(func() error {
		var err error
		events, err = a.h.Load(id, dir)
		return err
	}, func() {
		delete(a.retryDrafts, id)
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
