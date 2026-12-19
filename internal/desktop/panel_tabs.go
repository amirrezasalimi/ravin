package desktop

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/terminal"
)

// A chat owns its panels. Moving a tab transfers the instance, including its
// editor, scroll state and any outstanding read, rather than reopening it.
type panelTab struct {
	ID                     int             `json:"id"`
	Kind                   string          `json:"kind"`
	Title                  string          `json:"title"`
	Icon                   string          `json:"icon"`
	Key                    string          `json:"key"`
	Data                   json.RawMessage `json:"data,omitempty"`
	view                   *panelDocument
	terminal               *terminalView
	target                 terminal.Target
	input                  string
	preview, wrap, restore bool
	line                   int
	zoom                   int
}

type panelStack struct {
	joining                bool
	target                 terminal.Target
	command                string
	width                  float32
	tabs                   []*panelTab
	active                 *panelTab // nil shows the launcher without discarding tabs
	visible, focus, adding bool
	reveal                 bool
}

// Never serialize a running terminal, a file buffer or a Git diff. Reopen
// the referenced resource only when its tab becomes visible.
type savedPanels struct{ Left, Right savedStack }
type savedStack struct {
	Tabs    []savedPanel `json:",omitempty"`
	Visible bool
	Active  int
	Width   float32
}
type savedPanel struct {
	Target                 terminal.Target `json:",omitzero"`
	Zoom                   int             `json:",omitempty"`
	Kind, Key, Title, Icon string
	Data                   json.RawMessage `json:",omitempty"`
	Input                  string          `json:",omitempty"`
	Preview, Wrap          bool
}

func (s *panelSet) snapshot() *savedPanels {
	if s == nil {
		return nil
	}
	save := func(p *panelStack) savedStack {
		out := savedStack{Visible: p.visible, Width: p.width}
		for _, t := range p.tabs {
			out.Tabs = append(out.Tabs, savedPanel{Kind: t.Kind, Key: t.Key, Title: t.Title, Icon: t.Icon, Data: t.Data, Input: t.input, Preview: t.preview, Wrap: t.wrap, Zoom: t.zoom, Target: t.target})
			if t == p.active {
				out.Active = len(out.Tabs)
			}
		}
		return out
	}
	return &savedPanels{Left: save(&s.left), Right: save(&s.right)}
}

func (a *app) restorePanels(dir string, s *savedPanels) *panelSet {
	if s == nil {
		return nil
	}
	load := func(saved savedStack) panelStack {
		p := panelStack{visible: saved.Visible, width: saved.Width}
		for i, item := range saved.Tabs {
			a.panelSerial++
			t := &panelTab{ID: a.panelSerial, Kind: item.Kind, Key: item.Key, Icon: item.Icon, Title: item.Title, Data: item.Data, input: item.Input, preview: item.Preview, wrap: item.Wrap, restore: true}
			t.zoom = clampZoom(item.Zoom)
			if t.Kind == "dock" && t.Key == terminalDock {
				t.target = item.Target
			}
			p.tabs = append(p.tabs, t)
			if i+1 == saved.Active {
				p.active, p.reveal = t, true
			}
		}
		return p
	}
	return &panelSet{dir: dir, left: load(s.Left), right: load(s.Right)}
}

type panelSet struct {
	left, right panelStack
	dir         string
}

func (a *app) panelSet() *panelSet {
	t := &a.tabs[a.current]
	if t.panels == nil || t.panels.dir != a.cwd {
		t.panels.stopTerminals()
		t.panels = &panelSet{dir: a.cwd}
	}
	return t.panels
}

func (s *panelSet) side(side string) *panelStack {
	if side == "left" {
		return &s.left
	}
	return &s.right
}

func (p *panelStack) dock() string {
	if p.visible && p.active != nil && p.active.Kind == "dock" {
		return p.active.Key
	}
	return ""
}

func (a *app) preparePanels() {
	if !a.panelReady {
		a.panelReady = true
		left, right := a.opts.LeftDock, a.opts.Dock
		if a.tabs[a.current].panels == nil {
			if left != "" {
				_ = a.showDock(left, "left")
			}
			if right != "" {
				_ = a.showDock(right, "right")
			}
		}
	}
	s := a.panelSet()
	a.opts.LeftDock, a.opts.Dock = s.left.dock(), s.right.dock()
	if a.opts.LeftDock != terminalDock && a.opts.Dock != terminalDock {
		a.terminalFocused = false
	}
}

