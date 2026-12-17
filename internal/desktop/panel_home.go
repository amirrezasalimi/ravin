package desktop

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type panelChoice struct {
	kind, title, icon, key string
}

var panelChoices = []panelChoice{
	{"browser", "Browser", "globe", "B"},
	{"files", "File viewer", "folder", "F"},
	{"terminal", "Terminal", "terminal", "T"},
	{"chat", "New chat", "chat", "S"},
	{"fork", "Fork chat", "git-branch", "K"},
	{"changes", "Changes", "document-add", "C"},
	{"history", "History", "git-commit", "H"},
}

func panelHeading(c *ui.Context, label string) {
	ui.Text(c, label).MarginTop(31).MarginBottom(11).MarginLeft(8).FontSize(11).FontWeight(600).TextColor(faint)
}

func (a *app) panelRow(c *ui.Context, icon, title, key string, disabled bool) bool {
	r := ui.Row(c.Key(title)).FillWidth().Height(32).PaddingX(8).Gap(13).Radius(7).AlignItems(ui.Center).Focusable().Label(title).Disabled(disabled)
	if disabled {
		r.Opacity(.55)
	} else {
		r.Cursor(ui.CursorPointer)
		if r.Hovered() || r.Focused() {
			r.Background(wash)
		}
	}
	r.Children(func() {
		if icon == "project" {
			a.badge(c, a.cwd, 16)
		} else {
			glyph(c, icon).Size(17, 17).TextColor(muted)
		}
		color := ink
		if icon == "plus" {
			color = muted
		}
		ui.Text(c, title).FontSize(13).FontWeight(500).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").TextColor(color)
		if key != "" {
			ui.Row(c).Size(20, 20).Radius(4).Background(glass).Center().Children(func() {
				ui.Text(c, key).FontSize(12).FontWeight(600).TextColor(faint)
			})
		}
	})
	return !disabled && r.Clicked()
}

func (a *app) panelHome(c *ui.Context, side string, p *panelStack) {
	body := ui.Scroll(c.Key("home")).Grow(1).MinHeight(0).FillWidth().Focusable().Padding(30, 17, 24)
	if p.focus {
		body.Focus()
		p.focus = false
	}
	body.Children(func() {
		if a.panelRow(c, "laptop", a.device, "", false) {
			a.section = "Devices"
			a.preferences = true
		}
		if a.panelRow(c, "project", filepath.Base(a.cwd), "", false) {
			a.section = "Projects"
			a.preferences = true
		}
		a.surface(c, "panelBranch", props{"branch": a.ref, "device": a.device, "side": side}, func() {
			if a.ref != "" && a.ref != "No ref" && a.panelRow(c, "git-branch", a.ref, "", false) {
				a.launchPanel(side, panelChoices[5])
			}
		})
		panelHeading(c, "Actions")
		if a.panelActions == nil {
			a.panelActions = map[string][]string{}
		}
		for i, cmd := range a.panelActions[a.cwd] {
			ui.Row(c.Key(cmd)).FillWidth().AlignItems(ui.Center).Children(func() {
				if flat(c, cmd).Grow(1).MinWidth(0).Clicked() {
					a.runExtension(c, props{"command": cmd})
				}
				if action(c, "close", "Remove action", false) {
					a.panelActions[a.cwd] = slices.Delete(slices.Clone(a.panelActions[a.cwd]), i, i+1)
					a.workspaceDirty = true
				}
			})
		}
		if a.panelRow(c, "plus", "Add action", "", false) {
			p.adding = !p.adding
		}
		if p.adding {
			for _, cmd := range a.lua.Commands {
				if a.panelRow(c, "command", cmd, "", slices.Contains(a.panelActions[a.cwd], cmd)) {
					a.panelActions[a.cwd] = append(a.panelActions[a.cwd], cmd)
					p.adding = false
					a.workspaceDirty = true
				}
			}
		}
		a.surface(c, "panelActions", props{"side": side}, func() {})
		panelHeading(c, "Open")
		for _, item := range panelChoices {
			disabled := item.kind == "fork" && (!a.caps.Fork || a.sid == "" || a.busy)
			a.surface(c, "panelChoice", props{"side": side, "kind": item.kind, "title": item.title, "key": item.key, "icon": item.icon}, func() {
				if a.panelRow(c, item.icon, item.title, item.key, disabled) || !disabled && body.FocusWithin() && body.Shortcut(0, ui.KeyA+ui.Key(item.key[0]-'A')) {
					a.launchPanel(side, item)
				}
			})
		}
		for _, d := range a.lua.Docks {
			if d.Name != terminalDock && a.panelRow(c.Key(d.Name), d.Icon, d.Title, "", false) {
				_ = a.showDock(d.Name, side)
			}
		}
		a.surface(c, "panelOpen", props{"side": side}, func() {})
		panelHeading(c, "Chats")
		ui.Row(c).Height(30).PaddingX(6).Gap(7).AlignItems(ui.Center).Children(func() {
			a.badge(c, a.cwd, 18)
			fadingTitle(c, filepath.Base(a.cwd), ink)
		})
		ui.Row(c).MarginLeft(16).Height(32).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "╰").TextColor(faint)
			ui.Row(c).Size(18, 18).Center().Background(glass).Radius(4).Children(func() { glyph(c, "laptop").Size(12, 12).TextColor(muted) })
			fadingTitle(c, a.device, ink)
		})
		ui.Column(c).MarginLeft(33).FillWidth().Children(func() {
			for _, r := range a.sessions {
				if r.SessionID == a.sid || r.Cwd != a.cwd {
					continue
				}
				if a.panelRow(c.Key(r.SessionID), "chat", a.title(r.SessionID), elapsed(r.UpdatedAt), a.tabsLocked()) {
					a.openSide(side, r.SessionID)
				}
			}
		})
	})
}

