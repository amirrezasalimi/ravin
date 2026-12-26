package desktop

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"ravin/internal/acp"
	"ravin/internal/bridge"
	"ravin/internal/plugins"
)

type props map[string]any
type parts map[string]func(widget)
type widget struct {
	MaxHeight                                                 float32
	HoverOnly, Single                                         bool
	Kind, Label, Text, Title, Key, Color, Background, Tooltip string
	Checked, Disabled, Full, Wrap                             bool
	Size, Width, Height, PadX, PadY, Gap, Radius, Grow        float32
	Value, Lo, Hi                                             float64
	Action                                                    int
	Count, Row                                                int
	Children                                                  []widget
	Options                                                   []string
}

type presentation struct {
	Queue struct {
		Count   int
		Editing bool
	}
	Model, Permission string
	Colors            map[string]string
}

func (a *app) hook(name, text string) {
	_, err := a.lua.Run(`local name,text=(...):match('^(.-)\n(.*)$');ravin.emit(name,text)`, name, name+"\n"+text)
	if err != nil {
		a.scriptError = err.Error()
	}
}

func role(s *plugins.Runtime, provider string, opt acp.Selector) string {
	roles := s.Adapters[provider].Roles
	if r := roles[opt.Category]; r != "" {
		return r
	}
	if r := roles[opt.ID]; r != "" {
		return r
	}
	return "select"
}

func (a *app) role(opt acp.Selector) string { return role(a.lua, a.key, opt) }

// Pass summaries, never the full transcript, model catalog or live Go objects.
func (a *app) frame(s *plugins.Runtime, width float32) (presentation, error) {
	if !s.IconsReady {
		raw, _ := json.Marshal(iconNames)
		if _, err := s.Run(`ravin.setIcons(...)`, "icons", string(raw)); err != nil {
			return presentation{}, err
		}
		s.IconsReady = true
	}
	input, err := a.snapshot(s, width)
	if err != nil {
		return presentation{}, err
	}
	call := `return ravin.frame(...)`
	if a.passiveChat {
		call = `return ravin.frame(..., true)`
	}
	raw, err := s.Run(call, "frame", string(input))
	if err != nil {
		return presentation{}, err
	}
	var p presentation
	err = json.Unmarshal([]byte(raw), &p)
	return p, err
}