func (a *app) panelContext() props {
	s := a.panelSet()
	ctx := props{"id": a.tabs[a.current].key, "session": a.sid}
	for _, side := range []string{"left", "right"} {
		p := s.side(side)
		id := 0
		if p.active != nil {
			id = p.active.ID
		}
		rows := make([]props, 0, len(p.tabs))
		for _, t := range p.tabs {
			rows = append(rows, props{"id": t.ID, "kind": t.Kind, "title": t.Title, "icon": t.Icon, "key": t.Key})
		}
		ctx[side] = props{"visible": p.visible, "active": id, "tabs": rows}
	}
	return ctx
}

func (a *app) panelChanged(side string) {
	a.workspaceDirty = true
	s := a.panelSet()
	p := s.side(side)
	a.opts.LeftDock, a.opts.Dock = s.left.dock(), s.right.dock()
	if p.dock() == terminalDock && p.active.terminal != nil {
		p.active.terminal.focus = true
	}
	if a.opts.LeftDock != terminalDock && a.opts.Dock != terminalDock {
		a.terminalFocused = false
	}
	p.focus = p.visible && p.active == nil
	p.reveal = p.active != nil
	p.adding = false
	p.joining = false
	a.focusPrompt = !p.visible
	a.notify("panel.changed", props{"side": side, "name": p.dock(), "left": a.opts.LeftDock, "right": a.opts.Dock, "panel": a.panelContext()})
}

func (a *app) togglePanel() {
	p := &a.panelSet().right
	p.visible = !p.visible
	if p.visible {
		// The split button opens the launcher. A hidden terminal is still a
		// tab, but only an explicit terminal action should focus it.
		p.active = nil
	}
	a.preferences = false
	a.panelChanged("right")
}

func (p *panelStack) remove(t *panelTab) {
	i := slices.Index(p.tabs, t)
	if i < 0 {
		return
	}
	p.tabs = slices.Delete(p.tabs, i, i+1)
	if p.active == t {
		p.active = nil
		if len(p.tabs) > 0 {
			p.active = p.tabs[min(i, len(p.tabs)-1)]
		}
	}
}

func (a *app) movePanel(t *panelTab, side string, index int) {
	s := a.panelSet()
	dest := s.side(side)
	for _, p := range []*panelStack{&s.left, &s.right} {
		if slices.Contains(p.tabs, t) {
			p.remove(t)
			if len(p.tabs) == 0 {
				p.visible = false
			}
		}
	}
	if index < 0 {
		index = len(dest.tabs)
	}
	dest.tabs = slices.Insert(dest.tabs, min(index, len(dest.tabs)), t)
	dest.active, dest.visible = t, true
	a.panelChanged(side)
}

func (a *app) openPanel(side string, t *panelTab) {
	a.preferences = false
	s := a.panelSet()
	if t.Kind == "dock" && t.Key == terminalDock {
		t.Title = s.nextTerminalTitle(t.Title)
		if a.opts.PersistentTerminals && t.target == (terminal.Target{}) {
			t.target = terminal.NewTarget()
		}
	} else {
		for _, p := range []*panelStack{&s.left, &s.right} {
			for _, existing := range p.tabs {
				if existing.Kind != t.Kind || existing.Key != t.Key {
					continue
				}
				if p != s.side(side) {
					a.movePanel(existing, side, -1)
					return
				}
				p.active, p.visible = existing, true
				a.panelChanged(side)
				return
			}
		}
	}
	a.panelSerial++
	t.ID = a.panelSerial
	a.movePanel(t, side, -1)
}

func (a *app) panelAction(raw json.RawMessage) error {
	var req struct {
		Op, Side  string
		ID, Index int
		Tab       panelTab
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return err
	}
	if req.Side == "" {
		req.Side = "right"
	}
	if req.Side != "left" && req.Side != "right" {
		return fmt.Errorf("invalid panel side")
	}
	switch req.Op {
	case "open":
		t := &req.Tab
		if t.Kind == "" || t.Title == "" {
			return fmt.Errorf("expected a panel kind and title")
		}
		t.Kind = "plugin:" + t.Kind
		if t.Key == "" {
			t.Key = t.Title
		}
		if t.Icon == "" {
			t.Icon = "widget"
		}
		a.openPanel(req.Side, t)
		return nil
	case "home", "hide":
		p := a.panelSet().side(req.Side)
		p.visible = req.Op == "home"
		if p.visible {
			p.active = nil
		}
		a.panelChanged(req.Side)
		return nil
	}
	for _, side := range []string{"left", "right"} {
		p := a.panelSet().side(side)
		for _, t := range p.tabs {
			if t.ID != req.ID {
				continue
			}
			switch req.Op {
			case "activate":
				p.active, p.visible = t, true
			case "close":
				if t.dirty() {
					return fmt.Errorf("save or discard file edits first")
				}
				if t.busyTerminal() {
					return fmt.Errorf("close the busy terminal from its tab")
				}
				t.stopTerminal()
				p.remove(t)
			case "move":
				a.movePanel(t, req.Side, req.Index-1)
				return nil
			default:
				return fmt.Errorf("unknown panel operation")
			}
			a.panelChanged(side)
			return nil
		}
	}
	return fmt.Errorf("panel tab no longer open")
}

