package desktop

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

var iconAlias = map[string]string{
	"down": "alt-arrow-down", "lock": "lock-keyhole-unlocked", "mic": "microphone", "right": "split-columns",
	"prev": "alt-arrow-left", "next": "alt-arrow-right", "new": "pen-new-square", "chat": "chat-round-line",
	"gear": "settings", "clip": "paperclip", "branch": "git-branch", "file": "document", "pulse": "status-working",
}

func (a *app) filterEvent(name, value string) (string, bool) {
	if !slices.Contains(a.lua.Subscriptions, name) {
		return value, true
	}
	raw, _ := json.Marshal(props{"name": name, "value": value})
	out, err := a.lua.Run(`return ravin.event(...)`, "event", string(raw))
	var result struct{ Value any }
	if err == nil {
		err = json.Unmarshal([]byte(out), &result)
	}
	if err != nil {
		a.scriptError = err.Error()
		return "", false
	}
	text, ok := result.Value.(string)
	return text, ok
}

func (a *app) notify(name string, data props) {
	if !slices.Contains(a.lua.Subscriptions, name) {
		return
	}
	raw, err := json.Marshal(props{"name": name, "value": data})
	if err == nil {
		_, err = a.lua.Run(`ravin.event(...)`, "event", string(raw))
	}
	if err != nil {
		a.scriptError = err.Error()
	}
}

func (a *app) surface(c *ui.Context, name string, data props, draw func()) {
	if name == "markdownBlock" || name == "codeBlock" {
		if a.inMarkdownRenderer {
			draw()
			return
		}
		a.inMarkdownRenderer = true
		defer func() { a.inMarkdownRenderer = false }()
	}
	if name != "codeBlock" && name != "markdownBlock" && !slices.Contains(a.lua.Custom, name) {
		draw()
		return
	}
	a.component(c, name, data, parts{"body": func(widget) { draw() }})
}

func (a *app) blockRenderer() func(*ui.Context, *parser.Document, int) bool {
	if len(a.lua.Blocks) == 0 {
		return nil
	}
	return func(c *ui.Context, d *parser.Document, i int) bool {
		kind := d.Block(i).Kind.String()
		if !slices.Contains(a.lua.Blocks, kind) && !slices.Contains(a.lua.Blocks, "*") {
			return false
		}
		var runs []props
		for _, in := range d.Inlines(i) {
			runs = append(runs, props{"kind": in.Kind.String(), "text": in.Text, "dest": in.Dest, "title": in.Title, "start": in.Start, "end": in.End})
		}
		handled := true
		a.surface(c, "markdownBlock", props{"kind": kind, "text": d.Lines(i), "index": i, "inlines": runs}, func() { handled = false })
		return handled
	}
}

func (a *app) codeRenderer() func(*ui.Context, *markdown.CodeBlockView) {
	if !a.lua.Code {
		return nil
	}
	return func(c *ui.Context, b *markdown.CodeBlockView) {
		a.surface(c, "codeBlock", props{"language": b.Language, "info": b.Info, "text": b.Code(), "line": b.SourceLine(), "open": b.Open}, func() { markdown.DefaultCodeBlock(c, b) })
	}
}

var epoch = time.Now()

func (a *app) pluginTick(c *ui.Context) {
	wait, err := a.lua.Run(`return ravin.tick(...)`, "timers", strconv.FormatInt(time.Since(epoch).Milliseconds(), 10))
	if a.ctx != nil && a.update != nil {
		if err := a.lua.Dispatch(a.ctx, a.cwd, a.configDir, a.update, func(err error) { a.scriptError = err.Error() }, func(id string, img image.Image) {
			if a.pictures == nil {
				a.pictures = map[string]*ui.Bitmap{}
			}
			if len(a.pictures) >= 16 {
				a.scriptError = "Plugin image limit reached"
				return
			}
			a.pictures[id] = ui.NewBitmap(img)
		}); err != nil {
			a.scriptError = err.Error()
		}
	}
	if err != nil {
		a.scriptError = err.Error()
		c.After(time.Second)
		return
	}
	if ms, err := strconv.ParseFloat(wait, 64); err == nil {
		c.After(time.Duration(max(1, min(ms, 86400000))) * time.Millisecond)
	}
}