func (a *app) snapshot(s *plugins.Runtime, width float32) ([]byte, error) {
	selectors := make([]props, 0, len(a.settings[a.sid]))
	if a.sid == "" {
		model := a.newChatModel()
		if model.Value != "" {
			label := model.Name
			if label == "" {
				label = model.Value
			}
			selectors = append(selectors, props{"role": "model", "label": label, "value": model.Value})
		}
		if a.defaults.Effort != "" {
			selectors = append(selectors, props{"role": "effort", "label": a.defaults.Effort, "value": a.defaults.Effort})
		}
	}
	for _, opt := range a.settings[a.sid] {
		selectors = append(selectors, props{"id": opt.ID, "category": opt.Category, "role": role(s, a.key, opt),
			"name": opt.Name, "label": selectorLabel(opt), "value": opt.CurrentValue, "count": len(opt.Options)})
	}
	u := a.contextUsage()
	palette := a.activePalette()
	tabs := make([]props, 0, len(a.tabs))
	var records map[string]props
	for _, pkg := range s.Packages {
		if pkg.Enabled && pkg.Blocked == "" && slices.Contains(pkg.Granted, "sessions.read") {
			records = make(map[string]props)
			break
		}
	}
	for i, t := range a.tabs {
		if records != nil && t.kind == "" && t.id != "" {
			pending, problem := t.permissions, t.problem
			if i == a.current {
				pending, problem = a.permissions, a.problem
			}
			status := "done"
			switch {
			case len(pending) > 0 && pending[0].Form != nil:
				status = "input"
			case len(pending) > 0:
				status = "approval"
			case a.activeTurns[t.id] != nil:
				status = "working"
			case problem != "" && problem == t.promptProblem:
				status = "failed"
			}
			records[t.id] = props{"title": a.title(t.id), "status": status}
		}
		d := t.draft
		if i == a.current {
			d = a.draft
		}
		tabs = append(tabs, props{"key": t.key, "kind": t.kind, "ref": t.ref, "data": t.data, "session": t.id, "cwd": t.dir, "draft": d, "chips": t.chips, "selection": props{"start": t.selectionStart, "end": t.selectionEnd}})
	}
	terminalTheme := a.opts.TerminalTheme
	if terminalTheme == "" {
		terminalTheme = "Auto"
	}
	var accounts []props
	var meters []acp.Meter
	if q := a.quota; q != nil && q.key == a.key && q.dir == a.cwd {
		for _, account := range q.data.Accounts {
			accounts = append(accounts, props{"active": account.Active, "readOnly": account.ReadOnly})
		}
		meters = q.data.Meters
	}
	return json.Marshal(props{
		"accounts": accounts, "meters": meters,
		"sessionsByID": records,
		"colors":       props{"ink": palette.Text, "muted": palette.Muted, "faint": palette.Faint, "canvas": palette.Background, "card": palette.Card, "window": palette.Shell, "frost": palette.Shell, "glass": palette.Raised, "danger": palette.Danger, "warning": palette.Warning, "accent": palette.Accent, "popover": palette.Card},
		"panel":        a.panelContext(), "docks": props{"left": a.opts.LeftDock, "right": a.opts.Dock}, "chips": tabs[a.current]["chips"], "selection": tabs[a.current]["selection"],
		"tabs": tabs, "tab": a.tabs[a.current].key, "height": a.windowHeight, "focused": a.focused, "reducedMotion": a.reducedMotion, "dock": a.opts.Dock,
		"cwd": a.cwd, "provider": a.key, "agent": a.name, "session": a.sid, "draft": a.draft,
		"busy": a.busy, "asking": a.asking, "connected": a.h != nil, "section": a.section,
		"preferences": a.preferences, "page": a.page, "voice": a.opts.Voice, "compact": a.opts.Compact,
		"options": props{"terminalTheme": terminalTheme, "queue": a.queueMode(), "voice": a.opts.Voice, "compact": a.opts.Compact, "escape": a.opts.Escape, "cmdEnter": a.opts.CmdEnter,
			"light": a.opts.Light, "sky": a.opts.Sky, "frosted": a.opts.Frosted, "opacity": a.opts.Opacity},
		"theme": a.activeTheme(), "light": a.opts.Light, "width": width, "files": a.files,
		"selectors": selectors, "usage": props{"reported": u.Reported, "estimated": u.Estimated, "used": u.Used, "size": u.Size, "cost": u.Cost, "cacheRead": u.CacheRead, "cacheInput": u.CacheInput},
		"capabilities": a.acpCapabilities(),
	})
}

func (a *app) panel(c *ui.Context, slot string) {
	a.render(c, slot, nil, nil, true)
}

func (a *app) component(c *ui.Context, name string, data props, native parts) {
	a.render(c, name, data, native, false)
}

type renderRequest struct {
	Name     string `json:"name"`
	Props    props  `json:"props"`
	Panel    bool   `json:"panel"`
	Fallback bool   `json:"fallback"`
}

// Lua still runs on every frame to register current actions and list rows.
// Reuse only small, identical results. Drawing works on widget copies, and
// native parts are validated against the current caller even on cache hits.
func (a *app) decodeWidget(tree string) (*widget, error) {
	if w := a.widgetTrees[tree]; w != nil {
		return w, nil
	}
	w := new(widget)
	if err := json.Unmarshal([]byte(tree), w); err != nil {
		return nil, err
	}
	if len(tree) <= 2048 {
		if a.widgetTrees == nil || len(a.widgetTrees) >= 32 {
			a.widgetTrees = make(map[string]*widget)
		}
		a.widgetTrees[tree] = w
	}
	return w, nil
}