type draggedPanel struct{ tab *panelTab }

func (a *app) panelDrop(c *ui.Context, box ui.Element, side string) {
	hover, over := ui.DragOver[draggedPanel](box)
	d, drop := ui.Drop[draggedPanel](box)
	if !over && !drop {
		return
	}
	center := side == ""
	if center {
		x, _, _ := box.PointerPosition()
		side = "left"
		if x > box.Bounds().W/2 {
			side = "right"
		}
	}
	if drop {
		hover = d
	}
	if hover.tab != nil {
		s := a.panelSet()
		if !slices.Contains(s.left.tabs, hover.tab) && !slices.Contains(s.right.tabs, hover.tab) {
			return
		}
	}
	if over {
		accent := c.Theme().Accent
		box.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if center {
				r.W /= 2
				if side == "right" {
					r.X += r.W
				}
			}
			r.X += 4
			r.Y += 4
			r.W -= 8
			r.H -= 8
			p.Fill(r, accent.Alpha(.18), 9)
			if side == "right" {
				r.X += r.W - 3
			}
			r.W = 3
			p.Fill(r, accent, 2)
		})
	}
	if drop {
		a.movePanel(d.tab, side, -1)
		c.After(0)
	}
}

func (a *app) drawPanel(c *ui.Context, side string, p *panelStack) {
	box := ui.Column(c.Key("deck:"+side)).Fill().MinWidth(0).Clip().Background(canvas).Radius(12).Border(1, edge)
	a.panelDrop(c, box, side)
	a.chatDrop(c, box, a.tabs[a.current].key, side)
	box.Children(func() {
		a.panelStrip(c, side, p, box.Hovered())
		if p.active == nil {
			a.surface(c, "panelHome", props{"side": side}, func() { a.panelHome(c, side, p) })
			return
		}
		t := p.active
		body := ui.Column(c.Key(t.ID)).Grow(1).MinHeight(0).FillWidth().Clip().Padding(0, 8, 8)
		if t.Kind == "files" {
			a.listenFiles(body, t.Key, func(force bool) {
				if d := t.view; d != nil {
					d.nextCheck = time.Time{}
					d.refresh = d.refresh || force
				}
			})
		}
		a.zoom.target(box, &t.zoom)
		body.Children(func() {
			zoomContent(c, t.zoom, func() {
				a.surface(c, "panelBody", props{"side": side, "item": t}, func() { a.panelBody(c, side, t) })
			})
		})
	})
}