func (a *app) launchPanel(side string, item panelChoice) {
	switch item.kind {
	case "terminal":
		_ = a.showDock(terminalDock, side)
	case "fork":
		a.forkToPanel(side)
	case "files":
		a.openDocument(side, a.cwd)
	case "chat":
		a.openSide(side, "")
	default:
		t := &panelTab{Kind: item.kind, Title: item.title, Icon: item.icon}
		a.openPanel(side, t)
		if t.ID != 0 && (item.kind == "changes" || item.kind == "history") {
			a.loadDocument(t)
		}
	}
}

func (a *app) panelBody(c *ui.Context, side string, t *panelTab) {
	switch t.Kind {
	case "dock":
		var native parts
		if t.Key == terminalDock {
			native = parts{"terminal": func(w widget) { a.terminalView(c, w.Text) }}
		}
		data := props{"name": t.Key, "title": t.Title, "side": side}
		ui.Row(c.Key("header")).FillWidth().AlignItems(ui.Center).Children(func() {
			a.component(c, "pluginDockHeader", data, parts{"title": func(widget) { fadingTitle(c, t.Title, ink) }})
		})
		a.component(c, "pluginDock", data, native)
	case "files", "changes", "history", "commit":
		a.documentPanel(c, side, t)
	case "browser":
		ui.Text(c, "Open in your default browser").FontSize(13).TextColor(muted).MarginBottom(8)
		field := ui.TextInput(c.Key("url"), &t.input).Placeholder("https://…").FillWidth()
		if field.Changed() {
			a.workspaceDirty = true
		}
		if flat(c, "Open link").Clicked() || field.Submitted() {
			raw := strings.TrimSpace(t.input)
			if !strings.Contains(raw, "://") {
				raw = "https://" + raw
			}
			u, err := url.Parse(raw)
			if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
				a.problem = "Enter an HTTP or HTTPS address"
				return
			}
			go func() {
				if err := mygo.Shell.OpenExternal(raw); err != nil {
					a.update(func() { a.problem = err.Error() })
				}
			}()
		}
	default:
		a.component(c, "pluginPanelTab", props{"id": t.ID, "kind": strings.TrimPrefix(t.Kind, "plugin:"), "title": t.Title, "data": t.Data, "side": side}, nil)
	}
}