func (a *app) render(c *ui.Context, name string, data props, native parts, panel bool) {
	var root *widget
	for _, fallback := range []bool{false, true} {
		arg, err := json.Marshal(renderRequest{name, data, panel, fallback})
		if err == nil {
			var tree string
			tree, err = a.lua.Run(`return ravin.render(...)`, name, string(arg))
			if err == nil {
				if tree == "" {
					return
				}
				if root, err = a.decodeWidget(tree); err == nil {
					err = root.validate(native, map[string]bool{})
				}
			}
		}
		if err == nil {
			break
		}
		a.scriptError = name + ": " + err.Error()
		if panel || fallback {
			return
		}
	}
	path := "lua:" + name
	if name == "selector" {
		path += ":" + fmt.Sprint(data["id"])
	} else if name == "pluginTab" {
		path += fmt.Sprintf(":%d", a.tabs[a.current].key)
	} else if name == "pluginDock" || name == "pluginDockHeader" {
		path += ":" + fmt.Sprint(data["name"])
	}
	draw := func() { a.drawWidget(c, *root, native, path) }
	if panel {
		ui.Column(c.Key("panel:"+name)).Background(glass).Padding(6, 10).Radius(14).Gap(5).Children(draw)
	} else {
		draw()
	}
}

func (w widget) validate(native parts, seen map[string]bool) error {
	switch w.Kind {
	case "list":
		if w.Count < 0 || w.Count > 1000000 || w.Row < 1 {
			return fmt.Errorf("invalid list")
		}
	case "native":
		if native[w.Label] == nil || seen[w.Label] {
			return fmt.Errorf("unknown or repeated native part %q", w.Label)
		}
		seen[w.Label] = true
	case "slider":
		if w.Lo >= w.Hi {
			return fmt.Errorf("invalid slider range")
		}
	case "group", "row", "column", "scroll", "setting", "text", "heading", "markdown", "button", "iconButton", "toggle", "input", "spacer", "divider", "icon", "progress", "capacity", "select", "tree", "item", "dialog", "popover", "image":
	default:
		return fmt.Errorf("unknown widget %q", w.Kind)
	}
	for _, v := range []float32{w.Width, w.Height, w.MaxHeight, w.Gap, w.Size, w.PadX, w.PadY, w.Radius, w.Grow} {
		if v < 0 || v > 4096 {
			return fmt.Errorf("invalid widget dimension")
		}
	}
	keys := map[string]bool{}
	for _, child := range w.Children {
		if child.Key != "" {
			if keys[child.Key] {
				return fmt.Errorf("duplicate widget key %q", child.Key)
			}
			keys[child.Key] = true
		}
		if err := child.validate(native, seen); err != nil {
			return err
		}
	}
	return nil
}

func widgetColor(name string) ui.Color {
	switch name {
	case "mint":
		return ui.RGB(32, 192, 147)
	case "violet":
		return ui.RGB(154, 116, 250)
	case "azure":
		return ui.RGB(56, 163, 243)
	case "muted":
		return muted
	case "faint":
		return faint
	case "danger":
		return danger
	case "warning":
		return warning
	case "glass":
		return glass
	case "wash":
		return wash
	case "card":
		return card
	case "canvas":
		return canvas
	}
	return ink
}

func (w widget) style(e ui.Element) ui.Element {
	if w.Full {
		e.FillWidth()
	}
	if w.Width > 0 {
		e.Width(w.Width)
	}
	if w.Height > 0 {
		e.Height(w.Height)
	}
	if w.MaxHeight > 0 {
		e.MaxHeight(w.MaxHeight)
	}
	if w.Grow > 0 {
		e.Grow(w.Grow).MinWidth(0)
	}
	if w.PadX > 0 {
		e.PaddingX(w.PadX)
	}
	if w.PadY > 0 {
		e.PaddingY(w.PadY)
	}
	if w.Radius > 0 {
		e.Radius(w.Radius)
	}
	if w.Background != "" {
		e.Background(widgetColor(w.Background))
	}
	if w.Tooltip != "" {
		e.Tooltip(w.Tooltip)
	}
	if w.Disabled {
		e.Disabled(true)
	}
	return e
}