func (a *app) panelStrip(c *ui.Context, side string, p *panelStack, hover bool) {
	other := "left"
	if side == "left" {
		other = "right"
	}
	var change func()
	ui.Row(c.Key("strip")).Height(42).FillWidth().PaddingX(7).AlignItems(ui.Center).Children(func() {
		ui.ScrollHorizontal(c.Key("tabs")).Height(32).MinWidth(0).Scrollbars(false).AlignItems(ui.Center).Gap(2).Children(func() {
			for i, t := range p.tabs {
				title := t.displayTitle()
				tab := ui.Row(c.Key(t.ID)).Height(28).MaxWidth(185).Shrink(0).PaddingX(4).Gap(6).AlignItems(ui.Center).Radius(8).Focusable().Cursor(ui.CursorPointer).Drag(draggedPanel{t}).Label(title).Tooltip(title)
				if p.reveal && t == p.active {
					tab.ScrollIntoView()
					p.reveal = false
				}
				if tab.Focused() {
					next := i
					switch {
					case tab.Shortcut(0, ui.KeyLeft):
						next = (i + len(p.tabs) - 1) % len(p.tabs)
					case tab.Shortcut(0, ui.KeyRight):
						next = (i + 1) % len(p.tabs)
					case tab.Shortcut(0, ui.KeyHome):
						next = 0
					case tab.Shortcut(0, ui.KeyEnd):
						next = len(p.tabs) - 1
					}
					if next != i {
						change = func() { p.active = p.tabs[next]; a.panelChanged(side); p.focus = true }
					}
				}
				if p.focus && t == p.active {
					tab.Focus()
					p.focus = false
				}
				tabStyle(tab, p.active == t, a.opts.Light)
				if d, ok := ui.DragOver[draggedPanel](tab); ok && d.tab != t {
					tab.Border(1, c.Theme().Accent)
				}
				if d, ok := ui.Drop[draggedPanel](tab); ok {
					change = func() { a.movePanel(d.tab, side, i) }
				}
				closeTab := func() {
					if t.dirty() {
						p.active = t
						t.view.confirm = true
						return
					}
					a.closePanels(side, []*panelTab{t}, nil)
				}
				tab.ContextMenu(func(m *ui.Menu) {
					if t.Kind == "dock" && t.Key == terminalDock {
						if cmd := t.target.AttachCommand(); cmd != "" && m.Item("Copy attach command").Chosen() {
							c.WriteClipboard(cmd)
						}
						if m.Item("New terminal").Chosen() {
							change = func() { _ = a.newDock(terminalDock, side) }
						}
						if m.Item("New terminal in " + other + " split").Chosen() {
							change = func() { _ = a.newDock(terminalDock, other) }
						}
					}
					if m.Item("Move to " + other + " split").Chosen() {
						change = func() { a.movePanel(t, other, -1) }
					}
					closeLabel := "Close tab"
					if t.target.Name != "" {
						closeLabel = "Detach and close tab"
					}
					if m.Item(closeLabel).Chosen() {
						change = closeTab
					}
					if m.Item("Close other tabs").Disabled(len(p.tabs) < 2).Chosen() {
						change = func() {
							others := slices.DeleteFunc(slices.Clone(p.tabs), func(x *panelTab) bool { return x == t || x.dirty() })
							a.closePanels(side, others, t)
						}
					}
					a.pluginMenu(c, m, "panelTab", props{"side": side, "item": t})
				})
				if b, down := tab.PressedButton(); down && b == 2 {
					change = closeTab
				}
				if tab.Clicked() {
					change = func() { p.active = t; a.panelChanged(side) }
				}
				tab.Children(func() {
					a.surface(c, "panelTab", props{"side": side, "item": t, "active": p.active == t}, func() {
						ui.Row(c).Size(20, 20).Background(glass).Radius(4).Center().Children(func() {
							color := muted
							if t.Icon == "file-markdown" {
								color = ui.Hex("#58a6ff")
							}
							glyph(c, t.Icon).Size(13, 13).TextColor(color)
						})
						color := muted
						if p.active == t || tab.Hovered() {
							color = ink
						}
						ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(color).MaxLines(1).Ellipsis("…").MinWidth(0)
					})
					ui.Row(c).Size(18, 18).Center().Children(func() {
						if t.dirty() && !tab.Hovered() {
							ui.Text(c, "•").TextColor(ink)
						}
						if tab.Hovered() && iconAction(c, "close", "Close tab", false, 18, 12) {
							change = closeTab
						}
					})
				})
			}
		})
		if action(c, "plus", "Open panel tab", false) {
			change = func() { p.active = nil; a.panelChanged(side) }
		}
		grip := ui.Row(c.Key("grip")).Grow(1).MinWidth(22).Height(28).Center()
		if p.active != nil {
			grip.Drag(draggedPanel{p.active}).Label("Move panel").Tooltip("Drag to move panel").Cursor(ui.CursorPointer)
			if hover || grip.Dragging() {
				grip.Children(func() {
					color := faint
					if grip.Hovered() {
						color = ink
					}
					ui.Row(c).Size(20, 3).Radius(2).Background(color)
				})
			}
		}
		if hover {
			if p.active != nil {
				a.zoomReset(c, &p.active.zoom)
			}
			if p.active != nil && action(c, "split-columns", "Move to "+other+" split", false) {
				t := p.active
				change = func() { a.movePanel(t, other, -1) }
			}
			if action(c, "close", "Hide panel", false) {
				change = func() { p.visible = false; a.panelChanged(side) }
			}
		}
	})
	if change != nil {
		change()
		c.After(0)
	}
}