func (a *app) runExtension(c *ui.Context, e props) {
	if _, ok := e["draft"]; !ok {
		e["draft"] = a.draft
	}
	raw, err := json.Marshal(e)
	if err == nil {
		var out string
		out, err = a.lua.Run(`return ravin.click(...)`, "extension", string(raw))
		if err == nil {
			err = a.applyAction(out)
		}
	}
	if err != nil {
		a.scriptError = err.Error()
	}
	if c != nil {
		c.After(0)
	}
}

func (a *app) pluginMenu(c *ui.Context, m *ui.Menu, kind string, data props) {
	for _, entry := range a.lua.Menus {
		if entry.Kind == kind && m.Item(entry.Label).Chosen() {
			a.runExtension(c, props{"menu": entry.Key, "context": data})
		}
	}
}

func (a *app) moveTab(from, to int) {
	if a.busy || from == to || to < 0 || to >= len(a.tabs) {
		return
	}
	active := a.tabs[a.current].key
	t := a.tabs[from]
	if from < to {
		copy(a.tabs[from:to], a.tabs[from+1:to+1])
	} else {
		copy(a.tabs[to+1:from+1], a.tabs[to:from])
	}
	a.tabs[to] = t
	for i, tab := range a.tabs {
		if tab.key == active {
			a.current = i
			break
		}
	}
	a.workspaceDirty = true
}

func (a *app) extensionAction(name string, raw json.RawMessage) error {
	if name == "dock" {
		var d struct{ Name, Side string }
		if err := json.Unmarshal(raw, &d); err != nil {
			if err := json.Unmarshal(raw, &d.Name); err != nil {
				return err
			}
		}
		return a.showDock(d.Name, d.Side)
	}
	if name == "notice" {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		a.notice, a.noticeUntil = text, time.Now().Add(4*time.Second)
		return nil
	}
	var v struct {
		Kind, Ref, Text string
		Data            json.RawMessage
		Key             *int
		Index           int
		Append          bool
		Selection       bool
		Chip            *draftChip
	}
	if name == "command" {
		var cmd string
		if err := json.Unmarshal(raw, &cmd); err != nil {
			return err
		}
		a.openPalette(cmd)
		return nil
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
	}
	i := a.current
	if v.Key != nil {
		i = -1
		for j, t := range a.tabs {
			if t.key == *v.Key {
				i = j
				break
			}
		}
		if i < 0 {
			return fmt.Errorf("tab closed")
		}
	}
	switch name {
	case "cancel":
		if p := a.tabs[i].pages; p != nil && p.queued != "" {
			p.queued = ""
			return nil
		}
		if i != a.current {
			return fmt.Errorf("select the active chat")
		}
		if a.asking {
			a.stop()
		}
		return nil
	case "compose":
		if a.tabs[i].kind != "" {
			return fmt.Errorf("select a chat")
		}
		t := &a.tabs[i]
		if v.Chip != nil {
			return t.addChip(*v.Chip)
		}
		text, ok := a.filterEvent("compose", v.Text)
		if !ok {
			return nil
		}
		target := &a.tabs[i].draft
		if i == a.current {
			target = &a.draft
		}
		if v.Selection {
			r := []rune(*target)
			start, end := min(t.selectionStart, len(r)), min(t.selectionEnd, len(r))
			*target = string(r[:start]) + text + string(r[end:])
			t.selectionStart = start + len([]rune(text))
			t.selectionEnd = t.selectionStart
			t.restoreCaret = true
		} else if v.Append {
			*target += text
		} else {
			*target = text
		}
		return nil
	}
	if a.busy && !(name == "send" && a.asking && a.queueMode() != "Off") || a.loading != nil {
		return fmt.Errorf("workspace busy")
	}
	switch name {
	case "send":
		if i != a.current || a.tabs[i].kind != "" || strings.HasPrefix(a.draft, "/:") {
			return fmt.Errorf("select a chat draft")
		}
		a.send()
	case "openTab":
		for _, spec := range a.lua.Tabs {
			if spec.Kind != v.Kind {
				continue
			}
			a.page, a.preferences = "", false
			for j, t := range a.tabs {
				if t.kind == v.Kind && t.ref == v.Ref && t.dir == a.cwd {
					if v.Data != nil {
						a.tabs[j].data = v.Data
					}
					a.activate(j)
					return nil
				}
			}
			a.serial++
			a.tabs = append(a.tabs, chatTab{key: a.serial, kind: v.Kind, ref: v.Ref, data: v.Data, dir: a.cwd})
			a.activate(len(a.tabs) - 1)
			a.hook("tab.open", fmt.Sprint(a.serial))
			return nil
		}
		return fmt.Errorf("unknown tab kind %q", v.Kind)
	case "activateTab":
		a.page, a.preferences = "", false
		a.activate(i)
	case "closeTab":
		a.closeTab(i)
	case "moveTab":
		a.moveTab(i, v.Index)
	}
	return nil
}