func (a *app) drawWidget(c *ui.Context, w widget, native parts, path string) {
	// Fragments and native slots don't own state or consume an element key.
	switch w.Kind {
	case "native":
		native[w.Label](w)
	case "group":
		a.drawChildren(c, w.Children, native, path, false)
	default:
		a.drawControl(c.Key(path), w, native, path)
	}
}

func (a *app) drawChildren(c *ui.Context, children []widget, native parts, path string, hovered bool) {
	for i, child := range children {
		if child.HoverOnly && !hovered {
			continue
		}
		id := path
		if child.Kind != "native" {
			if child.Key != "" {
				id = fmt.Sprintf("%s/%q", path, child.Key)
			} else {
				id = fmt.Sprintf("%s/%d", path, i)
			}
		}
		a.drawWidget(c, child, native, id)
	}
}

func (a *app) drawControl(c *ui.Context, w widget, native parts, path string) {
	hovered := false
	children := func() { a.drawChildren(c, w.Children, native, path, hovered) }
	color := widgetColor(w.Color)
	var changed bool
	var value any
	switch w.Kind {
	case "list":
		box := w.style(ui.Column(c)).MinHeight(0)
		state := ui.Local(box, "rows", func() ui.ListState { return ui.ListState{} })
		box.Children(func() {
			ui.List(c.Key("items"), state, w.Count, func(index int) {
				raw := fmt.Sprintf(`{"row":%d,"index":%d}`, w.Row, index+1)
				out, err := a.lua.Run(`return ravin.render(...)`, "list row", raw)
				var row widget
				if err == nil && out == "" {
					return
				}
				if err == nil {
					err = json.Unmarshal([]byte(out), &row)
				}
				if err == nil {
					err = row.validate(nil, map[string]bool{})
				}
				if err != nil {
					a.scriptError = err.Error()
					ui.Text(c, "Unavailable row").TextColor(muted)
					return
				}
				key := fmt.Sprintf("%s/%d", path, index)
				if row.Key != "" {
					key = fmt.Sprintf("%s/%q", path, row.Key)
				}
				a.drawWidget(c, row, nil, key)
			}).Fill()
		})
	case "setting":
		setting(c, w.Label, w.Text, children)
	case "row", "column", "scroll":
		var box ui.Element
		switch w.Kind {
		case "row":
			box = ui.Row(c).AlignItems(ui.Center)
			if w.Wrap {
				box.Wrap()
			}
		case "column":
			box = ui.Column(c)
		case "scroll":
			box = ui.Scroll(c).MinHeight(0)
		}
		hovered = box.Hovered()
		w.style(box).Gap(w.Gap).Children(children)
	case "text", "heading":
		e := contentText(ui.Text(c, w.Label), w.Label).TextColor(color)
		if w.Single {
			e.MaxLines(1).Ellipsis("…")
		}
		if w.Kind == "heading" {
			e.Bold()
			if w.Size == 0 {
				w.Size = 14
			}
		}
		if w.Size == 0 {
			w.Size = 13
		}
		w.style(e.FontSize(w.Size))
	case "markdown":
		w.style(markdown.View(c, w.Label, &markdown.Options{Theme: &markdown.Theme{Font: contentFont(w.Label), CodeColors: a.codeColors(c)}, CodeBlock: a.codeRenderer(), Block: a.blockRenderer()}).Direction(textDirection(w.Label)).FillWidth().Selectable())
	case "tree":
		w.style(ui.Tree(c, children))
	case "image":
		if img := a.pictures[w.Label]; img != nil {
			if w.style(ui.Image(c, img).Fit(ui.Contain).Label(w.Text).Cursor(ui.CursorPointer)).Clicked() {
				a.lightbox = w.Label
				c.After(0)
			}
		} else {
			ui.Text(c, w.Text).TextColor(muted)
		}
	case "item", "dialog", "popover":
		before := w.Checked
		switch w.Kind {
		case "item":
			ui.TreeItem(c, w.Label, &w.Checked, children)
		case "dialog":
			ui.Modal(c, &w.Checked, children)
		case "popover":
			anchor := chip(c, w.Label)
			if anchor.Clicked() {
				w.Checked = !w.Checked
			}
			ui.Popover(c.Key(path+":popup"), anchor, &w.Checked, children)
		}
		changed, value = before != w.Checked, w.Checked
	case "select":
		changed = w.style(ui.Select(c, &w.Text, w.Options).Label(w.Label)).Changed()
		value = w.Text
	case "icon":
		if w.Size == 0 {
			w.Size = 16
		}
		w.style(glyph(c, w.Label).Size(w.Size, w.Size).TextColor(color))
	case "divider":
		ui.Divider(c)
	case "spacer":
		ui.Row(c).Grow(1)
	case "capacity":
		a.capacityGrid(c)
	case "progress":
		if w.Count > 0 {
			n := min(w.Count, 128)
			if w.Height == 0 {
				w.Height = 9
			}
			w.style(ui.Row(c).FillWidth()).Draw(func(p *ui.Painter, r ui.Rect) {
				step := r.W / float32(n)
				for i := 0; i < n; i++ {
					tint := ink.Alpha(.10)
					if float64(i)+.5 <= w.Value*float64(n) {
						tint = color.Alpha(.56 + .44*float32(i+1)/float32(n))
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y, W: max(0, step-min(2, step*.25)), H: r.H}, tint, 1)
				}
			})
			break
		}
		if w.Height == 0 {
			w.Height = 4
		}
		w.style(ui.Row(c).FillWidth().Radius(2).Background(ink.Alpha(.13))).Children(func() {
			ui.Row(c).WidthPercent(float32(max(0, min(1, w.Value))) * 100).Height(w.Height).Radius(2).Background(color)
		})
	case "button":
		changed = w.style(chip(c, w.Label).TextColor(color)).Clicked()
	case "iconButton":
		if w.Width == 0 {
			w.Width = 23
		}
		if w.Size == 0 {
			w.Size = 14
		}
		b := ui.Row(c).Size(w.Width, w.Width).Center().Radius(6).Focusable().Cursor(ui.CursorPointer).Label(w.Tooltip).Tooltip(w.Tooltip).Disabled(w.Disabled)
		fg := muted
		if w.Checked || b.Hovered() {
			b.Background(wash)
			fg = ink
		}
		b.Children(func() { glyph(c, w.Label).Size(w.Size, w.Size).TextColor(fg) })
		changed = b.Clicked()
	case "toggle":
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			changed = w.style(ui.Switch(c.Key("switch"), &w.Checked).Label(w.Label)).Changed()
			if w.Label != "" {
				ui.Text(c, w.Label).TextColor(color).FontSize(13)
			}
		})
		value = w.Checked
	case "input":
		changed = w.style(contentText(ui.TextInput(c, &w.Text).Placeholder(w.Label).Label(w.Label), w.Text)).Changed()
		value = w.Text
	case "slider":
		w.Value = max(w.Lo, min(w.Hi, w.Value))
		changed = w.style(ui.Slider(c, &w.Value, w.Lo, w.Hi).Label(w.Label)).Changed()
		value = w.Value
	}
	if changed && !w.Disabled && w.Action > 0 {
		input, err := json.Marshal(props{"action": w.Action, "value": value, "draft": a.draft})
		if err == nil {
			var result string
			result, err = a.lua.Run(`return ravin.click(...)`, "action", string(input))
			if err == nil {
				err = a.applyAction(result)
				c.After(0)
			}
		}
		if err != nil {
			a.scriptError = err.Error()
		}
	}
}