func (a *app) openPalette(filter string) {
	a.palette, a.paletteFocus = true, true
	a.paletteEnter, a.paletteIndex = false, 0
	a.commandFilter = filter
}

func (a *app) pluginShortcuts(c *ui.Context) {
	if a.dialog != "" || a.renaming != "" || a.updates.open {
		return
	}
	if c.Shortcut(ui.Super|ui.Shift, ui.KeyP) {
		if a.palette {
			a.palette = false
		} else if id := a.hoverSession; id != "" && !a.preferences && !a.hidden && a.renaming == "" {
			a.placeSessions([]string{id}, "", !a.pinned[id])
		} else {
			a.openPalette("")
		}
	}
	if a.palette && c.Shortcut(0, ui.KeyEscape) {
		a.palette = false
		return
	}
	if a.palette {
		return
	}
	scope := "chat"
	if a.preferences {
		scope = "settings"
	} else if a.page != "" {
		scope = "page"
	} else if k := a.tabs[a.current].kind; k != "" {
		scope = k
	}
	for _, s := range a.lua.Shortcuts {
		if s.Scope != "global" && s.Scope != scope {
			continue
		}
		var mods ui.Modifiers
		var key ui.Key
		for _, part := range strings.Split(s.Keys, "+") {
			switch part {
			case "cmd":
				mods |= ui.Super
			case "ctrl":
				mods |= ui.Ctrl
			case "alt":
				mods |= ui.Alt
			case "shift":
				mods |= ui.Shift
			case "`":
				key = ui.KeyBackquote
			default:
				if len(part) == 1 && part[0] >= 'a' && part[0] <= 'z' {
					key = ui.KeyA + ui.Key(part[0]-'a')
				}
			}
		}
		if mods != 0 && key != 0 && c.Shortcut(mods, key) {
			a.runExtension(c, props{"command": s.Command})
			return
		}
	}
}

func (a *app) commandPalette(c *ui.Context) {
	if !a.palette {
		return
	}
	width, _ := c.Size()
	box := ui.Column(c.Key("commands")).Absolute().Top(52).Left((width-400)/2).Width(400).MaxHeight(380).Padding(10).Gap(6).Radius(12).Background(popoverBG).Border(1, edge).ZIndex(200)
	if box.PressedOutside() {
		a.palette = false
		return
	}
	box.Children(func() {
		field := ui.TextInput(c.Key("filter"), &a.commandFilter).Placeholder("Search plugin commands, tabs and panels").FillWidth()
		if a.paletteFocus {
			field.Focus()
			a.paletteFocus = false
		}
		if field.Changed() {
			a.paletteIndex = 0
		}
		enter := a.paletteEnter
		a.paletteEnter = false
		field.OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyUp:
				a.paletteIndex = max(0, a.paletteIndex-1)
			case ui.KeyDown:
				a.paletteIndex++
			case ui.KeyEnter:
				a.paletteEnter = true
			case ui.KeyEscape:
				a.palette = false
			default:
				return false
			}
			return true
		})
		match := func(name string) bool {
			return strings.Contains(strings.ToLower(name), strings.ToLower(a.commandFilter))
		}
		ui.Scroll(c.Key("results")).FillWidth().Height(270).Children(func() {
			count := 0
			choose := func(icon, title string) bool {
				selected := count == a.paletteIndex
				count++
				return nav(c.Key(count), icon, title, selected) || selected && enter
			}
			for _, name := range a.lua.Commands {
				if !match(name) {
					continue
				}
				if choose("command", name) {
					a.palette = false
					a.runExtension(c, props{"command": name})
				}
			}
			for _, tab := range a.lua.Tabs {
				if !match(tab.Title) {
					continue
				}
				if choose(tab.Icon, tab.Title) {
					raw, _ := json.Marshal(props{"kind": tab.Kind})
					if err := a.extensionAction("openTab", raw); err != nil {
						a.scriptError = err.Error()
					}
					a.palette = false
				}
			}
			for _, dock := range a.lua.Docks {
				if !match(dock.Title) {
					continue
				}
				if choose(dock.Icon, dock.Title) {
					_ = a.showDock(dock.Name, "")
					a.palette = false
				}
			}
			a.paletteIndex = min(a.paletteIndex, max(0, count-1))
			if count == 0 {
				ui.Text(c, "No matching plugin commands or tabs").TextColor(muted)
			}
		})
	})
}