// Only callbacks from an activated control can request these host actions.
// Session configuration is checked against the current agent snapshot.
func (a *app) applyAction(result string) error {
	var e struct {
		Action string
		Value  json.RawMessage
	}
	if err := json.Unmarshal([]byte(result), &e); err != nil {
		return err
	}
	switch e.Action {
	case "plugin":
		var req struct {
			ID, Action string
			Proposal   *plugins.Proposal
		}
		if err := json.Unmarshal(e.Value, &req); err != nil {
			return err
		}
		if p := req.Proposal; p != nil {
			if err := p.Validate(); err != nil {
				return err
			}
			req.ID, req.Action = p.ID, "install"
		}
		_, err := a.pluginRequest(req.ID, req.Proposal, req.Action)
		return err
	case "acp":
		var req bridge.ACPAction
		if err := json.Unmarshal(e.Value, &req); err != nil {
			return err
		}
		return a.acpAction(req)
	case "queue":
		var cmd queueCommand
		if err := json.Unmarshal(e.Value, &cmd); err != nil {
			return err
		}
		switch cmd.Op {
		case "toggle", "add", "edit", "move", "remove", "steer", "interrupt", "pause", "resume", "save", "cancel":
			return a.queueEvent(cmd)
		}
		return fmt.Errorf("unknown queue action %q", cmd.Op)
	case "panelTab", "openTab", "activateTab", "closeTab", "moveTab", "compose", "send", "cancel", "command", "dock", "notice":
		return a.extensionAction(e.Action, e.Value)
	case "draft":
		var text string
		if err := json.Unmarshal(e.Value, &text); err != nil {
			return err
		}
		if text != a.draft {
			if result, ok := a.filterEvent("compose", text); ok {
				a.draft = result
			}
		}
		return nil
	case "settings":
		var section string
		if err := json.Unmarshal(e.Value, &section); err != nil {
			return err
		}
		for _, group := range a.lua.Sections {
			if slices.Contains(group[1:], section) {
				a.preferences = true
				a.section = section
				return nil
			}
		}
	case "page":
		var page string
		if err := json.Unmarshal(e.Value, &page); err != nil {
			return err
		}
		if page == "" || slices.Contains(a.lua.Pages, page) {
			a.preferences = false
			a.page = page
			return nil
		}
	case "layout":
		var layout struct{ Hidden, Files bool }
		if err := json.Unmarshal(e.Value, &layout); err != nil {
			return err
		}
		a.hidden = layout.Hidden
		a.files = false
		if layout.Files {
			a.browse(a.cwd)
		}
		a.preferences = false
		a.page = ""
		return nil
	case "option":
		var option struct {
			Name  string
			Value json.RawMessage
		}
		if err := json.Unmarshal(e.Value, &option); err != nil {
			return err
		}
		if option.Name == "terminalTheme" {
			var name string
			if json.Unmarshal(option.Value, &name) != nil || !slices.Contains([]string{"Auto", "Midnight", "Paper"}, name) {
				return fmt.Errorf("invalid terminal theme")
			}
			a.opts.TerminalTheme = name
			return nil
		}
		if option.Name == "queue" {
			var mode string
			if json.Unmarshal(option.Value, &mode) != nil || !slices.Contains([]string{"Queue", "Steer", "Interrupt", "Pause", "Off"}, mode) {
				return fmt.Errorf("invalid queue mode")
			}
			a.opts.Queue = mode
			return nil
		}
		if option.Name == "opacity" {
			var n float64
			if err := json.Unmarshal(option.Value, &n); err != nil {
				return err
			}
			a.opts.Opacity = max(10, min(100, n))
			return nil
		}
		target := map[string]*bool{"compact": &a.opts.Compact, "voice": &a.opts.Voice, "cmdEnter": &a.opts.CmdEnter,
			"escape": &a.opts.Escape, "light": &a.opts.Light, "sky": &a.opts.Sky, "frosted": &a.opts.Frosted}[option.Name]
		if target != nil {
			return json.Unmarshal(option.Value, target)
		}
	case "configure":
		var choice struct{ ID, Value string }
		if err := json.Unmarshal(e.Value, &choice); err != nil {
			return err
		}
		return a.configureChoice(choice.ID, choice.Value)
	case "newChat":
		if !a.tabsLocked() {
			a.preferences = false
			a.page = ""
			a.newTab()
			return nil
		}
	case "toggleSidebar":
		a.hidden = !a.hidden
		return nil
	case "toggleFiles":
		a.toggleFiles()
		return nil
	}
	return fmt.Errorf("invalid or unavailable action %q", e.Action)
}