func (a *app) showDock(name, side string) error {
	if name != "" {
		found := false
		for _, d := range a.lua.Docks {
			if d.Name == name {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("unknown dock %q", name)
		}
	}
	if side == "" {
		side = "right"
		if name != "" && (a.opts.LeftDock == name || a.opts.Dock != "" && a.opts.Dock != name && a.opts.LeftDock == "") {
			side = "left"
		}
	}
	dest, other := &a.opts.Dock, &a.opts.LeftDock
	if side == "left" {
		dest, other = other, dest
	} else if side != "right" {
		return fmt.Errorf("invalid dock side")
	}
	if name != "" && *other == name {
		*other = *dest
	}
	*dest = name
	a.focusTerminal = name == terminalDock
	if a.opts.LeftDock != terminalDock && a.opts.Dock != terminalDock {
		a.terminalFocused = false
	}
	a.preferences = false
	a.focusPrompt = name == ""
	a.notify("panel.changed", props{"side": side, "name": name, "left": a.opts.LeftDock, "right": a.opts.Dock})
	return nil
}

func (a *app) docked(c *ui.Context, center func(), width float32) (func(), float32) {
	minimum := float32(390)
	if a.preferences {
		return center, minimum
	}
	for _, side := range []string{"right", "left"} {
		id, size, other := a.opts.Dock, &a.opts.DockWidth, "left"
		if side == "left" {
			id, size, other = a.opts.LeftDock, &a.opts.LeftDockWidth, "right"
		}
		if id == "" {
			continue
		}
		for _, dock := range a.lua.Docks {
			if dock.Name != id {
				continue
			}
			initial, limit := float32(260), float32(460)
			if id == terminalDock {
				initial, limit = 410, 1000
			}
			if *size < 190 {
				*size = initial
			}
			inner, innerMin := center, minimum
			panel := func() {
				ui.Column(c.Key("dock:" + id)).Fill().MinWidth(0).Clip().Background(frost).Padding(10).Radius(12).Gap(8).Children(func() {
					ui.Row(c.Key("header")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						glyph(c, dock.Icon)
						a.component(c, "pluginDockHeader", props{"name": id, "side": side, "title": dock.Title}, parts{
							"title": func(widget) { fadingTitle(c, dock.Title, ink) },
						})
						if action(c.Key("move"), "split-columns", "Move panel "+other, false) {
							_ = a.showDock(id, other)
							c.After(0)
						}
						if action(c.Key("close"), "close", "Close panel", false) {
							_ = a.showDock("", side)
							c.After(0)
						}
					})
					var native parts
					if id == terminalDock {
						native = parts{"terminal": func(w widget) { a.terminalView(c, w.Text) }}
					}
					a.component(c, "pluginDock", props{"name": id, "side": side}, native)
				})
			}
			if width < minimum+194 {
				center = func() {
					inner()
					overlay := ui.Column(c.Key("overlay:"+id)).Absolute().Top(4).Bottom(4).Width(min(*size, width-16)).ZIndex(80).Background(popoverBG).Radius(12).Border(1, edge)
					if side == "left" {
						overlay.Left(4)
					} else {
						overlay.Right(4)
					}
					overlay.Children(panel)
				}
				continue
			}
			minimum += 194
			center = func() {
				if side == "left" {
					ui.Split(c.Key("split:"+id), size, panel, inner).SplitReset(initial).SplitGap(4).SplitLimits(ui.SplitLimits{FirstMin: 190, FirstMax: limit, SecondMin: innerMin}).Fill()
				} else {
					ui.Split(c.Key("split:"+id), size, inner, panel).SplitSecond().SplitReset(initial).SplitGap(4).SplitLimits(ui.SplitLimits{FirstMin: innerMin, SecondMin: 190, SecondMax: limit}).Fill()
				}
			}
		}
	}
	return center, minimum
}
